package timeline_test

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestMilestoneEventsCarryTheirGoal(t *testing.T) {
	a := newApp(t)
	area := a.create(t, "/api/areas", `{"name":"Area","color":"blue","icon":"circle"}`)
	goal := a.create(t, "/api/goals", fmt.Sprintf(`{"areaId":%q,"title":"Goal","startDate":"2027-01-01","endDate":"2027-12-31","progressType":"auto"}`, area))
	milestone := a.create(t, "/api/goals/"+goal+"/milestones", `{"title":"Halfway"}`)
	a.write(t, http.MethodPatch, "/api/milestones/"+milestone, `{"completed":true}`, 200)
	a.create(t, "/api/tasks", `{"title":"Loose","completed":true}`)
	// An archived goal can still be opened, so the link stays.
	a.write(t, http.MethodPatch, "/api/goals/"+goal, `{"archived":true}`, 200)

	links := func(token string) map[string]string {
		t.Helper()
		got := map[string]string{}
		for _, item := range a.list(t, token, "").Items {
			got[item.Title] = "none"
			if item.GoalID != nil {
				got[item.Title] = *item.GoalID
			}
		}
		return got
	}
	if got := links(a.owner); got["Halfway"] != goal || got["Loose"] != "none" || len(got) != 2 {
		t.Fatalf("goal ids = %v, want Halfway on %s", got, goal)
	}

	// Another user's event about the same milestone ID learns nothing.
	other := a.signIn(t, "other")
	a.exec(t, `INSERT INTO timeline_events (user_id, occurred_at, event_type, source, entity_type, entity_id, payload)
		SELECT id, $1, 'milestone.completed', 'app', 'milestone', $2, '{"title":"Guess"}'
		FROM users WHERE google_id = 'other'`, time.Now(), milestone)
	if got := links(other); got["Guess"] != "none" {
		t.Fatalf("another user learned the goal: %v", got)
	}
}
