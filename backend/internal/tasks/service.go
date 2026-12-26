// Package tasks manages one-off tasks, recurring tasks, and daily focus.
package tasks

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

type Service struct {
	pool  *pgxpool.Pool
	areas *areas.Service
	now   func() time.Time
}

func NewService(pool *pgxpool.Pool, areas *areas.Service, now func() time.Time) *Service {
	return &Service{pool: pool, areas: areas, now: now}
}

func (s *Service) list(ctx context.Context, user auth.User, params tasksdb.ListTasksParams, unscheduled bool) (taskPage, error) {
	if unscheduled {
		today, err := dayOf(user, s.now())
		if err != nil {
			return taskPage{}, err
		}
		params.UnscheduledOn = pgDate(today)
	}
	if params.AreaID.Valid {
		ids, err := goals.AreaMilestoneIDs(ctx, s.pool, params.UserID, params.AreaID)
		if err != nil {
			return taskPage{}, err
		}
		params.AreaMilestoneIds = ids
	}
	rows, err := tasksdb.New(s.pool).ListTasks(ctx, params)
	if err != nil {
		return taskPage{}, err
	}
	page := taskPage{}
	if len(rows) == int(params.PageSize) {
		rows = rows[:len(rows)-1]
		cursor := cursorFor(taskRow(rows[len(rows)-1]))
		page.NextCursor = &cursor
	}
	page.Tasks = taskList(taskRows(rows))
	return page, nil
}

func (s *Service) get(ctx context.Context, userID, id pgtype.UUID) (taskResponse, error) {
	row, err := findTask(ctx, tasksdb.New(s.pool), userID, id)
	return taskFromRow(row), err
}

// CreateInTx creates a plain one-off task in the caller's transaction.
// An invalid title or notes returns a ValidationError.
func (s *Service) CreateInTx(ctx context.Context, tx pgx.Tx, user auth.User, title, notes string) (pgtype.UUID, error) {
	title, err := taskText(title, notes)
	if err != nil {
		return pgtype.UUID{}, err
	}
	row, err := tasksdb.New(tx).CreateTask(ctx, tasksdb.CreateTaskParams{UserID: user.ID, Title: title, Notes: notes})
	return row.ID, err
}

func (s *Service) create(ctx context.Context, user auth.User, in taskFields) (taskResponse, error) {
	var row taskRow
	err := s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		fields, err := in.apply(taskRow{UserID: user.ID}, s.now())
		if err != nil {
			return err
		}
		fields, err = in.applyRecurrence(fields, time.Time{})
		if err != nil {
			return err
		}
		if err := s.checkLink(ctx, tx, fields); err != nil {
			return err
		}
		created, err := tasksdb.New(tx).CreateTask(ctx, tasksdb.CreateTaskParams{
			UserID: user.ID, AreaID: fields.AreaID, MilestoneID: fields.MilestoneID, Title: fields.Title, Notes: fields.Notes,
			DueDate: fields.DueDate, RecurrenceRule: fields.RecurrenceRule, RecurrenceStart: fields.RecurrenceStart,
			CompletedAt: fields.CompletedAt,
			PlannedDate: fields.PlannedDate, PlannedStart: fields.PlannedStart, PlannedEnd: fields.PlannedEnd,
		})
		row = taskRow(created)
		if err != nil || !row.CompletedAt.Valid {
			return err
		}
		return appendCompletion(ctx, tx, row, pgtype.Date{}, true)
	})
	return taskFromRow(row), err
}

func (s *Service) patch(ctx context.Context, user auth.User, id pgtype.UUID, in patchInput) (taskResponse, error) {
	var row taskRow
	err := s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		q := tasksdb.New(tx)
		current, err := findTask(ctx, q, user.ID, id)
		if err != nil {
			return err
		}
		now := s.now()
		row, err = in.apply(current, now)
		if err != nil {
			return err
		}
		today, err := dayOf(user, now)
		if err != nil {
			return err
		}
		planned := taskPlan(row)
		row, err = in.applyRecurrence(row, today)
		if err != nil {
			return err
		}
		archived := in.Archived.Or(current.ArchivedAt.Valid)
		if row == current && archived == current.ArchivedAt.Valid {
			return nil
		}
		if row.AreaID != current.AreaID || row.MilestoneID != current.MilestoneID || (current.ArchivedAt.Valid && !archived) {
			if err := s.checkLink(ctx, tx, row); err != nil {
				return err
			}
		}
		updated, err := q.UpdateTask(ctx, tasksdb.UpdateTaskParams{
			UserID: user.ID, ID: id, AreaID: row.AreaID, MilestoneID: row.MilestoneID, Title: row.Title, Notes: row.Notes,
			DueDate: row.DueDate, RecurrenceRule: row.RecurrenceRule, RecurrenceStart: row.RecurrenceStart,
			CompletedAt: row.CompletedAt, Archived: archived,
			PlannedDate: row.PlannedDate, PlannedStart: row.PlannedStart, PlannedEnd: row.PlannedEnd,
		})
		if err != nil {
			return err
		}
		row = taskRow(updated)
		if row.RecurrenceRule != current.RecurrenceRule || row.RecurrenceStart != current.RecurrenceStart {
			if err := settlePlans(ctx, q, row, today); err != nil {
				return err
			}
			if planned.date.Valid && row.RecurrenceRule.Valid {
				if err := carryPlan(ctx, q, row, planned); err != nil {
					return err
				}
			}
		}
		if current.CompletedAt.Valid == row.CompletedAt.Valid {
			return nil
		}
		return appendCompletion(ctx, tx, row, pgtype.Date{}, row.CompletedAt.Valid)
	})
	return taskFromRow(row), err
}

func appendCompletion(ctx context.Context, tx pgx.Tx, task taskRow, date pgtype.Date, completed bool) error {
	kind := timeline.TaskReopened
	if completed {
		kind = timeline.TaskCompleted
	}
	return timeline.Append(ctx, tx, task.UserID, timeline.Event{
		Type: kind, EntityID: task.ID, EntityDate: date, Title: task.Title,
	})
}

func (s *Service) checkLink(ctx context.Context, tx pgx.Tx, row taskRow) error {
	if row.AreaID.Valid {
		return s.areas.RequireActive(ctx, tx, row.UserID, row.AreaID)
	}
	if row.MilestoneID.Valid {
		return goals.RequireActiveMilestone(ctx, tx, row.UserID, row.MilestoneID)
	}
	return nil
}

func findTask(ctx context.Context, q *tasksdb.Queries, userID, id pgtype.UUID) (taskRow, error) {
	row, err := q.GetTask(ctx, tasksdb.GetTaskParams{UserID: userID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, errNotFound
	}
	return row, err
}

func userLocation(user auth.User) (*time.Location, error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return nil, fmt.Errorf("load time zone: %w", err)
	}
	return loc, nil
}

// dayOf returns the user's day of an instant.
func dayOf(user auth.User, at time.Time) (time.Time, error) {
	loc, err := userLocation(user)
	if err != nil {
		return time.Time{}, err
	}
	return day.Of(at, loc), nil
}

// CountMilestoneTasks supplies goal progress with the counts of active one-off
// tasks, and with the last time any task of the milestone was done.
func CountMilestoneTasks(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, ids []pgtype.UUID) (map[pgtype.UUID]goals.TaskCounts, error) {
	rows, err := tasksdb.New(tx).CountMilestoneTasks(ctx, tasksdb.CountMilestoneTasksParams{UserID: userID, MilestoneIds: ids})
	if err != nil {
		return nil, err
	}
	counts := make(map[pgtype.UUID]goals.TaskCounts, len(rows))
	for _, row := range rows {
		counts[row.MilestoneID] = goals.TaskCounts{Done: row.Done, Total: row.Total, LastDoneAt: row.LastDoneAt}
	}
	return counts, nil
}
