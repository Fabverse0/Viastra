package areas

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	areasPath = "/api/areas"
	orderPath = areasPath + "/order"
	missingID = "00000000-0000-0000-0000-000000000001"
)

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
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelError}))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(db, []string{"id@example.com", "en@example.com"})
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	authHandler.Register(router)
	withoutGoals := func(context.Context, pgx.Tx, pgtype.UUID, pgtype.UUID) (bool, error) {
		return false, nil
	}
	NewHandler(NewService(db, withoutGoals), logger).Register(router, authHandler.RequireUser)
	return &testApp{db: db, auth: authService, router: router, logs: logs}
}

func (a *testApp) signIn(t *testing.T, locale string) string {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{
		GoogleID: locale, Email: locale + "@example.com", Name: locale,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.db.Exec(t.Context(), "UPDATE users SET locale = $1 WHERE google_id = $1", locale); err != nil {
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
	if code != "" {
		if got := decodeResponse[map[string]string](t, rec)["error"]; got != code {
			t.Fatalf("error = %q, want %q", got, code)
		}
	}
	if status == http.StatusNoContent && rec.Body.Len() != 0 {
		t.Fatalf("unexpected 204 response body: %s", rec.Body)
	}
}

func decodeResponse[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return body
}

func (a *testApp) list(t *testing.T, token string, archived bool) []Area {
	t.Helper()
	path := areasPath
	if archived {
		path += "?archived=true"
	}
	rec := a.request(t, token, http.MethodGet, path, "")
	wantResponse(t, rec, http.StatusOK, "")
	return decodeResponse[listResponse](t, rec).Areas
}

func areaBody(name, color, icon string) string {
	return fmt.Sprintf(`{"name":%q,"color":%q,"icon":%q}`, name, color, icon)
}

func (a *testApp) create(t *testing.T, token, name string) Area {
	t.Helper()
	rec := a.request(t, token, http.MethodPost, areasPath, areaBody(name, "gray", "circle"))
	wantResponse(t, rec, http.StatusCreated, "")
	return decodeResponse[Area](t, rec)
}

func (a *testApp) patch(t *testing.T, token string, area Area, body string) Area {
	t.Helper()
	rec := a.request(t, token, http.MethodPatch, areasPath+"/"+area.ID.String(), body)
	wantResponse(t, rec, http.StatusOK, "")
	return decodeResponse[Area](t, rec)
}

func wantNames(t *testing.T, areas []Area, want ...string) {
	t.Helper()
	if areas == nil {
		t.Fatal("areas is null or missing")
	}
	got := make([]string, 0, len(areas))
	for _, area := range areas {
		got = append(got, area.Name)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("names = %v, want %v", got, want)
	}
}

func areaIDs(areas []Area) []string {
	ids := make([]string, 0, len(areas))
	for _, area := range areas {
		ids = append(ids, area.ID.String())
	}
	return ids
}

func TestDefaults(t *testing.T) {
	a := newTestApp(t)
	id := a.signIn(t, "id")
	en := a.signIn(t, "en")
	wantNames(t, a.list(t, id, true))

	first := a.list(t, id, false)
	wantNames(t, first, "Kuliah", "Karier", "Kesehatan", "Keuangan", "Organisasi", "Hobi", "Relasi")
	wantNames(t, a.list(t, en, false), "Study", "Career", "Health", "Finance", "Organization", "Hobbies", "Relationships")
	if again := a.list(t, id, false); !slices.Equal(again, first) {
		t.Fatalf("second list differs: %v", again)
	}

	for _, area := range first {
		a.patch(t, id, area, `{"archived":true}`)
	}
	wantNames(t, a.list(t, id, false))
	wantNames(t, a.list(t, id, true), "Relasi", "Hobi", "Organisasi", "Keuangan", "Kesehatan", "Karier", "Kuliah")
	wantResponse(t, a.request(t, id, http.MethodPut, orderPath, `{"ids":[]}`), 204, "")
}

func TestConcurrentDefaults(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "id")
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			<-start
			responses <- a.request(t, token, http.MethodGet, areasPath, "")
		}()
	}
	close(start)
	first, second := <-responses, <-responses
	wantResponse(t, first, http.StatusOK, "")
	wantResponse(t, second, http.StatusOK, "")
	one := decodeResponse[listResponse](t, first).Areas
	two := decodeResponse[listResponse](t, second).Areas
	wantNames(t, one, "Kuliah", "Karier", "Kesehatan", "Keuangan", "Organisasi", "Hobi", "Relasi")
	if !slices.Equal(one, two) {
		t.Fatalf("concurrent requests returned different defaults: %v and %v", one, two)
	}
	var count int
	if err := a.db.QueryRow(t.Context(), "SELECT count(*) FROM areas").Scan(&count); err != nil || count != 7 {
		t.Fatalf("area count = %d, want 7, error = %v", count, err)
	}
}

func TestCreateValidation(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "id")
	valid := areaBody("Area", "gray", "circle")
	tests := []struct {
		name, body, code string
		status           int
	}{
		{"malformed", `{"name":`, "invalid_json", 400},
		{"unknown", `{"name":"A","color":"gray","icon":"circle","userId":"other"}`, "invalid_json", 400},
		{"type", `{"name":123}`, "invalid_json", 400},
		{"null", `{"name":null}`, "invalid_json", 400},
		{"trailing", valid + "{}", "invalid_json", 400},
		{"oversize", valid + strings.Repeat(" ", 64*1024), "invalid_json", 400},
		{"empty name", areaBody("", "gray", "circle"), "invalid_name", 422},
		{"blank name", areaBody("  ", "gray", "circle"), "invalid_name", 422},
		{"long ASCII name", areaBody(strings.Repeat("a", 51), "gray", "circle"), "invalid_name", 422},
		{"long Unicode name", areaBody(strings.Repeat("猫", 51), "gray", "circle"), "invalid_name", 422},
		{"control in name", `{"name":"A\u0000B","color":"gray","icon":"circle"}`, "invalid_name", 422},
		{"control at edge", areaBody("A\t", "gray", "circle"), "invalid_name", 422},
		{"unsupported color", areaBody("A", "#eeeeee", "circle"), "invalid_color", 422},
		{"unsupported icon", areaBody("A", "gray", "https://example.com/icon"), "invalid_icon", 422},
		{"missing name", `{"color":"gray","icon":"circle"}`, "invalid_name", 422},
		{"missing color", `{"name":"A","icon":"circle"}`, "invalid_color", 422},
		{"missing icon", `{"name":"A","color":"gray"}`, "invalid_icon", 422},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantResponse(t, a.request(t, token, http.MethodPost, areasPath, tt.body), tt.status, tt.code)
		})
	}

	name := strings.Repeat("猫", 50)
	area := a.create(t, token, "  "+name+"  ")
	if area.Name != name || !area.ID.Valid || area.Color != "gray" || area.Icon != "circle" || area.ArchivedAt != nil {
		t.Fatalf("created area = %+v", area)
	}
	a.create(t, token, "Personal")
	wantResponse(t, a.request(t, token, http.MethodPost, areasPath, areaBody(" personal ", "red", "wallet")), 409, "name_taken")
	wantNames(t, a.list(t, token, false), name, "Personal")
}

type storedState struct {
	position  int32
	createdAt time.Time
	updatedAt time.Time
}

func (a *testApp) state(t *testing.T, area Area) storedState {
	t.Helper()
	var state storedState
	err := a.db.QueryRow(t.Context(), "SELECT position, created_at, updated_at FROM areas WHERE id = $1", area.ID).
		Scan(&state.position, &state.createdAt, &state.updatedAt)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func TestPatchAndRestore(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "id")
	first := a.create(t, token, "First")
	second := a.create(t, token, "Second")
	path := areasPath + "/" + first.ID.String()

	for _, field := range []string{"name", "color", "icon", "archived"} {
		wantResponse(t, a.request(t, token, http.MethodPatch, path, fmt.Sprintf(`{%q:null}`, field)), 400, "invalid_json")
	}
	for _, tt := range []struct{ body, code string }{
		{`{"name":"","archived":true}`, "invalid_name"},
		{`{"color":"white","archived":true}`, "invalid_color"},
		{`{"icon":"unknown","archived":true}`, "invalid_icon"},
	} {
		wantResponse(t, a.request(t, token, http.MethodPatch, path, tt.body), 422, tt.code)
	}
	wantResponse(t, a.request(t, token, http.MethodPatch, path, `{"name":"SECOND","icon":"wallet"}`), 409, "name_taken")
	wantNames(t, a.list(t, token, false), first.Name, second.Name)
	wantNames(t, a.list(t, token, true))

	renamed := a.patch(t, token, first, `{"name":"  Revised  "}`)
	if renamed.Name != "Revised" || renamed.Color != first.Color || renamed.Icon != first.Icon || renamed.ArchivedAt != nil {
		t.Fatalf("renamed area = %+v", renamed)
	}
	archived := a.patch(t, token, first, `{"color":"red","icon":"wallet","archived":true}`)
	if archived.Name != renamed.Name || archived.Color != "red" || archived.Icon != "wallet" || archived.ArchivedAt == nil {
		t.Fatalf("archived area = %+v", archived)
	}
	state := a.state(t, first)
	if again := a.patch(t, token, first, `{"archived":true}`); again.ArchivedAt == nil ||
		!again.ArchivedAt.Equal(*archived.ArchivedAt) || a.state(t, first) != state {
		t.Fatal("archiving twice changed the stored state")
	}

	replacement := a.create(t, token, "revised")
	wantResponse(t, a.request(t, token, http.MethodPatch, path, `{"archived":false,"color":"purple"}`), 409, "name_taken")
	if got := a.list(t, token, true); len(got) != 1 || got[0].Color != "red" || a.state(t, first) != state {
		t.Fatalf("failed restore changed the archived area: %v", got)
	}
	restored := a.patch(t, token, first, `{"name":"Restored","archived":false}`)
	if restored.ArchivedAt != nil || restored.Color != "red" || restored.Icon != "wallet" {
		t.Fatalf("restored area = %+v", restored)
	}
	wantNames(t, a.list(t, token, false), second.Name, replacement.Name, "Restored")
	state = a.state(t, first)
	for _, body := range []string{`{"archived":false}`, `{}`} {
		if again := a.patch(t, token, first, body); again != restored || a.state(t, first) != state {
			t.Fatalf("no-op patch %s changed the stored state", body)
		}
	}
}

func orderBody(t *testing.T, ids ...string) string {
	t.Helper()
	body, err := json.Marshal(map[string][]string{"ids": ids})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func TestOrderAndIsolation(t *testing.T) {
	a := newTestApp(t)
	owner := a.signIn(t, "id")
	other := a.signIn(t, "en")
	one := a.create(t, owner, "One")
	two := a.create(t, owner, "Two")
	foreign := a.create(t, other, "One")
	archived := a.create(t, owner, "Old")
	a.patch(t, owner, archived, `{"archived":true}`)

	wantResponse(t, a.request(t, owner, http.MethodPut, orderPath, orderBody(t, two.ID.String(), one.ID.String())), 204, "")
	wantNames(t, a.list(t, owner, false), "Two", "One")
	if a.state(t, two).position != 1 || a.state(t, one).position != 2 {
		t.Fatal("positions were not updated")
	}
	state := a.state(t, one)
	for _, tt := range []struct {
		name string
		ids  []string
	}{
		{"missing", []string{one.ID.String()}},
		{"duplicate", []string{one.ID.String(), strings.ToUpper(one.ID.String())}},
		{"foreign", []string{one.ID.String(), foreign.ID.String()}},
		{"archived", []string{one.ID.String(), archived.ID.String()}},
		{"unknown", []string{one.ID.String(), missingID}},
		{"malformed", []string{one.ID.String(), "bad-id"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			wantResponse(t, a.request(t, owner, http.MethodPut, orderPath, orderBody(t, tt.ids...)), 409, "order_outdated")
			wantNames(t, a.list(t, owner, false), "Two", "One")
			if a.state(t, one) != state {
				t.Fatal("outdated order changed the stored state")
			}
		})
	}
	for _, body := range []string{`{}`, `{"ids":null}`, `{"ids":[null]}`, `{"ids":"not an array"}`} {
		wantResponse(t, a.request(t, owner, http.MethodPut, orderPath, body), 400, "invalid_json")
	}

	wantNames(t, a.list(t, other, false), "One")
	wantNames(t, a.list(t, other, true))
	wantNames(t, a.list(t, owner, true), "Old")
	for _, id := range []string{one.ID.String(), archived.ID.String(), missingID, "bad-id"} {
		wantResponse(t, a.request(t, other, http.MethodPatch, areasPath+"/"+id, `{"name":"Changed","archived":false}`), 404, "not_found")
	}
	wantResponse(t, a.request(t, other, http.MethodPut, orderPath, orderBody(t, one.ID.String())), 409, "order_outdated")
	if got := areaIDs(a.list(t, other, false)); !slices.Equal(got, []string{foreign.ID.String()}) {
		t.Fatalf("second user's area IDs = %v", got)
	}
	wantNames(t, a.list(t, owner, false), "Two", "One")
	wantNames(t, a.list(t, owner, true), "Old")
}

func TestConcurrentCreateAndOrder(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "id")
	one := a.create(t, token, "One")
	two := a.create(t, token, "Two")
	order := orderBody(t, two.ID.String(), one.ID.String())
	start := make(chan struct{})
	created := make(chan *httptest.ResponseRecorder, 1)
	ordered := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		<-start
		created <- a.request(t, token, http.MethodPost, areasPath, areaBody("Three", "gray", "circle"))
	}()
	go func() {
		<-start
		ordered <- a.request(t, token, http.MethodPut, orderPath, order)
	}()
	close(start)
	wantResponse(t, <-created, 201, "")
	rec := <-ordered
	final := a.list(t, token, false)
	if rec.Code == http.StatusNoContent {
		wantNames(t, final, "Two", "One", "Three")
	} else {
		wantResponse(t, rec, 409, "order_outdated")
		wantNames(t, final, "One", "Two", "Three")
	}
}

func TestAreasRequireSession(t *testing.T) {
	a := newTestApp(t)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, areasPath},
		{http.MethodGet, areasPath + "?archived=true"},
		{http.MethodPost, areasPath},
		{http.MethodPatch, areasPath + "/" + missingID},
		{http.MethodPut, orderPath},
	} {
		wantResponse(t, a.request(t, "", route.method, route.path, "{}"), 401, "unauthenticated")
	}
}

func TestUnexpectedAreaErrorDoesNotExposeContent(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "id")
	_, err := a.db.Exec(t.Context(), "ALTER TABLE areas ADD CHECK (name <> 'private-area-marker')")
	if err != nil {
		t.Fatal(err)
	}
	rec := a.request(t, token, http.MethodPost, areasPath, areaBody("private-area-marker", "gray", "circle"))
	wantResponse(t, rec, 500, "internal")
	if logs := a.logs.String(); !strings.Contains(logs, "23514") || strings.Contains(logs, "private-area-marker") {
		t.Fatalf("expected only safe database diagnostics, got: %s", logs)
	}
}
