package recurrence

import (
	"fmt"
	"time"
)

// A Series tells for many dates whether a rule has them. Only a rule with COUNT has to be
// walked from its start for that, and a Series does it once, whatever the order of the
// dates. It is not safe for concurrent use.
type Series struct {
	rule      Rule
	start     Date
	walked    int // The last day that was counted.
	remaining int
	last      int // The latest date that was counted.
}

// NewSeries takes a rule as it is stored, and its start at midnight UTC.
func NewSeries(rule string, start time.Time) (*Series, error) {
	parsed, err := Parse(rule)
	if err != nil {
		return nil, fmt.Errorf("parse stored recurrence: %w", err)
	}
	first, err := NewDate(start.Date())
	if err != nil {
		return nil, err
	}
	return &Series{rule: parsed, start: first, walked: first.ordinal - 1, remaining: parsed.count}, nil
}

// Has reports what Between finds for this day alone.
func (s *Series) Has(day time.Time) (bool, error) {
	date, err := NewDate(day.Date())
	if err != nil {
		return false, err
	}
	if date.ordinal < s.start.ordinal || s.rule.until.ordinal != 0 && date.ordinal > s.rule.until.ordinal || !s.matches(date.ordinal) {
		return false, nil
	}
	if s.rule.count == 0 {
		return true, nil
	}
	for s.walked < date.ordinal && s.remaining > 0 {
		if s.walked+1-s.start.ordinal >= MaxScanDays {
			return false, &Error{Kind: ScanLimitExceeded, Reason: "search exceeds 36600 calendar days"}
		}
		s.walked++
		if s.matches(s.walked) {
			s.remaining--
			s.last = s.walked
		}
	}
	return s.remaining > 0 || date.ordinal <= s.last, nil
}

func (s *Series) matches(ordinal int) bool {
	return s.rule.matches(s.start.utc(), Date{ordinal: ordinal}.utc(), ordinal-s.start.ordinal)
}
