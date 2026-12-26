package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestMCPChecksTitlesAndNextFocus(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	area := a.add(session, "/api/areas", `{"name":"Private","icon":"circle","color":"blue"}`)
	goal := a.add(session, "/api/goals", fmt.Sprintf(
		`{"areaId":%q,"title":"Planning","startDate":"2026-01-01","endDate":"2027-12-31","progressType":"auto"}`, area))
	note := a.add(session, "/api/notes", fmt.Sprintf(
		`{"title":%q,"body":"weekly plan"}`, "[[goal:"+goal+"|title reference]]"))
	today := a.call("GET", "/api/daily-logs/today", session, "", 200)["date"].(string)
	review := a.call("PATCH", "/api/reviews/weekly/"+today, session,
		fmt.Sprintf(`{"nextFocus":%q}`, "[[goal:"+goal+"|focus reference]]"), 200)
	period := map[string]any{"from": review["periodStart"], "to": today}
	kinds := []string{"goals", "notes", "reviews", "timeline"}
	_, closed := a.aiToken(session, aiAccess{kinds: kinds})
	_, open := a.aiToken(session, aiAccess{kinds: kinds, areas: []string{area}})

	if got := a.tool(closed, "cari_catatan", map[string]any{"note_id": note}); !got.refused {
		t.Error("a note that refers to a closed goal was readable")
	}
	for _, tc := range []struct {
		tool, label string
		input       map[string]any
	}{
		{"cari_catatan", "title reference", map[string]any{"query": "weekly"}},
		{"timeline", "title reference", map[string]any{}},
		{"ringkas_periode", "focus reference", period},
	} {
		if got := a.tool(closed, tc.tool, tc.input); got.refused || strings.Contains(got.text, tc.label) {
			t.Errorf("%s did not return a filtered result", tc.tool)
		}
		if got := a.tool(open, tc.tool, tc.input); got.refused || !strings.Contains(got.text, tc.label) {
			t.Errorf("%s did not return the open reference: %s", tc.tool, got.text)
		}
	}
}

func TestMCPTimelineUsesCurrentTitles(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	task := a.add(session, "/api/tasks", `{"title":"Former task title","completed":true}`)
	note := a.add(session, "/api/notes", `{"title":"Former note title","body":"A note"}`)
	a.call("PATCH", "/api/tasks/"+task, session, `{"title":"Current task title"}`, 200)
	a.call("PATCH", "/api/notes/"+note, session, `{"title":"Current note title"}`, 200)
	_, token := a.aiToken(session, aiAccess{kinds: []string{"tasks", "notes", "timeline"}, withoutArea: true})
	result := a.tool(token, "timeline", map[string]any{})
	if result.refused || strings.Contains(result.text, "Former") ||
		!strings.Contains(result.text, "Current task title") || !strings.Contains(result.text, "Current note title") {
		t.Errorf("timeline did not use both current titles: %s", result.text)
	}
}
