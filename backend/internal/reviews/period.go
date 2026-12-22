package reviews

import (
	"time"

	"github.com/Fabverse0/viastra/backend/internal/platform/day"
)

const (
	weekly  = "weekly"
	monthly = "monthly"
	yearly  = "yearly"
)

type period struct {
	start time.Time
	end   time.Time // Inclusive calendar date.
}

func validKind(kind string) bool {
	return kind == weekly || kind == monthly || kind == yearly
}

// date is a calendar date represented as midnight UTC, as in package day.
func periodFor(kind string, date time.Time) period {
	if kind == yearly {
		start := time.Date(date.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
		return period{start: start, end: start.AddDate(1, 0, -1)}
	}
	if kind == monthly {
		y, m, _ := date.Date()
		start := time.Date(y, m, 1, 0, 0, 0, 0, time.UTC)
		return period{start: start, end: start.AddDate(0, 1, -1)}
	}
	daysSinceMonday := (int(date.Weekday()) + 6) % 7
	start := date.AddDate(0, 0, -daysSinceMonday)
	return period{start: start, end: start.AddDate(0, 0, 6)}
}

func startedPeriod(kind string, date, now time.Time, loc *time.Location) (period, error) {
	p := periodFor(kind, date)
	if p.start.After(day.Of(now, loc)) {
		return period{}, errDateInFuture
	}
	return p, nil
}

func (p period) instants(loc *time.Location) (from, until time.Time) {
	from, _ = day.Range(p.start, loc)
	_, until = day.Range(p.end, loc)
	return from, until
}
