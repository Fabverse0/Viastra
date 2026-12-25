package day

import (
	"testing"
	"time"
)

func date(t *testing.T, raw string) time.Time {
	t.Helper()
	at, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func span(t *testing.T, startDate, start, endDate, end string) Span {
	t.Helper()
	from, fromOK := ParseClock(start)
	to, toOK := ParseClock(end)
	if !fromOK || !toOK {
		t.Fatalf("clock times %q and %q", start, end)
	}
	return Span{StartDate: date(t, startDate), Start: from, EndDate: date(t, endDate), End: to}
}

func TestSpanInstants(t *testing.T) {
	for _, tc := range []struct {
		name, zone                     string
		startDate, start, endDate, end string
		from, to                       string
		length                         time.Duration
	}{
		{"an afternoon", "Asia/Jakarta", "2027-01-07", "15:00", "2027-01-07", "16:00", "2027-01-07T08:00:00Z", "2027-01-07T09:00:00Z", time.Hour},
		{"after midnight is still the same day", "Asia/Jakarta", "2027-01-07", "23:00", "2027-01-07", "01:00", "2027-01-07T16:00:00Z", "2027-01-07T18:00:00Z", 2 * time.Hour},
		{"the last minute of a day", "Asia/Jakarta", "2027-01-07", "02:59", "2027-01-08", "03:00", "2027-01-07T19:59:00Z", "2027-01-07T20:00:00Z", time.Minute},
		{"the first minute of a day", "Asia/Jakarta", "2027-01-07", "03:00", "2027-01-07", "03:01", "2027-01-06T20:00:00Z", "2027-01-06T20:01:00Z", time.Minute},
		{"several days", "Asia/Jakarta", "2027-01-08", "09:00", "2027-01-10", "17:00", "2027-01-08T02:00:00Z", "2027-01-10T10:00:00Z", 56 * time.Hour},

		// In New York 02:00 becomes 03:00 on March 14 and becomes 01:00 on November 7.
		{"a night that is an hour shorter", "America/New_York", "2027-03-13", "22:00", "2027-03-14", "06:00", "2027-03-14T03:00:00Z", "2027-03-14T10:00:00Z", 8 * time.Hour},
		{"a start that is skipped", "America/New_York", "2027-03-13", "02:30", "2027-03-14", "04:00", "2027-03-14T07:00:00Z", "2027-03-14T08:00:00Z", 90 * time.Minute},
		{"all of it is skipped", "America/New_York", "2027-03-13", "02:15", "2027-03-13", "02:45", "2027-03-14T07:00:00Z", "2027-03-14T07:30:00Z", 30 * time.Minute},
		{"a time that comes twice", "America/New_York", "2027-11-06", "01:15", "2027-11-06", "01:45", "2027-11-07T05:15:00Z", "2027-11-07T05:45:00Z", 30 * time.Minute},
		{"a night that is an hour longer", "America/New_York", "2027-11-06", "22:00", "2027-11-07", "06:00", "2027-11-07T02:00:00Z", "2027-11-07T11:00:00Z", 8 * time.Hour},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loc, err := time.LoadLocation(tc.zone)
			if err != nil {
				t.Fatal(err)
			}
			s := span(t, tc.startDate, tc.start, tc.endDate, tc.end)
			from, to := s.In(loc)
			if got := from.Format(time.RFC3339); got != tc.from {
				t.Errorf("from = %s, want %s", got, tc.from)
			}
			if got := to.Format(time.RFC3339); got != tc.to {
				t.Errorf("to = %s, want %s", got, tc.to)
			}
			if got := s.Length(); got != tc.length {
				t.Errorf("length = %s, want %s", got, tc.length)
			}
		})
	}
}

// Every minute of every day around both clock changes gives one instant, never before
// the previous one, so nothing can be lost or come out of order.
func TestSpanNeverGoesBackwards(t *testing.T) {
	for _, zone := range []string{"America/New_York", "Europe/Berlin", "Australia/Lord_Howe", "Africa/Cairo", "America/Santiago", "Asia/Jakarta"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		var last time.Time
		for at := date(t, "2027-01-01"); at.Year() == 2027; at = at.AddDate(0, 0, 1) {
			start, end := Range(at, loc)
			for minute := range 24 * 60 / 15 {
				clock := (boundaryHour*time.Hour + time.Duration(minute)*15*time.Minute) % (24 * time.Hour)
				from, to := Span{StartDate: at, Start: clock, EndDate: at.AddDate(0, 0, 1), End: clock}.In(loc)
				if from.Before(last) || from.Before(start) || from.After(end) || !to.After(from) {
					t.Fatalf("%s %s %s = %s to %s, after %s", zone, at.Format(time.DateOnly), clock, from, to, last)
				}
				last = from
			}
		}
	}
}

func TestSpanLengthDecidesTheOrder(t *testing.T) {
	for _, tc := range []struct {
		startDate, start, endDate, end string
		positive                       bool
	}{
		{"2027-01-07", "15:00", "2027-01-07", "15:00", false},
		{"2027-01-07", "15:00", "2027-01-07", "14:59", false},
		{"2027-01-07", "01:00", "2027-01-07", "23:00", false}, // 01:00 is late in the day.
		{"2027-01-07", "23:00", "2027-01-07", "01:00", true},
		{"2027-01-08", "09:00", "2027-01-07", "10:00", false},
	} {
		if got := span(t, tc.startDate, tc.start, tc.endDate, tc.end).Length() > 0; got != tc.positive {
			t.Errorf("%+v is positive: %t", tc, got)
		}
	}
}

func TestClockText(t *testing.T) {
	for _, raw := range []string{"00:00", "02:59", "03:00", "09:05", "23:59"} {
		clock, ok := ParseClock(raw)
		if !ok || FormatClock(clock) != raw {
			t.Errorf("%s = %s, %t", raw, FormatClock(clock), ok)
		}
	}
	for _, raw := range []string{"", "9:00", "24:00", "12:60", "12:00:00", "12.00", " 12:00", "ab:cd"} {
		if _, ok := ParseClock(raw); ok {
			t.Errorf("%q was accepted", raw)
		}
	}
}

func TestClockOf(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2027, 1, 7, 18, 0, 0, 0, time.UTC) // Friday 01:00 in Jakarta.
	on, clock := ClockOf(at, loc)
	if on.Format(time.DateOnly) != "2027-01-07" || FormatClock(clock) != "01:00" {
		t.Errorf("clock = %s %s", on, FormatClock(clock))
	}
}
