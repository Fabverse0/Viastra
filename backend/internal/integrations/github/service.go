package github

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/integrations/github/githubdb"
	"github.com/Fabverse0/viastra/backend/internal/integrations/outbound"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

const (
	provider = "github"
	// Shorter than an hour, so that a scheduler that calls every 30 minutes and is a
	// little early does not make it an hour and a half.
	syncInterval = 55 * time.Minute
	// countedDays are counted again each time, today included. Work on another branch
	// appears when it is merged, on the days when it was written.
	countedDays = 31
	// When commits that GitHub did not deliver are asked for again. A fault may be over
	// at the next sync, and anything else takes someone to change it.
	retryFault = 50 * time.Minute
	retryOther = 23 * time.Hour
)

type githubError string

func (e githubError) Error() string { return string(e) }

const (
	errInvalidToken githubError = "invalid_token"
	errClassicToken githubError = "classic_token"
	errNotFound     githubError = "not_found"
)

// Repo is a repository as the user sees it.
type Repo struct {
	ID                 pgtype.UUID `json:"id"`
	Name               string      `json:"name"` // With its owner.
	Description        string      `json:"description"`
	Language           *string     `json:"language"`
	URL                string      `json:"url"`
	Private            bool        `json:"private"`
	Fork               bool        `json:"fork"`
	PushedAt           *time.Time  `json:"pushedAt"`
	PortfolioCandidate bool        `json:"portfolioCandidate"`
	InTimeline         bool        `json:"inTimeline"`
	CommitsRefused     bool        `json:"commitsRefused"` // The token may not read them.
	MissingSince       *time.Time  `json:"missingSince"`
}

type Service struct {
	pool         *pgxpool.Pool
	queries      *githubdb.Queries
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
		pool: pool, queries: githubdb.New(pool), integrations: integrationService,
		client: client{out: outbound.New(apiHost, maxAnswer, transport), now: now}, now: now, changed: changed, logger: logger,
	}
}

// Source is what a job runs.
func (s *Service) Source() integrations.Source {
	return integrations.Source{Provider: provider, Interval: syncInterval, Sync: s.sync}
}

// connect checks a token once and stores it.
func (s *Service) connect(ctx context.Context, userID pgtype.UUID, raw string) (integrations.Integration, error) {
	raw = strings.TrimSpace(raw)
	if classicToken.MatchString(raw) {
		return integrations.Integration{}, errClassicToken
	}
	if !validToken.MatchString(raw) {
		return integrations.Integration{}, errInvalidToken
	}
	if !s.integrations.CanStore() {
		return integrations.Integration{}, secret.ErrNoKey
	}
	token := secret.New(raw)
	login, err := s.client.account(ctx, token)
	if err != nil {
		return integrations.Integration{}, err
	}
	// GitHub does not tell what a fine-grained token may do, so there are no scopes to store.
	if err := s.integrations.ConnectAccount(ctx, userID, provider, login, nil, integrations.Tokens{Access: token}); err != nil {
		return integrations.Integration{}, err
	}
	if err := s.queries.RetryCounts(ctx, userID); err != nil {
		return integrations.Integration{}, err
	}
	return s.integrations.Status(ctx, userID, provider)
}

func (s *Service) list(ctx context.Context, userID pgtype.UUID) ([]Repo, error) {
	rows, err := s.queries.ListRepos(ctx, userID)
	if err != nil {
		return nil, err
	}
	repos := make([]Repo, 0, len(rows))
	for _, row := range rows {
		repos = append(repos, toRepo(row.GithubRepo, row.Refused))
	}
	return repos, nil
}

type choices struct {
	portfolioCandidate, inTimeline *bool
}

// choose stores what the user decided about a repository. Leaving it out of the
// timeline hides its earlier commits as well, and taking it in shows them again.
func (s *Service) choose(ctx context.Context, userID, id pgtype.UUID, input choices) (Repo, error) {
	var updated githubdb.GithubRepo
	var refused bool
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// In the same order as a sync, so that the two never wait for each other.
		if err := auth.HoldOffImport(ctx, tx, userID); err != nil {
			return err
		}
		// What GitHub refused may not matter after this choice. A sync holds the connection
		// before it takes a repository, so this comes first as well.
		if input.inTimeline != nil {
			if err := s.integrations.RetryRefused(ctx, tx, userID, provider, s.now()); err != nil {
				return err
			}
		}
		q := s.queries.WithTx(tx)
		row, err := q.GetRepoForUpdate(ctx, githubdb.GetRepoForUpdateParams{ID: id, UserID: userID})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		before := inTimeline(row)
		if input.portfolioCandidate != nil {
			row.PortfolioCandidate = *input.portfolioCandidate
		}
		if input.inTimeline != nil {
			row.InTimeline = pgtype.Bool{Bool: *input.inTimeline, Valid: true}
		}
		updated, err = q.UpdateRepo(ctx, githubdb.UpdateRepoParams{
			ID: id, UserID: userID, PortfolioCandidate: row.PortfolioCandidate, InTimeline: row.InTimeline,
		})
		if err != nil {
			return err
		}
		if before != inTimeline(updated) {
			// Its commits were not counted while it was left out.
			if err := q.ForgetCount(ctx, githubdb.ForgetCountParams{RepoID: id, UserID: userID}); err != nil {
				return err
			}
		}
		if refused, err = q.IsRefused(ctx, githubdb.IsRefusedParams{RepoID: id, UserID: userID}); err != nil || input.inTimeline == nil {
			return err
		}
		return showAgain(ctx, tx, userID, []githubdb.GithubRepo{updated})
	})
	return toRepo(updated, refused), err
}

// showAgain tells the timeline about every stored day of these repositories, after they
// were hidden, shown or renamed.
func showAgain(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, repos []githubdb.GithubRepo) error {
	if len(repos) == 0 {
		return nil
	}
	byID := make(map[pgtype.UUID]githubdb.GithubRepo, len(repos))
	ids := make([]pgtype.UUID, 0, len(repos))
	for _, repo := range repos {
		byID[repo.ID] = repo
		ids = append(ids, repo.ID)
	}
	days, err := githubdb.New(tx).ListAllCommitDays(ctx, githubdb.ListAllCommitDaysParams{UserID: userID, RepoIds: ids})
	if err != nil {
		return err
	}
	events := make([]timeline.Day, 0, len(days))
	for _, counted := range days {
		events = append(events, commitEvent(byID[counted.RepoID], counted.Day.Time, int(counted.Commits), counted.LastCommitAt.Time))
	}
	return timeline.AppendDays(ctx, tx, userID, events)
}

func (s *Service) sync(ctx context.Context, conn integrations.Connection, user auth.User) (string, error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return "", errors.New("load the time zone of the user")
	}
	// The name can change, and commits are looked up by it.
	login, err := s.client.account(ctx, conn.Tokens.Access)
	if err != nil {
		return "", err
	}
	changed := false
	defer func() {
		if changed {
			s.changed(user.ID)
		}
	}()
	found, err := s.client.repos(ctx, conn.Tokens.Access, conn.Marker)
	if err != nil {
		return "", err
	}
	if !found.unchanged {
		if changed, err = s.storeRepos(ctx, conn, found); err != nil {
			return "", err
		}
	}
	rows, err := s.queries.ListReposToCount(ctx, githubdb.ListReposToCountParams{
		UserID: user.ID, TimeZone: user.TimeZone, Now: pgtype.Timestamptz{Time: s.now(), Valid: true},
	})
	if err != nil {
		return "", err
	}
	today := day.Of(s.now(), loc)
	w := window{from: today.AddDate(0, 0, 1-countedDays), to: today, loc: loc}
	for _, row := range rows {
		counted, err := s.count(ctx, conn, login, row.GithubRepo, w)
		changed = changed || counted
		if ctx.Err() != nil {
			return "", integrations.ErrUnfinished
		}
		if trouble, ok := errors.AsType[repoError](err); ok {
			err = s.postpone(ctx, row.GithubRepo, trouble)
		}
		if err != nil {
			return "", err
		}
	}
	refused, err := s.queries.HasRefusedRepos(ctx, user.ID)
	if err != nil {
		return "", err
	}
	if refused {
		return login, integrations.RefusedError{Reason: integrations.ReasonMissingPermission, Partly: true}
	}
	return login, nil
}

// postpone leaves a repository alone for a while. The log does not name it.
func (s *Service) postpone(ctx context.Context, repo githubdb.GithubRepo, trouble repoError) error {
	s.logger.WarnContext(ctx, "GitHub did not deliver the commits of a repository, it is asked again later", "repo_id", repo.ID, "error", trouble.error)
	wait := retryOther
	if errors.Is(trouble, outbound.ErrTemporary) {
		wait = retryFault
	}
	now := s.now()
	return s.queries.PostponeCount(ctx, githubdb.PostponeCountParams{
		RepoID: repo.ID, UserID: repo.UserID, RetryAt: pgtype.Timestamptz{Time: now.Add(wait), Valid: true},
		RefusedAt: pgtype.Timestamptz{Time: now, Valid: trouble.refused},
	})
}

// storeRepos also hides what turned private and gives renamed repositories their new
// name in the timeline.
func (s *Service) storeRepos(ctx context.Context, conn integrations.Connection, found listing) (changed bool, err error) {
	params := make([]githubdb.UpsertRepoParams, 0, len(found.repos))
	listed := make([]int64, 0, len(found.repos))
	for _, repo := range found.repos {
		if repo.ID <= 0 || !validName.MatchString(repo.FullName) || slices.Contains(listed, repo.ID) {
			continue
		}
		listed = append(listed, repo.ID)
		row := githubdb.UpsertRepoParams{
			UserID: conn.UserID, GithubID: repo.ID, FullName: repo.FullName, Private: repo.Private, Fork: repo.Fork,
			// Built here, because a page turns it into a link.
			Url: webBase + repo.FullName,
		}
		if repo.Description != nil {
			row.Description = clean(*repo.Description, maxDescriptionRunes)
		}
		if repo.Language != nil {
			language := clean(*repo.Language, maxLanguageRunes)
			row.Language = pgtype.Text{String: language, Valid: language != ""}
		}
		if repo.PushedAt != nil {
			row.PushedAt = pgtype.Timestamptz{Time: repo.PushedAt.Truncate(time.Microsecond), Valid: true}
		}
		params = append(params, row)
	}
	err = s.store(ctx, conn, func(tx pgx.Tx, q *githubdb.Queries) error {
		rows, err := q.ListReposForUpdate(ctx, conn.UserID)
		if err != nil {
			return err
		}
		before := make(map[pgtype.UUID]githubdb.GithubRepo, len(rows))
		for _, row := range rows {
			before[row.ID] = row
		}
		var failed error
		q.UpsertRepo(ctx, params).Exec(func(_ int, err error) { failed = cmpError(failed, err) })
		if failed != nil {
			return failed
		}
		if found.complete {
			if _, err := q.MarkMissingRepos(ctx, githubdb.MarkMissingReposParams{UserID: conn.UserID, Listed: listed}); err != nil {
				return err
			}
		}
		if rows, err = q.ListReposForUpdate(ctx, conn.UserID); err != nil {
			return err
		}
		var affected []githubdb.GithubRepo
		for _, row := range rows {
			old, known := before[row.ID]
			changed = changed || !known || !old.UpdatedAt.Time.Equal(row.UpdatedAt.Time)
			if !known || inTimeline(old) == inTimeline(row) && old.FullName == row.FullName {
				continue
			}
			affected = append(affected, row)
			if inTimeline(row) && !inTimeline(old) {
				if err := q.ForgetCount(ctx, githubdb.ForgetCountParams{RepoID: row.ID, UserID: row.UserID}); err != nil {
					return err
				}
			}
		}
		if err := showAgain(ctx, tx, conn.UserID, affected); err != nil {
			return err
		}
		return s.integrations.SetMarker(ctx, tx, conn, found.etag)
	})
	return changed && err == nil, err
}

// window holds the days that are counted again.
type window struct {
	from, to time.Time
	loc      *time.Location
}

type tally struct {
	commits int
	last    time.Time
}

// tallyDays sorts commits by the user's day. Those outside the window are left out,
// such as an old commit that was only moved, or one from a clock that is ahead.
func (w window) tallyDays(written map[string]time.Time) map[time.Time]tally {
	days := map[time.Time]tally{}
	for _, at := range written {
		date := day.Of(at, w.loc)
		if date.Before(w.from) || date.After(w.to) {
			continue
		}
		sum := days[date]
		sum.commits++
		if at.After(sum.last) {
			sum.last = at
		}
		days[date] = sum
	}
	return days
}

// count replaces the numbers of one repository in the window. All of it is stored
// together with the push that it covers, so a run that is cut off counts it again.
func (s *Service) count(ctx context.Context, conn integrations.Connection, login string, repo githubdb.GithubRepo, w window) (changed bool, err error) {
	since, _ := day.Range(w.from, w.loc)
	var found map[time.Time]tally
	complete := true
	if !repo.PushedAt.Time.Before(since) {
		var written map[string]time.Time
		written, complete, err = s.client.commits(ctx, conn.Tokens.Access, repo.FullName, repo.Private, login, since)
		if err != nil {
			return false, err
		}
		found = w.tallyDays(written)
	}
	err = s.store(ctx, conn, func(tx pgx.Tx, q *githubdb.Queries) error {
		current, err := q.GetRepoForUpdate(ctx, githubdb.GetRepoForUpdateParams{ID: repo.ID, UserID: repo.UserID})
		// The user may have left it out while GitHub was answering.
		if err != nil || !inTimeline(current) {
			return err
		}
		stored, err := q.ListCommitDays(ctx, githubdb.ListCommitDaysParams{RepoID: repo.ID, UserID: repo.UserID, FromDay: pgDate(w.from)})
		if err != nil {
			return err
		}
		before := map[time.Time]tally{}
		for _, row := range stored {
			before[row.Day.Time] = tally{int(row.Commits), row.LastCommitAt.Time}
			// Without a question to GitHub nothing is known to be gone.
			if _, still := found[row.Day.Time]; !still && found != nil && complete {
				found[row.Day.Time] = tally{0, row.LastCommitAt.Time}
			}
		}
		var rows []githubdb.UpsertCommitDayParams
		var events []timeline.Day
		for date, sum := range found {
			sum.last = sum.last.UTC().Truncate(time.Microsecond)
			known, ok := before[date]
			if ok && (known.commits == sum.commits && known.last.Equal(sum.last) || !complete && sum.commits < known.commits) {
				continue
			}
			rows = append(rows, githubdb.UpsertCommitDayParams{
				RepoID: repo.ID, UserID: repo.UserID, Day: pgDate(date),
				Commits: int32(sum.commits), LastCommitAt: pgtype.Timestamptz{Time: sum.last, Valid: true}, //nolint:gosec // At most maxPages * perPage.
			})
			events = append(events, commitEvent(current, date, sum.commits, sum.last))
		}
		changed = len(rows) > 0
		var failed error
		q.UpsertCommitDay(ctx, rows).Exec(func(_ int, err error) { failed = cmpError(failed, err) })
		if failed != nil {
			return failed
		}
		slices.SortFunc(events, func(a, b timeline.Day) int { return a.Date.Compare(b.Date) })
		if err := timeline.AppendDays(ctx, tx, repo.UserID, events); err != nil {
			return err
		}
		return q.SetCounted(ctx, githubdb.SetCountedParams{
			RepoID: repo.ID, UserID: repo.UserID, PushedAt: repo.PushedAt, TimeZone: pgtype.Text{String: w.loc.String(), Valid: true},
		})
	})
	return changed && err == nil, err
}

// store writes what a sync found, unless the user has disconnected meanwhile.
func (s *Service) store(ctx context.Context, conn integrations.Connection, write func(pgx.Tx, *githubdb.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		// An import can add the same repositories.
		if err := auth.HoldOffImport(ctx, tx, conn.UserID); err != nil {
			return err
		}
		if err := s.integrations.Hold(ctx, tx, conn); err != nil {
			return err
		}
		return write(tx, s.queries.WithTx(tx))
	})
}

// inTimeline follows the user's choice. Without one, private repositories stay out,
// because their names alone can tell something that the user does not want to show. So do
// forks, because their commits are often in the original too and would count twice.
func inTimeline(row githubdb.GithubRepo) bool {
	if row.InTimeline.Valid {
		return row.InTimeline.Bool
	}
	return !row.Private && !row.Fork
}

func commitEvent(repo githubdb.GithubRepo, date time.Time, commits int, last time.Time) timeline.Day {
	event := timeline.Day{Type: timeline.CommitsCleared, EntityID: repo.ID, Date: date}
	if commits > 0 && inTimeline(repo) {
		event.Type, event.Title, event.Commits, event.At = timeline.CommitsRecorded, repo.FullName, commits, last
	}
	return event
}

func toRepo(row githubdb.GithubRepo, refused bool) Repo {
	repo := Repo{
		ID: row.ID, Name: row.FullName, Description: row.Description, URL: row.Url, Private: row.Private, Fork: row.Fork,
		PushedAt: optionalTime(row.PushedAt), PortfolioCandidate: row.PortfolioCandidate, InTimeline: inTimeline(row), CommitsRefused: refused,
		MissingSince: optionalTime(row.MissingSince),
	}
	if row.Language.Valid {
		repo.Language = &row.Language.String
	}
	return repo
}

func optionalTime(at pgtype.Timestamptz) *time.Time {
	if !at.Valid {
		return nil
	}
	utc := at.Time.UTC()
	return &utc
}

func pgDate(date time.Time) pgtype.Date { return pgtype.Date{Time: date, Valid: true} }

func cmpError(first, next error) error {
	if first != nil {
		return first
	}
	return next
}
