package tasks

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/recurrence"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

func (in taskFields) applyRecurrence(row taskRow, today time.Time) (taskRow, error) {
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
	if recurring && in.Plan.Value != nil {
		return row, errInvalidRecurrence
	}
	if recurring {
		row = withPlan(row, plan{}) // Its occurrences have plans instead.
	}
	if recurring != row.RecurrenceStart.Valid || (recurring && (row.DueDate.Valid || row.CompletedAt.Valid)) {
		return row, errInvalidRecurrence
	}
	return row, nil
}

func occursOn(row taskRow, date time.Time) (bool, error) {
	dates, err := ruleDates(row.RecurrenceRule, row.RecurrenceStart, date, date)
	return len(dates) != 0, err
}

// ruleDates returns the dates a stored rule produces between two dates, both
// included. A task without a rule has none.
func ruleDates(stored pgtype.Text, storedStart pgtype.Date, from, to time.Time) ([]time.Time, error) {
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
	found, err := rule.Between(start, first, last)
	dates := make([]time.Time, 0, len(found))
	for _, date := range found {
		year, month, day := date.Parts()
		dates = append(dates, time.Date(year, month, day, 0, 0, 0, 0, time.UTC))
	}
	return dates, err
}

// An occurrence is known by the date its rule gave it, which never changes. It can be
// moved to another day, and what the user did with it stays with it.
type occurrence struct {
	date time.Time
	row  tasksdb.TaskOccurrence // Empty while the user has not touched it.
}

// day is where the occurrence is now.
func (o occurrence) day() time.Time {
	if o.row.PlannedDate.Valid {
		return o.row.PlannedDate.Time
	}
	return o.date
}

func (o occurrence) status() string {
	if o.row.Status == "" {
		return "open"
	}
	return o.row.Status
}

// A schedule is the rule of one task with the occurrences that the user touched.
type schedule struct {
	rule     pgtype.Text
	start    pgtype.Date
	touched  []tasksdb.TaskOccurrence
	doneOnly bool // For an archived task, whose other occurrences are out of sight.
}

func byTask(rows []tasksdb.TaskOccurrence) map[pgtype.UUID][]tasksdb.TaskOccurrence {
	tasks := map[pgtype.UUID][]tasksdb.TaskOccurrence{}
	for _, row := range rows {
		tasks[row.TaskID] = append(tasks[row.TaskID], row)
	}
	return tasks
}

// between returns the occurrences that are on these days now, both included, in order.
// touched must hold at least the rows of ListOccurrences for the same days.
//
// Those that count are the dates of the current rule, whatever has been done, and
// whatever was moved. A date that the rule no longer has and that was only skipped or
// reopened is history that no view shows.
func (s schedule) between(from, to time.Time) ([]occurrence, error) {
	rule := map[int64]bool{}
	var dates []time.Time
	if !s.doneOnly {
		var err error
		if dates, err = ruleDates(s.rule, s.start, from, to); err != nil {
			return nil, err
		}
	}
	for _, date := range dates {
		rule[date.Unix()] = true
	}
	var found []occurrence
	for _, row := range s.touched {
		one := occurrence{row.OccurrenceDate.Time, row}
		produced := rule[one.date.Unix()]
		delete(rule, one.date.Unix())
		moved := row.PlannedDate.Valid && s.rule.Valid && !s.doneOnly
		on := one.day()
		if (row.Status == "done" || moved || produced) && !on.Before(from) && !on.After(to) {
			found = append(found, one)
		}
	}
	for _, date := range dates {
		if rule[date.Unix()] {
			found = append(found, occurrence{date: date})
		}
	}
	slices.SortFunc(found, func(a, b occurrence) int {
		return cmp.Or(a.day().Compare(b.day()), a.date.Compare(b.date))
	})
	return found, nil
}

func scheduleOf(row taskRow, touched []tasksdb.TaskOccurrence) schedule {
	return schedule{rule: row.RecurrenceRule, start: row.RecurrenceStart, touched: touched, doneOnly: row.ArchivedAt.Valid}
}

// occurrencesOn reads the occurrences of one task that are on a day.
func occurrencesOn(ctx context.Context, q *tasksdb.Queries, task taskRow, date time.Time) ([]occurrence, error) {
	rows, err := q.ListOccurrences(ctx, tasksdb.ListOccurrencesParams{
		UserID: task.UserID, TaskID: task.ID, FromDate: pgDate(date), ToDate: pgDate(date),
	})
	if err != nil {
		return nil, err
	}
	return scheduleOf(task, rows).between(date, date)
}

// findOccurrence returns an occurrence of an active task by its own date. The rule
// must have the date, or the user must have touched it before.
func findOccurrence(ctx context.Context, q *tasksdb.Queries, task taskRow, date time.Time) (occurrence, error) {
	if task.ArchivedAt.Valid {
		return occurrence{}, errTaskArchived
	}
	row, err := q.GetOccurrence(ctx, tasksdb.GetOccurrenceParams{UserID: task.UserID, TaskID: task.ID, OccurrenceDate: pgDate(date)})
	if errors.Is(err, pgx.ErrNoRows) {
		matches, err := occursOn(task, date)
		if err == nil && !matches {
			err = errInvalidOccurrence
		}
		return occurrence{date: date}, err
	}
	return occurrence{date, row}, err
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
		current, err := findOccurrence(ctx, q, task, date)
		if err != nil {
			return err
		}
		// An untouched occurrence is already open. Only a reversal needs a row.
		if current.status() == status {
			response = occurrenceFrom(taskFromRow(task), current)
			return nil
		}
		params := tasksdb.UpsertOccurrenceParams{UserID: user.ID, TaskID: id, OccurrenceDate: pgDate(date), Status: status}
		wasDone, done := current.status() == "done", status == "done"
		if done {
			now := s.now()
			if err := checkNotAhead(user, now, current.day()); err != nil {
				return err
			}
			params.CompletedAt = pgTime(now)
		}
		current.row, err = q.UpsertOccurrence(ctx, params)
		if err != nil {
			return err
		}
		response = occurrenceFrom(taskFromRow(task), current)
		if wasDone != done {
			return appendCompletion(ctx, tx, task, pgDate(date), done)
		}
		return nil
	})
	return response, err
}

// checkNotAhead refuses to have something done on a day that has not started.
func checkNotAhead(user auth.User, now, date time.Time) error {
	today, err := dayOf(user, now)
	if err == nil && date.After(today) {
		err = errDateInFuture
	}
	return err
}
