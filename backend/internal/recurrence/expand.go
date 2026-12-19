package recurrence

import (
	"slices"
	"time"
)

const (
	// MaxRangeDays is the maximum inclusive span of a Between query.
	MaxRangeDays = 3660
	// MaxResults is the maximum number of dates returned by Between.
	MaxResults = 1000
	// MaxScanDays bounds the calendar walk, including COUNT history before from.
	MaxScanDays = 36_600
)

// Between returns matching dates in ascending order, including from and to.
// Start anchors the interval and supplies any omitted calendar components.
// When start does not match the rule, it is skipped and does not consume COUNT.
// A limit error returns no partial results.
func (r Rule) Between(start, from, to Date) ([]Date, error) {
	if r.freq == "" {
		return nil, &Error{Kind: InvalidRule, Reason: "rule must be initialized with Parse"}
	}
	switch {
	case start.ordinal == 0:
		return nil, &Error{Kind: InvalidDate, Part: "start", Reason: "date is required"}
	case from.ordinal == 0:
		return nil, &Error{Kind: InvalidDate, Part: "from", Reason: "date is required"}
	case to.ordinal == 0:
		return nil, &Error{Kind: InvalidDate, Part: "to", Reason: "date is required"}
	case to.ordinal < from.ordinal:
		return nil, &Error{Kind: InvalidRange, Reason: "end date precedes beginning of range"}
	case to.ordinal-from.ordinal+1 > MaxRangeDays:
		return nil, &Error{Kind: RangeTooLarge, Reason: "range exceeds 3660 calendar days"}
	}

	first := max(start.ordinal, from.ordinal)
	last := to.ordinal
	if r.until.ordinal != 0 {
		last = min(last, r.until.ordinal)
	}
	if first > last {
		return nil, nil
	}
	if r.count != 0 {
		first = start.ordinal
	}

	anchor := start.utc()
	remaining := r.count
	var dates []Date
	for ordinal := first; ordinal <= last; ordinal++ {
		if ordinal-first >= MaxScanDays {
			return nil, &Error{Kind: ScanLimitExceeded, Reason: "search exceeds 36600 calendar days"}
		}
		date := Date{ordinal: ordinal}
		if !r.matches(anchor, date.utc(), ordinal-start.ordinal) {
			continue
		}
		if ordinal >= from.ordinal {
			if len(dates) == MaxResults {
				return nil, &Error{Kind: TooManyResults, Reason: "result exceeds 1000 dates"}
			}
			dates = append(dates, date)
		}
		if r.count != 0 {
			remaining--
			if remaining == 0 {
				break
			}
		}
	}
	return dates, nil
}

// Occurs reports whether day is an occurrence of the rule starting at start.
func (r Rule) Occurs(start, day Date) (bool, error) {
	dates, err := r.Between(start, day, day)
	return len(dates) != 0, err
}

func (r Rule) matches(start, candidate time.Time, elapsedDays int) bool {
	if !r.inPeriod(start, candidate, elapsedDays) {
		return false
	}
	if len(r.months) > 0 && !slices.Contains(r.months, int(candidate.Month())) {
		return false
	}
	if len(r.monthDays) > 0 {
		day := candidate.Day()
		fromEnd := day - daysInMonth(candidate) - 1
		if !slices.Contains(r.monthDays, day) && !slices.Contains(r.monthDays, fromEnd) {
			return false
		}
	}
	return len(r.weekdays) == 0 || r.matchesWeekday(candidate)
}

func (r Rule) inPeriod(start, candidate time.Time, elapsedDays int) bool {
	switch r.freq {
	case daily:
		return elapsedDays%r.interval == 0
	case weekly:
		elapsedWeeks := (elapsedDays + weekdayIndex(start.Weekday())) / 7
		return elapsedWeeks%r.interval == 0 && (len(r.weekdays) != 0 || start.Weekday() == candidate.Weekday())
	case monthly:
		elapsedMonths := (candidate.Year()-start.Year())*12 + int(candidate.Month()-start.Month())
		return elapsedMonths%r.interval == 0 && (r.expandsDays() || candidate.Day() == start.Day())
	case yearly:
		if (candidate.Year()-start.Year())%r.interval != 0 {
			return false
		}
		if r.expandsDays() {
			return true
		}
		return candidate.Day() == start.Day() && (len(r.months) != 0 || candidate.Month() == start.Month())
	default:
		return false
	}
}

func (r Rule) expandsDays() bool {
	return len(r.weekdays) != 0 || len(r.monthDays) != 0
}

func (r Rule) matchesWeekday(candidate time.Time) bool {
	index := weekdayIndex(candidate.Weekday())
	for _, day := range r.weekdays {
		if day.index > index {
			return false
		}
		if day.index == index && (day.ordinal == 0 || r.matchesOrdinal(candidate, day.ordinal)) {
			return true
		}
	}
	return false
}

func (r Rule) matchesOrdinal(candidate time.Time, ordinal int) bool {
	var day, last int
	if r.freq == yearly && len(r.months) == 0 {
		day = candidate.YearDay()
		last = time.Date(candidate.Year(), time.December, 31, 0, 0, 0, 0, time.UTC).YearDay()
	} else {
		day = candidate.Day()
		last = daysInMonth(candidate)
	}
	if ordinal < 0 {
		return ordinal == -1-(last-day)/7
	}
	return ordinal == 1+(day-1)/7
}

func daysInMonth(date time.Time) int {
	return time.Date(date.Year(), date.Month()+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func weekdayIndex(day time.Weekday) int {
	return (int(day) + 6) % 7
}
