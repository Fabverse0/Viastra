package recurrence_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/recurrence"
)

func TestParseNormalizes(t *testing.T) {
	input := "rrule:bymonth=12,02,2;count=003;interval=01;byday=+1mo,-01fr,1mo;bymonthday=+2,-1,2;freq=monthly"
	want := "FREQ=MONTHLY;BYDAY=1MO,-1FR;BYMONTHDAY=-1,2;BYMONTH=2,12;COUNT=3"
	if got := mustRule(t, input).String(); got != want {
		t.Fatalf("String = %q, want %q", got, want)
	}
}

func TestParseRejectsInvalidRules(t *testing.T) {
	tests := []struct {
		input string
		kind  recurrence.ErrorKind
	}{
		{"", recurrence.InvalidRule},
		{"COUNT=5", recurrence.InvalidRule},
		{"FREQ=", recurrence.InvalidRule},
		{"FREQ=DAILY;FREQ=WEEKLY", recurrence.InvalidRule},
		{"FREQ=DAILY;", recurrence.InvalidRule},
		{" FREQ=DAILY", recurrence.InvalidRule},
		{"FREQ=DAILY\nRRULE:FREQ=DAILY", recurrence.InvalidRule},
		{"DTSTART:20270101\nRRULE:FREQ=DAILY", recurrence.InvalidRule},
		{"FREQ=DAILY\r", recurrence.InvalidRule},
		{"FREQ=DAILY\n", recurrence.InvalidRule},
		{"FREQ=HOURLY", recurrence.UnsupportedRule},
		{"FREQ=MINUTELY", recurrence.UnsupportedRule},
		{"FREQ=SECONDLY", recurrence.UnsupportedRule},
		{"FREQ=DAILY;BYHOUR=10", recurrence.UnsupportedRule},
		{"FREQ=DAILY;BYMINUTE=0", recurrence.UnsupportedRule},
		{"FREQ=DAILY;BYSECOND=0", recurrence.UnsupportedRule},
		{"FREQ=DAILY;DTSTART=20270101", recurrence.UnsupportedRule},
		{"FREQ=DAILY;RDATE=20270101", recurrence.UnsupportedRule},
		{"FREQ=MONTHLY;BYSETPOS=1", recurrence.UnsupportedRule},
		{"FREQ=WEEKLY;WKST=MO", recurrence.UnsupportedRule},
		{"FREQ=YEARLY;BYWEEKNO=1", recurrence.UnsupportedRule},
		{"FREQ=YEARLY;BYYEARDAY=1", recurrence.UnsupportedRule},
		{"FREQ=DAILY;COUNT=2;UNTIL=20270102", recurrence.InvalidRule},
		{"FREQ=DAILY;UNTIL=20270102T000000Z", recurrence.InvalidRule},
		{"FREQ=DAILY;UNTIL=20270102Z", recurrence.InvalidRule},
		{"FREQ=DAILY;UNTIL=2027-01-02", recurrence.InvalidRule},
		{"FREQ=DAILY;UNTIL=20270229", recurrence.InvalidRule},
		{"FREQ=DAILY;UNTIL=00001231", recurrence.InvalidRule},
		{"FREQ=DAILY;INTERVAL=0", recurrence.InvalidRule},
		{"FREQ=DAILY;INTERVAL=+2", recurrence.InvalidRule},
		{"FREQ=DAILY;INTERVAL=2147483648", recurrence.InvalidRule},
		{"FREQ=DAILY;COUNT=-1", recurrence.InvalidRule},
		{"FREQ=DAILY;COUNT=0", recurrence.InvalidRule},
		{"FREQ=DAILY;COUNT=2147483648", recurrence.InvalidRule},
		{"FREQ=DAILY;BYDAY=1MO", recurrence.InvalidRule},
		{"FREQ=WEEKLY;BYDAY=-1FR", recurrence.InvalidRule},
		{"FREQ=MONTHLY;BYDAY=0MO", recurrence.InvalidRule},
		{"FREQ=MONTHLY;BYDAY=54MO", recurrence.InvalidRule},
		{"FREQ=MONTHLY;BYDAY=MO,", recurrence.InvalidRule},
		{"FREQ=MONTHLY;BYDAY=MＯ", recurrence.InvalidRule},
		{"FREQ=MONTHLY;BYDAY=ſU", recurrence.InvalidRule},
		{"FREQ=WEEKLY;BYMONTHDAY=1", recurrence.InvalidRule},
		{"FREQ=MONTHLY;BYMONTHDAY=0", recurrence.InvalidRule},
		{"FREQ=MONTHLY;BYMONTHDAY=-32", recurrence.InvalidRule},
		{"FREQ=YEARLY;BYMONTH=0", recurrence.InvalidRule},
		{"FREQ=YEARLY;BYMONTH=13", recurrence.InvalidRule},
		{"FREQ=YEARLY;BYMONTH=+1", recurrence.InvalidRule},
		{strings.Repeat(" ", 1025), recurrence.RuleTooLong},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			_, err := recurrence.Parse(tt.input)
			requireErrorKind(t, err, tt.kind)
		})
	}
}

func TestCivilDates(t *testing.T) {
	for _, input := range []string{"0000-01-01", "2027-02-29", "2027-2-01", "2027-01-01T00:00:00Z"} {
		_, err := recurrence.ParseDate(input)
		requireErrorKind(t, err, recurrence.InvalidDate)
	}
	_, err := recurrence.NewDate(2027, time.April, 31)
	requireErrorKind(t, err, recurrence.InvalidDate)

	got, err := recurrence.NewDate(2028, time.February, 29)
	if err != nil || got.String() != "2028-02-29" {
		t.Fatalf("NewDate = %v, %v", got, err)
	}
	year, month, day := got.Parts()
	if year != 2028 || month != time.February || day != 29 {
		t.Errorf("Parts = %d %v %d", year, month, day)
	}
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"FREQ=DAILY",
		"RRULE:freq=weekly;byday=mo,th",
		"BYMONTH=11,2;FREQ=YEARLY;BYDAY=-1FR,+1MO;BYMONTHDAY=-1,1;INTERVAL=2;COUNT=12",
		"FREQ=MONTHLY;UNTIL=20280229",
		"DTSTART:20270101\nRRULE:FREQ=MONTHLY",
		"FREQ=MONTHLY;BYDAY=--1FR",
		strings.Repeat("X", 1025),
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		rule, err := recurrence.Parse(input)
		if err != nil {
			var typed *recurrence.Error
			if !errors.As(err, &typed) {
				t.Fatalf("Parse error type = %T", err)
			}
			return
		}
		normalized := rule.String()
		roundTrip, err := recurrence.Parse(normalized)
		if err != nil || !reflect.DeepEqual(roundTrip, rule) || roundTrip.String() != normalized {
			t.Fatalf("round trip of %q through %q yielded %q, %v", input, normalized, roundTrip, err)
		}
	})
}

func date(t *testing.T, input string) recurrence.Date {
	t.Helper()
	d, err := recurrence.ParseDate(input)
	if err != nil {
		t.Fatalf("ParseDate(%q): %v", input, err)
	}
	return d
}

func mustRule(t *testing.T, input string) recurrence.Rule {
	t.Helper()
	rule, err := recurrence.Parse(input)
	if err != nil {
		t.Fatalf("Parse(%q): %v", input, err)
	}
	return rule
}

func requireErrorKind(t *testing.T, err error, kind recurrence.ErrorKind) {
	t.Helper()
	var typed *recurrence.Error
	if !errors.As(err, &typed) || typed.Kind != kind {
		t.Fatalf("error = %v, want *recurrence.Error with kind %q", err, kind)
	}
}

func TestDates(t *testing.T) {
	at := func(raw string) time.Time {
		t.Helper()
		date, err := time.Parse(time.DateOnly, raw)
		if err != nil {
			t.Fatal(err)
		}
		return date
	}
	got, err := recurrence.Dates("FREQ=WEEKLY;BYDAY=TH", at("2027-01-01"), at("2027-01-01"), at("2027-01-14"))
	if err != nil || len(got) != 2 || !got[0].Equal(at("2027-01-07")) || got[0] != at("2027-01-07") || got[1] != at("2027-01-14") {
		t.Errorf("dates = %v, %v", got, err)
	}
	for _, c := range []struct {
		rule     string
		from, to time.Time
	}{{"malformed", at("2027-01-01"), at("2027-01-02")}, {"FREQ=DAILY", at("2027-01-02"), at("2027-01-01")}, {"FREQ=DAILY", time.Time{}.AddDate(-1, 0, 0), at("2027-01-01")}} {
		if _, err := recurrence.Dates(c.rule, at("2027-01-01"), c.from, c.to); err == nil {
			t.Errorf("%+v was accepted", c)
		}
	}
}
