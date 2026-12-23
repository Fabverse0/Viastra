// Package day maps instants to the user's own days, which change at 03.00
// local time rather than at midnight. A date is a time.Time at midnight UTC.
//
// A day starts at the first instant the local clock reads 03:00 or later on that
// date. So if 03:00 is skipped, the day starts when the clock jumps over it. If
// 03:00 occurs twice, the day starts at the first one and does not end again
// when the clock is turned back.
package day

import "time"

const boundaryHour = 3

// Of returns the date that instant belongs to in loc.
func Of(instant time.Time, loc *time.Location) time.Time {
	y, m, d := instant.In(loc).Date()
	date := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	// Comparing with the start, not the clock hour alone, keeps a day that has
	// already started from reverting when the clock is turned back.
	if instant.Before(start(date, loc)) {
		return date.AddDate(0, 0, -1)
	}
	// The clock can even be turned back to the previous date.
	if next := date.AddDate(0, 0, 1); !instant.Before(start(next, loc)) {
		return next
	}
	return date
}

// Range returns the instants [from, to) that belong to date in loc, in UTC.
// Only the year, month and day of date are used. It is not always 24 hours long.
func Range(date time.Time, loc *time.Location) (from, to time.Time) {
	y, m, d := date.Date()
	return start(date, loc), start(time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC), loc)
}

func start(date time.Time, loc *time.Location) time.Time {
	return firstReading(date, boundaryHour*time.Hour, loc)
}

// ClockTime returns when the local clock shows a time during the user's day, in UTC.
// The time counts from midnight, and one before 03:00 comes at the end of the day.
// If the clock shows it twice, the first one counts. If the clock skips it, that is
// when the clock jumps, which can be the moment the day ends.
func ClockTime(date time.Time, sinceMidnight time.Duration, loc *time.Location) time.Time {
	if sinceMidnight < boundaryHour*time.Hour {
		y, m, d := date.Date()
		date = time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC)
	}
	return firstReading(date, sinceMidnight, loc)
}

// firstReading returns the first instant at which the local clock on a calendar
// date shows a time or later. It walks the zone's offset periods, because time.Date
// does not say which instant it picks for a skipped or repeated clock reading.
func firstReading(date time.Time, sinceMidnight time.Duration, loc *time.Location) time.Time {
	y, m, d := date.Date()
	// The reading as if the clock showed UTC. An offset turns it into an instant.
	clock := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Add(sinceMidnight)
	// No offset is as large as two days, so the instant is later than this.
	period := clock.Add(-48 * time.Hour).In(loc)
	for {
		_, offset := period.Zone()
		_, next := period.ZoneBounds()
		at := clock.Add(-time.Duration(offset) * time.Second)
		if at.Before(period) {
			// The clock jumped past the reading when this period began.
			return period.UTC()
		}
		if next.IsZero() || at.Before(next) {
			return at.UTC()
		}
		period = next
	}
}
