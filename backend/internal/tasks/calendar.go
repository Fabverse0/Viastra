package tasks

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

// A CalendarTask is a planned one-off task, or one occurrence of a recurring task.
type CalendarTask struct {
	ID          pgtype.UUID `json:"id"`
	Title       string      `json:"title"`
	AreaID      pgtype.UUID `json:"areaId"` // For a milestone task the area of its goal.
	MilestoneID pgtype.UUID `json:"milestoneId"`
	Status      string      `json:"status"` // open, done or skipped.
	// The day it is on, and its hours when it has them.
	Date      string     `json:"date"`
	StartTime *string    `json:"startTime"`
	EndTime   *string    `json:"endTime"`
	StartsAt  *time.Time `json:"startsAt"`
	EndsAt    *time.Time `json:"endsAt"`
	// The date that the rule gave an occurrence, by which it is changed. Null for a
	// one-off task.
	OccurrenceDate *string `json:"occurrenceDate"`
	Moved          bool    `json:"moved"`
}

// A DueTask is a one-off task with its due date.
type DueTask struct {
	ID          pgtype.UUID
	Title       string
	AreaID      pgtype.UUID
	MilestoneID pgtype.UUID
	Date        time.Time
	Done        bool
}

// InCalendar returns the tasks that are on the days between two dates, both included,
// and those that are due on them. A plan that runs past 03:00 is on both of its days.
func InCalendar(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, from, to time.Time, loc *time.Location) ([]CalendarTask, []DueTask, error) {
	q := tasksdb.New(tx)
	rows, err := q.ListCalendarTasks(ctx, tasksdb.ListCalendarTasksParams{UserID: userID, FromDate: pgDate(from), ToDate: pgDate(to)})
	if err != nil {
		return nil, nil, err
	}
	before := from.AddDate(0, 0, -1)
	stored, err := q.ListOccurrences(ctx, tasksdb.ListOccurrencesParams{UserID: userID, FromDate: pgDate(before), ToDate: pgDate(to)})
	if err != nil {
		return nil, nil, err
	}
	var milestones []pgtype.UUID
	for _, row := range rows {
		if row.MilestoneID.Valid {
			milestones = append(milestones, row.MilestoneID)
		}
	}
	areas, err := goals.MilestoneAreas(ctx, tx, userID, milestones)
	if err != nil {
		return nil, nil, err
	}

	touched := byTask(stored)
	planned, due := []CalendarTask{}, []DueTask{}
	for _, row := range rows {
		if row.MilestoneID.Valid {
			row.AreaID = areas[row.MilestoneID]
		}
		task := CalendarTask{ID: row.ID, Title: row.Title, AreaID: row.AreaID, MilestoneID: row.MilestoneID, Status: "open"}
		schedule := schedule{
			rule: row.RecurrenceRule, start: row.RecurrenceStart, touched: touched[row.ID], doneOnly: row.ArchivedAt.Valid,
		}
		occurrences, err := schedule.between(before, to)
		if err != nil {
			return nil, nil, err
		}
		for _, one := range occurrences {
			at := occurrencePlan(one.row)
			at.date = pgDate(one.day())
			if !at.reaches(from) {
				continue
			}
			item := task.at(at, loc)
			item.Status, item.OccurrenceDate = one.status(), new(one.date.Format(time.DateOnly))
			item.Moved = !one.day().Equal(one.date)
			planned = append(planned, item)
		}
		if row.ArchivedAt.Valid {
			continue
		}
		if row.CompletedAt.Valid {
			task.Status = "done"
		}
		at := plan{row.PlannedDate, row.PlannedStart, row.PlannedEnd}
		if at.date.Valid && !at.date.Time.After(to) && at.reaches(from) {
			planned = append(planned, task.at(at, loc))
		}
		if row.DueDate.Valid && !row.DueDate.Time.Before(from) && !row.DueDate.Time.After(to) {
			due = append(due, DueTask{
				ID: row.ID, Title: row.Title, AreaID: row.AreaID, MilestoneID: row.MilestoneID,
				Date: row.DueDate.Time, Done: row.CompletedAt.Valid,
			})
		}
	}
	slices.SortStableFunc(planned, compareCalendar)
	return planned, due, nil
}

// reaches reports whether a plan is still going on a day, or on a later one.
func (p plan) reaches(date time.Time) bool {
	if !p.date.Time.Before(date) {
		return true
	}
	if !p.start.Valid {
		return false
	}
	// One that ends at 03:00 sharp does not go into the next day.
	span := p.span()
	return span.EndDate.After(date) || span.EndDate.Equal(date) && day.Position(span.End) > 0
}

func (t CalendarTask) at(p plan, loc *time.Location) CalendarTask {
	shown := p.response()
	t.Date, t.StartTime, t.EndTime = shown.Date, shown.StartTime, shown.EndTime
	if p.start.Valid {
		from, to := p.span().In(loc)
		t.StartsAt, t.EndsAt = &from, &to
	}
	return t
}

// compareCalendar puts tasks without hours first on their day.
func compareCalendar(a, b CalendarTask) int {
	position := func(t CalendarTask) time.Duration {
		if t.StartTime == nil {
			return -1
		}
		clock, _ := day.ParseClock(*t.StartTime)
		return day.Position(clock)
	}
	return cmp.Or(cmp.Compare(a.Date, b.Date), cmp.Compare(position(a), position(b)))
}
