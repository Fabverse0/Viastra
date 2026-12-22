package tasks_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

const consistencyPath = tasksPath + "/consistency"

type consistencyView struct {
	From, To        string
	Done, Scheduled int
	Percent         *int
	Days            []struct {
		Date            string
		Done, Scheduled int
	}
	Tasks []consistencyTaskView
}

type consistencyTaskView struct {
	ID, Title       string
	Done, Scheduled int
}

func (a *testApp) consistency(t *testing.T, token, query string) consistencyView {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, consistencyPath+query, "")
	want(t, rec, 200, "")
	return decode[consistencyView](t, rec)
}

func (a *testApp) mark(t *testing.T, token, id, status string, dates ...string) {
	t.Helper()
	for _, date := range dates {
		path := tasksPath + "/" + id + "/occurrences/" + date
		want(t, a.request(t, token, http.MethodPut, path, fmt.Sprintf(`{"status":%q}`, status)), 200, "")
	}
}

func (v consistencyView) check(t *testing.T, from, to string, done, scheduled int) {
	t.Helper()
	if v.From != from || v.To != to || v.Done != done || v.Scheduled != scheduled {
		t.Fatalf("score = %+v, want %d of %d from %s to %s", v, done, scheduled, from, to)
	}
}

func TestConsistencyRoute(t *testing.T) {
	a := newApp(t, "2027-01-04T19:59:59Z") // January 5 at 02:59:59 in Jakarta.
	owner, other := a.signIn(t, "owner"), a.signIn(t, "other")
	want(t, a.request(t, "", http.MethodGet, consistencyPath, ""), 401, "unauthenticated")

	rec := a.request(t, owner, http.MethodGet, consistencyPath+"?days=1", "")
	want(t, rec, 200, "")
	const empty = `{"from":"2027-01-04","to":"2027-01-04","done":0,"scheduled":0,"percent":null,` +
		`"days":[{"date":"2027-01-04","done":0,"scheduled":0}],"tasks":[]}`
	if got := strings.TrimSpace(rec.Body.String()); got != empty {
		t.Fatalf("empty score = %s, want %s", got, empty)
	}

	read := a.create(t, owner, tasksPath, `{"title":"Read","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2026-12-01"}`)
	stretch := a.create(t, owner, tasksPath, `{"title":"Stretch","recurrenceRule":"FREQ=WEEKLY;BYDAY=SA","recurrenceStart":"2026-12-01"}`)
	a.create(t, owner, tasksPath, `{"title":"One-off","dueDate":"2027-01-02","completed":true}`)
	foreign := a.create(t, other, tasksPath, `{"title":"Other","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-01-03"}`)
	a.mark(t, owner, read, "done", "2026-12-29", "2026-12-30", "2026-12-31", "2027-01-01", "2027-01-02")
	a.mark(t, owner, read, "skipped", "2027-01-03")
	a.mark(t, other, foreign, "done", "2027-01-03")

	before := a.consistency(t, owner, "")
	before.check(t, "2026-12-29", "2027-01-04", 5, 6)
	if before.Percent == nil || *before.Percent != 83 || len(before.Days) != 7 {
		t.Fatalf("score = %+v, want 83 percent over 7 days", before)
	}
	if wanted := []consistencyTaskView{{read, "Read", 5, 5}, {stretch, "Stretch", 0, 1}}; !slices.Equal(before.Tasks, wanted) {
		t.Fatalf("tasks = %+v, want %+v", before.Tasks, wanted)
	}
	a.now = a.now.Add(time.Second)
	after := a.consistency(t, owner, "?days=7")
	after.check(t, "2026-12-30", "2027-01-05", 4, 6) // January 4 became a miss.
	a.consistency(t, owner, "?days=2").check(t, "2027-01-04", "2027-01-05", 0, 1)
	a.mark(t, owner, read, "done", today)
	a.consistency(t, owner, "?days=2").check(t, "2027-01-04", "2027-01-05", 1, 2)

	foreignScore := a.consistency(t, other, "")
	foreignScore.check(t, "2026-12-30", "2027-01-05", 1, 2)
	if wanted := []consistencyTaskView{{foreign, "Other", 1, 2}}; !slices.Equal(foreignScore.Tasks, wanted) {
		t.Fatalf("other user's tasks = %+v", foreignScore.Tasks)
	}

	if longest := a.consistency(t, owner, "?days=366"); len(longest.Days) != 366 || longest.From != "2026-01-05" {
		t.Fatalf("longest window starts at %s with %d days", longest.From, len(longest.Days))
	}
	for _, days := range []string{"0", "-1", "367", "7.5", "week", "99999999999999999999"} {
		want(t, a.request(t, owner, http.MethodGet, consistencyPath+"?days="+days, ""), 422, "invalid_days")
	}
	want(t, a.request(t, owner, http.MethodGet, tasksPath+"/"+read, ""), 200, "")
}

func TestConsistencyAfterRuleChangesAndArchive(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z") // January 5 at 03:00 in Jakarta.
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Read","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2026-12-01"}`)
	path := tasksPath + "/" + id
	a.mark(t, token, id, "done", "2026-12-31", "2027-01-01")
	a.mark(t, token, id, "open", "2027-01-01")
	score := func() consistencyView {
		t.Helper()
		return a.consistency(t, token, "")
	}
	score().check(t, "2026-12-30", "2027-01-05", 1, 6)

	// The new rule starts today, so only the done occurrence remains. The day view
	// no longer shows the reopened one, so it cannot be a miss either.
	want(t, a.request(t, token, http.MethodPatch, path, `{"recurrenceRule":"FREQ=WEEKLY;BYDAY=TU,WE"}`), 200, "")
	score().check(t, "2026-12-30", "2027-01-05", 1, 1)
	want(t, a.request(t, token, http.MethodPatch, path, `{"recurrenceRule":null}`), 200, "")
	score().check(t, "2026-12-30", "2027-01-05", 1, 1)

	walk := a.create(t, token, tasksPath, `{"title":"Walk","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-01-01"}`)
	// The database clock sets archived_at, so the test overrides it.
	archiveAt := func(id, at string) {
		t.Helper()
		if _, err := a.pool.Exec(t.Context(), "UPDATE tasks SET archived_at = $1::text::timestamptz WHERE id = $2", at, id); err != nil {
			t.Fatal(err)
		}
	}
	archiveAt(id, "2027-01-04T20:00:00Z")
	score().check(t, "2026-12-30", "2027-01-05", 1, 5)
	archiveAt(walk, "2027-01-03T19:59:59Z") // Still January 3.
	score().check(t, "2026-12-30", "2027-01-05", 1, 3)
	archiveAt(walk, "2027-01-03T20:00:00Z")
	score().check(t, "2026-12-30", "2027-01-05", 1, 4)
	archiveAt(walk, "2026-12-20T00:00:00Z")
	score().check(t, "2026-12-30", "2027-01-05", 1, 1)
}

func TestConsistencyWindowAcrossDST(t *testing.T) {
	a := newApp(t, "2027-03-14T06:59:59Z") // One second before 03:00, which follows 01:59:59 that night.
	token := a.signIn(t, "owner")
	if _, err := a.pool.Exec(t.Context(), "UPDATE users SET time_zone = 'America/New_York' WHERE google_id = 'owner'"); err != nil {
		t.Fatal(err)
	}
	id := a.create(t, token, tasksPath, `{"title":"Read","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-03-01"}`)
	a.mark(t, token, id, "done", "2027-03-13")
	a.consistency(t, token, "").check(t, "2027-03-07", "2027-03-13", 1, 7)
	a.now = a.now.Add(time.Second)
	a.consistency(t, token, "").check(t, "2027-03-08", "2027-03-14", 1, 6)
}
