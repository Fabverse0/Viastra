package calendar

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/calendar/calendardb"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/recurrence"
)

// A window is a number of the user's days, with the instants that bound them.
type window struct {
	from, to     time.Time // Dates, both included.
	since, until time.Time
	loc          *time.Location
}

func newWindow(from, to time.Time, loc *time.Location) window {
	w := window{from: from, to: to, loc: loc}
	w.since, _ = day.Range(from, loc)
	_, w.until = day.Range(to, loc)
	return w
}

// timing returns when something is, or false when it is not in the window. Hours are
// shown as the clock really read, also when it skipped the ones that were chosen.
func (w window) timing(s schedule) (Timing, bool) {
	if s.allDay {
		return s.timing(time.Time{}, time.Time{}), s.touches(w.from, w.to)
	}
	from, to := s.span.In(w.loc)
	return schedule{span: spanOf(from, to, w.loc)}.timing(from, to), from.Before(w.until) && to.After(w.since)
}

// occurrences returns those of a repeating event that are in the window. changes holds
// the changed occurrences of the event that ListChangesBetween finds for reach.
func (w window) occurrences(row calendardb.CalendarEvent, changes []calendardb.CalendarEventOccurrence) ([]eventItem, error) {
	event := scheduleOf(row, w.loc)
	first, last := w.reach(event)
	dates, err := recurrence.Dates(event.rule, event.span.StartDate, first, last)
	if err != nil {
		return nil, err
	}
	var items []eventItem
	add := func(date time.Time, at schedule, moved bool) {
		if timing, inside := w.timing(at); inside {
			items = append(items, eventItem{
				ID: row.ID, Title: row.Title, AreaID: row.AreaID, Timing: timing,
				OccurrenceDate: new(date.Format(time.DateOnly)), Moved: moved,
			})
		}
	}
	changed := make(map[int64]bool, len(changes))
	for _, change := range changes {
		changed[change.OccurrenceDate.Time.Unix()] = true
		if at, moved := movedTo(change); moved && !change.Cancelled {
			add(change.OccurrenceDate.Time, at, true)
		}
	}
	for _, date := range dates {
		if !changed[date.Unix()] {
			add(date, event.on(date), false)
		}
	}
	return items, nil
}

// reach returns the dates on which an occurrence can start and still be in the window.
// One extra day covers an event that the clock pushes past the end of its day.
func (w window) reach(event schedule) (first, last time.Time) {
	return w.from.AddDate(0, 0, -event.days()-1), w.to
}

// loadChanges returns the changed occurrences of the repeating ones among some events.
func loadChanges(ctx context.Context, q *calendardb.Queries, userID pgtype.UUID, rows ...calendardb.CalendarEvent) (map[pgtype.UUID][]calendardb.CalendarEventOccurrence, error) {
	var ids []pgtype.UUID
	for _, row := range rows {
		if row.RecurrenceRule.Valid {
			ids = append(ids, row.ID)
		}
	}
	if len(ids) == 0 {
		return nil, nil
	}
	changes, err := q.ListChanges(ctx, calendardb.ListChangesParams{UserID: userID, EventIds: ids})
	return byEvent(changes), err
}

func byEvent(changes []calendardb.CalendarEventOccurrence) map[pgtype.UUID][]calendardb.CalendarEventOccurrence {
	events := map[pgtype.UUID][]calendardb.CalendarEventOccurrence{}
	for _, change := range changes {
		events[change.EventID] = append(events[change.EventID], change)
	}
	return events
}

// patchOccurrence moves or cancels one occurrence, or makes it like the others again.
func (s *Service) patchOccurrence(ctx context.Context, user auth.User, id pgtype.UUID, date time.Time, in occurrencePatch) (Event, error) {
	loc, err := location(user)
	if err != nil {
		return Event{}, err
	}
	var event Event
	err = s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		q := calendardb.New(tx)
		row, err := findEvent(ctx, q, user.ID, id)
		if err != nil {
			return err
		}
		if row.ArchivedAt.Valid {
			return errArchived
		}
		whole := scheduleOf(row, loc)
		occurs, err := whole.occursOn(date)
		if err != nil {
			return err
		}
		if !occurs {
			return errInvalidOccur
		}
		change, err := q.GetChange(ctx, calendardb.GetChangeParams{UserID: user.ID, EventID: id, OccurrenceDate: pgDate(date)})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		next, err := in.apply(whole.on(date), change)
		if err != nil {
			return err
		}
		if next != change {
			if err := saveChange(ctx, q, user.ID, id, date, next); err != nil {
				return err
			}
			if row, err = q.TouchEvent(ctx, calendardb.TouchEventParams{UserID: user.ID, ID: id}); err != nil {
				return err
			}
		}
		changes, err := loadChanges(ctx, q, user.ID, row)
		event = eventFromRow(row, changes[id], loc)
		return err
	})
	return event, err
}

// apply returns the change with the sent parts. usual is where the rule puts the
// occurrence, and moving it there is the same as putting it back.
func (in occurrencePatch) apply(usual schedule, change calendardb.CalendarEventOccurrence) (calendardb.CalendarEventOccurrence, error) {
	change.Cancelled = in.Cancelled.Or(change.Cancelled)
	if !in.Move.Set {
		return change, nil
	}
	target := usual
	if in.Move.Value != nil {
		current, moved := movedTo(change)
		if !moved {
			current = usual
		}
		var err error
		if target, err = in.Move.Value.apply(current, usual.allDay, ""); err != nil {
			return change, err
		}
	}
	if target == usual {
		change.StartDate, change.EndDate, change.StartTime, change.EndTime = pgtype.Date{}, pgtype.Date{}, pgtype.Time{}, pgtype.Time{}
		return change, nil
	}
	change.StartDate, change.EndDate, change.StartTime, change.EndTime = target.columns()
	return change, nil
}

func saveChange(ctx context.Context, q *calendardb.Queries, userID, eventID pgtype.UUID, date time.Time, change calendardb.CalendarEventOccurrence) error {
	if !change.Cancelled && !change.StartDate.Valid {
		return q.DeleteChanges(ctx, calendardb.DeleteChangesParams{UserID: userID, EventID: eventID, Dates: []pgtype.Date{pgDate(date)}})
	}
	return q.SaveChange(ctx, calendardb.SaveChangeParams{
		UserID: userID, EventID: eventID, OccurrenceDate: pgDate(date), Cancelled: change.Cancelled,
		StartDate: change.StartDate, EndDate: change.EndDate, StartTime: change.StartTime, EndTime: change.EndTime,
	})
}

// settleChanges removes the changes that a new schedule leaves without an occurrence, and
// the moves to hours when the event now lasts whole days, or the other way round.
func settleChanges(ctx context.Context, q *calendardb.Queries, event calendardb.CalendarEvent, next schedule) error {
	changes, err := q.ListChanges(ctx, calendardb.ListChangesParams{UserID: event.UserID, EventIds: []pgtype.UUID{event.ID}})
	if err != nil {
		return err
	}
	var series *recurrence.Series // Null when the event no longer repeats.
	if next.rule != "" {
		if series, err = next.series(); err != nil {
			return err
		}
	}
	var gone []pgtype.Date
	for _, change := range changes {
		if err := ctx.Err(); err != nil {
			return err
		}
		occurs := false
		if series != nil {
			if occurs, err = series.Has(change.OccurrenceDate.Time); err != nil {
				return err
			}
		}
		if !occurs {
			gone = append(gone, change.OccurrenceDate)
			continue
		}
		if at, moved := movedTo(change); moved && at.allDay != next.allDay {
			change.StartDate, change.EndDate, change.StartTime, change.EndTime = pgtype.Date{}, pgtype.Date{}, pgtype.Time{}, pgtype.Time{}
			if err := saveChange(ctx, q, event.UserID, event.ID, change.OccurrenceDate.Time, change); err != nil {
				return err
			}
		}
	}
	if len(gone) == 0 {
		return nil
	}
	return q.DeleteChanges(ctx, calendardb.DeleteChangesParams{UserID: event.UserID, EventID: event.ID, Dates: gone})
}
