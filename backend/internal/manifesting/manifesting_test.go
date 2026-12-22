package manifesting_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

const missingID = "00000000-0000-0000-0000-000000000001"

type app struct {
	db     *pgxpool.Pool
	router http.Handler
	auth   *auth.Service
	now    time.Time // Only for the manifesting module. Zero means the real time.
}

func newApp(t *testing.T) *app {
	t.Helper()
	t.Parallel() // Every test has its own schema.
	db := dbtest.New(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{db: db, router: router, auth: auth.NewService(db, []string{"owner@example.com", "other@example.com"})}
	requireUser := auth.NewHandler(a.auth, nil, baseURL, logger).RequireUser
	areaService := areas.NewService(db, goals.HasOpenGoals)
	areas.NewHandler(areaService, logger).Register(router, requireUser)
	goals.NewHandler(goals.NewService(db, areaService, tasks.CountMilestoneTasks, achievements.Sync), logger).Register(router, requireUser)
	now := func() time.Time {
		if a.now.IsZero() {
			return time.Now()
		}
		return a.now
	}
	manifesting.NewHandler(manifesting.NewService(db, areaService, now), logger).Register(router, requireUser)
	return a
}

// A person is a signed-in user with one area. The default time zone is Asia/Jakarta.
type person struct {
	*app
	token, name, area string
}

func (a *app) signIn(t *testing.T, name string) *person {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	p := &person{app: a, token: token, name: name}
	p.area = p.create(t, "/api/areas", `{"name":"Area","color":"blue","icon":"circle"}`)
	return p
}

func (a *app) count(t *testing.T, query string) (n int) {
	t.Helper()
	if err := a.db.QueryRow(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (p *person) request(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if p.token != "" {
		req.Header.Set("Cookie", "viastra_session="+p.token)
	}
	rec := httptest.NewRecorder()
	p.router.ServeHTTP(rec, req)
	return rec
}

func (p *person) send(t *testing.T, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	rec := p.request(t, method, path, body)
	if rec.Code != status {
		t.Fatalf("%s %s %.300s: status = %d, want %d, body = %s", method, path, body, rec.Code, status, rec.Body)
	}
	return rec
}

func (p *person) refuse(t *testing.T, method, path, body string, status int, code string) {
	t.Helper()
	rec := p.send(t, method, path, body, status)
	if got := decode[map[string]string](t, rec)["error"]; got != code {
		t.Fatalf("%s %s %.300s: error = %q, want %q", method, path, body, got, code)
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) (value T) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	return value
}

func (p *person) create(t *testing.T, path, body string) string {
	t.Helper()
	return decode[struct{ ID string }](t, p.send(t, http.MethodPost, path, body, 201)).ID
}

func (p *person) patch(t *testing.T, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	return p.send(t, http.MethodPatch, path, body, 200)
}

func (p *person) addGoal(t *testing.T, title string) string {
	t.Helper()
	return p.create(t, "/api/goals", `{"areaId":"`+p.area+`","title":"`+title+
		`","startDate":"2026-01-01","endDate":"2026-12-31","progressType":"manual"}`)
}

func (p *person) setGoal(t *testing.T, id, body string) {
	t.Helper()
	p.patch(t, "/api/goals/"+id, body)
}

func TestEveryRouteNeedsASession(t *testing.T) {
	stranger := &person{app: newApp(t)}
	for _, route := range []string{
		"GET /api/affirmations", "POST /api/affirmations", "GET /api/affirmations/today",
		"GET /api/affirmations/" + missingID, "PATCH /api/affirmations/" + missingID,
		"GET /api/vision-items", "POST /api/vision-items", "PUT /api/vision-items/order",
		"GET /api/vision-items/" + missingID, "PATCH /api/vision-items/" + missingID,
		"GET /api/wishlist", "POST /api/wishlist", "GET /api/wishlist/" + missingID,
		"PATCH /api/wishlist/" + missingID, "POST /api/wishlist/" + missingID + "/promote",
	} {
		method, path, _ := strings.Cut(route, " ")
		stranger.refuse(t, method, path, `{}`, 401, "unauthenticated")
	}
}
