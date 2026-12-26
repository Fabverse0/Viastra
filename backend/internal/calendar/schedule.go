package calendar

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/calendar/calendardb"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/recurrence"
)

// A schedule is when an event is, in the user's own days. One that lasts whole days has
// no clock times. With a rule the span is that of the first occurrence.
type schedule struct {
	allDay bool
	span   day.Span
	rule   string
}

// apply changes the sent parts of a schedule, which is empty for a new event. A new one
// ends on the day it starts unless it says otherwise.
func (in scheduleFields) apply(current schedule, allDay bool, rule string) (schedule, error) {
	next := schedule{allDay: allDay, span: current.span, rule: rule}
	if in.StartDate.Set {
		date, ok := parseDate(in.StartDate.Value)
		if !ok {
			return next, errInvalidDate
		}
		next.span.StartDate = date
	}
	switch {
	case in.EndDate.Set:
		date, ok := parseDate(in.EndDate.Value)
		if !ok {
			return next, errInvalidDate
		}
		next.span.EndDate = date
	case next.span.EndDate.IsZero():
		next.span.EndDate = next.span.StartDate
	}
	if next.span.StartDate.IsZero() {
		return next, errInvalidDate
	}
	if allDay {
		if in.StartTime.Value != nil || in.EndTime.Value != nil {
			return next, errInvalidSchedule
		}
		next.span.Start, next.span.End = 0, 0
		return next, next.checkChange(current)
	}
	hasTimes := !current.allDay && !current.span.StartDate.IsZero()
	for _, clock := range []struct {
		sent request.Nullable[string]
		dst  *time.Duration
	}{{in.StartTime, &next.span.Start}, {in.EndTime, &next.span.End}} {
		if !clock.sent.Set && hasTimes {
			continue
		}
		if clock.sent.Value == nil {
			return next, errInvalidTime
		}
		at, ok := day.ParseClock(*clock.sent.Value)
		if !ok {
			return next, errInvalidTime
		}
		*clock.dst = at
	}
	return next, next.checkChange(current)
}

// checkChange accepts what is stored already. In an hour that the clock shows twice, an
// event from another time zone can seem to end before it starts.
func (s schedule) checkChange(current schedule) error {
	if s == current {
		return nil
	}
	return s.check()
}

func (s schedule) check() error {
	if s.allDay {
		if days := s.days(); days < 0 || days >= maxEventDays {
			return errInvalidSchedule
		}
	} else if length := s.span.Length(); length <= 0 || length > maxEventDays*24*time.Hour {
		return errInvalidSchedule
	}
	if s.rule == "" {
		return nil
	}
	// Otherwise the event would not be on the day that the user chose.
	first, err := s.occursOn(s.span.StartDate)
	if err == nil && !first {
		err = errInvalidRepeat
	}
	return err
}

// days is how many days later the event ends.
func (s schedule) days() int { return int(s.span.EndDate.Sub(s.span.StartDate) / (24 * time.Hour)) }

func (s schedule) occursOn(date time.Time) (bool, error) {
	if s.rule == "" {
		return false, nil
	}
	series, err := s.series()
	if err != nil {
		return false, err
	}
	return series.Has(date)
}

// series is occursOn for many dates.
func (s schedule) series() (*recurrence.Series, error) {
	return recurrence.NewSeries(s.rule, s.span.StartDate)
}

// on returns the occurrence that the rule gives a date.
func (s schedule) on(date time.Time) schedule {
	s.span.EndDate = date.AddDate(0, 0, s.days())
	s.span.StartDate, s.rule = date, ""
	return s
}

// touches reports whether an event of whole days is on one of these days, both included.
func (s schedule) touches(from, to time.Time) bool {
	return !s.span.StartDate.After(to) && !s.span.EndDate.Before(from)
}

// scheduleOf reads a stored event as the user sees it in loc.
func scheduleOf(row calendardb.CalendarEvent, loc *time.Location) schedule {
	if !row.StartsAt.Valid {
		s := storedDays(row.StartDate, row.EndDate, row.StartTime, row.EndTime)
		s.rule = row.RecurrenceRule.String
		return s
	}
	return schedule{span: spanOf(row.StartsAt.Time, row.EndsAt.Time, loc)}
}

func spanOf(from, to time.Time, loc *time.Location) day.Span {
	var span day.Span
	span.StartDate, span.Start = day.ClockOf(from, loc)
	span.EndDate, span.End = day.ClockOf(to, loc)
	return span
}

func storedDays(startDate, endDate pgtype.Date, start, end pgtype.Time) schedule {
	return schedule{allDay: !start.Valid, span: day.Span{
		StartDate: startDate.Time, Start: time.Duration(start.Microseconds) * time.Microsecond,
		EndDate: endDate.Time, End: time.Duration(end.Microseconds) * time.Microsecond,
	}}
}

// movedTo returns where a changed occurrence is now, unless it was only cancelled.
func movedTo(row calendardb.CalendarEventOccurrence) (schedule, bool) {
	return storedDays(row.StartDate, row.EndDate, row.StartTime, row.EndTime), row.StartDate.Valid
}

// store writes a schedule to a row. Only an event with hours that happens once is stored
// as instants.
func (s schedule) store(row *calendardb.CalendarEvent, loc *time.Location) {
	row.StartsAt, row.EndsAt = pgtype.Timestamptz{}, pgtype.Timestamptz{}
	row.StartDate, row.EndDate, row.StartTime, row.EndTime = pgtype.Date{}, pgtype.Date{}, pgtype.Time{}, pgtype.Time{}
	row.RecurrenceRule = pgtype.Text{String: s.rule, Valid: s.rule != ""}
	if !s.allDay && s.rule == "" {
		from, to := s.span.In(loc)
		row.StartsAt, row.EndsAt = pgTime(from), pgTime(to)
		return
	}
	row.StartDate, row.EndDate, row.StartTime, row.EndTime = s.columns()
}

func (s schedule) columns() (startDate, endDate pgtype.Date, start, end pgtype.Time) {
	if !s.allDay {
		start = pgtype.Time{Microseconds: s.span.Start.Microseconds(), Valid: true}
		end = pgtype.Time{Microseconds: s.span.End.Microseconds(), Valid: true}
	}
	return pgDate(s.span.StartDate), pgDate(s.span.EndDate), start, end
}

func pgDate(date time.Time) pgtype.Date { return pgtype.Date{Time: date, Valid: true} }

func pgTime(at time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: at.UTC(), Valid: true}
}
