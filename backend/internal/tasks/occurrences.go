package tasks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/recurrence"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

func (in taskFields) applyRecurrence(row tasksdb.Task, today time.Time) (tasksdb.Task, error) {
	previous := row.RecurrenceRule
	if err := applyNullable(in.RecurrenceRule, &row.RecurrenceRule, parseNullableRule); err != nil {
		return row, err
	}
	switch {
	case in.RecurrenceStart.Set:
		if err := applyNullable(in.RecurrenceStart, &row.RecurrenceStart, parseNullableDate); err != nil {
			return row, err
		}
	case previous.Valid && !row.RecurrenceRule.Valid:
		row.RecurrenceStart = pgtype.Date{}
	case previous.Valid && row.RecurrenceRule != previous && today.After(row.RecurrenceStart.Time):
		row.RecurrenceStart = pgDate(today)
	}
	recurring := row.RecurrenceRule.Valid
	if recurring != row.RecurrenceStart.Valid || (recurring && (row.DueDate.Valid || row.CompletedAt.Valid)) {
		return row, errInvalidRecurrence
	}
	return row, nil
}

func occursOn(row tasksdb.Task, date time.Time) (bool, error) {
	dates, err := ruleDates(row.RecurrenceRule, row.RecurrenceStart, date, date)
	return len(dates) != 0, err
}

// ruleDates returns the dates a stored rule produces between two dates, both
// included. A task without a rule has none.
func ruleDates(stored pgtype.Text, storedStart pgtype.Date, from, to time.Time) ([]recurrence.Date, error) {
	if !stored.Valid {
		return nil, nil
	}
	rule, err := recurrence.Parse(stored.String)
	if err != nil {
		return nil, fmt.Errorf("parse stored recurrence: %w", err)
	}
	start, err := recurrence.NewDate(storedStart.Time.Date())
	if !storedStart.Valid || storedStart.InfinityModifier != pgtype.Finite || err != nil {
		return nil, errors.New("invalid stored recurrence start")
	}
	first, err := recurrence.NewDate(from.Date())
	if err != nil {
		return nil, err
	}
	last, err := recurrence.NewDate(to.Date())
	if err != nil {
		return nil, err
	}
	return rule.Between(start, first, last)
}

func (s *Service) setOccurrence(ctx context.Context, user auth.User, id pgtype.UUID, date time.Time, status string) (occurrenceResponse, error) {
	switch status {
	case "open", "done", "skipped":
	default:
		return occurrenceResponse{}, errInvalidStatus
	}
	var response occurrenceResponse
	err := s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		q := tasksdb.New(tx)
		task, err := findTask(ctx, q, user.ID, id)
		if err != nil {
			return err
		}
		if task.ArchivedAt.Valid {
			return errTaskArchived
		}
		dateParam := pgDate(date)
		row, err := q.GetOccurrence(ctx, tasksdb.GetOccurrenceParams{UserID: user.ID, TaskID: id, OccurrenceDate: dateParam})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			matches, err := occursOn(task, date)
			if err != nil {
				return err
			}
			if !matches {
				return errInvalidOccurrence
			}
		case err != nil:
			return err
		}
		// An untouched occurrence is already open. Only a reversal needs a row.
		if row.Status == status || (row.Status == "" && status == "open") {
			response = occurrenceFromRow(taskFromRow(task), date.Format(time.DateOnly), row)
			return nil
		}
		params := tasksdb.UpsertOccurrenceParams{UserID: user.ID, TaskID: id, OccurrenceDate: dateParam, Status: status}
		wasDone, done := row.Status == "done", status == "done"
		if done {
			loc, err := userLocation(user)
			if err != nil {
				return err
			}
			now := s.now()
			if date.After(day.Of(now, loc)) {
				return errDateInFuture
			}
			params.CompletedAt = pgTime(now)
		}
		row, err = q.UpsertOccurrence(ctx, params)
		if err != nil {
			return err
		}
		response = occurrenceFromRow(taskFromRow(task), date.Format(time.DateOnly), row)
		if wasDone != done {
			return appendCompletion(ctx, tx, task, dateParam, done)
		}
		return nil
	})
	return response, err
}
