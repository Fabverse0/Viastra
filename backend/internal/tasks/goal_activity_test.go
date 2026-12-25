package tasks_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

type goalActivity struct {
	ID             string
	LastProgressAt *time.Time
}

func TestGoalLastProgress(t *testing.T) {
	a := newApp(t, "2027-01-02T10:00:00Z")
	token, other := a.signIn(t, "owner"), a.signIn(t, "other")
	area := a.create(t, token, "/api/areas", `{"name":"Area","color":"blue","icon":"circle"}`)
	milestone, goal := a.createMilestone(t, token, area)
	second := a.create(t, token, "/api/goals/"+goal+"/milestones", `{"title":"Second"}`)
	goalOf := func(extra string) string {
		return a.create(t, token, "/api/goals", fmt.Sprintf(`{"areaId":%q,"title":"Goal","startDate":"2027-01-01","endDate":"2027-12-31",%s}`, area, extra))
	}
	target := goalOf(`"progressType":"target","targetValue":10`)
	manual := goalOf(`"progressType":"manual"`)

	// The list, the detail and a change of the goal must all say the same.
	check := func(goalID, expected string) {
		t.Helper()
		rec := a.request(t, token, http.MethodGet, "/api/goals", "")
		want(t, rec, 200, "")
		var listed *goalActivity
		for _, row := range decode[struct{ Goals []goalActivity }](t, rec).Goals {
			if row.ID == goalID {
				listed = &row
			}
		}
		if listed == nil {
			t.Fatalf("goal %s is not listed: %s", goalID, rec.Body)
		}
		got := map[string]*time.Time{"list": listed.LastProgressAt}
		for name, request := range map[string][2]string{"detail": {http.MethodGet, ""}, "patch": {http.MethodPatch, `{}`}} {
			rec := a.request(t, token, request[0], "/api/goals/"+goalID, request[1])
			want(t, rec, 200, "")
			got[name] = decode[goalActivity](t, rec).LastProgressAt
		}
		for name, at := range got {
			switch {
			case expected == "" && at == nil:
			case expected != "" && at != nil && at.Format(time.RFC3339) == expected:
			default:
				t.Fatalf("%s: lastProgressAt = %v, want %q", name, at, expected)
			}
		}
	}
	at := func(instant string) {
		t.Helper()
		var err error
		if a.now, err = time.Parse(time.RFC3339, instant); err != nil {
			t.Fatal(err)
		}
	}
	sql := func(query string, args ...any) {
		t.Helper()
		if _, err := a.pool.Exec(t.Context(), query, args...); err != nil {
			t.Fatal(err)
		}
	}
	patch := func(path, body string) {
		t.Helper()
		want(t, a.request(t, token, http.MethodPatch, path, body), 200, "")
	}

	once := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Once","milestoneId":%q}`, milestone))
	daily := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Daily","milestoneId":%q,"recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-01-01"}`, milestone))
	// A task without a milestone moves no goal.
	a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Loose","areaId":%q,"completed":true}`, area))
	patch("/api/goals/"+manual, `{"manualProgress":40}`)
	for _, id := range []string{goal, target, manual} {
		check(id, "") // Nothing done yet, and a percentage change has no stored time.
	}

	patch(tasksPath+"/"+once, `{"completed":true}`)
	check(goal, "2027-01-02T10:00:00Z")

	at("2027-01-03T10:00:00Z")
	occurrence := tasksPath + "/" + daily + "/occurrences/2027-01-03"
	want(t, a.request(t, token, http.MethodPut, occurrence, `{"status":"done"}`), 200, "")
	check(goal, "2027-01-03T10:00:00Z")
	want(t, a.request(t, token, http.MethodPut, occurrence, `{"status":"skipped"}`), 200, "")
	check(goal, "2027-01-02T10:00:00Z")

	patch("/api/milestones/"+second, `{"completed":true}`)
	sql("UPDATE milestones SET completed_at = '2027-01-04T10:00:00Z' WHERE id = $1", second)
	check(goal, "2027-01-04T10:00:00Z")
	// Tasks of a completed milestone count as well.
	at("2027-01-05T10:00:00Z")
	late := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Late","milestoneId":%q,"completed":true}`, second))
	check(goal, "2027-01-05T10:00:00Z")
	patch(tasksPath+"/"+late, archive)
	check(goal, "2027-01-04T10:00:00Z")
	patch("/api/milestones/"+second, archive)
	check(goal, "2027-01-02T10:00:00Z")

	entry := a.create(t, token, "/api/goals/"+target+"/entries", `{"value":1}`)
	// The moment the number was added counts, not the date it is for.
	sql("UPDATE goal_progress_entries SET created_at = '2027-01-06T10:00:00Z' WHERE id = $1", entry)
	check(target, "2027-01-06T10:00:00Z")
	patch("/api/goal-entries/"+entry, archive)
	check(target, "")

	rec := a.request(t, other, http.MethodGet, "/api/goals", "")
	want(t, rec, 200, "")
	if rows := decode[struct{ Goals []goalActivity }](t, rec).Goals; len(rows) != 0 {
		t.Fatalf("another user saw goals: %s", rec.Body)
	}
	err := pgx.BeginFunc(t.Context(), a.pool, func(tx pgx.Tx) error {
		var otherID, milestoneID pgtype.UUID
		if err := tx.QueryRow(t.Context(), "SELECT id FROM users WHERE google_id = 'other'").Scan(&otherID); err != nil {
			return err
		}
		if err := milestoneID.Scan(milestone); err != nil {
			return err
		}
		counts, err := tasks.CountMilestoneTasks(t.Context(), tx, otherID, []pgtype.UUID{milestoneID})
		if len(counts) != 0 {
			t.Errorf("another user read activity: %v", counts)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
