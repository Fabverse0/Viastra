package day

import (
	"testing"
	"time"
	_ "time/tzdata" // The cases must not depend on the machine's zone files.
)

func location(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func instant(t *testing.T, value string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

// The offsets make each instant unambiguous, even in a repeated hour.
func TestOf(t *testing.T) {
	tests := []struct{ name, zone, at, want string }{
		{"Jakarta before boundary", "Asia/Jakarta", "2026-12-20T02:59:59.999999999+07:00", "2026-12-19"},
		{"Jakarta at boundary", "Asia/Jakarta", "2026-12-20T03:00:00+07:00", "2026-12-20"},
		{"Jakarta midnight", "Asia/Jakarta", "2026-12-20T00:00:00+07:00", "2026-12-19"},
		{"Jakarta late evening", "Asia/Jakarta", "2026-12-20T23:59:59+07:00", "2026-12-20"},
		{"input in another zone", "Asia/Jakarta", "2026-12-19T20:00:00Z", "2026-12-20"},

		{"ahead of UTC before", "Pacific/Auckland", "2026-12-19T13:59:59Z", "2026-12-19"},
		{"ahead of UTC at", "Pacific/Auckland", "2026-12-19T14:00:00Z", "2026-12-20"},
		{"behind UTC before", "America/Los_Angeles", "2026-12-20T10:59:59Z", "2026-12-19"},
		{"behind UTC at", "America/Los_Angeles", "2026-12-20T11:00:00Z", "2026-12-20"},

		{"spring forward before", "Europe/Berlin", "2027-03-28T01:59:59+01:00", "2027-03-27"},
		{"spring forward lands on boundary", "Europe/Berlin", "2027-03-28T03:00:00+02:00", "2027-03-28"},
		{"fall back first 02:30", "Europe/Berlin", "2027-10-31T02:30:00+02:00", "2027-10-30"},
		{"fall back second 02:59", "Europe/Berlin", "2027-10-31T02:59:59+01:00", "2027-10-30"},
		{"fall back boundary", "Europe/Berlin", "2027-10-31T03:00:00+01:00", "2027-10-31"},

		{"skipped boundary before", "Europe/Helsinki", "2027-03-28T02:59:59+02:00", "2027-03-27"},
		{"skipped boundary after", "Europe/Helsinki", "2027-03-28T04:00:00+03:00", "2027-03-28"},
		{"repeated boundary before", "Europe/Helsinki", "2027-10-31T02:59:59+03:00", "2027-10-30"},
		{"repeated boundary first", "Europe/Helsinki", "2027-10-31T03:00:00+03:00", "2027-10-31"},
		{"repeated boundary second", "Europe/Helsinki", "2027-10-31T03:00:00+02:00", "2027-10-31"},

		// Chatham goes back from 03:45 to 02:45, behind a boundary it has passed.
		{"clock returns behind boundary", "Pacific/Chatham", "2027-04-04T02:50:00+12:45", "2027-04-04"},
		{"clock skips 03:00 before", "Pacific/Chatham", "2027-09-26T02:44:59+12:45", "2027-09-25"},
		{"clock skips 03:00 after", "Pacific/Chatham", "2027-09-26T03:45:00+13:45", "2027-09-26"},

		// Sitka went back by almost a whole day, so its clock showed the previous date again.
		{"clock returns to previous date", "America/Sitka", "1867-10-19T00:31:13Z", "1867-10-19"},

		{"month end", "Asia/Jakarta", "2027-03-01T02:59:00+07:00", "2027-02-28"},
		{"leap day", "Asia/Jakarta", "2028-03-01T02:59:00+07:00", "2028-02-29"},
		{"year end before", "Asia/Jakarta", "2027-01-01T02:59:00+07:00", "2026-12-31"},
		{"year end at", "Asia/Jakarta", "2027-01-01T03:00:00+07:00", "2027-01-01"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Of(instant(t, tt.at), location(t, tt.zone))
			if got.Format(time.DateOnly) != tt.want {
				t.Fatalf("Of(%s) = %s, want %s", tt.at, got.Format(time.DateOnly), tt.want)
			}
			if got.Location() != time.UTC || got.Hour() != 0 || got.Minute() != 0 || got.Nanosecond() != 0 {
				t.Fatalf("date = %s, want midnight UTC", got)
			}
		})
	}
}

func TestRange(t *testing.T) {
	tests := []struct{ name, zone, date, start, end string }{
		{"Jakarta year end", "Asia/Jakarta", "2026-12-31", "2026-12-31T03:00:00+07:00", "2027-01-01T03:00:00+07:00"},
		{"month end", "Asia/Jakarta", "2027-02-28", "2027-02-28T03:00:00+07:00", "2027-03-01T03:00:00+07:00"},
		{"ahead of UTC", "Pacific/Auckland", "2026-12-20", "2026-12-20T03:00:00+13:00", "2026-12-21T03:00:00+13:00"},
		{"behind UTC", "America/Los_Angeles", "2026-12-20", "2026-12-20T03:00:00-08:00", "2026-12-21T03:00:00-08:00"},
		{"23 hours", "Europe/Berlin", "2027-03-27", "2027-03-27T03:00:00+01:00", "2027-03-28T03:00:00+02:00"},
		{"25 hours", "Europe/Berlin", "2027-10-30", "2027-10-30T03:00:00+02:00", "2027-10-31T03:00:00+01:00"},
		{"starts at the skip", "Europe/Helsinki", "2027-03-28", "2027-03-28T04:00:00+03:00", "2027-03-29T03:00:00+03:00"},
		{"starts at first 03:00", "Europe/Helsinki", "2027-10-31", "2027-10-31T03:00:00+03:00", "2027-11-01T03:00:00+02:00"},
		{"Chatham skip", "Pacific/Chatham", "2027-09-26", "2027-09-26T03:45:00+13:45", "2027-09-27T03:00:00+13:45"},
		{"Chatham repeat", "Pacific/Chatham", "2027-04-04", "2027-04-04T03:00:00+13:45", "2027-04-05T03:00:00+12:45"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			date, err := time.Parse(time.DateOnly, tt.date)
			if err != nil {
				t.Fatal(err)
			}
			start, end := Range(date, location(t, tt.zone))
			if !start.Equal(instant(t, tt.start)) || !end.Equal(instant(t, tt.end)) {
				t.Fatalf("Range(%s) = [%s, %s), want [%s, %s)", tt.date, start, end, tt.start, tt.end)
			}
			if start.Location() != time.UTC || end.Location() != time.UTC {
				t.Fatalf("range is not in UTC: %s, %s", start, end)
			}
		})
	}
}

func TestClockTime(t *testing.T) {
	tests := []struct{ name, zone, date, clock, want string }{
		{"Jakarta", "Asia/Jakarta", "2027-01-04", "06h30m", "2027-01-04T06:30:00+07:00"},
		{"midnight", "Asia/Jakarta", "2027-01-04", "0s", "2027-01-05T00:00:00+07:00"},
		{"last minute of the day", "Asia/Jakarta", "2027-01-31", "02h59m", "2027-02-01T02:59:00+07:00"},
		{"first minute of the day", "Asia/Jakarta", "2027-01-31", "03h", "2027-01-31T03:00:00+07:00"},
		{"before the clock springs forward", "Europe/Berlin", "2027-03-27", "06h30m", "2027-03-27T06:30:00+01:00"},
		{"after the clock springs forward", "Europe/Berlin", "2027-03-28", "06h30m", "2027-03-28T06:30:00+02:00"},
		{"skipped", "Europe/Berlin", "2027-03-27", "02h30m", "2027-03-28T03:00:00+02:00"},
		{"repeated", "Europe/Berlin", "2027-10-30", "02h30m", "2027-10-31T02:30:00+02:00"},
		{"after the clock falls back", "Europe/Berlin", "2027-10-31", "21h", "2027-10-31T21:00:00+01:00"},
	}
	for _, tt := range tests {
		date, err := time.Parse(time.DateOnly, tt.date)
		if err != nil {
			t.Fatal(err)
		}
		clock, err := time.ParseDuration(tt.clock)
		if err != nil {
			t.Fatal(err)
		}
		if got := ClockTime(date, clock, location(t, tt.zone)); !got.Equal(instant(t, tt.want)) || got.Location() != time.UTC {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
}

// Apia skipped 30 December 2011, so counting days in that zone would land on the wrong date.
func TestRangeIgnoresZoneOfDate(t *testing.T) {
	apia := location(t, "Pacific/Apia")
	from, to := Range(time.Date(2011, 12, 29, 0, 0, 0, 0, apia), apia)
	wantFrom, wantTo := Range(time.Date(2011, 12, 29, 0, 0, 0, 0, time.UTC), apia)
	if !from.Equal(wantFrom) || !to.Equal(wantTo) {
		t.Fatalf("Range = [%s, %s), want [%s, %s)", from, to, wantFrom, wantTo)
	}
}

// Of and Range must agree on every day, including years past the zone tables.
func TestRangeMatchesOf(t *testing.T) {
	zones := []string{
		"UTC", "Asia/Jakarta", "Asia/Kathmandu", "Europe/Berlin", "Europe/Helsinki", "America/Los_Angeles",
		"America/Santiago", "Pacific/Auckland", "Pacific/Chatham", "Pacific/Apia", "Pacific/Kiritimati",
		"Australia/Lord_Howe", "Antarctica/Troll",
	}
	for _, zone := range zones {
		t.Run(zone, func(t *testing.T) {
			loc := location(t, zone)
			last := time.Date(2045, 1, 1, 0, 0, 0, 0, time.UTC)
			for date := time.Date(2010, 1, 1, 0, 0, 0, 0, time.UTC); date.Before(last); date = date.AddDate(0, 0, 1) {
				start, end := Range(date, loc)
				if !start.Before(end) {
					t.Fatalf("%s: empty range [%s, %s)", date.Format(time.DateOnly), start, end)
				}
				previous := date.AddDate(0, 0, -1)
				if !Of(start, loc).Equal(date) || !Of(end.Add(-1), loc).Equal(date) || !Of(start.Add(-1), loc).Equal(previous) {
					t.Fatalf("%s: Of disagrees with range [%s, %s)", date.Format(time.DateOnly), start, end)
				}
			}
		})
	}
}
