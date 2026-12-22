package reviews

import (
	"errors"
	"testing"
	"time"
	_ "time/tzdata"
)

func TestStartedPeriod(t *testing.T) {
	for _, tc := range []struct {
		name, kind, zone, now, date, start, end string
	}{
		{"Monday before cutoff", "weekly", "Asia/Jakarta", "2026-12-20T19:59:00Z", "2026-12-21", "", ""},
		{"Monday at cutoff", "weekly", "Asia/Jakarta", "2026-12-20T20:00:00Z", "2026-12-27", "2026-12-21", "2026-12-27"},
		{"First before cutoff", "monthly", "Asia/Jakarta", "2026-12-31T19:59:00Z", "2027-01-01", "", ""},
		{"First at cutoff", "monthly", "Asia/Jakarta", "2026-12-31T20:00:00Z", "2027-01-31", "2027-01-01", "2027-01-31"},
		{"Week across years", "weekly", "Asia/Jakarta", "2027-01-01T01:00:00Z", "2027-01-01", "2026-12-28", "2027-01-03"},
		{"Leap February", "monthly", "Asia/Jakarta", "2028-02-01T01:00:00Z", "2028-02-29", "2028-02-01", "2028-02-29"},
		{"Future month", "monthly", "Asia/Jakarta", "2028-02-01T01:00:00Z", "2028-03-01", "", ""},
		{"31 December before cutoff", "yearly", "Asia/Jakarta", "2026-12-31T19:59:00Z", "2027-01-01", "", ""},
		{"1 January at cutoff", "yearly", "Asia/Jakarta", "2026-12-31T20:00:00Z", "2027-12-31", "2027-01-01", "2027-12-31"},
		{"Leap year", "yearly", "Asia/Jakarta", "2028-03-01T01:00:00Z", "2028-02-29", "2028-01-01", "2028-12-31"},
		{"Future year", "yearly", "Asia/Jakarta", "2027-06-01T01:00:00Z", "2028-01-01", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loc, err := time.LoadLocation(tc.zone)
			if err != nil {
				t.Fatal(err)
			}
			now := mustTime(t, time.RFC3339, tc.now)
			date := mustTime(t, time.DateOnly, tc.date)
			got, err := startedPeriod(tc.kind, date, now, loc)
			if tc.start == "" {
				if !errors.Is(err, errDateInFuture) {
					t.Fatalf("error = %v, want date_in_future", err)
				}
				return
			}
			if err != nil || got.start.Format(time.DateOnly) != tc.start || got.end.Format(time.DateOnly) != tc.end {
				t.Fatalf("period = %v, error = %v, want %s to %s", got, err, tc.start, tc.end)
			}
		})
	}
}

func TestPeriodInstantsAcrossDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	p := periodFor("weekly", mustTime(t, time.DateOnly, "2027-03-14"))
	from, until := p.instants(loc)
	if got := from.Format(time.RFC3339); got != "2027-03-08T08:00:00Z" {
		t.Errorf("start = %s", got)
	}
	if got := until.Format(time.RFC3339); got != "2027-03-15T07:00:00Z" {
		t.Errorf("end = %s", got)
	}
}

func mustTime(t *testing.T, layout, raw string) time.Time {
	t.Helper()
	at, err := time.Parse(layout, raw)
	if err != nil {
		t.Fatal(err)
	}
	return at
}
