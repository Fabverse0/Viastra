package calendar

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"
)

const lecture = `{"title":"Kuliah","startDate":"2027-01-07","startTime":"08:00","endTime":"09:40","recurrenceRule":"FREQ=WEEKLY;BYDAY=TH"}`

func (a account) wantStarts(t *testing.T, from, to string, expected ...string) []eventItem {
	t.Helper()
	items := a.calendar(t, from, to).Events
	got := make([]string, 0, len(items))
	for _, item := range items {
		text := item.StartDate
		if item.StartTime != nil {
			text += " " + *item.StartTime
		}
		if item.OccurrenceDate == nil {
			t.Errorf("%s has no occurrence date", item.Title)
		} else if item.Moved || *item.OccurrenceDate != item.StartDate {
			text += " of " + *item.OccurrenceDate
		}
		got = append(got, text)
	}
	if !slices.Equal(got, slices.Concat([]string{}, expected)) {
		t.Errorf("occurrences from %s to %s = %q, want %q", from, to, got, expected)
	}
	return items
}

func TestRepeatingEvent(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	created := read[Event](t, a, http.MethodPost, eventsPath, lecture)
	if *created.RecurrenceRule != "FREQ=WEEKLY;BYDAY=TH" || when(created.Timing) != "2027-01-07 08:00 to 2027-01-07 09:40" ||
		created.StartsAt.Format(time.RFC3339) != "2027-01-07T01:00:00Z" || len(created.Changes) != 0 {
		t.Fatalf("created = %+v", created)
	}
	a.wantStarts(t, "2027-01-01", "2027-01-31", "2027-01-07 08:00", "2027-01-14 08:00", "2027-01-21 08:00", "2027-01-28 08:00")
	a.wantStarts(t, "2027-01-08", "2027-01-13")

	path := eventsPath + "/" + created.ID.String()
	// Moving one leaves the others, and it stays the one of its own date.
	moved := read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-14", `{"move":{"startDate":"2027-01-15","startTime":"10:00","endDate":"2027-01-15","endTime":"11:40"}}`)
	if len(moved.Changes) != 1 || moved.Changes[0].OccurrenceDate != "2027-01-14" || moved.Changes[0].Cancelled ||
		when(*moved.Changes[0].Move) != "2027-01-15 10:00 to 2027-01-15 11:40" || moved.Changes[0].Move.StartsAt.Format(time.RFC3339) != "2027-01-15T03:00:00Z" {
		t.Fatalf("moved = %+v", moved.Changes)
	}
	a.wantStarts(t, "2027-01-14", "2027-01-21", "2027-01-15 10:00 of 2027-01-14", "2027-01-21 08:00")
	a.wantStarts(t, "2027-01-14", "2027-01-14")
	a.wantStarts(t, "2027-01-15", "2027-01-15", "2027-01-15 10:00 of 2027-01-14")

	// Cancelling hides one, and taking it back finds the move again.
	if got := read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-14", `{"cancelled":true}`); !got.Changes[0].Cancelled || got.Changes[0].Move == nil {
		t.Errorf("cancelled = %+v", got.Changes)
	}
	a.wantStarts(t, "2027-01-14", "2027-01-21", "2027-01-21 08:00")
	read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-14", `{"cancelled":false}`)
	a.wantStarts(t, "2027-01-15", "2027-01-15", "2027-01-15 10:00 of 2027-01-14")
	if got := read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-14", `{"move":{"startTime":"13:00","endTime":"14:00"}}`); when(*got.Changes[0].Move) != "2027-01-15 13:00 to 2027-01-15 14:00" {
		t.Errorf("a change of only the hours = %+v", got.Changes[0].Move)
	}
	if got := read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-14", `{"move":null}`); len(got.Changes) != 0 {
		t.Errorf("put back = %+v", got.Changes)
	}
	// So is moving it to where it was.
	if got := read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-14", `{"move":{"startDate":"2027-01-14","startTime":"08:00","endDate":"2027-01-14","endTime":"09:40"}}`); len(got.Changes) != 0 {
		t.Errorf("not moved = %+v", got.Changes)
	}
	// The first one can go to before the start of the event.
	read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-07", `{"move":{"startDate":"2027-01-04","endDate":"2027-01-04"}}`)
	a.wantStarts(t, "2027-01-04", "2027-01-05", "2027-01-04 08:00 of 2027-01-07")
	// Two on one day are fine, because they have different hours.
	read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-14", `{"move":{"startDate":"2027-01-21","endDate":"2027-01-21","startTime":"13:00","endTime":"14:00"}}`)
	a.wantStarts(t, "2027-01-21", "2027-01-21", "2027-01-21 08:00", "2027-01-21 13:00 of 2027-01-14")

	read[Event](t, a, http.MethodPatch, path, `{"archived":true}`)
	a.wantStarts(t, "2027-01-01", "2027-01-31")
	a.refused(t, 409, "event_archived", http.MethodPatch, path+"/occurrences/2027-01-14", `{"cancelled":true}`)
	if got := read[Event](t, a, http.MethodPatch, path, `{"archived":false}`); len(got.Changes) != 2 {
		t.Errorf("changes after restoring = %+v", got.Changes)
	}
}

func TestRepeatRules(t *testing.T) {
	app := newApp(t)
	a, other := app.signIn(t, "owner", "Asia/Jakarta"), app.signIn(t, "other", "Asia/Jakarta")
	path := eventsPath + "/" + a.add(t, eventsPath, lecture)
	for _, c := range [][2]string{
		{"invalid_recurrence_rule", `"FREQ=HOURLY"`}, {"invalid_recurrence_rule", `""`},
		{"invalid_recurrence", `"FREQ=WEEKLY;BYDAY=FR"`}, {"invalid_recurrence", `"FREQ=DAILY;UNTIL=20270106"`},
	} {
		body := `{"title":"A","startDate":"2027-01-07","startTime":"08:00","endTime":"09:00","recurrenceRule":` + c[1] + `}`
		a.refused(t, 422, c[0], http.MethodPost, eventsPath, body)
		a.refused(t, 422, c[0], http.MethodPatch, path, body)
	}
	a.refused(t, 422, "invalid_recurrence", http.MethodPatch, path, `{"startDate":"2027-01-08","endDate":"2027-01-08"}`)

	one := path + "/occurrences/2027-01-14"
	for _, c := range [][2]string{
		{"invalid_date", `{"startDate":"x"}`}, {"invalid_time", `{"startTime":"8:00"}`}, {"invalid_time", `{"startTime":null}`},
		{"invalid_schedule", `{"startTime":"10:00"}`}, // After its end.
		{"invalid_schedule", `{"startDate":"2027-01-15"}`},
	} {
		a.refused(t, 422, c[0], http.MethodPatch, one, `{"move":`+c[1]+`}`)
	}
	for _, body := range []string{`{"move":{"allDay":true}}`, `{"move":[]}`, `{"cancelled":null}`, `{"title":"A"}`} {
		a.refused(t, 400, "invalid_json", http.MethodPatch, one, body)
	}
	a.refused(t, 422, "invalid_occurrence", http.MethodPatch, path+"/occurrences/2027-01-15", `{"cancelled":true}`)
	a.refused(t, 422, "invalid_occurrence", http.MethodPatch, path+"/occurrences/2026-12-31", `{"cancelled":true}`)
	a.refused(t, 404, "not_found", http.MethodPatch, path+"/occurrences/x", `{"cancelled":true}`)
	other.refused(t, 404, "not_found", http.MethodPatch, one, `{"cancelled":true}`)
	account{app, ""}.refused(t, 401, "unauthenticated", http.MethodPatch, one, `{"cancelled":true}`)
	once := eventsPath + "/" + a.add(t, eventsPath, event("A", "2027-01-14", "08:00", "2027-01-14", "09:00"))
	a.refused(t, 422, "invalid_occurrence", http.MethodPatch, once+"/occurrences/2027-01-14", `{"cancelled":true}`)
	if got := read[Event](t, a, http.MethodPatch, one, `{}`); len(got.Changes) != 0 {
		t.Errorf("an empty change = %+v", got.Changes)
	}
}

func TestChangingARepeatingEvent(t *testing.T) {
	setUp := func(t *testing.T) (account, string) {
		a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
		path := eventsPath + "/" + a.add(t, eventsPath, lecture)
		read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-14", `{"move":{"startDate":"2027-01-15","endDate":"2027-01-15"}}`)
		read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-21", `{"cancelled":true}`)
		read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-01-28", `{"cancelled":true,"move":{"startTime":"07:00"}}`)
		return a, path
	}
	for _, tc := range []struct {
		name, change string
		changes      string
		january      []string
	}{
		{"a title changes nothing else", `{"title":"Kuliah umum"}`, "2027-01-14 moved, 2027-01-21 cancelled, 2027-01-28 cancelled moved, ",
			[]string{"2027-01-07 08:00", "2027-01-15 08:00 of 2027-01-14"}},
		{"new hours leave a moved one where it is", `{"startTime":"09:00","endTime":"10:40"}`, "2027-01-14 moved, 2027-01-21 cancelled, 2027-01-28 cancelled moved, ",
			[]string{"2027-01-07 09:00", "2027-01-15 08:00 of 2027-01-14"}},
		{"every other week loses two", `{"recurrenceRule":"FREQ=WEEKLY;INTERVAL=2"}`, "2027-01-21 cancelled, ",
			[]string{"2027-01-07 08:00"}},
		{"another day", `{"startDate":"2027-01-08","endDate":"2027-01-08","recurrenceRule":"FREQ=WEEKLY"}`, "",
			[]string{"2027-01-08 08:00", "2027-01-15 08:00", "2027-01-22 08:00", "2027-01-29 08:00"}},
		{"whole days keep only what is cancelled", `{"allDay":true}`, "2027-01-21 cancelled, 2027-01-28 cancelled, ",
			[]string{"2027-01-07", "2027-01-14"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, path := setUp(t)
			got := ""
			for _, change := range read[Event](t, a, http.MethodPatch, path, tc.change).Changes {
				got += change.OccurrenceDate
				if change.Cancelled {
					got += " cancelled"
				}
				if change.Move != nil {
					got += " moved"
				}
				got += ", "
			}
			if got != tc.changes {
				t.Errorf("changes = %q, want %q", got, tc.changes)
			}
			a.wantStarts(t, "2027-01-01", "2027-01-31", tc.january...)
		})
	}
	t.Run("no longer repeating", func(t *testing.T) {
		a, path := setUp(t)
		got := read[Event](t, a, http.MethodPatch, path, `{"recurrenceRule":null}`)
		if got.RecurrenceRule != nil || len(got.Changes) != 0 || when(got.Timing) != "2027-01-07 08:00 to 2027-01-07 09:40" {
			t.Errorf("event = %+v", got)
		}
		a.wantEvents(t, "2027-01-01", "2027-01-31", "Kuliah 2027-01-07 08:00 to 2027-01-07 09:40")
		read[Event](t, a, http.MethodPatch, path, `{"recurrenceRule":"FREQ=WEEKLY;COUNT=2"}`)
		a.wantStarts(t, "2027-01-01", "2027-01-31", "2027-01-07 08:00", "2027-01-14 08:00")
	})
}

// A lecture stays at its hour when the clock changes, and when the user moves.
func TestRepeatsKeepTheLocalHour(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "America/New_York")
	a.add(t, eventsPath, `{"title":"Class","startDate":"2027-03-07","startTime":"08:00","endTime":"09:00","recurrenceRule":"FREQ=WEEKLY;COUNT=3"}`)
	items := a.wantStarts(t, "2027-03-01", "2027-03-31", "2027-03-07 08:00", "2027-03-14 08:00", "2027-03-21 08:00")
	for i, want := range []string{"2027-03-07T13:00:00Z", "2027-03-14T12:00:00Z", "2027-03-21T12:00:00Z"} {
		if got := items[i].StartsAt.Format(time.RFC3339); got != want {
			t.Errorf("occurrence %d is at %s, want %s", i, got, want)
		}
	}
	a.moveTo(t, "Asia/Tokyo")
	a.wantStarts(t, "2027-03-01", "2027-03-31", "2027-03-07 08:00", "2027-03-14 08:00", "2027-03-21 08:00")
}

// Every night around both clock changes has its occurrence, with a length, in the period
// and on some single day.
func TestNightlyRepeatsAcrossClockChanges(t *testing.T) {
	app := newApp(t)
	users := 0
	for _, tc := range []struct{ zone, change string }{
		{"America/New_York", "2027-03-14"}, {"America/New_York", "2027-11-07"},
		{"Europe/Berlin", "2027-03-28"}, {"Europe/Berlin", "2027-10-31"}, {"Australia/Lord_Howe", "2027-10-03"},
	} {
		for _, hours := range [][2]string{{"02:10", "02:40"}, {"01:30", "02:30"}, {"02:30", "03:30"}, {"22:00", "06:00"}} {
			t.Run(tc.zone+" "+tc.change+" "+hours[0], func(t *testing.T) {
				a := app.signIn(t, fmt.Sprintf("user%d", users), tc.zone)
				users++
				change, err := time.Parse(time.DateOnly, tc.change)
				if err != nil {
					t.Fatal(err)
				}
				date := func(days int) string { return change.AddDate(0, 0, days).Format(time.DateOnly) }
				end := date(-2)
				if hours[1] > "03:00" {
					end = date(-1)
				}
				a.add(t, eventsPath, fmt.Sprintf(`{"title":"Night","startDate":%q,"startTime":%q,"endDate":%q,"endTime":%q,"recurrenceRule":"FREQ=DAILY;COUNT=4"}`,
					date(-2), hours[0], end, hours[1]))
				whole := map[string]int{}
				for _, item := range a.calendar(t, date(-3), date(4)).Events {
					whole[*item.OccurrenceDate]++
					if !item.EndsAt.After(*item.StartsAt) {
						t.Errorf("%s ends at its start", *item.OccurrenceDate)
					}
				}
				alone := map[string]int{}
				for day := -3; day <= 4; day++ {
					for _, item := range a.calendar(t, date(day), date(day)).Events {
						alone[*item.OccurrenceDate]++
					}
				}
				for day := -2; day <= 1; day++ {
					if whole[date(day)] != 1 || alone[date(day)] < 1 || alone[date(day)] > 2 {
						t.Errorf("%s is there %d times in the period and on %d single days", date(day), whole[date(day)], alone[date(day)])
					}
				}
				if len(whole) != 4 || len(alone) != 4 {
					t.Errorf("occurrences = %v and %v", whole, alone)
				}
			})
		}
	}
}

func TestRepeatsOfWholeDays(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	path := eventsPath + "/" + a.add(t, eventsPath, `{"title":"Piket","allDay":true,"startDate":"2027-01-01","endDate":"2027-01-03","recurrenceRule":"FREQ=MONTHLY;BYMONTHDAY=1"}`)
	a.wantStarts(t, "2027-02-03", "2027-02-03", "2027-02-01")
	a.wantStarts(t, "2027-02-04", "2027-02-28")
	read[Event](t, a, http.MethodPatch, path+"/occurrences/2027-02-01", `{"move":{"startDate":"2027-02-10","endDate":"2027-02-10"}}`)
	a.wantStarts(t, "2027-02-01", "2027-02-28", "2027-02-10 of 2027-02-01")
}
