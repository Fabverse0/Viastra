package tasks_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

func TestTaskRouteOwnership(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	owner, other := a.signIn(t, "owner"), a.signIn(t, "other")
	area := a.create(t, owner, "/api/areas", `{"name":"Work","color":"blue","icon":"circle"}`)
	milestone, _ := a.createMilestone(t, owner, area)
	oneOff := a.create(t, owner, tasksPath, fmt.Sprintf(`{"title":"Do","areaId":%q,"dueDate":%q}`, area, today))
	recurring := a.create(t, owner, tasksPath, fmt.Sprintf(`{"title":"Repeat","recurrenceRule":"FREQ=DAILY","recurrenceStart":%q}`, today))
	otherTask := a.create(t, other, tasksPath, `{"title":"Other"}`)
	focusBody := fmt.Sprintf(`{"taskIds":[%q]}`, oneOff)
	want(t, a.request(t, owner, http.MethodPut, focusPath+today, focusBody), 200, "")

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, tasksPath, ""},
		{http.MethodPost, tasksPath, `{"title":"New"}`},
		{http.MethodGet, tasksPath + "/" + oneOff, ""},
		{http.MethodPatch, tasksPath + "/" + oneOff, archive},
		{http.MethodPut, tasksPath + "/" + recurring + "/occurrences/" + today, `{"status":"done"}`},
		{http.MethodGet, dayPath + today, ""},
		{http.MethodPut, focusPath + today, focusBody},
	} {
		want(t, a.request(t, "", tc.method, tc.path, tc.body), 401, "unauthenticated")
	}

	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, tasksPath + "/" + oneOff, ""},
		{http.MethodPatch, tasksPath + "/" + oneOff, archive},
		{http.MethodPut, tasksPath + "/" + recurring + "/occurrences/" + today, `{"status":"done"}`},
		{http.MethodPut, focusPath + today, focusBody},
		{http.MethodPost, tasksPath, fmt.Sprintf(`{"title":"Foreign","areaId":%q}`, area)},
		{http.MethodPost, tasksPath, fmt.Sprintf(`{"title":"Foreign","milestoneId":%q}`, milestone)},
		{http.MethodPatch, tasksPath + "/" + otherTask, fmt.Sprintf(`{"areaId":%q}`, area)},
		{http.MethodPatch, tasksPath + "/" + otherTask, fmt.Sprintf(`{"milestoneId":%q}`, milestone)},
	} {
		want(t, a.request(t, other, tc.method, tc.path, tc.body), 404, "not_found")
	}

	for _, query := range []string{"?areaId=" + area, "?milestoneId=" + milestone} {
		rec := a.request(t, other, http.MethodGet, tasksPath+query, "")
		want(t, rec, 200, "")
		checkTasks(t, decode[taskPageView](t, rec).Tasks)
	}
	rec := a.request(t, other, http.MethodGet, tasksPath, "")
	want(t, rec, 200, "")
	checkTasks(t, decode[taskPageView](t, rec).Tasks, otherTask)

	rec = a.request(t, other, http.MethodGet, dayPath+today, "")
	want(t, rec, 200, "")
	view := decode[dayView](t, rec)
	if len(view.DueTasks)+len(view.Occurrences)+len(view.CompletedTasks)+len(view.Focus)+len(view.OverdueTasks) != 0 {
		t.Fatalf("foreign user's day contained tasks: %s", rec.Body)
	}
	rec = a.request(t, owner, http.MethodGet, dayPath+today, "")
	want(t, rec, 200, "")
	view = decode[dayView](t, rec)
	checkTasks(t, view.Focus, oneOff)
	if len(view.Occurrences) != 1 || view.Occurrences[0].Status != "open" {
		t.Fatalf("owner's occurrence changed: %s", rec.Body)
	}
}

func (a *testApp) createMilestone(t *testing.T, token, areaID string) (string, string) {
	t.Helper()
	goal := a.create(t, token, "/api/goals", fmt.Sprintf(`{"areaId":%q,"title":"Goal","startDate":"2027-01-01","endDate":"2027-12-31","progressType":"auto"}`, areaID))
	milestone := a.create(t, token, "/api/goals/"+goal+"/milestones", `{"title":"Milestone"}`)
	return milestone, goal
}

func TestTaskLinksAndArchiving(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	area := a.create(t, token, "/api/areas", `{"name":"Direct","color":"blue","icon":"circle"}`)
	goalArea := a.create(t, token, "/api/areas", `{"name":"Indirect","color":"blue","icon":"circle"}`)
	milestone, goal := a.createMilestone(t, token, goalArea)
	direct := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Direct","areaId":%q}`, area))
	linked := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Linked","milestoneId":%q}`, milestone))
	directPath, linkedPath := tasksPath+"/"+direct, tasksPath+"/"+linked

	want(t, a.request(t, token, http.MethodPatch, directPath, fmt.Sprintf(`{"milestoneId":%q}`, milestone)), 422, "invalid_task_link")
	want(t, a.request(t, token, http.MethodPatch, "/api/areas/"+area, archive), 200, "")
	want(t, a.request(t, token, http.MethodPatch, "/api/milestones/"+milestone, archive), 200, "")
	for _, tc := range []struct{ path, key, id, archived string }{
		{directPath, "areaId", area, "area_archived"},
		{linkedPath, "milestoneId", milestone, "milestone_archived"},
	} {
		rec := a.request(t, token, http.MethodGet, tc.path, "")
		want(t, rec, 200, "")
		if got := decode[map[string]any](t, rec)[tc.key]; got != tc.id {
			t.Fatalf("%s = %v, want %s", tc.key, got, tc.id)
		}
		want(t, a.request(t, token, http.MethodPatch, tc.path, `{"title":"Rename"}`), 200, "")
		want(t, a.request(t, token, http.MethodPost, tasksPath, fmt.Sprintf(`{"title":"New",%q:%q}`, tc.key, tc.id)), 409, tc.archived)
		want(t, a.request(t, token, http.MethodPatch, tc.path, archive), 200, "")
		want(t, a.request(t, token, http.MethodPatch, tc.path, restore), 409, tc.archived)
	}
	want(t, a.request(t, token, http.MethodPatch, "/api/milestones/"+milestone, restore), 200, "")
	want(t, a.request(t, token, http.MethodPatch, linkedPath, restore), 200, "")
	want(t, a.request(t, token, http.MethodPatch, "/api/goals/"+goal, archive), 200, "")
	want(t, a.request(t, token, http.MethodPatch, directPath, fmt.Sprintf(`{"areaId":null,"milestoneId":%q}`, milestone)), 409, "milestone_archived")
	want(t, a.request(t, token, http.MethodPatch, directPath, `{"areaId":null,"archived":false}`), 200, "")
}

type taskPageView struct {
	Tasks      []taskView
	NextCursor *string
}

func TestTaskListKeysetAndFilters(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	area := a.create(t, token, "/api/areas", `{"name":"Area","color":"blue","icon":"circle"}`)
	milestone, _ := a.createMilestone(t, token, area)
	done := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Done","completed":true,"areaId":%q}`, area))
	linked := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Linked","milestoneId":%q}`, milestone))
	old := a.create(t, token, tasksPath, `{"title":"Archived"}`)
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+old, archive), 200, "")
	if _, err := a.pool.Exec(t.Context(), "UPDATE tasks SET updated_at = '2027-01-01 00:00:00Z'"); err != nil {
		t.Fatal(err)
	}
	rec := a.request(t, token, http.MethodGet, tasksPath+"?limit=1", "")
	want(t, rec, 200, "")
	first := decode[taskPageView](t, rec)
	if first.NextCursor == nil {
		t.Fatal("missing next cursor")
	}
	checkTasks(t, first.Tasks, linked)
	rec = a.request(t, token, http.MethodGet, tasksPath+"?limit=1&cursor="+*first.NextCursor, "")
	want(t, rec, 200, "")
	second := decode[taskPageView](t, rec)
	checkTasks(t, second.Tasks, done)
	if second.NextCursor != nil {
		t.Fatalf("unexpected next cursor: %q", *second.NextCursor)
	}

	for _, tc := range []struct{ query, id string }{
		{"?milestoneId=" + milestone, linked},
		{"?status=open", linked}, {"?status=completed", done}, {"?archived=true", old},
	} {
		rec := a.request(t, token, http.MethodGet, tasksPath+tc.query, "")
		want(t, rec, 200, "")
		checkTasks(t, decode[taskPageView](t, rec).Tasks, tc.id)
	}
	// The milestone belongs to a goal of the area, so its task is listed too.
	rec = a.request(t, token, http.MethodGet, tasksPath+"?areaId="+area, "")
	want(t, rec, 200, "")
	checkTasks(t, decode[taskPageView](t, rec).Tasks, linked, done)
	want(t, a.request(t, token, http.MethodGet, tasksPath+"?cursor=%21", ""), 422, "invalid_cursor")
}

func TestOneOffCompletionAndConversion(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Task","dueDate":%q,"notes":"  # Markdown","completed":true}`, today))
	path := tasksPath + "/" + id
	first := decode[taskView](t, a.request(t, token, http.MethodGet, path, "")).CompletedAt
	a.now = a.now.Add(time.Hour)
	rec := a.request(t, token, http.MethodPatch, path, `{"completed":true,"title":"Rename"}`)
	want(t, rec, 200, "")
	task := decode[taskView](t, rec)
	if first == nil || task.CompletedAt == nil || !task.CompletedAt.Equal(*first) ||
		task.DueDate == nil || *task.DueDate != today || task.Notes != "  # Markdown" {
		t.Fatalf("partial patch = %s", rec.Body)
	}
	want(t, a.request(t, token, http.MethodPatch, path, `{"completed":false}`), 200, "")
	rec = a.request(t, token, http.MethodGet, path, "")
	want(t, rec, 200, "")
	if decode[taskView](t, rec).CompletedAt != nil {
		t.Fatal("reopening must clear the completion time")
	}
	change := fmt.Sprintf(`{"recurrenceRule":"RRULE:FREQ=DAILY;INTERVAL=1","recurrenceStart":%q}`, today)
	want(t, a.request(t, token, http.MethodPatch, path, change), 422, "invalid_recurrence")
	change = strings.TrimSuffix(change, "}") + `,"dueDate":null}`
	rec = a.request(t, token, http.MethodPatch, path, change)
	want(t, rec, 200, "")
	if got := decode[map[string]any](t, rec)["recurrenceRule"]; got != "FREQ=DAILY" {
		t.Fatalf("canonical rule = %v", got)
	}
	want(t, a.request(t, token, http.MethodPatch, path, `{"completed":true}`), 422, "invalid_recurrence")
	want(t, a.request(t, token, http.MethodPut, path+"/occurrences/"+today, `{"status":"done"}`), 200, "")
	rec = a.request(t, token, http.MethodPatch, path, `{"recurrenceRule":null,"completed":true}`)
	want(t, rec, 200, "")
	task = decode[taskView](t, rec)
	if task.RecurrenceStart != nil || task.CompletedAt == nil {
		t.Fatalf("expected a completed one-off: %s", rec.Body)
	}
	rec = a.request(t, token, http.MethodGet, dayPath+today, "")
	want(t, rec, 200, "")
	view := decode[dayView](t, rec)
	checkTasks(t, view.CompletedTasks, id)
	if len(view.Occurrences) != 1 || view.Occurrences[0].Status != "done" {
		t.Fatalf("expected stored occurrence after conversion: %s", rec.Body)
	}
}

func TestMalformedStoredRuleFailsDay(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Repeat","recurrenceRule":"FREQ=DAILY","recurrenceStart":%q}`, today))
	if _, err := a.pool.Exec(t.Context(), "UPDATE tasks SET recurrence_rule = 'malformed' WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	want(t, a.request(t, token, http.MethodGet, dayPath+today, ""), 500, "internal")
}

func TestCreateInTxValidatesAndHonorsRollback(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	var userID, created pgtype.UUID
	if err := a.pool.QueryRow(t.Context(), "SELECT id FROM users WHERE google_id = 'owner'").Scan(&userID); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback")
	err := pgx.BeginFunc(t.Context(), a.pool, func(tx pgx.Tx) error {
		_, err := a.tasks.CreateInTx(t.Context(), tx, auth.User{ID: userID}, " ", "")
		if code, ok := errors.AsType[tasks.ValidationError](err); !ok || code.Error() != "invalid_title" {
			t.Errorf("invalid title returned %v", err)
		}
		_, err = a.tasks.CreateInTx(t.Context(), tx, auth.User{ID: userID}, "Title", "bad\x00notes")
		if code, ok := errors.AsType[tasks.ValidationError](err); !ok || code.Error() != "invalid_notes" {
			t.Errorf("invalid notes returned %v", err)
		}
		created, err = a.tasks.CreateInTx(t.Context(), tx, auth.User{ID: userID}, "  Task  ", "# Note")
		if err != nil {
			return err
		}
		var title, notes string
		if err := tx.QueryRow(t.Context(), "SELECT title, notes FROM tasks WHERE user_id = $1 AND id = $2", userID, created).Scan(&title, &notes); err != nil {
			return err
		}
		if title != "Task" || notes != "# Note" {
			t.Errorf("unexpected task text: %q, %q", title, notes)
		}
		return rollback
	})
	if !errors.Is(err, rollback) {
		t.Fatalf("transaction = %v, want rollback", err)
	}
	want(t, a.request(t, token, http.MethodGet, tasksPath+"/"+created.String(), ""), 404, "not_found")
}
