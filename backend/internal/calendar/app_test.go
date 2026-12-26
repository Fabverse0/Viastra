package calendar

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

const eventsPath = "/api/calendar/events"

type testApp struct {
	pool    *pgxpool.Pool
	router  chi.Router
	auth    *auth.Service
	queries *queryCounter
	now     time.Time
}

// newApp starts at Tuesday, January 5, 2027 at 10:00 in Jakarta, the zone of new users.
func newApp(t *testing.T) *testApp {
	t.Helper()
	t.Parallel()
	pool, queries := counted(t, dbtest.New(t))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	emails := []string{"owner@example.com", "other@example.com"}
	for i := range 20 {
		emails = append(emails, fmt.Sprintf("user%d@example.com", i))
	}
	authService := auth.NewService(pool, emails)
	guard := auth.NewHandler(authService, nil, "http://localhost:5173", logger).RequireUser
	areaService := areas.NewService(pool, goals.HasOpenGoals)
	app := &testApp{
		pool: pool, router: chi.NewRouter(), auth: authService, queries: queries,
		now: time.Date(2027, 1, 5, 3, 0, 0, 0, time.UTC),
	}
	areas.NewHandler(areaService, logger).Register(app.router, guard)
	goals.NewHandler(goals.NewService(pool, areaService, tasks.CountMilestoneTasks, achievements.Sync), logger).Register(app.router, guard)
	tasks.NewHandler(tasks.NewService(pool, areaService, func() time.Time { return app.now }), logger).Register(app.router, guard)
	NewHandler(NewService(pool, areaService, authService.Location), logger).Register(app.router, guard)
	return app
}

// A queryCounter counts the statements that reach the database.
type queryCounter struct{ n atomic.Int64 }

func (c *queryCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}
func (c *queryCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func counted(t *testing.T, pool *pgxpool.Pool) (*pgxpool.Pool, *queryCounter) {
	t.Helper()
	counter := &queryCounter{}
	cfg := pool.Config()
	cfg.ConnConfig.Tracer = counter
	traced, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(traced.Close)
	return traced, counter
}

type account struct {
	*testApp
	token string
}

func (a *testApp) signIn(t *testing.T, name, zone string) account {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	user := account{a, token}
	user.moveTo(t, zone)
	return user
}

func (a account) moveTo(t *testing.T, zone string) {
	t.Helper()
	user, _, err := a.auth.Authenticate(t.Context(), a.token)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.pool.Exec(t.Context(), "UPDATE users SET time_zone = $1 WHERE id = $2", zone, user.ID); err != nil {
		t.Fatal(err)
	}
}

func (a account) send(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if a.token != "" {
		req.Header.Set("Cookie", "viastra_session="+a.token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func read[T any](t *testing.T, a account, method, path, body string) T {
	t.Helper()
	rec := a.send(t, method, path, body)
	var value T
	if rec.Code >= 300 {
		t.Fatalf("%s %s %s = %d %s", method, path, body, rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func (a account) refused(t *testing.T, status int, code, method, path, body string) {
	t.Helper()
	rec := a.send(t, method, path, body)
	if rec.Code != status || !strings.Contains(rec.Body.String(), `"error":"`+code+`"`) {
		t.Errorf("%s %s %s = %d %s, want %d %s", method, path, body, rec.Code, rec.Body, status, code)
	}
}

func (a account) add(t *testing.T, path, body string) string {
	t.Helper()
	return read[struct{ ID string }](t, a, http.MethodPost, path, body).ID
}

func (a account) area(t *testing.T, name string) string {
	t.Helper()
	return a.add(t, "/api/areas", fmt.Sprintf(`{"name":%q,"color":"blue","icon":"circle"}`, name))
}

func (a account) calendar(t *testing.T, from, to string) calendarResponse {
	t.Helper()
	return read[calendarResponse](t, a, http.MethodGet, "/api/calendar?from="+from+"&to="+to, "")
}

// when writes a timing as "date time to date time", or "date to date" for whole days.
func when(timing Timing) string {
	text := func(date string, clock *string) string {
		if clock == nil {
			return date
		}
		return date + " " + *clock
	}
	return text(timing.StartDate, timing.StartTime) + " to " + text(timing.EndDate, timing.EndTime)
}

func (a account) wantEvents(t *testing.T, from, to string, expected ...string) []eventItem {
	t.Helper()
	items := a.calendar(t, from, to).Events
	got := make([]string, 0, len(items))
	for _, item := range items {
		got = append(got, item.Title+" "+when(item.Timing))
	}
	if strings.Join(got, "\n") != strings.Join(expected, "\n") {
		t.Errorf("events from %s to %s = %q, want %q", from, to, got, expected)
	}
	return items
}

// addIn adds an event while the user is in another time zone.
func (a account) addIn(t *testing.T, zone, back, body string) string {
	t.Helper()
	a.moveTo(t, zone)
	id := a.add(t, eventsPath, body)
	a.moveTo(t, back)
	return id
}
