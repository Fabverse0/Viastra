package dataimport

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// paths are the pages of an account. #601 stands for id(601).
var paths = []string{
	"/api/areas", "/api/areas?archived=true", "/api/goals", "/api/goals?archived=true", "/api/goals/#201", "/api/goals/#201/entries",
	"/api/achievements", "/api/achievements?archived=true", "/api/affirmations", "/api/affirmations/today",
	"/api/vision-items", "/api/wishlist", "/api/tasks", "/api/tasks?archived=true", "/api/tasks/consistency?days=30",
	"/api/tasks/day/2026-12-24", "/api/tasks/day/2026-12-19", "/api/calendar?from=2026-12-19&to=2027-01-31",
	"/api/calendar/events", "/api/calendar/events?archived=true", "/api/links/event/#681", "/api/notes", "/api/notes/#601", "/api/inbox", "/api/inbox?status=processed",
	"/api/daily-logs/2026-12-20", "/api/daily-logs?from=2026-12-01&to=2026-12-31",
	"/api/reviews/weekly/2026-12-21", "/api/reviews/monthly/2026-12-01", "/api/reviews/yearly/2026-01-01", "/api/reviews/focus",
	"/api/settings/notifications", "/api/timeline", "/api/links/goal/#201", "/api/links/note/#601", "/api/search?q=lari", "/api/search?q=baik",
}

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

	// Looking around in a new account must not fill it.
	for _, path := range paths {
		if rec := other.send(t, http.MethodGet, strings.Replace(path, "#", "", 1), nil); rec.Code >= http.StatusInternalServerError {
			t.Errorf("GET %s in a new account = %d", path, rec.Code)
		}
	}
	result := other.restore(t, file)
	if result.DryRun || result.Counts["areas"] != 3 || result.Counts["timelineEvents"] != 14 || result.Counts["taskOccurrences"] != 4 {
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
	for _, path := range paths {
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
// value to lose, which is neither null nor the default. Without it the comparison would
// pass for a column that is dropped.
func (a account) checkSeed(t *testing.T) {
	t.Helper()
	rows, err := a.db.Query(t.Context(), `
		SELECT c.relname, a.attname, COALESCE(pg_get_expr(d.adbin, d.adrelid), 'NULL')
		FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid
		LEFT JOIN pg_attrdef d ON d.adrelid = c.oid AND d.adnum = a.attnum AND a.attgenerated = ''
		WHERE c.relname = ANY ($1) AND c.relnamespace = current_schema()::regnamespace AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY 1, 2`, append(a.userTables(t), "users"))
	if err != nil {
		t.Fatal(err)
	}
	columns, err := pgx.CollectRows(rows, pgx.RowToStructByPos[struct{ Table, Name, Default string }])
	if err != nil {
		t.Fatal(err)
	}
	for _, column := range columns {
		name, owner := column.Table+"."+column.Name, "user_id"
		if notRestored[column.Table] {
			continue
		}
		if column.Table == "users" {
			owner = "id"
		}
		var filled bool
		query := fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %s WHERE %s = $1 AND %s IS DISTINCT FROM (%s) AND %[3]s IS NOT NULL)",
			column.Table, owner, column.Name, column.Default)
		if err := a.db.QueryRow(t.Context(), query, a.user).Scan(&filled); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !filled && name != "users.archived_at" {
			t.Errorf("the seed has only the default in %s, so losing it would go unnoticed", name)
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
