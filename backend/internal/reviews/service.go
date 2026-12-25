// Package reviews stores weekly, monthly and yearly reflections and assembles their summaries.
package reviews

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/reviews/reviewsdb"
)

type Review struct {
	ID          pgtype.UUID `json:"id"` // Null until the period's review is first saved.
	Kind        string      `json:"kind"`
	PeriodStart string      `json:"periodStart"`
	PeriodEnd   string      `json:"periodEnd"`
	Content     string      `json:"content"`
	NextFocus   string      `json:"nextFocus"`
	CompletedAt *time.Time  `json:"completedAt"`
	UpdatedAt   *time.Time  `json:"updatedAt"`
}

type Detail struct {
	Review
	Summary Summary `json:"summary"`
}

type Page struct {
	Items      []Review `json:"items"`
	NextCursor *string  `json:"nextCursor"`
}

type Focus struct {
	Focus       string `json:"focus"`
	PeriodStart string `json:"periodStart"` // The current period, not the review the focus was written in.
}

type CurrentFocus struct {
	Week  *Focus `json:"week"`
	Month *Focus `json:"month"`
	Year  *Focus `json:"year"`
}

type Service struct {
	pool         *pgxpool.Pool
	queries      *reviewsdb.Queries
	now          func() time.Time
	areas        areaReader
	goals        goalReader
	timeline     activityReader
	dailylog     moodReader
	tasks        consistencyReader
	achievements achievementReader
	wishes       wishReader
}

func NewService(pool *pgxpool.Pool, now func() time.Time, areas areaReader, goals goalReader, timeline activityReader, dailylog moodReader, tasks consistencyReader, achievements achievementReader, wishes wishReader) *Service {
	return &Service{
		pool: pool, queries: reviewsdb.New(pool), now: now, areas: areas, goals: goals, timeline: timeline, dailylog: dailylog, tasks: tasks,
		achievements: achievements, wishes: wishes,
	}
}

// ReadWeek is the review of the week holding date, with its summary, as of the
// instant at. It writes nothing.
func (s *Service) ReadWeek(ctx context.Context, user auth.User, date, at time.Time) (Detail, error) {
	return s.reviewAt(ctx, user, weekly, date, at, patchInput{})
}

// review reads or patches a started period. An empty input only reads.
func (s *Service) review(ctx context.Context, user auth.User, kind string, date time.Time, input patchInput) (Detail, error) {
	return s.reviewAt(ctx, user, kind, date, s.now(), input)
}

func (s *Service) reviewAt(ctx context.Context, user auth.User, kind string, date, now time.Time, input patchInput) (Detail, error) {
	loc, err := loadLocation(user)
	if err != nil {
		return Detail{}, err
	}
	p, err := startedPeriod(kind, date, now, loc)
	if err != nil {
		return Detail{}, err
	}
	params, err := input.params()
	if err != nil {
		return Detail{}, err
	}
	// Build the summary before writing, so a summary failure cannot save a patch.
	summary, err := s.summarize(ctx, user.ID, kind, p, day.Of(now, loc), loc)
	if err != nil {
		return Detail{}, err
	}
	detail := Detail{
		Review:  Review{Kind: kind, PeriodStart: p.start.Format(time.DateOnly), PeriodEnd: p.end.Format(time.DateOnly)},
		Summary: summary,
	}
	var row reviewsdb.GetReviewRow
	if input.empty() {
		row, err = s.queries.GetReview(ctx, reviewsdb.GetReviewParams{
			UserID: user.ID, Kind: kind, PeriodStart: pgDate(p.start),
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return detail, nil
		}
	} else {
		params.UserID, params.Kind, params.PeriodStart = user.ID, kind, pgDate(p.start)
		var saved reviewsdb.UpsertReviewRow
		saved, err = s.save(ctx, params, input.ExpectedUpdatedAt)
		row = reviewsdb.GetReviewRow(saved)
	}
	if err != nil {
		return Detail{}, err
	}
	detail.Review = fromRow(row)
	return detail, nil
}

// save stores a review together with its links. Under read committed, a save that
// waited for another one sees what that one stored.
// save stores the review together with its links. Under read committed, a save that waited for
// another one sees what that one stored.
func (s *Service) save(ctx context.Context, params reviewsdb.UpsertReviewParams, expected request.Nullable[time.Time]) (reviewsdb.UpsertReviewRow, error) {
	var row reviewsdb.UpsertReviewRow
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		err := auth.HoldOffImport(ctx, tx, params.UserID)
		if err != nil {
			return err
		}
		q := s.queries.WithTx(tx)
		// Serialize writes even when the review does not exist yet.
		if err := q.LockReview(ctx, reviewsdb.LockReviewParams{UserID: params.UserID, Kind: params.Kind, PeriodStart: params.PeriodStart}); err != nil {
			return err
		}
		if expected.Set {
			current, err := q.GetReview(ctx, reviewsdb.GetReviewParams{UserID: params.UserID, Kind: params.Kind, PeriodStart: params.PeriodStart})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			stored := current.UpdatedAt
			if stored.Valid != (expected.Value != nil) || (stored.Valid && !stored.Time.Equal(*expected.Value)) {
				return errStaleEdit
			}
		}
		row, err = q.UpsertReview(ctx, params)
		if err != nil || !params.SetContent {
			return err
		}
		return links.Save(ctx, tx, params.UserID, links.TypeReview, row.ID, row.Content)
	})
	return row, err
}

func (s *Service) list(ctx context.Context, userID pgtype.UUID, query listQuery) (Page, error) {
	rows, err := s.queries.ListReviews(ctx, reviewsdb.ListReviewsParams{
		UserID: userID, Kind: query.kind, BeforeDate: query.before, MaxRows: int32(query.limit + 1), //nolint:gosec // At most maxLimit + 1.
	})
	if err != nil {
		return Page{}, err
	}
	var page Page
	if len(rows) > query.limit {
		rows = rows[:query.limit]
		last := rows[len(rows)-1].PeriodStart.Time.Format(time.DateOnly)
		cursor := base64.RawURLEncoding.EncodeToString([]byte(query.kind + " " + last))
		page.NextCursor = &cursor
	}
	page.Items = make([]Review, 0, len(rows))
	for _, row := range rows {
		page.Items = append(page.Items, fromRow(reviewsdb.GetReviewRow(row)))
	}
	return page, nil
}

func (s *Service) focus(ctx context.Context, user auth.User) (CurrentFocus, error) {
	loc, err := loadLocation(user)
	if err != nil {
		return CurrentFocus{}, err
	}
	today := day.Of(s.now(), loc)
	week := periodFor(weekly, today)
	month := periodFor(monthly, today)
	year := periodFor(yearly, today)
	rows, err := s.queries.ListPreviousFocus(ctx, reviewsdb.ListPreviousFocusParams{
		UserID:        user.ID,
		PreviousWeek:  pgDate(week.start.AddDate(0, 0, -7)),
		PreviousMonth: pgDate(month.start.AddDate(0, -1, 0)),
		PreviousYear:  pgDate(year.start.AddDate(-1, 0, 0)),
	})
	if err != nil {
		return CurrentFocus{}, err
	}
	var result CurrentFocus
	for _, row := range rows {
		switch row.Kind {
		case weekly:
			result.Week = &Focus{Focus: row.NextFocus, PeriodStart: week.start.Format(time.DateOnly)}
		case monthly:
			result.Month = &Focus{Focus: row.NextFocus, PeriodStart: month.start.Format(time.DateOnly)}
		case yearly:
			result.Year = &Focus{Focus: row.NextFocus, PeriodStart: year.start.Format(time.DateOnly)}
		}
	}
	return result, nil
}

func fromRow(row reviewsdb.GetReviewRow) Review {
	p := periodFor(row.Kind, row.PeriodStart.Time)
	review := Review{
		ID: row.ID, Kind: row.Kind, PeriodStart: p.start.Format(time.DateOnly), PeriodEnd: p.end.Format(time.DateOnly),
		Content: row.Content, NextFocus: row.NextFocus,
	}
	updatedAt := row.UpdatedAt.Time.UTC()
	review.UpdatedAt = &updatedAt
	if row.CompletedAt.Valid {
		completedAt := row.CompletedAt.Time.UTC()
		review.CompletedAt = &completedAt
	}
	return review
}

func loadLocation(user auth.User) (*time.Location, error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return nil, fmt.Errorf("load time zone: %w", err)
	}
	return loc, nil
}

func pgDate(date time.Time) pgtype.Date {
	return pgtype.Date{Time: date, Valid: true}
}
