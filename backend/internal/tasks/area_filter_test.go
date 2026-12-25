package tasks_test

import (
	"fmt"
	"net/http"
	"slices"
	"testing"
)

func TestAreaFilterIncludesMilestoneTasks(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token, other := a.signIn(t, "owner"), a.signIn(t, "other")
	area := a.create(t, token, "/api/areas", `{"name":"Area","color":"blue","icon":"circle"}`)
	elsewhere := a.create(t, token, "/api/areas", `{"name":"Elsewhere","color":"blue","icon":"circle"}`)
	milestone, goal := a.createMilestone(t, token, area)
	foreignMilestone, _ := a.createMilestone(t, token, elsewhere)

	link := func(title, key, id string) string {
		return a.create(t, token, tasksPath, fmt.Sprintf(`{"title":%q,%q:%q}`, title, key, id))
	}
	direct := link("Direct", "areaId", area)
	linked := link("Linked", "milestoneId", milestone)
	done := link("Done", "milestoneId", milestone)
	gone := link("Gone", "milestoneId", milestone)
	link("Elsewhere", "milestoneId", foreignMilestone)
	a.create(t, token, tasksPath, `{"title":"Loose"}`)
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+done, `{"completed":true}`), 200, "")
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+gone, archive), 200, "")
	// Tasks of an archived milestone or goal still belong to the area.
	want(t, a.request(t, token, http.MethodPatch, "/api/milestones/"+milestone, archive), 200, "")
	want(t, a.request(t, token, http.MethodPatch, "/api/goals/"+goal, archive), 200, "")

	list := func(as, query string) []string {
		t.Helper()
		var ids []string
		cursor := ""
		for {
			rec := a.request(t, as, http.MethodGet, tasksPath+"?areaId="+area+query+cursor, "")
			want(t, rec, 200, "")
			page := decode[taskPageView](t, rec)
			for _, task := range page.Tasks {
				ids = append(ids, task.ID)
			}
			if page.NextCursor == nil {
				slices.Sort(ids)
				return ids
			}
			cursor = "&cursor=" + *page.NextCursor
		}
	}
	for query, expected := range map[string][]string{
		"":                                 {direct, linked, done},
		"&limit=1":                         {direct, linked, done},
		"&status=open":                     {direct, linked},
		"&status=completed":                {done},
		"&archived=true":                   {gone},
		"&milestoneId=" + foreignMilestone: nil,
	} {
		slices.Sort(expected)
		if got := list(token, query); !slices.Equal(got, expected) {
			t.Errorf("%q: task ids = %v, want %v", query, got, expected)
		}
	}
	if got := list(other, ""); len(got) != 0 {
		t.Fatalf("another user saw %v", got)
	}
}
