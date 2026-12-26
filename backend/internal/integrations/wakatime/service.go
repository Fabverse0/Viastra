package wakatime

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/integrations/outbound"
	"github.com/Fabverse0/viastra/backend/internal/integrations/wakatime/wakatimedb"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

const (
	provider = "wakatime"
	// The scope that durations need. It is what the user has to choose, because WakaTime
	// does not say what a token may do.
	scope = "read_heartbeats"
	// A little less than three hours, see the interval of GitHub.
	syncInterval = 2*time.Hour + 55*time.Minute
	// freshDays are counted again each time, today included. They touch at most seven
	// calendar dates, which is what the free plan shows.
	freshDays = 6
	// maxSummaryDays covers a yearly review.
	maxSummaryDays = 366
)

type wakatimeError string

func (e wakatimeError) Error() string { return string(e) }

const (
	errInvalidToken wakatimeError = "invalid_token"
	errAPIKey       wakatimeError = "api_key_not_supported" //nolint:gosec // A code, not a key.
	errInvalidRange wakatimeError = "invalid_range"
)

// Summary is the coding time of a period. Days without any are left out.
type Summary struct {
	From         string        `json:"from"`
	To           string        `json:"to"`
	TotalSeconds int64         `json:"totalSeconds"`
	Days         []DayTime     `json:"days"`
	Projects     []ProjectTime `json:"projects"` // The longest first.
}

type DayTime struct {
	Date    string `json:"date"`
	Seconds int64  `json:"seconds"`
}

type ProjectTime struct {
	Name    string `json:"name"`
	Seconds int64  `json:"seconds"`
}

type Service struct {
	pool         *pgxpool.Pool
	queries      *wakatimedb.Queries
	integrations *integrations.Service
	client       client
	now          func() time.Time
	changed      func(pgtype.UUID)
	logger       *slog.Logger
}

// NewService calls changed after a sync that changed what a user sees. A nil
// transport means the network.
func NewService(
	pool *pgxpool.Pool, integrationService *integrations.Service, transport http.RoundTripper,
	now func() time.Time, changed func(pgtype.UUID), logger *slog.Logger,
) *Service {
	return &Service{
		pool: pool, queries: wakatimedb.New(pool), integrations: integrationService,
		client: client{out: outbound.New(apiHost, maxAnswer, transport), now: now}, now: now, changed: changed, logger: logger,
	}
}

// Source is what a job runs.
func (s *Service) Source() integrations.Source {
	return integrations.Source{Provider: provider, Interval: syncInterval, Sync: s.sync}
}

// connect checks a token once and stores it.
func (s *Service) connect(ctx context.Context, user auth.User, raw string) (integrations.Integration, error) {
	raw = strings.TrimSpace(raw)
	if apiKey.MatchString(raw) {
		return integrations.Integration{}, errAPIKey
	}
	if !validToken.MatchString(raw) {
		return integrations.Integration{}, errInvalidToken
	}
	if !s.integrations.CanStore() {
		return integrations.Integration{}, secret.ErrNoKey
	}
	loc, err := loadZone(user)
	if err != nil {
		return integrations.Integration{}, err
	}
	token := secret.New(raw)
	if _, _, err := s.client.sessions(ctx, token, dateOf(s.now(), loc), user.TimeZone, true); err != nil {
		return integrations.Integration{}, err
	}
	if err := s.integrations.Connect(ctx, user.ID, provider, []string{scope}, integrations.Tokens{Access: token}); err != nil {
		return integrations.Integration{}, err
	}
	return s.integrations.Status(ctx, user.ID, provider)
}

// Summarize adds up the coding time of the days from one date to another, both included.
func (s *Service) Summarize(ctx context.Context, userID pgtype.UUID, from, to time.Time) (Summary, error) {
	if to.Before(from) || to.Sub(from) >= maxSummaryDays*24*time.Hour {
		return Summary{}, errInvalidRange
	}
	summary := Summary{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Days: []DayTime{}, Projects: []ProjectTime{}}
	days, err := s.queries.ListCodingDays(ctx, wakatimedb.ListCodingDaysParams{UserID: userID, FromDay: pgDate(from), ToDay: pgDate(to)})
	if err != nil {
		return Summary{}, err
	}
	for _, row := range days {
		if row.Seconds > 0 {
			summary.TotalSeconds += row.Seconds
			summary.Days = append(summary.Days, DayTime{row.Day.Time.Format(time.DateOnly), row.Seconds})
		}
	}
	projects, err := s.queries.ListProjectTimes(ctx, wakatimedb.ListProjectTimesParams{UserID: userID, FromDay: pgDate(from), ToDay: pgDate(to)})
	if err != nil {
		return Summary{}, err
	}
	for _, row := range projects {
		summary.Projects = append(summary.Projects, ProjectTime{row.Project, row.Seconds})
	}
	return summary, nil
}

func (s *Service) sync(ctx context.Context, conn integrations.Connection, user auth.User) (string, error) {
	loc, err := loadZone(user)
	if err != nil {
		return "", err
	}
	now := s.now()
	today, latest := day.Of(now, loc), dateOf(now, loc)
	from := today.AddDate(0, 0, 1-freshDays)
	rows, err := s.queries.ListCodingDays(ctx, wakatimedb.ListCodingDaysParams{UserID: user.ID, FromDay: pgDate(from), ToDay: pgDate(latest)})
	if err != nil {
		return "", err
	}
	stored := make(map[time.Time]wakatimedb.ListCodingDaysRow, len(rows))
	for _, row := range rows {
		stored[row.Day.Time] = row
	}
	changed := false
	defer func() {
		if changed {
			s.changed(user.ID)
		}
	}()
	store := func(date time.Time, found *codingDay) error {
		differs, err := s.replace(ctx, conn, date, found)
		changed = changed || differs
		return err
	}

	// The newest first, and each day as soon as it is known, so that a slow service or a
	// date that fails does not hold up the others.
	found := map[time.Time]*codingDay{}
	// doubtful holds days that lost time to an empty answer. Beyond the history that the
	// plan shows, that means nothing.
	doubtful := map[time.Time]*codingDay{}
	var failed error
	nextKnown := true
	for date := latest; !date.Before(from); date = date.AddDate(0, 0, -1) {
		sessions, shown, err := s.client.sessions(ctx, conn.Tokens.Access, date, user.TimeZone, date.Equal(latest))
		if ctx.Err() != nil {
			return "", integrations.ErrUnfinished
		}
		_, refused := errors.AsType[integrations.RefusedError](err)
		_, limited := errors.AsType[integrations.LimitedError](err)
		if refused || limited {
			return "", err
		}
		if err != nil {
			s.logger.WarnContext(ctx, "WakaTime did not deliver one date", "days_ago", int(latest.Sub(date).Hours()/24), "error", err)
			if date.Equal(latest) {
				failed = err
			}
			nextKnown = false
			continue
		}
		if !shown {
			break
		}
		split(found, sessions, date, loc)
		// A day ends at 03:00 on the next date, so it needs that one too.
		complete := nextKnown && !date.After(today)
		nextKnown = true
		if len(sessions) > 0 {
			for doubted, less := range doubtful {
				if err := store(doubted, less); err != nil {
					return "", err
				}
			}
			clear(doubtful)
		}
		if !complete {
			continue
		}
		coded, before := found[date], stored[date]
		if len(sessions) == 0 && before.Seconds > coded.total() {
			if coded == nil {
				coded = &codingDay{last: before.LastActiveAt.Time}
			}
			doubtful[date] = coded
			continue
		}
		if coded == nil {
			continue
		}
		if err := store(date, coded); err != nil {
			return "", err
		}
	}
	return "", failed
}

// replace stores the numbers of one day in place of the earlier ones.
func (s *Service) replace(ctx context.Context, conn integrations.Connection, date time.Time, found *codingDay) (changed bool, err error) {
	times := found.seconds()
	last := found.last.UTC().Truncate(time.Microsecond)
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// An import can add the same day.
		if err := auth.HoldOffImport(ctx, tx, conn.UserID); err != nil {
			return err
		}
		if err := s.integrations.Hold(ctx, tx, conn); err != nil {
			return err
		}
		q := s.queries.WithTx(tx)
		row, err := q.UpsertCodingDay(ctx, wakatimedb.UpsertCodingDayParams{
			UserID: conn.UserID, Day: pgDate(date), LastActiveAt: pgtype.Timestamptz{Time: last, Valid: true},
		})
		if err != nil {
			return err
		}
		stored, err := q.ListCodingTimes(ctx, wakatimedb.ListCodingTimesParams{CodingDayID: row.ID, UserID: conn.UserID})
		if err != nil {
			return err
		}
		before := make(map[string]int32, len(stored))
		for _, project := range stored {
			before[project.Project] = project.Seconds
		}
		if changed = !maps.Equal(before, times); changed {
			if err := q.DeleteCodingTimes(ctx, wakatimedb.DeleteCodingTimesParams{CodingDayID: row.ID, UserID: conn.UserID}); err != nil {
				return err
			}
			rows := make([]wakatimedb.AddCodingTimesParams, 0, len(times))
			for project, seconds := range times {
				rows = append(rows, wakatimedb.AddCodingTimesParams{CodingDayID: row.ID, UserID: conn.UserID, Project: project, Seconds: seconds})
			}
			if _, err := q.AddCodingTimes(ctx, rows); err != nil {
				return err
			}
			if err := q.TouchCodingDay(ctx, wakatimedb.TouchCodingDayParams{ID: row.ID, UserID: conn.UserID}); err != nil {
				return err
			}
		}
		return timeline.AppendDays(ctx, tx, conn.UserID, []timeline.Day{codingEvent(row.ID, date, times, last)})
	})
	return changed && err == nil, err
}

// codingEvent counts full minutes, so that a few seconds more are no new event.
func codingEvent(id pgtype.UUID, date time.Time, times map[string]int32, last time.Time) timeline.Day {
	total := 0
	for _, seconds := range times {
		total += int(seconds)
	}
	if total -= total % 60; total == 0 {
		return timeline.Day{Type: timeline.CodingCleared, EntityID: id, Date: date}
	}
	projects := slices.SortedFunc(maps.Keys(times), func(a, b string) int {
		return cmp.Or(cmp.Compare(times[b], times[a]), cmp.Compare(a, b))
	})
	return timeline.Day{
		Type: timeline.CodingRecorded, EntityID: id, Date: date, At: last,
		Seconds: total, Projects: projects[:min(len(projects), timeline.MaxProjects)],
	}
}

func loadZone(user auth.User) (*time.Location, error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return nil, errors.New("load the time zone of the user")
	}
	return loc, nil
}

// dateOf is the date on the calendar, which changes at midnight.
func dateOf(at time.Time, loc *time.Location) time.Time {
	y, m, d := at.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

func pgDate(date time.Time) pgtype.Date { return pgtype.Date{Time: date, Valid: true} }
