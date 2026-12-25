package tasks_test

import (
	"fmt"
	"net/http"
	"testing"
)

type milestoneProgress struct {
	ID       string
	Progress *int
}

func TestMilestoneProgressMatchesGoalProgress(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	area := a.create(t, token, "/api/areas", `{"name":"Area","color":"blue","icon":"circle"}`)
	partial, goal := a.createMilestone(t, token, area)
	empty := a.create(t, token, "/api/goals/"+goal+"/milestones", `{"title":"Empty"}`)
	finished := a.create(t, token, "/api/goals/"+goal+"/milestones", `{"title":"Finished"}`)
	for _, completed := range []bool{true, false, false} {
		a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Step","milestoneId":%q,"completed":%t}`, partial, completed))
	}
	a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Habit","milestoneId":%q,"recurrenceRule":"FREQ=DAILY","recurrenceStart":%q}`, partial, today))

	patched := func(id, body string, expected int) {
		t.Helper()
		rec := a.request(t, token, http.MethodPatch, "/api/milestones/"+id, body)
		want(t, rec, 200, "")
		if got := decode[milestoneProgress](t, rec).Progress; got == nil || *got != expected {
			t.Fatalf("patched milestone = %s, want progress %d", rec.Body, expected)
		}
	}
	patched(finished, `{"completed":true}`, 100)
	patched(partial, `{}`, 33)

	check := func(total int, expected map[string]int) {
		t.Helper()
		rec := a.request(t, token, http.MethodGet, "/api/goals/"+goal, "")
		want(t, rec, 200, "")
		detail := decode[struct {
			Progress   *int
			Milestones []milestoneProgress
		}](t, rec)
		got := map[string]int{}
		for _, row := range detail.Milestones {
			if row.Progress != nil {
				got[row.ID] = *row.Progress
			}
		}
		if fmt.Sprint(got) != fmt.Sprint(expected) || detail.Progress == nil || *detail.Progress != total {
			t.Fatalf("goal = %s, want %d with %v", rec.Body, total, expected)
		}
	}
	check(44, map[string]int{partial: 33, empty: 0, finished: 100})
	// An archived milestone leaves the goal's number but keeps its own.
	patched(partial, archive, 33)
	check(50, map[string]int{partial: 33, empty: 0, finished: 100})

	rec := a.request(t, token, http.MethodPost, "/api/goals/"+goal+"/milestones", `{"title":"New"}`)
	want(t, rec, 201, "")
	if got := decode[milestoneProgress](t, rec).Progress; got == nil || *got != 0 {
		t.Fatalf("new milestone = %s, want progress 0", rec.Body)
	}
}
