package calendar

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func event(title, startDate, startTime, endDate, endTime string) string {
	return fmt.Sprintf(`{"title":%q,"startDate":%q,"startTime":%q,"endDate":%q,"endTime":%q}`, title, startDate, startTime, endDate, endTime)
}

func TestEventLife(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	area := a.area(t, "Organisasi")
	created := read[Event](t, a, http.MethodPost, eventsPath,
		`{"title":" Rapat organisasi ","notes":"Bawa *laptop*","areaId":"`+area+`","startDate":"2027-01-07","startTime":"15:00","endTime":"16:00"}`)
	if created.Title != "Rapat organisasi" || created.Notes != "Bawa *laptop*" || created.AreaID.String() != area || created.AllDay ||
		when(created.Timing) != "2027-01-07 15:00 to 2027-01-07 16:00" || created.ArchivedAt != nil ||
		created.StartsAt.Format(time.RFC3339) != "2027-01-07T08:00:00Z" || created.EndsAt.Format(time.RFC3339) != "2027-01-07T09:00:00Z" {
		t.Fatalf("created = %+v", created)
	}
	path := eventsPath + "/" + created.ID.String()
	for _, step := range []struct{ body, when string }{
		{`{"startTime":"14:30"}`, "2027-01-07 14:30 to 2027-01-07 16:00"},
		{`{"startDate":"2027-01-08","startTime":"22:00","endDate":"2027-01-08","endTime":"01:00"}`, "2027-01-08 22:00 to 2027-01-08 01:00"},
		{`{"allDay":true,"endDate":"2027-01-10"}`, "2027-01-08 to 2027-01-10"},
		{`{"title":"Rapat besar"}`, "2027-01-08 to 2027-01-10"},
		{`{"allDay":false,"startTime":"09:00","endTime":"17:00"}`, "2027-01-08 09:00 to 2027-01-10 17:00"},
		{`{"areaId":null,"notes":""}`, "2027-01-08 09:00 to 2027-01-10 17:00"},
	} {
		if got := read[Event](t, a, http.MethodPatch, path, step.body); when(got.Timing) != step.when {
			t.Errorf("after %s = %s, want %s", step.body, when(got.Timing), step.when)
		}
	}
	got := read[Event](t, a, http.MethodGet, path, "")
	if got.Title != "Rapat besar" || got.AreaID.Valid || got.Notes != "" {
		t.Errorf("read = %+v", got)
	}

	// Archiving takes it out of the calendar, and restoring brings it back as it was.
	a.wantEvents(t, "2027-01-08", "2027-01-08", "Rapat besar 2027-01-08 09:00 to 2027-01-10 17:00")
	if got := read[Event](t, a, http.MethodPatch, path, `{"archived":true}`); got.ArchivedAt == nil {
		t.Error("not archived")
	}
	a.wantEvents(t, "2027-01-08", "2027-01-08")
	archived := read[eventPage](t, a, http.MethodGet, eventsPath+"?archived=true", "")
	if len(archived.Events) != 1 || archived.Events[0].ID != created.ID || len(read[eventPage](t, a, http.MethodGet, eventsPath, "").Events) != 0 {
		t.Errorf("archived = %+v", archived)
	}
	read[Event](t, a, http.MethodPatch, path, `{"archived":false}`)
	a.wantEvents(t, "2027-01-08", "2027-01-08", "Rapat besar 2027-01-08 09:00 to 2027-01-10 17:00")
	if rec := a.send(t, http.MethodDelete, path, ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("DELETE = %d", rec.Code)
	}
}

func TestEventRules(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	path := eventsPath + "/" + a.add(t, eventsPath, event("A", "2027-01-07", "15:00", "2027-01-07", "16:00"))
	whole := eventsPath + "/" + a.add(t, eventsPath, `{"title":"A","allDay":true,"startDate":"2027-01-07"}`)
	long := func(n int) string { return strings.Repeat("é", n) }
	timed := func(change string) string {
		return `{"title":"A","startDate":"2027-01-07","startTime":"15:00","endDate":"2027-01-07","endTime":"16:00",` + change + `}`
	}
	for _, c := range []struct{ code, body string }{
		{"invalid_title", `{"title":" "}`},
		{"invalid_title", `{"title":"a\nb"}`},
		{"invalid_title", `{"title":"` + long(201) + `"}`},
		{"invalid_notes", `{"title":"A","notes":"` + long(10_001) + `"}`},
		{"invalid_notes", `{"title":"A","notes":"\u0000"}`},
		{"invalid_area_id", `{"title":"A","areaId":"x"}`},
		{"invalid_date", `{"title":"A","startDate":"2027-02-30","startTime":"15:00","endTime":"16:00"}`},
		{"invalid_date", `{"title":"A","startDate":"1999-12-31","startTime":"15:00","endTime":"16:00"}`},
		{"invalid_date", `{"title":"A","startDate":"2027-01-07","startTime":"15:00","endDate":"2100-01-01","endTime":"16:00"}`},
		{"invalid_time", `{"title":"A","startDate":"2027-01-07","startTime":"9:00","endTime":"16:00"}`},
		{"invalid_time", `{"title":"A","startDate":"2027-01-07","startTime":"15:00","endTime":null}`},
		{"invalid_schedule", `{"title":"A","startDate":"2027-01-07","startTime":"15:00","endTime":"15:00"}`},
		{"invalid_schedule", `{"title":"A","startDate":"2027-01-07","startTime":"01:00","endTime":"23:00"}`}, // 01:00 is at the end.
		{"invalid_schedule", `{"title":"A","startDate":"2027-01-07","startTime":"15:00","endDate":"2027-01-06","endTime":"16:00"}`},
		{"invalid_schedule", `{"title":"A","startDate":"2027-01-07","startTime":"15:00","endDate":"2028-01-08","endTime":"15:01"}`},
		{"invalid_schedule", `{"title":"A","allDay":true,"startDate":"2027-01-07","endDate":"2027-01-06"}`},
		{"invalid_schedule", `{"title":"A","allDay":true,"startDate":"2027-01-07","endDate":"2028-01-08"}`},
		{"invalid_schedule", `{"title":"A","allDay":true,"startDate":"2027-01-07","startTime":"15:00"}`},
	} {
		a.refused(t, 422, c.code, http.MethodPost, eventsPath, c.body)
		a.refused(t, 422, c.code, http.MethodPatch, path, c.body)
	}
	a.refused(t, 422, "invalid_date", http.MethodPost, eventsPath, `{"title":"A","startTime":"15:00","endTime":"16:00"}`)
	a.refused(t, 422, "invalid_time", http.MethodPost, eventsPath, `{"title":"A","startDate":"2027-01-07"}`)
	a.refused(t, 422, "invalid_time", http.MethodPatch, whole, `{"allDay":false,"startTime":"15:00"}`)
	for _, body := range []string{`{"title":null}`, `{"allDay":null}`, `{"startsAt":"2027-01-07T08:00:00Z"}`, `[]`, `{"title":"` + strings.Repeat("a", maxRequestBytes) + `"}`} {
		a.refused(t, 400, "invalid_json", http.MethodPost, eventsPath, body)
		a.refused(t, 400, "invalid_json", http.MethodPatch, path, body)
	}

	// The longest that is allowed, and notes that JSON writes six times as long.
	read[Event](t, a, http.MethodPatch, path, `{"endDate":"2028-01-08","endTime":"15:00"}`)
	read[Event](t, a, http.MethodPatch, whole, `{"endDate":"2028-01-07"}`)
	read[Event](t, a, http.MethodPatch, path, `{"notes":"`+strings.Repeat(`\u00e9`, maxNotesRunes)+`"}`)

	old := a.area(t, "Old")
	read[Event](t, a, http.MethodPatch, path, `{"areaId":"`+old+`","archived":true}`)
	read[struct{}](t, a, http.MethodPatch, "/api/areas/"+old, `{"archived":true}`)
	a.refused(t, 409, "area_archived", http.MethodPost, eventsPath, timed(`"areaId":"`+old+`"`))
	a.refused(t, 409, "area_archived", http.MethodPatch, whole, `{"areaId":"`+old+`"}`)
	a.refused(t, 409, "area_archived", http.MethodPatch, path, `{"archived":false}`)
	read[Event](t, a, http.MethodPatch, path, `{"title":"Still editable"}`)
	read[Event](t, a, http.MethodPatch, path, `{"areaId":null,"archived":false}`)
	a.refused(t, 404, "not_found", http.MethodPost, eventsPath, timed(`"areaId":"019b0000-0000-7000-8000-000000000000"`))
}

func TestEventsBelongToTheirUser(t *testing.T) {
	app := newApp(t)
	owner, other := app.signIn(t, "owner", "Asia/Jakarta"), app.signIn(t, "other", "Asia/Jakarta")
	area := owner.area(t, "Mine")
	path := eventsPath + "/" + owner.add(t, eventsPath, event("Secret", "2027-01-07", "15:00", "2027-01-07", "16:00"))
	owner.add(t, eventsPath, `{"title":"Secret","allDay":true,"startDate":"2027-01-07"}`)
	owner.add(t, "/api/tasks", `{"title":"Secret","dueDate":"2027-01-07","plan":{"date":"2027-01-07","startTime":"15:00","endTime":"16:00"}}`)
	owner.add(t, "/api/tasks", `{"title":"Secret","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-01-01"}`)
	owner.add(t, "/api/goals", `{"areaId":"`+area+`","title":"Secret","startDate":"2027-01-01","endDate":"2027-01-07","progressType":"auto"}`)

	seen := other.calendar(t, "2027-01-01", "2027-01-31")
	if len(seen.Events)+len(seen.Tasks)+len(seen.Deadlines) != 0 || seen.Events == nil || seen.Tasks == nil || seen.Deadlines == nil {
		t.Errorf("another user sees %+v", seen)
	}
	other.refused(t, 404, "not_found", http.MethodGet, path, "")
	other.refused(t, 404, "not_found", http.MethodPatch, path, `{"title":"Mine now"}`)
	other.refused(t, 404, "not_found", http.MethodPost, eventsPath,
		`{"title":"A","areaId":"`+area+`","allDay":true,"startDate":"2027-01-07"}`)
	if got := read[eventPage](t, other, http.MethodGet, eventsPath, ""); len(got.Events) != 0 {
		t.Errorf("another user lists %+v", got)
	}
	nobody := account{app, ""}
	for _, target := range [][2]string{{"GET", "/api/calendar?from=2027-01-01&to=2027-01-02"}, {"GET", eventsPath}, {"POST", eventsPath}, {"GET", path}, {"PATCH", path}} {
		nobody.refused(t, 401, "unauthenticated", target[0], target[1], "{}")
	}
}

func TestEventPages(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	for i := range 3 {
		a.add(t, eventsPath, fmt.Sprintf(`{"title":"%d","allDay":true,"startDate":"2027-01-07"}`, i))
	}
	first := read[eventPage](t, a, http.MethodGet, eventsPath+"?limit=2", "")
	if len(first.Events) != 2 || first.Events[0].Title != "2" || first.NextCursor == nil {
		t.Fatalf("first page = %+v", first)
	}
	second := read[eventPage](t, a, http.MethodGet, eventsPath+"?limit=2&cursor="+*first.NextCursor, "")
	if len(second.Events) != 1 || second.Events[0].Title != "0" || second.NextCursor != nil {
		t.Fatalf("second page = %+v", second)
	}
	for query, code := range map[string]string{
		"limit=0": "invalid_limit", "limit=101": "invalid_limit", "cursor=x": "invalid_cursor", "archived=x": "invalid_archived",
	} {
		a.refused(t, 422, code, http.MethodGet, eventsPath+"?"+query, "")
	}
}

// An event keeps its moment when the user moves, and its days when it has no hours.
func TestEventsAfterMovingZone(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	id := a.add(t, eventsPath, event("Meeting", "2027-01-07", "14:00", "2027-01-07", "14:30"))
	a.add(t, eventsPath, `{"title":"Camp","allDay":true,"startDate":"2027-01-07","endDate":"2027-01-08"}`)
	a.add(t, "/api/tasks", `{"title":"Read","plan":{"date":"2027-01-07","startTime":"19:00","endTime":"20:00"}}`)
	a.moveTo(t, "America/New_York")
	a.wantEvents(t, "2027-01-07", "2027-01-07", "Camp 2027-01-07 to 2027-01-08")
	items := a.wantEvents(t, "2027-01-06", "2027-01-06", "Meeting 2027-01-06 02:00 to 2027-01-06 02:30")
	if len(items) == 1 && items[0].StartsAt.Format(time.RFC3339) != "2027-01-07T07:00:00Z" {
		t.Errorf("starts at %s", items[0].StartsAt)
	}
	// Sending back what the page shows changes nothing.
	got := read[Event](t, a, http.MethodPatch, eventsPath+"/"+id, event("Meeting", "2027-01-06", "02:00", "2027-01-06", "02:30"))
	if got.StartsAt.Format(time.RFC3339) != "2027-01-07T07:00:00Z" {
		t.Errorf("starts at %s after the same schedule was sent", got.StartsAt)
	}
	// 01:30 before the clock in New York goes back, until 01:15 after it.
	odd := eventsPath + "/" + a.addIn(t, "Asia/Jakarta", "America/New_York", event("Odd", "2027-11-07", "12:30", "2027-11-07", "13:15"))
	if got := read[Event](t, a, http.MethodPatch, odd, `{"title":"Odd night"}`); when(got.Timing) != "2027-11-06 01:30 to 2027-11-06 01:15" ||
		got.EndsAt.Sub(*got.StartsAt) != 45*time.Minute {
		t.Errorf("after a new title = %+v", got)
	}
	if planned := a.calendar(t, "2027-01-07", "2027-01-07").Tasks; len(planned) != 1 || *planned[0].StartTime != "19:00" {
		t.Errorf("a plan is on the user's own day, got %+v", planned)
	}
}

// 06:30 UTC is the second 01:30 of that night in New York.
func TestChangingOneSideKeepsTheOther(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	for _, tc := range []struct{ change, starts, ends string }{
		{`{"endTime":"04:00","endDate":"2027-11-07"}`, "06:30", "09:00"},
		{`{"endTime":"01:45"}`, "06:30", "06:45"}, // Not before the start, which was the first 01:45.
		{`{"startTime":"23:00"}`, "03:00", "06:50"},
		{`{"startTime":"01:30","endTime":"01:50","title":"Same"}`, "06:30", "06:50"},
	} {
		path := eventsPath + "/" + a.addIn(t, "Asia/Jakarta", "America/New_York", event("Night", "2027-11-07", "13:30", "2027-11-07", "13:50"))
		got := read[Event](t, a, http.MethodPatch, path, tc.change)
		if starts, ends := got.StartsAt.Format("15:04"), got.EndsAt.Format("15:04"); starts != tc.starts || ends != tc.ends {
			t.Errorf("after %s = %s to %s UTC, want %s to %s", tc.change, starts, ends, tc.starts, tc.ends)
		}
	}
}
