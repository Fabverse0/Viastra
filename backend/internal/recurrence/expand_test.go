package recurrence_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/Fabverse0/viastra/backend/internal/recurrence"
)

func TestBetween(t *testing.T) {
	tests := []struct {
		name, rule, start, from, to, want string
	}{
		{"RFC daily 10 times", "FREQ=DAILY;COUNT=10", "1997-09-02", "1997-09-06", "1997-09-13",
			"1997-09-06 1997-09-07 1997-09-08 1997-09-09 1997-09-10 1997-09-11"},
		{"RFC Tuesday Thursday every other week", "FREQ=WEEKLY;INTERVAL=2;BYDAY=TU,TH;COUNT=10", "1997-09-02", "1997-09-01", "1997-11-01",
			"1997-09-02 1997-09-04 1997-09-16 1997-09-18 1997-09-30 1997-10-02 1997-10-14 1997-10-16 1997-10-28 1997-10-30"},
		{"RFC first and last Sunday every other month", "FREQ=MONTHLY;INTERVAL=2;COUNT=10;BYDAY=1SU,-1SU", "1997-09-07", "1997-09-01", "1998-06-01",
			"1997-09-07 1997-09-28 1997-11-02 1997-11-30 1998-01-04 1998-01-25 1998-03-01 1998-03-29 1998-05-03 1998-05-31"},
		{"RFC presidential elections", "FREQ=YEARLY;INTERVAL=4;BYMONTH=11;BYDAY=TU;BYMONTHDAY=2,3,4,5,6,7,8", "1996-11-05", "1999-01-01", "2005-01-01",
			"2000-11-07 2004-11-02"},
		{"RFC first and last Mondays by year", "FREQ=YEARLY;COUNT=3;BYDAY=1MO,-1MO", "1997-01-06", "1997-01-01", "1998-12-31",
			"1997-01-06 1997-12-29 1998-01-05"},
		{"weekly default weekday over year end", "FREQ=WEEKLY;INTERVAL=3", "2026-12-19", "2026-12-18", "2027-02-01",
			"2026-12-19 2027-01-09 2027-01-30"},
		{"weekly interval anchored to Monday", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO,SU", "2026-12-27", "2026-12-21", "2027-01-17",
			"2026-12-27 2027-01-04 2027-01-10"},
		{"daily interval over month and year end", "FREQ=DAILY;INTERVAL=3", "2026-12-30", "2026-12-30", "2027-01-05",
			"2026-12-30 2027-01-02 2027-01-05"},
		{"daily filters intersect", "FREQ=DAILY;BYDAY=MO,TU;BYMONTHDAY=-1;BYMONTH=1,2", "2027-01-01", "2027-01-01", "2029-04-01",
			"2028-01-31 2028-02-29"},
		{"monthly 31 skips invalid dates without consuming count", "FREQ=MONTHLY;COUNT=3", "2027-01-31", "2027-01-01", "2027-08-01",
			"2027-01-31 2027-03-31 2027-05-31"},
		{"monthly interval crosses year end", "FREQ=MONTHLY;INTERVAL=2", "2026-10-31", "2026-12-01", "2027-09-01",
			"2026-12-31 2027-08-31"},
		{"last day and leap day", "FREQ=MONTHLY;BYMONTHDAY=-1;UNTIL=20240331", "2024-01-31", "2024-02-01", "2024-05-01",
			"2024-02-29 2024-03-31"},
		{"negative monthday and ordinal weekday intersect", "FREQ=MONTHLY;BYDAY=-1FR;BYMONTHDAY=-1,-2,-3", "2027-01-01", "2027-01-01", "2027-05-31",
			"2027-01-29 2027-02-26 2027-04-30"},
		{"yearly leap day skips non-leap century", "FREQ=YEARLY;COUNT=2", "2096-02-29", "2100-01-01", "2104-12-31", "2104-02-29"},
		{"yearly by month keeps start day", "FREQ=YEARLY;BYMONTH=2,12", "2026-12-31", "2027-01-01", "2028-12-31",
			"2027-12-31 2028-12-31"},
		{"yearly by monthday across months", "FREQ=YEARLY;INTERVAL=2;BYMONTHDAY=31", "2026-12-31", "2027-01-01", "2028-04-01",
			"2028-01-31 2028-03-31"},
		{"yearly ordinal with months is per month", "FREQ=YEARLY;BYMONTH=1,12;BYDAY=-1FR", "2027-01-29", "2027-01-01", "2028-02-01",
			"2027-01-29 2027-12-31 2028-01-28"},
		{"yearly plain weekdays expand across months", "FREQ=YEARLY;INTERVAL=2;BYDAY=SA;COUNT=4", "2026-12-26", "2028-01-01", "2028-02-01",
			"2028-01-01 2028-01-08 2028-01-15"},
		{"overlapping selectors yield one date and count once", "FREQ=MONTHLY;COUNT=2;BYDAY=FR,-1FR;BYMONTHDAY=29,-1", "2027-01-29", "2027-01-29", "2027-06-01",
			"2027-01-29 2027-04-30"},
		{"start outside filter anchors period but does not consume count", "FREQ=WEEKLY;INTERVAL=2;BYDAY=MO;COUNT=1", "2027-01-05", "2027-01-01", "2027-02-01", "2027-01-18"},
		{"query after count", "FREQ=DAILY;COUNT=1", "2027-01-01", "2027-01-02", "2027-01-02", ""},
		{"query after until", "FREQ=DAILY;UNTIL=20270101", "2027-01-01", "2027-01-02", "2027-01-02", ""},
		{"until before start", "FREQ=DAILY;UNTIL=20261231", "2027-01-01", "2027-01-01", "2027-01-01", ""},
		{"query before start", "FREQ=DAILY", "2027-01-01", "2026-12-30", "2026-12-31", ""},
		{"impossible calendar rule", "FREQ=YEARLY;BYMONTH=2;BYMONTHDAY=30;COUNT=2", "2020-02-01", "2020-02-01", "2028-12-31", ""},
		{"impossible daily rule", "FREQ=DAILY;BYMONTH=2;BYMONTHDAY=30;COUNT=2", "2020-02-01", "2024-02-01", "2028-12-31", ""},
		{"maximum date and inclusive until", "FREQ=DAILY;UNTIL=99991231", "9999-12-30", "9999-12-30", "9999-12-31", "9999-12-30 9999-12-31"},
		{"minimum date and inclusive until", "FREQ=DAILY;UNTIL=00010101", "0001-01-01", "0001-01-01", "0001-01-02", "0001-01-01"},
		{"large interval and a distant query", "FREQ=WEEKLY;INTERVAL=2147483647;BYDAY=MO", "0001-01-01", "9999-12-30", "9999-12-31", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rule := mustRule(t, tt.rule)
			start, from, to := date(t, tt.start), date(t, tt.from), date(t, tt.to)
			got, err := rule.Between(start, from, to)
			if err != nil {
				t.Fatal(err)
			}
			var want []recurrence.Date
			for _, value := range strings.Fields(tt.want) {
				want = append(want, date(t, value))
			}
			if !slices.Equal(got, want) {
				t.Fatalf("Between = %v, want %v", got, want)
			}
			for _, day := range append(want, from, to) {
				got, err := rule.Occurs(start, day)
				if err != nil || got != slices.Contains(want, day) {
					t.Errorf("Occurs(%v) = %v, %v", day, got, err)
				}
			}
		})
	}
}

func TestQueryErrors(t *testing.T) {
	tests := []struct {
		name, rule, start, from, to string
		kind                        recurrence.ErrorKind
	}{
		{"invalid start", "FREQ=DAILY", "", "2027-01-01", "2027-01-02", recurrence.InvalidDate},
		{"invalid from", "FREQ=DAILY", "2027-01-01", "", "2027-01-02", recurrence.InvalidDate},
		{"invalid to", "FREQ=DAILY", "2027-01-01", "2027-01-01", "", recurrence.InvalidDate},
		{"reversed", "FREQ=DAILY", "2027-01-01", "2027-01-02", "2027-01-01", recurrence.InvalidRange},
		{"range exceeds limit", "FREQ=YEARLY", "2027-01-01", "2027-01-01", "2038-01-01", recurrence.RangeTooLarge},
		{"results exceed limit", "FREQ=DAILY", "2027-01-01", "2027-01-01", "2030-01-01", recurrence.TooManyResults},
		{"counted history exceeds work limit", "FREQ=DAILY;COUNT=2;BYMONTH=2;BYMONTHDAY=30", "0001-01-01", "9999-12-31", "9999-12-31", recurrence.ScanLimitExceeded},
		{"uninitialized rule", "", "2027-01-01", "2027-01-01", "2027-01-02", recurrence.InvalidRule},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var rule recurrence.Rule
			if tt.rule != "" {
				rule = mustRule(t, tt.rule)
			}
			got, err := rule.Between(optionalDate(t, tt.start), optionalDate(t, tt.from), optionalDate(t, tt.to))
			requireErrorKind(t, err, tt.kind)
			if got != nil {
				t.Errorf("Between returned partial results: %v", got)
			}
		})
	}
}

func TestQueryLimitsInclusive(t *testing.T) {
	start := date(t, "2027-01-01")
	daily := mustRule(t, "FREQ=DAILY;COUNT=1000")
	got, err := daily.Between(start, start, date(t, "2030-01-01"))
	if err != nil || len(got) != 1000 || got[999] != date(t, "2029-09-26") {
		t.Fatalf("got %d dates, %v, want 1000 through 2029-09-26", len(got), err)
	}
	yearly := mustRule(t, "FREQ=YEARLY")
	got, err = yearly.Between(start, start, date(t, "2037-01-07"))
	if err != nil || len(got) != 11 {
		t.Fatalf("got %d dates, %v, want 11 in 3660 days", len(got), err)
	}
}

func optionalDate(t *testing.T, input string) recurrence.Date {
	t.Helper()
	if input == "" {
		return recurrence.Date{}
	}
	return date(t, input)
}
