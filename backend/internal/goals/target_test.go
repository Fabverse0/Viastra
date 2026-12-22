package goals

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/migrations"
)

func createTargetGoal(t *testing.T, a *testApp, owner, area, fields string) *httptest.ResponseRecorder {
	t.Helper()
	body := strings.TrimSuffix(goalBody(area, "target"), "}") + "," + fields + "}"
	return a.request(t, owner, "POST", goalsPath, body)
}

func TestTargetProgressLifecycle(t *testing.T) {
	a := newTestApp(t)
	owner := a.signIn(t, "owner")
	other := a.signIn(t, "other")
	area := a.createArea(t, owner, "Health")
	rec := createTargetGoal(t, a, owner, area, `"targetValue":100,"unit":" km "`)
	wantResponse(t, rec, 201, "")
	path := goalsPath + "/" + decode[Goal](t, rec).ID.String()
	entries := path + "/entries"
	type targetResponse struct {
		Goal
		CurrentValue json.Number `json:"currentValue"`
		TargetValue  json.Number `json:"targetValue"`
		Unit         string      `json:"unit"`
	}
	check := func(want string, percent int) {
		t.Helper()
		rec := a.request(t, owner, "GET", path, "")
		wantResponse(t, rec, 200, "")
		goal := decode[targetResponse](t, rec)
		wantProgress(t, goal.Goal, percent)
		if goal.CurrentValue != json.Number(want) || goal.TargetValue != "100.00" || goal.Unit != "km" || goal.Status != "active" {
			t.Fatalf("goal = %+v, want current value %s", goal, want)
		}
	}
	add := func(value string) string {
		t.Helper()
		rec := a.request(t, owner, "POST", entries, `{"value":`+value+`,"date":"2026-01-01"}`)
		wantResponse(t, rec, 201, "")
		return decode[struct{ ID string }](t, rec).ID
	}
	check("0", 0)
	add("0.1")
	second := "/api/goal-entries/" + add("0.2")
	check("0.3", 0)
	add("99.69")
	check("99.99", 99)
	wantResponse(t, a.request(t, owner, "PATCH", second, `{"value":1}`), 200, "")
	check("100.79", 100)
	wantResponse(t, a.request(t, owner, "PATCH", second, `{"archived":true}`), 200, "")
	check("99.79", 99)
	rec = a.request(t, owner, "PATCH", path, `{"progressType":"manual"}`)
	wantResponse(t, rec, 200, "")
	manual := decode[targetResponse](t, rec)
	if manual.TargetValue != "" || manual.CurrentValue != "" || manual.Unit != "" {
		t.Fatalf("manual goal exposes target data: %+v", manual)
	}
	wantResponse(t, a.request(t, owner, "PATCH", path, `{"progressType":"target"}`), 200, "")
	check("99.79", 99)
	wantProgress(t, a.list(t, owner, "")[0], 99)
	wantResponse(t, a.request(t, other, "GET", entries, ""), 404, "not_found")
	wantResponse(t, a.request(t, other, "POST", entries, `{"value":1}`), 404, "not_found")
	wantResponse(t, a.request(t, other, "PATCH", second, `{"archived":false}`), 404, "not_found")
	wantResponse(t, a.request(t, "", "GET", entries, ""), 401, "unauthenticated")
	wantResponse(t, a.request(t, "", "POST", entries, `{"value":1}`), 401, "unauthenticated")
	wantResponse(t, a.request(t, "", "PATCH", second, `{"archived":false}`), 401, "unauthenticated")
}

func TestGoalEntryDatesAndPagination(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	area := a.createArea(t, token, "Health")
	rec := createTargetGoal(t, a, token, area, `"targetValue":50`)
	wantResponse(t, rec, 201, "")
	goal := decode[Goal](t, rec)
	path := goalsPath + "/" + goal.ID.String() + "/entries"
	// Jakarta reaches 03:00 on December 22 at 20:00 UTC on December 21.
	boundary := time.Date(2026, time.December, 21, 20, 0, 0, 0, time.UTC)
	a.goals.now = func() time.Time { return boundary.Add(-time.Second) }
	add := func(date, body string) goalEntry {
		t.Helper()
		rec := a.request(t, token, "POST", path, body)
		wantResponse(t, rec, 201, "")
		entry := decode[goalEntry](t, rec)
		if entry.Date != date || entry.GoalID != goal.ID {
			t.Fatalf("entry = %+v, want date %s and goal %s", entry, date, goal.ID)
		}
		return entry
	}
	old := add("2026-12-21", `{"value":1}`)
	const future = `{"value":1,"date":"2026-12-22"}`
	wantResponse(t, a.request(t, token, "POST", path, future), 422, "future_entry_date")
	oldPath := "/api/goal-entries/" + old.ID.String()
	wantResponse(t, a.request(t, token, "PATCH", oldPath, `{"date":"2026-12-22"}`), 422, "future_entry_date")

	a.goals.now = func() time.Time { return boundary }
	first := add("2026-12-22", `{"value":2,"note":"first"}`)
	second := add("2026-12-22", future)
	list := func(query string) entryPage {
		t.Helper()
		rec := a.request(t, token, "GET", path+query, "")
		wantResponse(t, rec, 200, "")
		return decode[entryPage](t, rec)
	}
	page := list("?limit=1")
	if page.NextCursor == nil || len(page.Entries) != 1 || page.Entries[0].ID != second.ID {
		t.Fatalf("first page = %+v", page)
	}
	page = list("?limit=2&cursor=" + *page.NextCursor)
	if page.NextCursor != nil || len(page.Entries) != 2 || page.Entries[0].ID != first.ID || page.Entries[1].ID != old.ID {
		t.Fatalf("second page = %+v", page)
	}
	rec = a.request(t, token, "PATCH", oldPath, `{"date":"2026-12-22","note":"edited","archived":true}`)
	wantResponse(t, rec, 200, "")
	patched := decode[goalEntry](t, rec)
	if patched.Date != "2026-12-22" || patched.Note != "edited" || patched.ArchivedAt == nil {
		t.Fatalf("edited entry = %+v", patched)
	}
	if archived := list("?archived=true"); len(archived.Entries) != 1 || archived.Entries[0].ID != old.ID {
		t.Fatalf("archived entries = %+v", archived)
	}
	for _, bad := range []struct{ query, code string }{
		{"?limit=0", "invalid_limit"}, {"?limit=101", "invalid_limit"},
		{"?cursor=bogus", "invalid_cursor"}, {"?archived=no", "invalid_archived"},
	} {
		wantResponse(t, a.request(t, token, "GET", path+bad.query, ""), 422, bad.code)
	}
}

func TestGoalEntryValidationAndClosedGoals(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	area := a.createArea(t, token, "Health")
	autoPath := goalsPath + "/" + a.createGoal(t, token, area, "auto").ID.String()
	wantResponse(t, a.request(t, token, "PATCH", autoPath, `{"progressType":"target"}`), 422, "invalid_target_value")
	wantResponse(t, a.request(t, token, "POST", autoPath+"/entries", `{"value":1}`), 409, "goal_not_loggable")
	rec := createTargetGoal(t, a, token, area, `"targetValue":999999999999.99`)
	wantResponse(t, rec, 201, "")
	goalPath := goalsPath + "/" + decode[Goal](t, rec).ID.String()
	for _, literal := range []string{`"1"`, `"NaN"`, "true", "0", "-1", "0.001", "1.000", "1e-3", "1e1000000", "1e2147483648", "1000000000000"} {
		t.Run(literal, func(t *testing.T) {
			wantResponse(t, createTargetGoal(t, a, token, area, `"targetValue":`+literal), 422, "invalid_target_value")
			wantResponse(t, a.request(t, token, "POST", goalPath+"/entries", `{"value":`+literal+`}`), 422, "invalid_entry_value")
		})
	}
	for _, unit := range []string{"km\nwalk", strings.Repeat("x", 51)} {
		wantResponse(t, createTargetGoal(t, a, token, area, fmt.Sprintf(`"targetValue":1,"unit":%q`, unit)), 422, "invalid_unit")
	}
	a.patchGoal(t, token, goalPath, `{"status":"paused","targetValue":1e2}`)
	rec = a.request(t, token, "POST", goalPath+"/entries", `{"value":12e-2}`)
	wantResponse(t, rec, 201, "")
	entryPath := "/api/goal-entries/" + decode[goalEntry](t, rec).ID.String()
	for _, patch := range []string{`{"archived":true}`, `{"archived":false,"status":"completed"}`, `{"status":"cancelled"}`} {
		a.patchGoal(t, token, goalPath, patch)
		wantResponse(t, a.request(t, token, "POST", goalPath+"/entries", `{"value":1}`), 409, "goal_not_loggable")
		wantResponse(t, a.request(t, token, "PATCH", entryPath, `{"note":"correction"}`), 200, "")
	}
}

func TestConcurrentGoalCompletionAndEntryCreation(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	area := a.createArea(t, token, "Health")
	rec := createTargetGoal(t, a, token, area, `"targetValue":2`)
	wantResponse(t, rec, 201, "")
	goal := decode[Goal](t, rec)
	path := goalsPath + "/" + goal.ID.String()
	added := make(chan *httptest.ResponseRecorder, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var owner pgtype.UUID
	if err := a.goals.pool.QueryRow(ctx, "SELECT user_id FROM goals WHERE id = $1", goal.ID).Scan(&owner); err != nil {
		t.Fatal(err)
	}
	err := a.goals.areas.WithLock(ctx, owner, func(tx pgx.Tx) error {
		var holder int32
		if err := tx.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&holder); err != nil {
			return err
		}
		go func() {
			added <- a.request(t, token, "POST", path+"/entries", `{"value":1}`)
		}()
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for waiting := false; !waiting; {
			select {
			case rec := <-added:
				return fmt.Errorf("entry creation did not wait for the goal lock: %d %s", rec.Code, rec.Body)
			case <-ctx.Done():
				return ctx.Err()
			case <-ticker.C:
			}
			if err := a.goals.pool.QueryRow(ctx, `SELECT EXISTS (
				SELECT FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`, holder).Scan(&waiting); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "UPDATE goals SET status = 'completed', completed_at = now() WHERE user_id = $1 AND id = $2", owner, goal.ID)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case rec := <-added:
		wantResponse(t, rec, 409, "goal_not_loggable")
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	wantProgress(t, a.detail(t, token, path).Goal, 0)
}

func TestTargetMigrationDown(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	area := a.createArea(t, token, "Health")
	rec := createTargetGoal(t, a, token, area, `"targetValue":3`)
	wantResponse(t, rec, 201, "")
	goal := decode[Goal](t, rec)
	path := goalsPath + "/" + goal.ID.String() + "/entries"
	wantResponse(t, a.request(t, token, "POST", path, `{"value":2}`), 201, "")
	manual := a.createGoal(t, token, area, "manual")
	a.patchGoal(t, token, goalsPath+"/"+manual.ID.String(), `{"manualProgress":17}`)

	ctx := t.Context()
	db := stdlib.OpenDBFromPool(a.goals.pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 8); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int{goal.ID.String(): 66, manual.ID.String(): 17} {
		var progressType string
		var progress int
		err := a.goals.pool.QueryRow(ctx, "SELECT progress_type, manual_progress FROM goals WHERE id = $1::uuid", id).Scan(&progressType, &progress)
		if err != nil || progressType != "manual" || progress != want {
			t.Fatalf("down goal = %s %d, want manual %d, err %v", progressType, progress, want, err)
		}
	}
	var removed bool
	if err := a.goals.pool.QueryRow(ctx, "SELECT to_regclass('goal_progress_entries') IS NULL").Scan(&removed); err != nil || !removed {
		t.Fatalf("entries table removed: %t, err %v", removed, err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatal(err)
	}
	wantProgress(t, a.detail(t, token, goalsPath+"/"+goal.ID.String()).Goal, 66)
}
