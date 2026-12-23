package notifications

import (
	"strings"
	"testing"
	"time"
	_ "time/tzdata" // The cases must not depend on the machine's zone files.

	"github.com/Fabverse0/viastra/backend/internal/platform/day"
)

// due lists what may be sent at an instant, each as "kind day until".
func due(t *testing.T, zone, at string, change func(*timetable)) string {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	now, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	times := timetableOf(defaults())
	if change != nil {
		change(&times)
	}
	var notices []string
	for _, n := range times.due(now, loc) {
		notices = append(notices, strings.Join([]string{n.kind, n.day.Format(time.DateOnly), n.until.In(loc).Format("15:04")}, " "))
	}
	return strings.Join(notices, ", ")
}

func at(clock string) *time.Duration {
	parsed, err := time.Parse(clockLayout, clock)
	if err != nil {
		panic(err)
	}
	since := time.Duration(parsed.Hour())*time.Hour + time.Duration(parsed.Minute())*time.Minute
	return &since
}

func quiet(start, end string) func(*timetable) {
	return func(s *timetable) { s.quiet = &quietHours{start: *at(start), end: *at(end)} }
}

func both(changes ...func(*timetable)) func(*timetable) {
	return func(s *timetable) {
		for _, change := range changes {
			change(s)
		}
	}
}

func noQuiet(s *timetable)                  { s.quiet = nil }
func checkIn(clock string) func(*timetable) { return func(s *timetable) { s.checkIn = *at(clock) } }
func morning(clock string) func(*timetable) { return func(s *timetable) { s.morning = at(clock) } }

// The defaults: quiet from 22:00 to 06:00, check-in at 21:00, morning at 06:30.
// 5 January 2027 is a Tuesday.
func TestDue(t *testing.T) {
	const jakarta = "Asia/Jakarta"
	tests := []struct {
		name, zone, at string
		change         func(*timetable)
		want           string
	}{
		{"a minute early", jakarta, "2027-01-05T06:29:59+07:00", nil, ""},
		{"on time", jakarta, "2027-01-05T06:30:00+07:00", nil, "morning_summary 2027-01-05 09:30"},
		{"late", jakarta, "2027-01-05T09:28:00+07:00", nil, "morning_summary 2027-01-05 09:30"},
		{"too late to arrive", jakarta, "2027-01-05T09:29:30+07:00", nil, ""},
		{"too late", jakarta, "2027-01-05T09:30:00+07:00", nil, ""},
		{"noon", jakarta, "2027-01-05T12:00:00+07:00", nil, ""},
		{"morning summary off", jakarta, "2027-01-05T06:30:00+07:00", func(s *timetable) { s.morning = nil }, ""},

		{"check-in a second early", jakarta, "2027-01-05T20:59:59+07:00", nil, ""},
		{"check-in, cut short by quiet hours", jakarta, "2027-01-05T21:00:00+07:00", nil, "check_in 2027-01-05 22:00"},
		{"check-in before quiet hours", jakarta, "2027-01-05T21:58:00+07:00", nil, "check_in 2027-01-05 22:00"},
		{"quiet hours win", jakarta, "2027-01-05T22:00:00+07:00", nil, ""},
		{"check-in without quiet hours", jakarta, "2027-01-05T22:00:00+07:00", noQuiet, "check_in 2027-01-05 00:00"},
		{"check-in inside quiet hours is never sent", jakarta, "2027-01-05T23:00:00+07:00", checkIn("23:00"), ""},

		{"quiet across midnight", jakarta, "2027-01-06T01:00:00+07:00", checkIn("00:30"), ""},
		{"quiet ends", jakarta, "2027-01-05T06:00:00+07:00", morning("05:00"), "morning_summary 2027-01-05 08:00"},
		{"quiet still on", jakarta, "2027-01-05T05:59:59+07:00", morning("05:00"), ""},
		{"quiet within one day", jakarta, "2027-01-05T13:00:00+07:00", both(quiet("12:00", "14:00"), morning("12:30")), ""},
		{"after quiet within one day", jakarta, "2027-01-05T14:00:00+07:00", both(quiet("12:00", "14:00"), morning("12:30")), "morning_summary 2027-01-05 15:30"},
		{"before quiet within one day", jakarta, "2027-01-05T11:00:00+07:00", both(quiet("12:00", "14:00"), morning("11:00")), "morning_summary 2027-01-05 12:00"},

		{"after midnight belongs to the day before", jakarta, "2027-01-06T00:30:00+07:00", both(noQuiet, checkIn("00:30")), "check_in 2027-01-05 03:00"},
		{"never for another day", jakarta, "2027-01-06T03:00:00+07:00", both(noQuiet, checkIn("02:00")), ""},
		{"until the day ends", jakarta, "2027-01-06T02:58:00+07:00", both(noQuiet, checkIn("02:00")), "check_in 2027-01-05 03:00"},
		{"at the start of the day", jakarta, "2027-01-05T03:00:00+07:00", both(noQuiet, morning("03:00")), "morning_summary 2027-01-05 06:00"},

		{"Monday", jakarta, "2027-01-04T06:30:00+07:00", nil, "morning_summary 2027-01-04 09:30, weekly_summary 2027-01-04 09:30"},
		{"Monday with the morning off", jakarta, "2027-01-04T06:30:00+07:00", func(s *timetable) { s.morning = nil }, ""},
		{"Monday before 03:00 is still Sunday", jakarta, "2027-01-04T02:00:00+07:00", both(noQuiet, morning("02:00")), "morning_summary 2027-01-03 03:00"},
		{"Tuesday before 03:00 is still Monday", jakarta, "2027-01-05T02:00:00+07:00", both(noQuiet, morning("02:00")), "morning_summary 2027-01-04 03:00, weekly_summary 2027-01-04 03:00"},

		{"the user's zone decides", "America/New_York", "2027-01-05T11:30:00Z", nil, "morning_summary 2027-01-05 09:30"},
		{"summer time starts", "Europe/Berlin", "2027-03-28T06:30:00+02:00", nil, "morning_summary 2027-03-28 09:30"},
		{"an hour before in summer time", "Europe/Berlin", "2027-03-28T05:30:00+02:00", nil, ""},
		{"summer time ends", "Europe/Berlin", "2027-10-31T06:30:00+01:00", nil, "morning_summary 2027-10-31 09:30"},
		{"still summer time for the clock", "Europe/Berlin", "2027-10-31T06:30:00+02:00", nil, ""},
		{"a skipped time is not sent the next day", "Europe/Berlin", "2027-03-28T03:00:00+02:00", both(noQuiet, checkIn("02:30")), ""},
		// 01:30 comes twice in New York, first in summer time. The window goes on.
		{"a repeated time counts once", "America/New_York", "2027-11-07T01:30:00-05:00", both(noQuiet, checkIn("01:30")), "check_in 2027-11-06 03:00"},
		// Quiet from 01:30 to 01:45 comes back after the clock is turned back.
		{"quiet hours come twice", "America/New_York", "2027-11-07T01:45:00-04:00", both(quiet("01:30", "01:45"), checkIn("01:00")), "check_in 2027-11-06 01:30"},
	}
	for _, tt := range tests {
		if got := due(t, tt.zone, tt.at, tt.change); got != tt.want {
			t.Errorf("%s: due = %q, want %q", tt.name, got, tt.want)
		}
	}
}

// Whatever the settings and the clock do, a notice never sounds in quiet hours and
// never belongs to another day.
func TestDueKeepsItsPromises(t *testing.T) {
	for _, zone := range []string{"Asia/Jakarta", "America/New_York", "Pacific/Chatham"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		found := 0
		for _, start := range []time.Time{
			time.Date(2027, 1, 3, 0, 0, 0, 0, time.UTC), time.Date(2027, 11, 6, 0, 0, 0, 0, time.UTC), time.Date(2027, 4, 3, 0, 0, 0, 0, time.UTC),
		} {
			for step := range 48 {
				clock := time.Duration(step) * 30 * time.Minute
				s := timetable{checkIn: clock, morning: &clock, quiet: &quietHours{start: 23 * time.Hour, end: 5 * time.Hour}}
				for now := start; now.Before(start.Add(48 * time.Hour)); now = now.Add(17 * time.Minute) {
					for _, n := range s.due(now, loc) {
						found++
						for moment := now; moment.Before(n.until); moment = moment.Add(time.Minute) {
							if hour := moment.In(loc).Hour(); hour >= 23 || hour < 5 {
								t.Fatalf("%s: %+v at %s reaches into quiet hours", zone, n, now.In(loc))
							}
						}
						if from, to := day.Range(n.day, loc); now.Before(from) || n.until.After(to) {
							t.Fatalf("%s: %+v at %s is not inside its day", zone, n, now.In(loc))
						}
					}
				}
			}
		}
		if found == 0 {
			t.Errorf("%s: nothing was ever due", zone)
		}
	}
}
