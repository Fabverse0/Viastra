package goals

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
)

const periodLimit = 200

type StatusCounts struct {
	Active    int64 `json:"active"`
	Paused    int64 `json:"paused"`
	Completed int64 `json:"completed"`
	Cancelled int64 `json:"cancelled"`
}

// A PeriodGoals counts every matching goal, but lists only the first ones to
// start, at most periodLimit of them. Archived goals are counted on their own.
type PeriodGoals struct {
	Goals    []Goal
	Statuses StatusCounts
	Archived int64
}

// ListOverlapping returns the goals whose period touches from to to, both included.
func (s *Service) ListOverlapping(ctx context.Context, userID pgtype.UUID, from, to time.Time) (PeriodGoals, error) {
	return s.listPeriod(ctx, goalsdb.CountPeriodGoalsParams{
		UserID:    userID,
		StartFrom: pgtype.Date{InfinityModifier: pgtype.NegativeInfinity, Valid: true},
		StartTo:   pgDate(to),
		EndFrom:   pgDate(from),
	})
}

// ListStarting returns the goals that start from from to to, both included.
func (s *Service) ListStarting(ctx context.Context, userID pgtype.UUID, from, to time.Time) (PeriodGoals, error) {
	// A goal never ends before it starts, so end_from adds no limit here.
	return s.listPeriod(ctx, goalsdb.CountPeriodGoalsParams{
		UserID: userID, StartFrom: pgDate(from), StartTo: pgDate(to), EndFrom: pgDate(from),
	})
}

func (s *Service) listPeriod(ctx context.Context, filter goalsdb.CountPeriodGoalsParams) (PeriodGoals, error) {
	var result PeriodGoals
	err := s.readSnapshot(ctx, func(tx pgx.Tx) error {
		q := goalsdb.New(tx)
		counts, err := q.CountPeriodGoals(ctx, filter)
		if err != nil {
			return err
		}
		result.Statuses = StatusCounts{
			Active: counts.Active, Paused: counts.Paused, Completed: counts.Completed, Cancelled: counts.Cancelled,
		}
		result.Archived = counts.Archived
		rows, err := q.ListPeriodGoals(ctx, goalsdb.ListPeriodGoalsParams{
			UserID: filter.UserID, StartFrom: filter.StartFrom, StartTo: filter.StartTo, EndFrom: filter.EndFrom,
			MaxRows: periodLimit,
		})
		if err != nil {
			return err
		}
		result.Goals, err = s.withProgress(ctx, tx, filter.UserID, rows)
		return err
	})
	return result, err
}

func pgDate(date time.Time) pgtype.Date {
	return pgtype.Date{Time: date, Valid: true}
}
