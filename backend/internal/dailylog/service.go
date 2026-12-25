// Package dailylog keeps one log per user and day: mood, tags, note and
// gratitude. It owns the daily_logs table.
package dailylog

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/dailylog/dailylogdb"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

const maxRangeDays = 366

// Log is one day's log. A day without a stored row has only its date.
type Log struct {
	ID        pgtype.UUID `json:"id"`
	Date      string      `json:"date"`
	Mood      *int16      `json:"mood"`
	MoodTags  []string    `json:"moodTags"`
	Note      string      `json:"note"`
	Gratitude string      `json:"gratitude"`
	UpdatedAt *time.Time  `json:"updatedAt"`
}

func emptyLog(date time.Time) Log {
	return Log{Date: date.Format(time.DateOnly), MoodTags: []string{}}
}

func fromRow(row dailylogdb.GetLogRow) Log {
	log := emptyLog(row.LogDate.Time)
	log.ID = row.ID
	if row.Mood.Valid {
		log.Mood = &row.Mood.Int16
	}
	if len(row.MoodTags) > 0 {
		log.MoodTags = row.MoodTags
	}
	log.Note = row.Note
	log.Gratitude = row.Gratitude
	updatedAt := row.UpdatedAt.Time.UTC()
	log.UpdatedAt = &updatedAt
	return log
}

// Service reads and writes daily logs. Dates are midnight UTC, as in package day.
type Service struct {
	pool    *pgxpool.Pool
	queries *dailylogdb.Queries
	now     func() time.Time
}

// NewService takes the clock that decides the current day, normally time.Now.
func NewService(pool *pgxpool.Pool, now func() time.Time) *Service {
	return &Service{pool: pool, queries: dailylogdb.New(pool), now: now}
}

// Today returns the log of the user's current day.
func (s *Service) Today(ctx context.Context, user auth.User) (Log, error) {
	date, err := s.currentDate(user)
	if err != nil {
		return Log{}, err
	}
	return s.find(ctx, user.ID, date)
}

// Get returns the log of a day that has begun. It never creates a row.
func (s *Service) Get(ctx context.Context, user auth.User, date time.Time) (Log, error) {
	if err := s.checkNotFuture(user, date); err != nil {
		return Log{}, err
	}
	return s.find(ctx, user.ID, date)
}

// List returns the stored logs from one date to another, both included.
func (s *Service) List(ctx context.Context, userID pgtype.UUID, from, to time.Time) ([]Log, error) {
	if to.Before(from) || to.After(from.AddDate(0, 0, maxRangeDays-1)) {
		return nil, errInvalidRange
	}
	rows, err := s.queries.ListLogs(ctx, dailylogdb.ListLogsParams{
		UserID: userID, FromDate: pgDate(from), ToDate: pgDate(to),
	})
	if err != nil {
		return nil, err
	}
	logs := make([]Log, 0, len(rows))
	for _, row := range rows {
		logs = append(logs, fromRow(dailylogdb.GetLogRow(row)))
	}
	return logs, nil
}

func (s *Service) patch(ctx context.Context, user auth.User, date time.Time, input patchInput) (Log, error) {
	if err := s.checkNotFuture(user, date); err != nil {
		return Log{}, err
	}
	// Nothing was sent, so there is nothing to create or change.
	if input.empty() {
		return s.find(ctx, user.ID, date)
	}
	params, err := input.params()
	if err != nil {
		return Log{}, err
	}
	params.UserID = user.ID
	params.LogDate = pgDate(date)
	row, err := s.upsert(ctx, params, input.ExpectedUpdatedAt)
	if err != nil {
		return Log{}, err
	}
	return fromRow(dailylogdb.GetLogRow(row)), nil
}

// upsert stores the log together with its links and mood event. Under read committed,
// a save that waited for another one sees what that one stored.
func (s *Service) upsert(ctx context.Context, params dailylogdb.UpsertLogParams, expected request.Nullable[time.Time]) (dailylogdb.UpsertLogRow, error) {
	var row dailylogdb.UpsertLogRow
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if err := auth.HoldOffImport(ctx, tx, params.UserID); err != nil {
			return err
		}
		q := s.queries.WithTx(tx)
		// Serialize writes even when this day's row does not yet exist.
		if err := q.LockLog(ctx, dailylogdb.LockLogParams{UserID: params.UserID, LogDate: params.LogDate}); err != nil {
			return err
		}
		var current dailylogdb.GetLogRow
		if params.SetMood || expected.Set {
			var err error
			current, err = q.GetLog(ctx, dailylogdb.GetLogParams{UserID: params.UserID, LogDate: params.LogDate})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
		if expected.Set {
			stored := current.UpdatedAt
			if stored.Valid != (expected.Value != nil) || (stored.Valid && !stored.Time.Equal(*expected.Value)) {
				return errStaleEdit
			}
		}
		var err error
		if row, err = q.UpsertLog(ctx, params); err != nil {
			return err
		}
		if params.SetNote || params.SetGratitude {
			if err := links.Save(ctx, tx, params.UserID, links.TypeDailyLog, row.ID, row.Note, row.Gratitude); err != nil {
				return err
			}
		}
		if !params.SetMood || current.Mood == row.Mood {
			return nil
		}
		kind := timeline.MoodCleared
		if row.Mood.Valid {
			kind = timeline.MoodRecorded
		}
		return timeline.Append(ctx, tx, params.UserID, timeline.Event{
			Type: kind, EntityID: row.ID, EntityDate: row.LogDate, Mood: row.Mood,
		})
	})
	return row, err
}

func (s *Service) find(ctx context.Context, userID pgtype.UUID, date time.Time) (Log, error) {
	row, err := s.queries.GetLog(ctx, dailylogdb.GetLogParams{UserID: userID, LogDate: pgDate(date)})
	if errors.Is(err, pgx.ErrNoRows) {
		return emptyLog(date), nil
	}
	if err != nil {
		return Log{}, err
	}
	return fromRow(row), nil
}

func (s *Service) currentDate(user auth.User) (time.Time, error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return time.Time{}, fmt.Errorf("load time zone: %w", err)
	}
	return day.Of(s.now(), loc), nil
}

func (s *Service) checkNotFuture(user auth.User, date time.Time) error {
	today, err := s.currentDate(user)
	if err != nil {
		return err
	}
	if date.After(today) {
		return errDateInFuture
	}
	return nil
}

func pgDate(date time.Time) pgtype.Date {
	return pgtype.Date{Time: date, Valid: true}
}
