package day

import (
	"fmt"
	"time"
)

const (
	fullDay     = 24 * time.Hour
	clockLayout = "15:04"
)

// A Span runs from one local clock time to another, each on one of the user's own days.
// The times count from midnight, and one before 03:00 is at the end of its day.
type Span struct {
	StartDate time.Time
	Start     time.Duration
	EndDate   time.Time
	End       time.Duration
}

// Length is what the clock says, whatever happens to it in between. A span that ends
// before it starts has a negative length.
func (s Span) Length() time.Duration {
	return s.EndDate.Sub(s.StartDate) + Position(s.End) - Position(s.Start)
}

// In returns when the span starts and ends in loc, in UTC. A span that the clock skips
// as a whole keeps its length from where the clock jumps, so it never ends at its start.
func (s Span) In(loc *time.Location) (from, to time.Time) {
	from, to = ClockTime(s.StartDate, s.Start, loc), ClockTime(s.EndDate, s.End, loc)
	if !to.After(from) {
		to = from.Add(s.Length())
	}
	return from, to
}

// Position is how far into the user's day a clock time is: 03:00 is the start.
func Position(sinceMidnight time.Duration) time.Duration {
	return (sinceMidnight - boundaryHour*time.Hour + fullDay) % fullDay
}

// ClockOf returns the user's day of an instant and what their clock shows, to the minute.
func ClockOf(instant time.Time, loc *time.Location) (date time.Time, sinceMidnight time.Duration) {
	hour, minute, _ := instant.In(loc).Clock()
	return Of(instant, loc), time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute
}

// ParseClock accepts exactly HH:MM. The length check refuses "9:00", which time.Parse
// accepts.
func ParseClock(raw string) (sinceMidnight time.Duration, ok bool) {
	at, err := time.Parse(clockLayout, raw)
	if err != nil || len(raw) != len(clockLayout) {
		return 0, false
	}
	return time.Duration(at.Hour())*time.Hour + time.Duration(at.Minute())*time.Minute, true
}

// FormatClock is the reverse of ParseClock.
func FormatClock(sinceMidnight time.Duration) string {
	return fmt.Sprintf("%02d:%02d", int(sinceMidnight.Hours()), int(sinceMidnight.Minutes())%60)
}
