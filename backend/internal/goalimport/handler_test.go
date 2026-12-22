package goalimport

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const importPath = "/api/goals/import"

const sample = header + `## Area:  karier 
### Goal: Portfolio
- progress: auto

Something used every day.

#### Milestone: Phase 1
- due: 2027-01-31
- celebrate: true

#### Milestone: Two READMEs

## Area: Reading
### Goal: Run
- progress: target
- target: 500
- unit: km
`

type testApp struct {
	db     *pgxpool.Pool
	auth   *auth.Service
	router http.Handler
	logs   *bytes.Buffer
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	db := dbtest.New(t)
	logs := new(bytes.Buffer)
	logger := slog.New(slog.NewTextHandler(logs, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(db, []string{"owner@example.com", "other@example.com"})
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	areaService := areas.NewService(db, goals.HasOpenGoals)
	areas.NewHandler(areaService, logger).Register(router, authHandler.RequireUser)
	goals.NewHandler(goals.NewService(db, areaService, nil, achievements.Sync), logger).Register(router, authHandler.RequireUser)
	NewHandler(NewService(areaService), logger).Register(router, authHandler.RequireUser)
	return &testApp{db: db, auth: authService, router: router, logs: logs}
}

func (a *testApp) signIn(t *testing.T, name string) string {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (a *testApp) request(t *testing.T, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Cookie", "viastra_session="+token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func body(t *testing.T, markdown string, dryRun bool) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"markdown": markdown, "dryRun": dryRun})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", rec.Body, err)
	}
	return out
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || (code != "" && decode[invalidResponse](t, rec).Error != code) {
		t.Fatalf("status = %d, body = %s, want %d %s", rec.Code, rec.Body, status, code)
	}
}

func (a *testApp) run(t *testing.T, token, markdown string, dryRun bool) Result {
	t.Helper()
	rec := a.request(t, token, http.MethodPost, importPath, body(t, markdown, dryRun))
	wantStatus(t, rec, 200, "")
	return decode[Result](t, rec)
}

func (a *testApp) refused(t *testing.T, token, markdown string, dryRun bool) []string {
	t.Helper()
	rec := a.request(t, token, http.MethodPost, importPath, body(t, markdown, dryRun))
	wantStatus(t, rec, 422, "invalid_document")
	return codes(decode[invalidResponse](t, rec).Problems, bodyLine-1)
}

type counts struct{ Areas, Goals, Milestones int }

func (a *testApp) counts(t *testing.T) counts {
	t.Helper()
	var c counts
	err := a.db.QueryRow(t.Context(), `SELECT (SELECT count(*) FROM areas), (SELECT count(*) FROM goals),
		(SELECT count(*) FROM milestones)`).Scan(&c.Areas, &c.Goals, &c.Milestones)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (a *testApp) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

// defaultAreas is how many areas a new user gets.
const defaultAreas = 7

func TestDryRunMatchesRealRunAndStoresNothing(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")

	preview := a.run(t, token, sample, true)
	if got := a.counts(t); got != (counts{}) {
		t.Fatalf("a dry run left rows: %+v", got)
	}
	real := a.run(t, token, sample, false)
	if !preview.DryRun || real.DryRun {
		t.Fatalf("dryRun = %v, %v", preview.DryRun, real.DryRun)
	}
	preview.DryRun = false
	if !reflect.DeepEqual(preview, real) {
		t.Fatalf("preview = %+v\nreal = %+v", preview, real)
	}

	due := "2027-01-31"
	want := []AreaResult{
		{Name: "Karier", Status: "existing", Goals: []GoalResult{{
			Title: "Portfolio", Status: "created", ProgressType: "auto",
			Milestones: []MilestoneResult{{Title: "Phase 1", DueDate: &due, Celebrate: true}, {Title: "Two READMEs"}},
		}}},
		{Name: "Reading", Status: "created", Goals: []GoalResult{{
			Title: "Run", Status: "created", ProgressType: "target", Milestones: []MilestoneResult{},
		}}},
	}
	if !reflect.DeepEqual(real.Areas, want) {
		t.Errorf("areas = %+v", real.Areas)
	}
	if real.Summary != (Summary{AreasCreated: 1, GoalsCreated: 2, MilestonesCreated: 2}) {
		t.Errorf("summary = %+v", real.Summary)
	}
	if len(real.Warnings) != 0 {
		t.Errorf("warnings = %+v", real.Warnings)
	}
	if got := a.counts(t); got != (counts{Areas: defaultAreas + 1, Goals: 2, Milestones: 2}) {
		t.Errorf("counts = %+v", got)
	}

	// The goals API reads back what was written.
	rec := a.request(t, token, http.MethodGet, "/api/areas", "")
	list := decode[struct{ Areas []areas.Area }](t, rec).Areas
	if last := list[len(list)-1]; len(list) != defaultAreas+1 || last.Name != "Reading" || last.Color != "gray" || last.Icon != "circle" {
		t.Errorf("areas = %+v", list)
	}
	rec = a.request(t, token, http.MethodGet, "/api/goals", "")
	for _, goal := range decode[struct{ Goals []goals.Goal }](t, rec).Goals {
		if goal.StartDate != "2027-01-01" || goal.EndDate != "2027-12-31" || goal.Status != "active" || goal.ManualProgress != 0 {
			t.Errorf("goal = %+v", goal)
		}
		if goal.Title == "Run" {
			target, err := goal.TargetValue.MarshalJSON()
			if err != nil || string(target) != "500.00" || goal.Description != "" || goal.ProgressType != "target" ||
				goal.Unit != "km" || goal.Progress == nil || *goal.Progress != 0 {
				t.Errorf("goal = %+v, target = %s, err = %v", goal, target, err)
			}
		}
		detail := a.request(t, token, http.MethodGet, "/api/goals/"+goal.ID.String(), "")
		milestones := decode[struct{ Milestones []goals.Milestone }](t, detail).Milestones
		if goal.Title == "Portfolio" && (len(milestones) != 2 || milestones[0].Title != "Phase 1" || milestones[1].Position != 2 ||
			!milestones[0].Celebrate || milestones[1].Celebrate) {
			t.Errorf("milestones = %+v", milestones)
		}
	}
}

func TestSecondImportSkips(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	a.run(t, token, sample, false)
	before := a.counts(t)

	// Case and archiving must not bring back a copy.
	a.exec(t, "UPDATE goals SET archived_at = now() WHERE title = 'Run'")
	again := a.run(t, token, strings.Replace(sample, "Goal: Portfolio", "Goal: PORTFOLIO", 1), false)
	if again.Summary != (Summary{GoalsSkipped: 2}) || a.counts(t) != before {
		t.Fatalf("summary = %+v, counts = %+v", again.Summary, a.counts(t))
	}
	for _, area := range again.Areas {
		if area.Status != "existing" || area.Goals[0].Status != "skipped" {
			t.Errorf("area = %+v", area)
		}
	}

	// A new milestone under a skipped goal is skipped with it.
	more := a.run(t, token, strings.Replace(sample, "## Area: Reading", "#### Milestone: Late\n## Area: Reading", 1), false)
	if more.Summary.MilestonesCreated != 0 || a.counts(t) != before {
		t.Fatalf("summary = %+v", more.Summary)
	}

	// The same titles in another year, or in another area, are other goals.
	nextYear := a.run(t, token, strings.Replace(sample, "period: 2027", "period: 2028", 1), false)
	moved := a.run(t, token, strings.Replace(sample, "## Area: Reading", "## Area: Hobi", 1), false)
	if nextYear.Summary.GoalsCreated != 2 || moved.Summary != (Summary{GoalsCreated: 1, GoalsSkipped: 1}) {
		t.Fatalf("next year = %+v, moved = %+v", nextYear.Summary, moved.Summary)
	}
}

func TestInvalidDocumentWritesNothing(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	a.run(t, token, sample, false)
	a.exec(t, "UPDATE areas SET archived_at = now() WHERE name = 'Reading'")
	before := a.counts(t)

	// Parser problems and archived areas are reported together, in line order.
	markdown := header + "## Area: New\n### Goal: Fine\n## Area: reading\n### Goal: Other\n## Area: Karier\n### Goal: X\n- progress: no\n"
	for _, dryRun := range []bool{true, false} {
		got := a.refused(t, token, markdown, dryRun)
		if want := []string{"area_archived@3", "invalid_progress@7"}; !slices.Equal(got, want) {
			t.Errorf("problems = %v, want %v", got, want)
		}
	}
	// An archived area alone refuses the document too.
	got := a.refused(t, token, header+"## Area: New\n### Goal: Fine\n## Area: Reading\n### Goal: Other\n", false)
	if want := []string{"area_archived@3"}; !slices.Equal(got, want) {
		t.Errorf("problems = %v, want %v", got, want)
	}
	if after := a.counts(t); after != before {
		t.Errorf("counts = %+v, want %+v", after, before)
	}

	// An empty archived area is skipped like every empty area.
	a.run(t, token, header+"## Area: Reading\n", false)

	// A name may be free again: the active area wins over the archived one.
	a.exec(t, `INSERT INTO areas (user_id, name, color, icon, position)
		SELECT user_id, 'READING', 'blue', 'circle', 99 FROM areas WHERE name = 'Reading'`)
	result := a.run(t, token, header+"## Area: reading\n### Goal: Other\n", false)
	if result.Areas[0].Status != "existing" || result.Areas[0].Name != "READING" {
		t.Errorf("area = %+v", result.Areas[0])
	}
}

func TestFailureMidwayRollsBack(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	a.exec(t, `CREATE FUNCTION refuse_milestone() RETURNS trigger LANGUAGE plpgsql
		AS $$ BEGIN RAISE EXCEPTION 'refused %', NEW.title; END $$`)
	a.exec(t, `CREATE TRIGGER refuse_milestone BEFORE INSERT ON milestones FOR EACH ROW
		WHEN (NEW.title = 'Secret milestone') EXECUTE FUNCTION refuse_milestone()`)

	markdown := sample + "#### Milestone: Secret milestone\n"
	for _, dryRun := range []bool{true, false} {
		rec := a.request(t, token, http.MethodPost, importPath, body(t, markdown, dryRun))
		wantStatus(t, rec, 500, "internal")
	}
	if got := a.counts(t); got != (counts{}) {
		t.Errorf("rows left after a failure: %+v", got)
	}
	for _, private := range []string{"Secret milestone", "Portfolio", "Something used every day"} {
		if strings.Contains(a.logs.String(), private) {
			t.Errorf("the log holds document text %q: %s", private, a.logs)
		}
	}
}

func TestUsersDoNotShareImports(t *testing.T) {
	a := newTestApp(t)
	owner, other := a.signIn(t, "owner"), a.signIn(t, "other")
	a.run(t, owner, sample, false)
	a.exec(t, `UPDATE areas SET archived_at = now() WHERE name = 'Reading'`)
	a.exec(t, `UPDATE users SET locale = 'en' WHERE email = 'other@example.com'`)

	result := a.run(t, other, sample, false)
	// The other user has English default areas, so "karier" is not one of them.
	if result.Summary != (Summary{AreasCreated: 2, GoalsCreated: 2, MilestonesCreated: 2}) {
		t.Fatalf("summary = %+v", result.Summary)
	}
	rec := a.request(t, other, http.MethodGet, "/api/goals", "")
	if list := decode[struct{ Goals []goals.Goal }](t, rec).Goals; len(list) != 2 {
		t.Errorf("goals of the other user = %+v", list)
	}
	var foreign int
	err := a.db.QueryRow(t.Context(), `SELECT count(*) FROM goals g JOIN areas a ON a.id = g.area_id
		JOIN milestones m ON m.goal_id = g.id WHERE g.user_id <> a.user_id OR m.user_id <> g.user_id`).Scan(&foreign)
	if err != nil || foreign != 0 {
		t.Errorf("rows crossing users = %d, %v", foreign, err)
	}
}

func TestConcurrentImportsCreateOneSet(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	payload := body(t, sample, false)

	responses := make([]*httptest.ResponseRecorder, 6)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range responses {
		wg.Go(func() {
			<-start
			responses[i] = a.request(t, token, http.MethodPost, importPath, payload)
		})
	}
	close(start)
	wg.Wait()

	var total Summary
	for _, rec := range responses {
		wantStatus(t, rec, 200, "")
		summary := decode[Result](t, rec).Summary
		total.AreasCreated += summary.AreasCreated
		total.GoalsCreated += summary.GoalsCreated
		total.MilestonesCreated += summary.MilestonesCreated
	}
	if total != (Summary{AreasCreated: 1, GoalsCreated: 2, MilestonesCreated: 2}) {
		t.Errorf("total = %+v", total)
	}
	if got := a.counts(t); got != (counts{Areas: defaultAreas + 1, Goals: 2, Milestones: 2}) {
		t.Errorf("counts = %+v", got)
	}
}

func TestRequestRules(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")

	wantStatus(t, a.request(t, "", http.MethodPost, importPath, body(t, sample, false)), 401, "unauthenticated")

	// Leaving dryRun out must not write.
	raw, err := json.Marshal(map[string]string{"markdown": sample})
	if err != nil {
		t.Fatal(err)
	}
	rec := a.request(t, token, http.MethodPost, importPath, string(raw))
	wantStatus(t, rec, 200, "")
	if !decode[Result](t, rec).DryRun || a.counts(t) != (counts{}) {
		t.Fatalf("body = %s, counts = %+v", rec.Body, a.counts(t))
	}

	for _, invalid := range []string{``, `[]`, `{"markdown":null}`, `{"dryRun":null}`, `{"markdown":"","dryRun":"false"}`, `{"text":""}`} {
		wantStatus(t, a.request(t, token, http.MethodPost, importPath, invalid), 400, "invalid_json")
	}
	if got := a.refused(t, token, "", true); len(got) != 1 {
		t.Errorf("empty document problems = %v", got)
	}

	// A document without goals answers with empty lists and reads nothing.
	rec = a.request(t, token, http.MethodPost, importPath, body(t, header+"## Area: Kuliah\n", false))
	wantStatus(t, rec, 200, "")
	want := `{"dryRun":false,"areas":[],"warnings":[],"summary":{"areasCreated":0,"goalsCreated":0,"goalsSkipped":0,"milestonesCreated":0}}`
	if got := strings.TrimSpace(rec.Body.String()); got != want || a.counts(t) != (counts{}) {
		t.Errorf("body = %s", got)
	}

	// The static path does not take the place of a goal ID.
	wantStatus(t, a.request(t, token, http.MethodGet, importPath, ""), 404, "not_found")

	many := a.refused(t, token, header+strings.Repeat("### Goal: G\n", maxProblems+20), true)
	if len(many) != maxProblems || many[0] != "goal_outside_area@1" {
		t.Errorf("got %d problems, first %v", len(many), many[0])
	}
}

func TestDocumentSizeLimit(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	// Every byte escaped is the longest a document can be on the wire.
	escaped := func(size int) string {
		text := header + strings.Repeat("x", size-len(header))
		var out strings.Builder
		out.WriteString(`{"markdown":"`)
		for _, b := range []byte(text) {
			_, _ = io.WriteString(&out, `\u00`+string("0123456789abcdef"[b>>4])+string("0123456789abcdef"[b&15]))
		}
		out.WriteString(`","dryRun":true}`)
		return out.String()
	}
	wantStatus(t, a.request(t, token, http.MethodPost, importPath, escaped(maxDocumentBytes)), 200, "")
	wantStatus(t, a.request(t, token, http.MethodPost, importPath, escaped(maxDocumentBytes+1)), 422, "document_too_large")
	huge := body(t, strings.Repeat("x", maxRequestBytes), true)
	wantStatus(t, a.request(t, token, http.MethodPost, importPath, huge), 400, "invalid_json")
}

// The goals API lists the newest goal first.
func TestGoalsKeepDocumentOrder(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	result := a.run(t, token, header+"## Area: Hobi\n### Goal: One\n### Goal: Two\n### Goal: Three\n", false)
	list := decode[struct{ Goals []goals.Goal }](t, a.request(t, token, http.MethodGet, "/api/goals", "")).Goals
	var stored, reported []string
	for _, goal := range list {
		stored = append(stored, goal.Title)
	}
	for _, goal := range result.Areas[0].Goals {
		reported = append(reported, goal.Title)
	}
	if want := []string{"One", "Two", "Three"}; !slices.Equal(stored, want) || !slices.Equal(reported, want) {
		t.Fatalf("stored = %v, reported = %v, want %v", stored, reported, want)
	}
}
