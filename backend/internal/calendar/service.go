// Package calendar manages events, and shows them together with planned tasks and the
// deadlines that other modules own.
package calendar

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/calendar/calendardb"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

// A Zone returns the time zone of a user.
type Zone func(ctx context.Context, userID pgtype.UUID) (*time.Location, error)

type Service struct {
	pool  *pgxpool.Pool
	areas *areas.Service
	zone  Zone
}

// NewService takes the zone for searches and links, which only know the user's ID.
func NewService(pool *pgxpool.Pool, areaService *areas.Service, zone Zone) *Service {
	return &Service{pool: pool, areas: areaService, zone: zone}
}

func location(user auth.User) (*time.Location, error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return nil, fmt.Errorf("load time zone: %w", err)
	}
	return loc, nil
}

// between returns everything on the days between two dates, both included. All modules
// read the same snapshot, with a number of queries that does not depend on the data.
func (s *Service) between(ctx context.Context, user auth.User, from, to time.Time) (calendarResponse, error) {
	response := calendarResponse{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Deadlines: []deadline{}}
	loc, err := location(user)
	if err != nil {
		return response, err
	}
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err = pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		var err error
		if response.Events, err = eventsBetween(ctx, tx, user.ID, from, to, loc); err != nil {
			return fmt.Errorf("list events: %w", err)
		}
		planned, due, err := tasks.InCalendar(ctx, tx, user.ID, from, to, loc)
		if err != nil {
			return fmt.Errorf("list tasks: %w", err)
		}
		goalDates, err := goals.Deadlines(ctx, tx, user.ID, from, to)
		if err != nil {
			return fmt.Errorf("list goal deadlines: %w", err)
		}
		response.Tasks = planned
		response.Deadlines = deadlines(goalDates, due)
		return nil
	})
	return response, err
}

func eventsBetween(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, from, to time.Time, loc *time.Location) ([]eventItem, error) {
	q, w := calendardb.New(tx), newWindow(from, to, loc)
	rows, err := q.ListEventsBetween(ctx, calendardb.ListEventsBetweenParams{
		UserID: userID, Since: pgTime(w.since), Until: pgTime(w.until), FromDate: pgDate(from), ToDate: pgDate(to),
	})
	if err != nil {
		return nil, err
	}
	// As far back as the longest event that can still go on.
	rowsChanged, err := q.ListChangesBetween(ctx, calendardb.ListChangesBetweenParams{
		UserID: userID, FromDate: pgDate(from.AddDate(0, 0, -maxEventDays-1)), ToDate: pgDate(to),
	})
	if err != nil {
		return nil, err
	}
	changes := byEvent(rowsChanged)
	items := make([]eventItem, 0, len(rows))
	for _, found := range rows {
		row := calendardb.CalendarEvent{
			ID: found.ID, AreaID: found.AreaID, Title: found.Title, StartsAt: found.StartsAt, EndsAt: found.EndsAt,
			StartDate: found.StartDate, EndDate: found.EndDate, StartTime: found.StartTime, EndTime: found.EndTime,
			RecurrenceRule: found.RecurrenceRule,
		}
		if row.RecurrenceRule.Valid {
			occurrences, err := w.occurrences(row, changes[row.ID])
			if err != nil {
				return nil, err
			}
			items = append(items, occurrences...)
			continue
		}
		items = append(items, eventItem{
			ID: row.ID, Title: row.Title, AreaID: row.AreaID,
			Timing: scheduleOf(row, loc).stored(row, loc),
		})
	}
	slices.SortStableFunc(items, compareItems)
	return items, nil
}

// compareItems sorts by day, with whole days before hours.
func compareItems(a, b eventItem) int {
	starts := func(item eventItem) int64 {
		if item.StartsAt == nil {
			return 0
		}
		return item.StartsAt.Unix()
	}
	return cmp.Or(cmp.Compare(a.StartDate, b.StartDate), cmp.Compare(starts(a), starts(b)))
}

func deadlines(goalDates []goals.Deadline, due []tasks.DueTask) []deadline {
	list := make([]deadline, 0, len(goalDates)+len(due))
	for _, one := range goalDates {
		kind := deadlineGoal
		if one.Milestone {
			kind = deadlineMilestone
		}
		list = append(list, deadline{
			Type: kind, ID: one.ID, GoalID: one.GoalID, Title: one.Title, AreaID: one.AreaID,
			Date: one.Date.Format(time.DateOnly), Done: one.Done,
		})
	}
	for _, one := range due {
		list = append(list, deadline{
			Type: deadlineTask, ID: one.ID, Title: one.Title, AreaID: one.AreaID,
			Date: one.Date.Format(time.DateOnly), Done: one.Done,
		})
	}
	slices.SortStableFunc(list, func(a, b deadline) int { return cmp.Compare(a.Date, b.Date) })
	return list
}

func (s *Service) list(ctx context.Context, user auth.User, params calendardb.ListEventsParams) (eventPage, error) {
	loc, err := location(user)
	if err != nil {
		return eventPage{}, err
	}
	q := calendardb.New(s.pool)
	rows, err := q.ListEvents(ctx, params)
	if err != nil {
		return eventPage{}, err
	}
	page := eventPage{Events: []Event{}}
	if len(rows) == int(params.PageSize) {
		rows = rows[:len(rows)-1]
		page.NextCursor = new(cursorFor(rows[len(rows)-1]))
	}
	changes, err := loadChanges(ctx, q, params.UserID, rows...)
	if err != nil {
		return eventPage{}, err
	}
	for _, row := range rows {
		page.Events = append(page.Events, eventFromRow(row, changes[row.ID], loc))
	}
	return page, nil
}

func (s *Service) get(ctx context.Context, user auth.User, id pgtype.UUID) (Event, error) {
	loc, err := location(user)
	if err != nil {
		return Event{}, err
	}
	q := calendardb.New(s.pool)
	row, err := findEvent(ctx, q, user.ID, id)
	if err != nil {
		return Event{}, err
	}
	changes, err := loadChanges(ctx, q, user.ID, row)
	return eventFromRow(row, changes[id], loc), err
}

func findEvent(ctx context.Context, q *calendardb.Queries, userID, id pgtype.UUID) (calendardb.CalendarEvent, error) {
	row, err := q.GetEvent(ctx, calendardb.GetEventParams{UserID: userID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, errNotFound
	}
	return row, err
}

// apply returns the row with the sent fields. An event whose schedule is sent as it
// already is keeps its instants, also when the clock shows them twice.
func (in eventFields) apply(row calendardb.CalendarEvent, loc *time.Location) (calendardb.CalendarEvent, error) {
	var err error
	row.Notes = in.Notes.Or(row.Notes)
	if row.Title, err = cleanText(in.Title.Or(row.Title), row.Notes); err != nil {
		return row, err
	}
	if in.AreaID.Set {
		if row.AreaID, err = parseArea(in.AreaID.Value); err != nil {
			return row, err
		}
	}
	var current schedule
	if row.StartsAt.Valid || row.StartDate.Valid {
		current = scheduleOf(row, loc)
	}
	rule := current.rule
	if in.RecurrenceRule.Set {
		if rule, err = parseRule(in.RecurrenceRule.Value); err != nil {
			return row, err
		}
	}
	next, err := in.scheduleFields.apply(current, in.AllDay.Or(current.allDay), rule)
	if err != nil {
		return row, err
	}
	if next != current {
		stored := row
		next.store(&row, loc)
		if stored.StartsAt.Valid && row.StartsAt.Valid {
			keepInstants(&row, stored, current, next)
		}
	}
	return row, nil
}

// keepInstants gives a side that did not change its stored instant back. In an hour that
// the clock shows twice, that can be another one than the clock time leads to.
func keepInstants(row *calendardb.CalendarEvent, stored calendardb.CalendarEvent, current, next schedule) {
	if next.span.StartDate.Equal(current.span.StartDate) && next.span.Start == current.span.Start {
		row.StartsAt = stored.StartsAt
	}
	if next.span.EndDate.Equal(current.span.EndDate) && next.span.End == current.span.End {
		row.EndsAt = stored.EndsAt
	}
	// The other side was read as the first of the two, and then it can be too early.
	if !row.EndsAt.Time.After(row.StartsAt.Time) {
		row.EndsAt = pgTime(row.StartsAt.Time.Add(next.span.Length()))
	}
}

func (s *Service) create(ctx context.Context, user auth.User, in eventFields) (Event, error) {
	loc, err := location(user)
	if err != nil {
		return Event{}, err
	}
	row, err := in.apply(calendardb.CalendarEvent{UserID: user.ID}, loc)
	if err != nil {
		return Event{}, err
	}
	err = s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		if row.AreaID.Valid {
			if err := s.areas.RequireActive(ctx, tx, user.ID, row.AreaID); err != nil {
				return err
			}
		}
		row, err = calendardb.New(tx).CreateEvent(ctx, calendardb.CreateEventParams{
			UserID: user.ID, AreaID: row.AreaID, Title: row.Title, Notes: row.Notes,
			StartsAt: row.StartsAt, EndsAt: row.EndsAt, StartDate: row.StartDate, EndDate: row.EndDate,
			StartTime: row.StartTime, EndTime: row.EndTime, RecurrenceRule: row.RecurrenceRule,
		})
		return err
	})
	if err != nil {
		return Event{}, err
	}
	return eventFromRow(row, nil, loc), nil
}

func (s *Service) patch(ctx context.Context, user auth.User, id pgtype.UUID, in eventPatch) (Event, error) {
	loc, err := location(user)
	if err != nil {
		return Event{}, err
	}
	var row calendardb.CalendarEvent
	var changes map[pgtype.UUID][]calendardb.CalendarEventOccurrence
	err = s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		q := calendardb.New(tx)
		current, err := findEvent(ctx, q, user.ID, id)
		if err != nil {
			return err
		}
		if row, err = in.apply(current, loc); err != nil {
			return err
		}
		archived := in.Archived.Or(current.ArchivedAt.Valid)
		restored := current.ArchivedAt.Valid && !archived
		if row == current && archived == current.ArchivedAt.Valid {
			changes, err = loadChanges(ctx, q, user.ID, row)
			return err
		}
		if row.AreaID.Valid && (row.AreaID != current.AreaID || restored) {
			if err := s.areas.RequireActive(ctx, tx, user.ID, row.AreaID); err != nil {
				return err
			}
		}
		row, err = q.UpdateEvent(ctx, calendardb.UpdateEventParams{
			UserID: user.ID, ID: id, AreaID: row.AreaID, Title: row.Title, Notes: row.Notes,
			StartsAt: row.StartsAt, EndsAt: row.EndsAt, StartDate: row.StartDate, EndDate: row.EndDate,
			StartTime: row.StartTime, EndTime: row.EndTime, RecurrenceRule: row.RecurrenceRule, Archived: archived,
		})
		if err != nil {
			return err
		}
		if before := scheduleOf(current, loc); before.rule != "" && before != scheduleOf(row, loc) {
			if err := settleChanges(ctx, q, row, scheduleOf(row, loc)); err != nil {
				return err
			}
		}
		changes, err = loadChanges(ctx, q, user.ID, row)
		return err
	})
	if err != nil {
		return Event{}, err
	}
	return eventFromRow(row, changes[id], loc), nil
}
