package recurrence

import (
	"fmt"
	"time"
)

// Dates is Between for a rule as it is stored, with dates at midnight UTC.
func Dates(rule string, start, from, to time.Time) ([]time.Time, error) {
	parsed, err := Parse(rule)
	if err != nil {
		return nil, fmt.Errorf("parse stored recurrence: %w", err)
	}
	var bounds [3]Date
	for i, at := range []time.Time{start, from, to} {
		if bounds[i], err = NewDate(at.Date()); err != nil {
			return nil, err
		}
	}
	found, err := parsed.Between(bounds[0], bounds[1], bounds[2])
	if err != nil {
		return nil, err
	}
	dates := make([]time.Time, 0, len(found))
	for _, date := range found {
		dates = append(dates, date.utc())
	}
	return dates, nil
}
