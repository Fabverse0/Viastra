package achievements_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goalimport"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

const (
	path      = "/api/achievements"
	missingID = "00000000-0000-0000-0000-000000000001"
)

type app struct {
	db     *pgxpool.Pool
	router http.Handler
	auth   *auth.Service
	now    time.Time // Only for the achievements module. Zero means the real time.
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
	goalimport.NewHandler(goalimport.NewService(areaService), logger).Register(router, requireUser)
	now := func() time.Time {
		if a.now.IsZero() {
			return time.Now()
		}
		return a.now
	}
	achievements.NewHandler(achievements.NewService(db, areaService, now), logger).Register(router, requireUser)
	return a
}

// A person is a signed-in user with one area.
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
	p.area = p.addArea(t, "Area")
	return p
}

func (a *app) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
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
		t.Fatalf("%s %s %s: status = %d, want %d, body = %s", method, path, body, rec.Code, status, rec.Body)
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

func (p *person) addArea(t *testing.T, name string) string {
	t.Helper()
	return p.create(t, "/api/areas", `{"name":"`+name+`","color":"blue","icon":"circle"}`)
}

func (p *person) addGoal(t *testing.T, title string) string {
	t.Helper()
	return "/api/goals/" + p.create(t, "/api/goals", `{"areaId":"`+p.area+`","title":"`+title+
		`","startDate":"2026-01-01","endDate":"2026-12-31","progressType":"manual"}`)
}

func (p *person) addMilestone(t *testing.T, goalPath, body string) string {
	t.Helper()
	return "/api/milestones/" + p.create(t, goalPath+"/milestones", body)
}

func (p *person) patch(t *testing.T, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	return p.send(t, http.MethodPatch, path, body, 200)
}

func (p *person) edit(t *testing.T, id pgtype.UUID, body string) achievements.Achievement {
	t.Helper()
	return decode[achievements.Achievement](t, p.patch(t, path+"/"+id.String(), body))
}

func (p *person) list(t *testing.T, query string) achievements.Page {
	t.Helper()
	page := decode[achievements.Page](t, p.send(t, http.MethodGet, path+query, "", 200))
	if page.Achievements == nil {
		t.Fatal("achievements must be an array")
	}
	return page
}

func (p *person) only(t *testing.T) achievements.Achievement {
	t.Helper()
	page := p.list(t, "")
	if len(page.Achievements) != 1 {
		t.Fatalf("achievements = %+v, want one", page.Achievements)
	}
	return page.Achievements[0]
}

func (p *person) wantTitles(t *testing.T, query string, want ...string) {
	t.Helper()
	got := make([]string, 0, len(want))
	for _, achievement := range p.list(t, query).Achievements {
		got = append(got, achievement.Title)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s: titles = %q, want %q", query, got, want)
	}
}

func completionDay(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	at := decode[struct{ CompletedAt time.Time }](t, rec).CompletedAt
	if at.IsZero() {
		t.Fatal("missing completion time")
	}
	// Jakarta is seven hours ahead of UTC, and its day starts at 03.00.
	return at.UTC().Add(4 * time.Hour).Format(time.DateOnly)
}

func lastPart(path string) string { return path[strings.LastIndex(path, "/")+1:] }
