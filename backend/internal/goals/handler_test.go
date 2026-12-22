package goals

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	goalsPath      = "/api/goals"
	milestonesPath = "/api/milestones/"
	areasPath      = "/api/areas/"
	missingID      = "00000000-0000-0000-0000-000000000001"
)

type testApp struct {
	router http.Handler
	auth   *auth.Service
	goals  *Service
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	pool := dbtest.New(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, pool, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(pool, []string{"owner@example.com", "other@example.com"})
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	areaService := areas.NewService(pool, HasOpenGoals)
	areas.NewHandler(areaService, logger).Register(router, authHandler.RequireUser)
	// Package achievements tests these calls, because it cannot be imported here.
	ignoreAchievement := func(context.Context, pgx.Tx, auth.User, AchievementOrigin) error { return nil }
	goalService := NewService(pool, areaService, nil, ignoreAchievement)
	NewHandler(goalService, logger).Register(router, authHandler.RequireUser)
	return &testApp{router: router, auth: authService, goals: goalService}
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

func wantResponse(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, status, rec.Body)
	}
	if code != "" && decode[map[string]string](t, rec)["error"] != code {
		t.Fatalf("body = %s, want error %q", rec.Body, code)
	}
	if status == http.StatusNoContent && rec.Body.Len() != 0 {
		t.Fatalf("unexpected 204 body: %s", rec.Body)
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func (a *testApp) createArea(t *testing.T, token, name string) string {
	t.Helper()
	rec := a.request(t, token, http.MethodPost, "/api/areas", fmt.Sprintf(`{"name":%q,"color":"blue","icon":"circle"}`, name))
	wantResponse(t, rec, 201, "")
	return decode[areas.Area](t, rec).ID.String()
}

func goalBody(areaID, progressType string) string {
	return fmt.Sprintf(`{"areaId":%q,"title":"  Run  ","startDate":"2027-01-01","endDate":"2027-12-31","progressType":%q}`, areaID, progressType)
}

func (a *testApp) createGoal(t *testing.T, token, areaID, progressType string) Goal {
	t.Helper()
	rec := a.request(t, token, http.MethodPost, goalsPath, goalBody(areaID, progressType))
	wantResponse(t, rec, 201, "")
	return decode[Goal](t, rec)
}

func (a *testApp) createMilestone(t *testing.T, token, goalPath, body string) Milestone {
	t.Helper()
	rec := a.request(t, token, http.MethodPost, goalPath+"/milestones", body)
	wantResponse(t, rec, 201, "")
	return decode[Milestone](t, rec)
}

func (a *testApp) patchGoal(t *testing.T, token, path, body string) Goal {
	t.Helper()
	rec := a.request(t, token, http.MethodPatch, path, body)
	wantResponse(t, rec, 200, "")
	return decode[Goal](t, rec)
}

func (a *testApp) detail(t *testing.T, token, path string) goalDetail {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, path, "")
	wantResponse(t, rec, 200, "")
	return decode[goalDetail](t, rec)
}

func (a *testApp) list(t *testing.T, token, filter string) []Goal {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, goalsPath+filter, "")
	wantResponse(t, rec, 200, "")
	list := decode[listResponse](t, rec).Goals
	if list == nil {
		t.Fatal("goals must be an array")
	}
	return list
}

func wantProgress(t *testing.T, goal Goal, value int) {
	t.Helper()
	if goal.Progress == nil || *goal.Progress != value {
		t.Fatalf("expected progress %d, got %+v", value, goal)
	}
}

func TestGoalAndMilestoneLifecycle(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	areaID := a.createArea(t, token, "Health")
	goal := a.createGoal(t, token, areaID, "auto")
	path := goalsPath + "/" + goal.ID.String()
	if goal.Title != "Run" || goal.Status != "active" || goal.StartDate != "2027-01-01" ||
		goal.EndDate != "2027-12-31" || goal.Progress != nil || goal.CompletedAt != nil {
		t.Fatalf("created goal = %+v", goal)
	}
	if detail := a.detail(t, token, path); detail.Milestones == nil || len(detail.Milestones) != 0 {
		t.Fatalf("empty detail milestones = %+v", detail.Milestones)
	}

	one := a.createMilestone(t, token, path, `{"title":"  First  ","dueDate":"2027-01-31","celebrate":true}`)
	two := a.createMilestone(t, token, path, `{"title":"Second"}`)
	three := a.createMilestone(t, token, path, `{"title":"Third","dueDate":null}`)
	if one.Title != "First" || one.DueDate == nil || *one.DueDate != "2027-01-31" || !one.Celebrate ||
		one.Position != 1 || two.Position != 2 || three.Position != 3 {
		t.Fatalf("created milestones = %+v, %+v, %+v", one, two, three)
	}
	firstPath := milestonesPath + one.ID.String()
	rec := a.request(t, token, http.MethodPatch, firstPath, `{"completed":true,"dueDate":null,"celebrate":false,"title":"Revised"}`)
	wantResponse(t, rec, 200, "")
	if done := decode[Milestone](t, rec); done.CompletedAt == nil || done.DueDate != nil || done.Celebrate || done.Title != "Revised" {
		t.Fatalf("patched milestone = %+v", done)
	}
	rec = a.request(t, token, http.MethodPatch, milestonesPath+two.ID.String(), `{"completed":true}`)
	wantResponse(t, rec, 200, "")
	wantProgress(t, a.detail(t, token, path).Goal, 66)

	orderPath := path + "/milestones/order"
	for _, body := range []string{
		orderBody(one.ID, two.ID),
		orderBody(one.ID, two.ID, one.ID),
		fmt.Sprintf(`{"ids":[%q,%q,"bad"]}`, one.ID.String(), two.ID.String()),
	} {
		wantResponse(t, a.request(t, token, http.MethodPut, orderPath, body), 409, "order_outdated")
	}
	wantResponse(t, a.request(t, token, http.MethodPut, orderPath, orderBody(three.ID, two.ID, one.ID)), 204, "")
	wantMilestoneOrder(t, a.detail(t, token, path), three.ID, two.ID, one.ID)

	rec = a.request(t, token, http.MethodPatch, milestonesPath+three.ID.String(), `{"archived":true}`)
	wantResponse(t, rec, 200, "")
	wantResponse(t, a.request(t, token, http.MethodPut, orderPath, orderBody(three.ID, two.ID, one.ID)), 409, "order_outdated")
	detail := a.detail(t, token, path)
	wantMilestoneOrder(t, detail, two.ID, one.ID, three.ID)
	wantProgress(t, detail.Goal, 100)
	// The list and PATCH load milestones with a different query than the detail.
	wantProgress(t, a.list(t, token, "")[0], 100)
	wantProgress(t, a.patchGoal(t, token, path, `{}`), 100)
	if detail.Status != "active" || detail.CompletedAt != nil {
		t.Fatalf("progress changed the goal status: %+v", detail.Goal)
	}

	rec = a.request(t, token, http.MethodPatch, milestonesPath+three.ID.String(), `{"archived":false,"completed":true}`)
	wantResponse(t, rec, 200, "")
	if restored := decode[Milestone](t, rec); restored.ArchivedAt != nil || restored.CompletedAt == nil || restored.Position != 4 {
		t.Fatalf("restored milestone = %+v", restored)
	}
	rec = a.request(t, token, http.MethodPatch, firstPath, `{"completed":false}`)
	wantResponse(t, rec, 200, "")
	if decode[Milestone](t, rec).CompletedAt != nil {
		t.Fatal("unchecking milestone kept completedAt")
	}
	wantProgress(t, a.detail(t, token, path).Goal, 66)

	manual := a.createGoal(t, token, areaID, "manual")
	wantProgress(t, manual, 0)
	manual = a.patchGoal(t, token, goalsPath+"/"+manual.ID.String(), `{"manualProgress":37}`)
	wantProgress(t, manual, 37)
	list := a.list(t, token, "?areaId="+areaID+"&status=active")
	if len(list) != 2 || list[0].ID != manual.ID || list[1].ID != goal.ID {
		t.Fatalf("active list = %+v", list)
	}
	wantProgress(t, list[0], 37)
	wantProgress(t, list[1], 66)

	completed := a.patchGoal(t, token, path, `{"status":"completed","description":"**Progress**"}`)
	if completed.CompletedAt == nil || completed.Description != "**Progress**" {
		t.Fatalf("completed goal = %+v", completed)
	}
	if again := a.patchGoal(t, token, path, `{"status":"completed"}`); again.CompletedAt == nil || !again.CompletedAt.Equal(*completed.CompletedAt) {
		t.Fatalf("completedAt changed after retry: %+v", again)
	}
	if paused := a.patchGoal(t, token, path, `{"status":"paused"}`); paused.CompletedAt != nil {
		t.Fatalf("completedAt kept after leaving completed: %+v", paused)
	}
	archive := a.patchGoal(t, token, path, `{"archived":true}`)
	if archive.ArchivedAt == nil || len(a.list(t, token, "?status=paused")) != 0 {
		t.Fatalf("goal was not archived: %+v", archive)
	}
	if archived := a.list(t, token, "?archived=true&status=paused"); len(archived) != 1 || archived[0].ID != goal.ID {
		t.Fatalf("archived list = %+v", archived)
	}
	if restored := a.patchGoal(t, token, path, `{"archived":false}`); restored.ArchivedAt != nil {
		t.Fatalf("goal was not restored: %+v", restored)
	}
}

func orderBody(ids ...pgtype.UUID) string {
	quoted := make([]string, 0, len(ids))
	for _, id := range ids {
		quoted = append(quoted, `"`+id.String()+`"`)
	}
	return `{"ids":[` + strings.Join(quoted, ",") + `]}`
}

func wantMilestoneOrder(t *testing.T, detail goalDetail, want ...pgtype.UUID) {
	t.Helper()
	got := make([]pgtype.UUID, 0, len(detail.Milestones))
	for _, milestone := range detail.Milestones {
		got = append(got, milestone.ID)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("milestone order = %v, want %v", got, want)
	}
}

func TestGoalValidation(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	areaID := a.createArea(t, token, "Health")
	goal := a.createGoal(t, token, areaID, "auto")
	path := goalsPath + "/" + goal.ID.String()
	valid := goalBody(areaID, "auto")
	milestone := a.createMilestone(t, token, path, `{"title":"First"}`)
	for _, tt := range []struct {
		method, path, body, code string
		status                   int
	}{
		{"POST", goalsPath, valid + "{}", "invalid_json", 400},
		{"POST", goalsPath, `{"status":"completed"}`, "invalid_json", 400},
		{"POST", goalsPath, `{}`, "invalid_area_id", 422},
		{"POST", goalsPath, strings.ReplaceAll(valid, "  Run  ", strings.Repeat("界", 201)), "invalid_title", 422},
		{"POST", goalsPath, strings.ReplaceAll(valid, "2027-01-01", "2027-02-29"), "invalid_date", 422},
		{"POST", goalsPath, strings.ReplaceAll(valid, "2027-12-31", "2026-12-31"), "invalid_date_range", 422},
		{"POST", goalsPath, goalBody(areaID, "target"), "invalid_target_value", 422},
		{"PATCH", path, `{"areaId":"bad"}`, "invalid_area_id", 422},
		{"PATCH", path, `{"title":" "}`, "invalid_title", 422},
		{"PATCH", path, fmt.Sprintf(`{"description":%q}`, strings.Repeat("界", 10001)), "invalid_description", 422},
		{"PATCH", path, `{"description":"\u0000"}`, "invalid_description", 422},
		{"PATCH", path, `{"status":"done"}`, "invalid_status", 422},
		{"PATCH", path, `{"endDate":"2026-12-31"}`, "invalid_date_range", 422},
		{"PATCH", path, `{"endDate":"2027-1-01"}`, "invalid_date", 422},
		{"PATCH", path, `{"manualProgress":101}`, "invalid_manual_progress", 422},
		{"PATCH", path, `{"manualProgress":-1}`, "invalid_manual_progress", 422},
		{"PATCH", path, `{"archived":null}`, "invalid_json", 400},
		{"POST", path + "/milestones", `{}`, "invalid_title", 422},
		{"PATCH", milestonesPath + milestone.ID.String(), `{"dueDate":"0000-01-01"}`, "invalid_date", 422},
		{"PATCH", milestonesPath + milestone.ID.String(), `{"completed":null}`, "invalid_json", 400},
		{"PUT", path + "/milestones/order", `{"ids":[null]}`, "invalid_json", 400},
		{"PUT", path + "/milestones/order", `{}`, "invalid_json", 400},
		{"GET", goalsPath + "?status=done", "", "invalid_status", 422},
		{"GET", goalsPath + "?archived=yes", "", "invalid_archived", 422},
		{"GET", goalsPath + "?areaId=bad", "", "invalid_area_id", 422},
	} {
		wantResponse(t, a.request(t, token, tt.method, tt.path, tt.body), tt.status, tt.code)
	}
	if detail := a.detail(t, token, path); detail.Title != goal.Title || detail.Status != goal.Status || detail.ManualProgress != 0 {
		t.Fatalf("invalid requests changed goal: %+v", detail.Goal)
	}
}

func TestGoalRoutesIsolationAndSession(t *testing.T) {
	a := newTestApp(t)
	owner := a.signIn(t, "owner")
	other := a.signIn(t, "other")
	areaID := a.createArea(t, owner, "Health")
	goal := a.createGoal(t, owner, areaID, "auto")
	path := goalsPath + "/" + goal.ID.String()
	milestone := a.createMilestone(t, owner, path, `{"title":"Owner milestone"}`)
	otherArea := a.createArea(t, other, "Other area")
	otherGoal := a.createGoal(t, other, otherArea, "auto")
	otherPath := goalsPath + "/" + otherGoal.ID.String()
	a.createMilestone(t, other, otherPath, `{"title":"Other milestone"}`)

	for _, tt := range []struct{ method, path, body string }{
		{"GET", goalsPath + "?areaId=" + areaID, ""},
		{"GET", path, ""},
		{"POST", goalsPath, goalBody(areaID, "auto")},
		{"PATCH", path, `{"title":"Stolen"}`},
		{"POST", path + "/milestones", `{"title":"Injected"}`},
		{"PATCH", milestonesPath + milestone.ID.String(), `{"completed":true}`},
		{"PUT", path + "/milestones/order", orderBody(milestone.ID)},
	} {
		wantResponse(t, a.request(t, "", tt.method, tt.path, tt.body), 401, "unauthenticated")
		if tt.method == "GET" && strings.HasPrefix(tt.path, goalsPath+"?") {
			if found := a.list(t, other, "?areaId="+areaID); len(found) != 0 {
				t.Fatalf("foreign area list returned data: %+v", found)
			}
			continue
		}
		wantResponse(t, a.request(t, other, tt.method, tt.path, tt.body), 404, "not_found")
	}
	wantResponse(t, a.request(t, other, http.MethodPatch, otherPath, fmt.Sprintf(`{"areaId":%q}`, areaID)), 404, "not_found")
	wantResponse(t, a.request(t, other, http.MethodPut, otherPath+"/milestones/order", orderBody(milestone.ID)), 409, "order_outdated")
	wantResponse(t, a.request(t, owner, http.MethodPost, goalsPath, goalBody(missingID, "auto")), 404, "not_found")
	if list := a.list(t, other, ""); len(list) != 1 || list[0].ID != otherGoal.ID {
		t.Fatalf("second user's list = %+v", list)
	}
}
