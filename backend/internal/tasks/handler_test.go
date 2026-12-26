package tasks_test

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type testApp struct {
	pool   *pgxpool.Pool
	router chi.Router
	auth   *auth.Service
	tasks  *tasks.Service
	now    time.Time
}

func newApp(t *testing.T, instant string) *testApp {
	t.Helper()
	pool := dbtest.New(t)
	now, err := time.Parse(time.RFC3339, instant)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, pool, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(pool, []string{"owner@example.com", "other@example.com"})
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	areaService := areas.NewService(pool, goals.HasOpenGoals)
	app := &testApp{pool: pool, router: router, auth: authService, now: now}
	areas.NewHandler(areaService, logger).Register(router, authHandler.RequireUser)
	goals.NewHandler(goals.NewService(pool, areaService, tasks.CountMilestoneTasks, achievements.Sync), logger).Register(router, authHandler.RequireUser)
	app.tasks = tasks.NewService(pool, areaService, func() time.Time { return app.now })
	tasks.NewHandler(app.tasks, logger).Register(router, authHandler.RequireUser)
	return app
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

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var value T
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func want(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, status, rec.Body)
	}
	if code != "" && decode[map[string]string](t, rec)["error"] != code {
		t.Fatalf("body = %s, want error %q", rec.Body, code)
	}
}

func (a *testApp) create(t *testing.T, token, path, body string) string {
	t.Helper()
	rec := a.request(t, token, http.MethodPost, path, body)
	want(t, rec, 201, "")
	id := decode[struct{ ID string }](t, rec).ID
	if id == "" {
		t.Fatal("missing id")
	}
	return id
}

type taskView struct {
	ID              string
	AreaID          *string
	DueDate         *string
	RecurrenceStart *string
	CompletedAt     *time.Time
	Notes           string
}

type occurrenceView struct {
	Task        taskView
	Status      string
	CompletedAt *time.Time
}

type dayView struct {
	DueTasks       []taskView
	Occurrences    []occurrenceView
	CompletedTasks []taskView
	Focus          []taskView
	OverdueTasks   []taskView
}

const (
	tasksPath = "/api/tasks"
	focusPath = "/api/focus/"
	dayPath   = tasksPath + "/day/"
	today     = "2027-01-05"
	archive   = `{"archived":true}`
	restore   = `{"archived":false}`
)

func TestOccurrenceRuleChangeRetainsHistory(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z") // January 5 at 03:00 in Jakarta.
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Read","notes":"# Book","recurrenceRule":"FREQ=DAILY;COUNT=2","recurrenceStart":"2027-01-01"}`)
	path := tasksPath + "/" + id
	occurrence := path + "/occurrences/"
	done := `{"status":"done"}`
	rec := a.request(t, token, http.MethodPut, occurrence+"2027-01-02", done)
	want(t, rec, 200, "")
	first := decode[occurrenceView](t, rec).CompletedAt
	a.now = a.now.Add(time.Hour)
	rec = a.request(t, token, http.MethodPut, occurrence+"2027-01-02", done)
	want(t, rec, 200, "")
	if got := decode[occurrenceView](t, rec).CompletedAt; first == nil || got == nil || !got.Equal(*first) {
		t.Fatalf("completion timestamps = %v and %v", first, got)
	}
	rec = a.request(t, token, http.MethodPatch, path, `{"recurrenceRule":"FREQ=DAILY;COUNT=3"}`)
	want(t, rec, 200, "")
	patched := decode[taskView](t, rec)
	if patched.RecurrenceStart == nil || *patched.RecurrenceStart != "2027-01-05" || patched.Notes != "# Book" {
		t.Fatalf("unexpected patch result: %+v", patched)
	}
	for _, tc := range []struct{ date, status string }{
		{"2027-01-01", ""}, {"2027-01-02", "done"}, {"2027-01-04", ""},
		{"2027-01-05", "open"}, {"2027-01-06", "open"}, {"2027-01-07", "open"}, {"2027-01-08", ""},
	} {
		rec := a.request(t, token, http.MethodGet, dayPath+tc.date, "")
		want(t, rec, 200, "")
		got := decode[dayView](t, rec).Occurrences
		if tc.status == "" && len(got) != 0 || tc.status != "" && (len(got) != 1 || got[0].Status != tc.status || got[0].Task.ID != id) {
			t.Fatalf("%s occurrences = %+v, want %q", tc.date, got, tc.status)
		}
	}
	want(t, a.request(t, token, http.MethodPut, occurrence+"2027-01-06", done), 422, "date_in_future")
	want(t, a.request(t, token, http.MethodPut, occurrence+"2027-01-06", `{"status":"skipped"}`), 200, "")
	want(t, a.request(t, token, http.MethodPut, occurrence+"2027-01-04", `{"status":"open"}`), 422, "invalid_occurrence")
	want(t, a.request(t, token, http.MethodPut, occurrence+"2027-01-02", `{"status":"open"}`), 200, "")
}

func TestRuleChangeKeepsFutureAnchorAndAcceptsExplicitDate(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Read","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-02-01"}`)
	path := tasksPath + "/" + id
	skipped := path + "/occurrences/2027-02-02"
	want(t, a.request(t, token, http.MethodPut, skipped, `{"status":"skipped"}`), 200, "")
	rec := a.request(t, token, http.MethodPatch, path, `{"recurrenceRule":"FREQ=DAILY;COUNT=1"}`)
	want(t, rec, 200, "")
	if got := decode[taskView](t, rec).RecurrenceStart; got == nil || *got != "2027-02-01" {
		t.Fatalf("expected original start date: %s", rec.Body)
	}
	rec = a.request(t, token, http.MethodPatch, path, `{"recurrenceRule":"FREQ=DAILY;COUNT=2","recurrenceStart":"2027-01-01"}`)
	want(t, rec, 200, "")
	if got := decode[taskView](t, rec).RecurrenceStart; got == nil || *got != "2027-01-01" {
		t.Fatalf("expected explicit start date: %s", rec.Body)
	}
	// Only a stored occurrence can be changed when its date no longer matches.
	want(t, a.request(t, token, http.MethodPut, skipped, `{"status":"open"}`), 200, "")
}

func TestDayBoundary(t *testing.T) {
	for _, tc := range []struct{ zone, instant, previous, next string }{
		{"Asia/Jakarta", "2027-01-04T19:59:59Z", "2027-01-04", "2027-01-05"},
		{"America/New_York", "2027-03-14T06:59:59Z", "2027-03-13", "2027-03-14"},
	} {
		t.Run(tc.zone, func(t *testing.T) {
			a := newApp(t, tc.instant)
			token := a.signIn(t, "owner")
			if _, err := a.pool.Exec(t.Context(), "UPDATE users SET time_zone = $1 WHERE google_id = 'owner'", tc.zone); err != nil {
				t.Fatal(err)
			}
			first := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"First","dueDate":%q,"completed":true}`, tc.previous))
			past := a.create(t, token, tasksPath, `{"title":"Overdue","dueDate":"2027-01-01"}`)
			rec := a.request(t, token, http.MethodGet, dayPath+tc.previous, "")
			want(t, rec, 200, "")
			view := decode[dayView](t, rec)
			checkTasks(t, view.DueTasks, first)
			checkTasks(t, view.CompletedTasks, first)
			checkTasks(t, view.OverdueTasks, past)
			a.now = a.now.Add(time.Second)
			second := a.create(t, token, tasksPath, `{"title":"Second","completed":true}`)
			rec = a.request(t, token, http.MethodGet, dayPath+tc.previous, "")
			want(t, rec, 200, "")
			view = decode[dayView](t, rec)
			checkTasks(t, view.CompletedTasks, first)
			checkTasks(t, view.OverdueTasks)
			rec = a.request(t, token, http.MethodGet, dayPath+tc.next, "")
			want(t, rec, 200, "")
			view = decode[dayView](t, rec)
			checkTasks(t, view.CompletedTasks, second)
			checkTasks(t, view.OverdueTasks, past)
		})
	}
}

func checkTasks(t *testing.T, rows []taskView, want ...string) {
	t.Helper()
	got := make([]string, 0, len(rows))
	for _, row := range rows {
		got = append(got, row.ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("task ids = %v, want %v", got, want)
	}
}

func TestFocusLimitsAndEligibility(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	first := a.create(t, token, tasksPath, `{"title":"First"}`)
	second := a.create(t, token, tasksPath, `{"title":"Second"}`)
	third := a.create(t, token, tasksPath, `{"title":"Third","recurrenceRule":"FREQ=DAILY;COUNT=1","recurrenceStart":"2027-01-05"}`)
	fourth := a.create(t, token, tasksPath, `{"title":"Fourth","completed":true}`)
	focus := func(date string, ids ...string) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(map[string][]string{"taskIds": ids})
		if err != nil {
			t.Fatal(err)
		}
		return a.request(t, token, http.MethodPut, focusPath+date, string(body))
	}
	const today = "2027-01-05"
	want(t, focus(today, first, second, third, fourth), 422, "invalid_focus")
	want(t, focus(today, first, first), 422, "invalid_focus")
	want(t, focus(today, fourth), 422, "invalid_focus_task")
	want(t, focus(today, third, first, second), 200, "")
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+first, `{"completed":true}`), 200, "")
	want(t, focus(today, first, second, third), 200, "")
	want(t, focus("2027-01-04", second), 422, "invalid_focus_date")
	want(t, focus("2027-01-06", third), 422, "invalid_focus_task")
	want(t, focus("2027-01-06", second), 200, "")
	want(t, focus("2027-01-07", second), 422, "invalid_focus_date")
	rec := a.request(t, token, http.MethodGet, dayPath+today, "")
	want(t, rec, 200, "")
	checkTasks(t, decode[dayView](t, rec).Focus, first, second, third)
}

func TestGoalProgressCountsPartialTasks(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	area := a.create(t, token, "/api/areas", `{"name":"Work","color":"blue","icon":"circle"}`)
	goal := a.create(t, token, "/api/goals", fmt.Sprintf(`{"areaId":%q,"title":"Goal","startDate":"2027-01-01","endDate":"2027-12-31","progressType":"auto"}`, area))
	path := "/api/goals/" + goal
	partial := a.create(t, token, path+"/milestones", `{"title":"Partial"}`)
	complete := a.create(t, token, path+"/milestones", `{"title":"Complete"}`)
	archived := a.create(t, token, path+"/milestones", `{"title":"Archived"}`)
	want(t, a.request(t, token, http.MethodPatch, "/api/milestones/"+complete, `{"completed":true}`), 200, "")
	want(t, a.request(t, token, http.MethodPatch, "/api/milestones/"+archived, `{"archived":true}`), 200, "")

	a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Done","milestoneId":%q,"completed":true}`, partial))
	a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Open","milestoneId":%q}`, partial))
	a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Open 2","milestoneId":%q}`, partial))
	archivedTask := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Archived","milestoneId":%q}`, partial))
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+archivedTask, archive), 200, "")
	a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Recurring","milestoneId":%q,"recurrenceRule":"FREQ=DAILY","recurrenceStart":%q}`, partial, today))
	rec := a.request(t, token, http.MethodGet, path, "")
	want(t, rec, 200, "")
	if got := decode[struct{ Progress *int }](t, rec).Progress; got == nil || *got != 66 {
		t.Fatalf("progress = %s, want 66", rec.Body)
	}
	rec = a.request(t, token, http.MethodGet, "/api/goals", "")
	want(t, rec, 200, "")
	got := decode[struct{ Goals []struct{ Progress *int } }](t, rec).Goals
	if len(got) != 1 || got[0].Progress == nil || *got[0].Progress != 66 {
		t.Fatalf("list progress = %s, want 66", rec.Body)
	}
}

func (a *testApp) user(t *testing.T, token string) auth.User {
	t.Helper()
	user, _, err := a.auth.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return user
}
