package recurrence

import (
	"math/rand/v2"
	"testing"
	"time"
)

func TestSeriesAgreesWithBetween(t *testing.T) {
	random := rand.New(rand.NewPCG(21, 22)) //nolint:gosec // The same dates in every run.
	start := time.Date(2027, 1, 5, 0, 0, 0, 0, time.UTC)
	for _, rule := range []string{
		"FREQ=DAILY", "FREQ=DAILY;COUNT=40", "FREQ=DAILY;INTERVAL=3;UNTIL=20270301", "FREQ=WEEKLY;BYDAY=MO,TH;COUNT=17",
		"FREQ=WEEKLY;INTERVAL=2", "FREQ=MONTHLY;BYDAY=-1FR;COUNT=5", "FREQ=MONTHLY;BYMONTHDAY=31", "FREQ=YEARLY;COUNT=2",
	} {
		series, err := NewSeries(rule, start)
		if err != nil {
			t.Fatal(err)
		}
		for range 1500 {
			day := start.AddDate(0, 0, random.IntN(600)-30)
			dates, err := Dates(rule, start, day, day)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := series.Has(day); err != nil || got != (len(dates) == 1) {
				t.Fatalf("%s has %s = %t, %v, want %d", rule, day.Format(time.DateOnly), got, err, len(dates))
			}
		}
	}
}

func TestSeriesWalksOnce(t *testing.T) {
	start := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
	series, err := NewSeries("FREQ=DAILY;COUNT=36500", start)
	if err != nil {
		t.Fatal(err)
	}
	late, early := start.AddDate(0, 0, 36_499), start.AddDate(0, 0, 10)
	for _, day := range []time.Time{late, early, late} {
		if has, err := series.Has(day); err != nil || !has {
			t.Errorf("has %s = %t, %v", day, has, err)
		}
		if walked := series.walked - series.start.ordinal + 1; walked != 36_500 {
			t.Errorf("walked %d days", walked)
		}
	}
	if has, err := series.Has(late.AddDate(0, 0, 1)); err != nil || has {
		t.Errorf("has a day after the last = %t, %v", has, err)
	}
	if _, err := NewSeries("malformed", start); err == nil {
		t.Error("a malformed rule was accepted")
	}
	endless, err := NewSeries("FREQ=DAILY;COUNT=100000", start)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := endless.Has(start.AddDate(0, 0, MaxScanDays)); err == nil {
		t.Error("a walk past the limit was accepted")
	}
}
