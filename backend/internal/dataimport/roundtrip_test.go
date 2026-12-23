package dataimport

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"
)

// What may differ after a round trip: the profile, which stays that of the account,
// the IDs, which all change in the same bits, and the numbers of the events, which
// keep their order.
func TestImportRestoresTheWholeExport(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, other := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	owner.checkSeed(t)
	file, before := owner.export(t)
	stored := owner.dump(t)

	result := other.restore(t, file)
	if result.DryRun || result.Counts["areas"] != 3 || result.Counts["timelineEvents"] != 10 || result.Counts["taskOccurrences"] != 4 {
		t.Errorf("result = %+v", result)
	}
	_, after := other.export(t)
	back := func(text string) string { return original(t, text, other.goalID(t), id(201)) }
	wantSame(t, "data.json", comparable(back(after)), comparable(before))
	// Also what an export leaves out: links and search vectors.
	wantSame(t, "database", back(other.dump(t)), stored)
	if owner.dump(t) != stored {
		t.Error("the import changed the account of another user")
	}

	// The new account answers every question like the old one.
	for _, path := range []string{
		"/api/areas", "/api/areas?archived=true", "/api/goals", "/api/goals?archived=true", "/api/goals/#201", "/api/goals/#201/entries",
		"/api/achievements", "/api/achievements?archived=true", "/api/affirmations", "/api/affirmations/today",
		"/api/vision-items", "/api/wishlist", "/api/tasks", "/api/tasks?archived=true", "/api/tasks/consistency?days=30",
		"/api/tasks/day/2026-12-24", "/api/tasks/day/2026-12-19", "/api/notes", "/api/notes/#601", "/api/inbox", "/api/inbox?status=processed",
		"/api/daily-logs/2026-12-20", "/api/daily-logs?from=2026-12-01&to=2026-12-31",
		"/api/reviews/weekly/2026-12-21", "/api/reviews/monthly/2026-12-01", "/api/reviews/yearly/2026-01-01", "/api/reviews/focus",
		"/api/settings/notifications", "/api/timeline", "/api/links/goal/#201", "/api/links/note/#601", "/api/search?q=lari", "/api/search?q=baik",
	} {
		mine, theirs := path, path
		if at := strings.Index(path, "#"); at >= 0 {
			var n int
			if _, err := fmt.Sscanf(path[at:], "#%d", &n); err != nil {
				t.Fatal(err)
			}
			mine = strings.Replace(path, fmt.Sprintf("#%d", n), id(n), 1)
			// The same XOR goes both ways.
			theirs = strings.Replace(path, fmt.Sprintf("#%d", n), back(id(n)), 1)
		}
		wantSame(t, path, back(other.get(t, theirs)), owner.get(t, mine))
	}

	// Reopening and completing a goal finds the achievement that came along.
	for _, c := range []struct {
		account
		goal string
	}{{owner, id(204)}, {other, back(id(204))}} {
		for _, status := range []string{"active", "completed"} {
			if rec := c.send(t, http.MethodPatch, "/api/goals/"+c.goal, []byte(`{"status":"`+status+`"}`)); rec.Code != http.StatusOK {
				t.Fatalf("%s = %d %s", status, rec.Code, rec.Body)
			}
		}
	}
	var achievements int
	if err := a.db.QueryRow(t.Context(), "SELECT count(*) FROM achievements WHERE user_id = $1", other.user).Scan(&achievements); err != nil {
		t.Fatal(err)
	}
	if achievements != 5 {
		t.Errorf("achievements = %d, want the same 5", achievements)
	}
	if text := a.logs.String(); text != "" {
		t.Errorf("logged %s", text)
	}
}

// checkSeed makes sure that every column, also one that a later migration adds, has a
// value to lose. Without it the comparison would pass for a column that is dropped.
func (a account) checkSeed(t *testing.T) {
	t.Helper()
	for _, table := range a.userTables(t) {
		var empty []string
		if err := a.db.QueryRow(t.Context(), `
			SELECT array_agg(a.attname::text) FROM pg_attribute a
			WHERE a.attrelid = to_regclass($1) AND a.attnum > 0 AND NOT a.attisdropped
			  AND a.attname::text <> ALL (SELECT jsonb_object_keys(jsonb_strip_nulls(to_jsonb(t))) FROM `+table+` t WHERE user_id = $2)`,
			table, a.user).Scan(&empty); err != nil {
			t.Fatal(err)
		}
		if table != "sessions" && len(empty) > 0 {
			t.Errorf("the seed has no value in %s %q, so losing it would go unnoticed", table, empty)
		}
	}
}

// comparable removes the parts of data.json that belong to the account.
func comparable(data string) string {
	lines := strings.Split(data, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, `  "profile"`) {
			zone := strings.Index(line, `"timeZone"`)
			lines[i] = line[zone:strings.Index(line, `, "createdAt"`)]
		}
	}
	return eventOrder.ReplaceAllString(strings.Join(lines, "\n"), "")
}

// The order itself is compared in the database dump.
var eventOrder = regexp.MustCompile(`"eventOrder": \d+, `)
