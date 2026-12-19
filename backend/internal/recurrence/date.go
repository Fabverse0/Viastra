// Package recurrence validates and expands a date-only subset of iCalendar recurrence rules.
package recurrence

import "time"

const secondsPerDay = 24 * 60 * 60

var firstDayUnix = time.Date(1, time.January, 1, 0, 0, 0, 0, time.UTC).Unix()

// Date is a comparable Gregorian calendar date in years 1 through 9999.
// Its zero value is invalid.
type Date struct {
	ordinal int // 1 is 0001-01-01.
}

// NewDate constructs a date without normalizing out-of-range components.
func NewDate(year int, month time.Month, day int) (Date, error) {
	if year < 1 || year > 9999 || month < time.January || month > time.December || day < 1 || day > 31 {
		return Date{}, &Error{Kind: InvalidDate, Reason: "date components out of range"}
	}
	at := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	if at.Day() != day {
		return Date{}, &Error{Kind: InvalidDate, Reason: "day does not exist in month"}
	}
	return dateFromTime(at), nil
}

// ParseDate reads a date in YYYY-MM-DD form.
func ParseDate(value string) (Date, error) {
	date, ok := parseDate(value, time.DateOnly)
	if !ok {
		return Date{}, &Error{Kind: InvalidDate, Reason: "expected a valid YYYY-MM-DD date"}
	}
	return date, nil
}

// Parts returns the calendar components, or all zeros for an invalid date.
func (d Date) Parts() (year int, month time.Month, day int) {
	if d.ordinal == 0 {
		return 0, 0, 0
	}
	return d.utc().Date()
}

// String returns YYYY-MM-DD, or the empty string for an invalid date.
func (d Date) String() string {
	if d.ordinal == 0 {
		return ""
	}
	return d.utc().Format(time.DateOnly)
}

func parseDate(value, layout string) (Date, bool) {
	if len(value) != len(layout) {
		return Date{}, false
	}
	at, err := time.Parse(layout, value)
	if err != nil || at.Year() < 1 {
		return Date{}, false
	}
	return dateFromTime(at), true
}

func dateFromTime(at time.Time) Date {
	return Date{ordinal: int((at.Unix()-firstDayUnix)/secondsPerDay) + 1}
}

func (d Date) utc() time.Time {
	return time.Unix(firstDayUnix+int64(d.ordinal-1)*secondsPerDay, 0).UTC()
}
