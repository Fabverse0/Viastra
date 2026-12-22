package timeline_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/platform/day"
)

func TestTaskTransitionsAndConcurrentTicks(t *testing.T) {
	a := newApp(t)
	one := a.create(t, "/api/tasks", `{"title":"one-off","notes":"private-task-note","completed":true}`)
	path := "/api/tasks/" + one
	a.write(t, http.MethodPatch, path, `{}`, 200)
	a.write(t, http.MethodPatch, path, `{"completed":true}`, 200)
	a.write(t, http.MethodPatch, path, `{"completed":false}`, 200)
	ready := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			<-ready
			results <- a.request(t, a.owner, http.MethodPatch, path, `{"completed":true}`)
		}()
	}
	close(ready)
	// Drain both requests before checking either response.
	first, second := <-results, <-results
	wantStatus(t, first, 200)
	wantStatus(t, second, 200)
	got := a.list(t, a.owner, "")
	wantTitles(t, got, "one-off")
	entry := got.Items[0]
	if entry.EntityID != one || entry.EntityType != "task" || entry.Type != "task.completed" || entry.EntityDate != nil {
		t.Fatalf("one-off item = %+v", entry)
	}
	if n := a.count(t, "SELECT count(*) FROM timeline_events WHERE event_type LIKE 'task.%'"); n != 3 {
		t.Fatalf("one-off event count = %d, want 3", n)
	}

	recurring := a.create(t, "/api/tasks", `{"title":"recurring","recurrenceRule":"FREQ=DAILY;COUNT=2","recurrenceStart":"2025-01-01"}`)
	const occurrenceDate = "2025-01-02"
	occurrence := "/api/tasks/" + recurring + "/occurrences/" + occurrenceDate
	a.write(t, http.MethodPut, occurrence, `{"status":"done"}`, 200)
	a.write(t, http.MethodPut, occurrence, `{"status":"done"}`, 200)
	a.write(t, http.MethodPut, occurrence, `{"status":"skipped"}`, 200)
	wantTitles(t, a.list(t, a.owner, ""), "one-off")
	a.write(t, http.MethodPut, occurrence, `{"status":"done"}`, 200)
	got = a.list(t, a.owner, "")
	wantTitles(t, got, "recurring", "one-off")
	entry = got.Items[0]
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	if entry.EntityID != recurring || entry.EntityDate == nil || *entry.EntityDate != occurrenceDate ||
		entry.Day != day.Of(entry.OccurredAt, loc).Format(time.DateOnly) || entry.Day == occurrenceDate {
		t.Fatalf("recurring item = %+v", entry)
	}
	a.write(t, http.MethodPut, occurrence, `{"status":"open"}`, 200)
	wantTitles(t, a.list(t, a.owner, ""), "one-off")
	if n := a.count(t, "SELECT count(*) FROM timeline_events WHERE entity_date = '2025-01-02'"); n != 4 {
		t.Fatalf("recurring event count = %d, want 4", n)
	}
	assertSmallPayloads(t, a)
}

func TestGoalAndMilestoneTransitions(t *testing.T) {
	a := newApp(t)
	area := a.create(t, "/api/areas", `{"name":"Area","color":"blue","icon":"circle"}`)
	goal := a.create(t, "/api/goals", `{"areaId":"`+area+`","title":"Goal","startDate":"2026-01-01","endDate":"2026-12-31","progressType":"manual"}`)
	goalPath := "/api/goals/" + goal
	milestone := a.create(t, goalPath+"/milestones", `{"title":"Milestone"}`)
	milestonePath := "/api/milestones/" + milestone
	for range 2 {
		a.write(t, http.MethodPatch, milestonePath, `{"completed":true}`, 200)
		a.write(t, http.MethodPatch, goalPath, `{"status":"completed"}`, 200)
	}
	got := a.list(t, a.owner, "")
	wantTitles(t, got, "Goal", "Milestone")
	if got.Items[0].Type != "goal.completed" || got.Items[1].Type != "milestone.completed" {
		t.Fatalf("events = %+v", got.Items)
	}
	a.write(t, http.MethodPatch, goalPath, `{}`, 200)
	a.write(t, http.MethodPatch, milestonePath, `{}`, 200)
	a.write(t, http.MethodPatch, goalPath, `{"status":"cancelled"}`, 200)
	a.write(t, http.MethodPatch, milestonePath, `{"completed":false}`, 200)
	wantTitles(t, a.list(t, a.owner, ""))
	if n := a.count(t, "SELECT count(*) FROM timeline_events"); n != 4 {
		t.Fatalf("event count = %d, want 4", n)
	}
}

func TestCreatedItemsStayAfterArchiving(t *testing.T) {
	a := newApp(t)
	const achievedOn = "2025-01-02"
	achievement := a.create(t, "/api/achievements", `{"title":"Won","description":"private-text","date":"`+achievedOn+`","evidence":[{"label":"private-label","url":"https://example.com"}]}`)
	note := a.create(t, "/api/notes", `{"title":"Note"}`)
	a.write(t, http.MethodPatch, "/api/achievements/"+achievement, `{"title":"Renamed","date":"2025-01-03","archived":true}`, 200)
	a.write(t, http.MethodPatch, "/api/notes/"+note, `{"archived":true}`, 200)
	got := a.list(t, a.owner, "")
	wantTitles(t, got, "Note", "Won")
	if entry := got.Items[1]; entry.Type != "achievement.created" || entry.EntityType != "achievement" || entry.EntityID != achievement ||
		entry.EntityDate == nil || *entry.EntityDate != achievedOn || entry.Day == achievedOn {
		t.Fatalf("achievement item = %+v", entry)
	}
	assertSmallPayloads(t, a)
}

func TestNotesAndMoodPayloads(t *testing.T) {
	a := newApp(t)
	a.create(t, "/api/notes", `{"title":"Direct note","body":"private-note-body","frontmatter":{"private-frontmatter":"secret"}}`)
	inboxID := a.create(t, "/api/inbox", `{"content":"private-inbox-body"}`)
	processPath := "/api/inbox/" + inboxID + "/process"
	a.write(t, http.MethodPost, processPath, `{"type":"note","title":"Inbox note"}`, 200)
	a.write(t, http.MethodPost, processPath, `{"type":"note","title":"Inbox note"}`, 409)
	const logDate = "2025-01-02"
	logPath := "/api/daily-logs/" + logDate
	for _, body := range []string{`{}`, `{"mood":null}`, `{"mood":3,"note":"private-log","gratitude":"private-gratitude","moodTags":["private-tag"]}`, `{"mood":3}`, `{"mood":4}`} {
		a.write(t, http.MethodPatch, logPath, body, 200)
	}
	got := a.list(t, a.owner, "")
	wantTitles(t, got, "", "Inbox note", "Direct note")
	if entry := got.Items[0]; entry.EntityID == "" || entry.EntityType != "daily_log" ||
		entry.EntityDate == nil || *entry.EntityDate != logDate || entry.Mood == nil || *entry.Mood != 4 ||
		entry.Type != "mood.recorded" || entry.Day == logDate {
		t.Fatalf("mood item = %+v", entry)
	}
	if got.Items[1].Type != "note.created" || got.Items[2].Type != "note.created" {
		t.Fatalf("notes = %+v", got.Items[1:])
	}
	for range 2 {
		a.write(t, http.MethodPatch, logPath, `{"mood":null}`, 200)
	}
	wantTitles(t, a.list(t, a.owner, ""), "Inbox note", "Direct note")
	if n := a.count(t, "SELECT count(*) FROM timeline_events"); n != 5 {
		t.Fatalf("event count = %d, want 5", n)
	}
	assertSmallPayloads(t, a)
}

func TestWishTransitions(t *testing.T) {
	a := newApp(t)
	path := "/api/wishlist/" + a.create(t, "/api/wishlist", `{"title":"Watch","description":"private-text","url":"https://private-shop.example"}`)
	wantTitles(t, a.list(t, a.owner, ""))
	for _, body := range []string{`{"fulfilled":false}`, `{"fulfilled":true}`, `{"fulfilled":true}`, `{"title":"Renamed"}`} {
		a.write(t, http.MethodPatch, path, body, 200)
	}
	got := a.list(t, a.owner, "")
	wantTitles(t, got, "Watch")
	if entry := got.Items[0]; entry.Type != "wishlist.fulfilled" || entry.EntityType != "wishlist_item" || "/api/wishlist/"+entry.EntityID != path {
		t.Fatalf("item = %+v", entry)
	}
	for range 2 {
		a.write(t, http.MethodPatch, path, `{"fulfilled":false}`, 200)
	}
	wantTitles(t, a.list(t, a.owner, ""))
	a.write(t, http.MethodPatch, path, `{"fulfilled":true}`, 200)
	a.write(t, http.MethodPatch, path, `{"archived":true}`, 200)
	wantTitles(t, a.list(t, a.owner, ""), "Renamed")
	if n := a.count(t, "SELECT count(*) FROM timeline_events"); n != 3 {
		t.Fatalf("event count = %d, want 3", n)
	}
	assertSmallPayloads(t, a)

	a.write(t, http.MethodPatch, path, `{"fulfilled":false}`, 200)
	a.exec(t, "ALTER TABLE timeline_events ADD CHECK (event_type <> 'wishlist.fulfilled') NOT VALID")
	a.write(t, http.MethodPatch, path, `{"fulfilled":true}`, 500)
	if a.count(t, "SELECT count(*) FROM wishlist_items WHERE fulfilled_at IS NOT NULL") != 0 {
		t.Fatal("a failed timeline write left the wish fulfilled")
	}
}

func assertSmallPayloads(t *testing.T, a *app) {
	t.Helper()
	if n := a.count(t, `SELECT count(*) FROM timeline_events
		WHERE payload::text LIKE '%private-%' OR NOT (
			CASE WHEN entity_type = 'daily_log' THEN payload = jsonb_build_object('mood', payload->'mood') AND payload ? 'mood'
			ELSE payload = jsonb_build_object('title', payload->'title') AND payload ? 'title' END
		)`); n != 0 {
		t.Fatalf("%d payloads include unexpected fields", n)
	}
}

func TestRollbackLeavesNoTimelineEvent(t *testing.T) {
	a := newApp(t)
	inboxID := a.create(t, "/api/inbox", `{"content":"private-inbox-body"}`)
	a.exec(t, "ALTER TABLE inbox_items ADD CHECK (result_id IS NULL)")
	a.write(t, http.MethodPost, "/api/inbox/"+inboxID+"/process", `{"type":"note","title":"Rolled back"}`, 500)
	if a.count(t, "SELECT count(*) FROM notes") != 0 || a.count(t, "SELECT count(*) FROM timeline_events") != 0 {
		t.Fatal("failed inbox sorting left a note or event")
	}
	a.exec(t, "ALTER TABLE timeline_events ADD CHECK (event_type <> 'task.completed')")
	a.write(t, http.MethodPost, "/api/tasks", `{"title":"Rolled back","completed":true}`, 500)
	if a.count(t, "SELECT count(*) FROM tasks") != 0 || a.count(t, "SELECT count(*) FROM timeline_events") != 0 {
		t.Fatal("a failed timeline write left a completed task or event")
	}
}

// Without the mood lock, parallel requests all read the old mood and each one
// appends an event.
func TestConcurrentMoodChanges(t *testing.T) {
	a := newApp(t)
	for n := 1; n <= 5; n++ {
		path := fmt.Sprintf("/api/daily-logs/2026-01-%02d", n)
		start := make(chan struct{})
		responses := make(chan *httptest.ResponseRecorder, 8)
		for range cap(responses) {
			go func() {
				<-start
				responses <- a.request(t, a.owner, http.MethodPatch, path, `{"mood":4}`)
			}()
		}
		close(start)
		for range cap(responses) {
			wantStatus(t, <-responses, 200)
		}
		if got := a.count(t, "SELECT count(*) FROM timeline_events"); got != n {
			t.Fatalf("%d events after %d days, want one per day", got, n)
		}
	}
}
