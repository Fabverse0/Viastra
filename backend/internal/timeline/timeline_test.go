package timeline_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/inbox"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

const timelinePath = "/api/timeline"

type app struct {
	db     *pgxpool.Pool
	router chi.Router
	auth   *auth.Service
	owner  string
}

func newApp(t *testing.T) *app {
	t.Helper()
	db := dbtest.New(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(db, []string{"owner@example.com", "other@example.com"})
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	requireUser := authHandler.RequireUser
	areaService := areas.NewService(db, goals.HasOpenGoals)
	taskService := tasks.NewService(db, areaService, time.Now)
	noteService := notes.NewService(db)
	areas.NewHandler(areaService, logger).Register(router, requireUser)
	goalService := goals.NewService(db, areaService, tasks.CountMilestoneTasks, achievements.Sync)
	goals.NewHandler(goalService, logger).Register(router, requireUser)
	achievementService := achievements.NewService(db, areaService, time.Now)
	achievements.NewHandler(achievementService, logger).Register(router, requireUser)
	tasks.NewHandler(taskService, logger).Register(router, requireUser)
	notes.NewHandler(noteService, logger).Register(router, requireUser)
	dailylog.NewHandler(dailylog.NewService(db, time.Now), logger).Register(router, requireUser)
	manifesting.NewHandler(manifesting.NewService(db, areaService, time.Now), logger).Register(router, requireUser)
	inboxService := inbox.NewService(db, map[string]inbox.CreateFunc{
		inbox.TypeTask:         taskService.CreateInTx,
		inbox.TypeNote:         noteService.CreateInTx,
		inbox.TypeAchievement:  achievementService.CreateInTx,
		inbox.TypeWishlistItem: manifesting.CreateWishlistItemInTx,
	}, func(err error) bool {
		_, invalidTask := errors.AsType[tasks.ValidationError](err)
		return invalidTask || errors.Is(err, notes.ErrInvalidInput) ||
			errors.Is(err, achievements.ErrInvalidInput) || errors.Is(err, manifesting.ErrInvalidInput)
	})
	inbox.NewHandler(inboxService, logger).Register(router, requireUser)
	timeline.NewHandler(timeline.NewService(db, goalService.MilestoneGoals), logger).Register(router, requireUser, func(ctx context.Context) (pgtype.UUID, string) {
		user := auth.CurrentUser(ctx)
		return user.ID, user.TimeZone
	})
	a := &app{db: db, router: router, auth: authService}
	a.owner = a.signIn(t, "owner")
	return a
}

func (a *app) signIn(t *testing.T, name string) string {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (a *app) request(t *testing.T, token, method, path, body string) *httptest.ResponseRecorder {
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
	var result T
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, status, rec.Body)
	}
}

func (a *app) write(t *testing.T, method, path, body string, status int) *httptest.ResponseRecorder {
	t.Helper()
	rec := a.request(t, a.owner, method, path, body)
	wantStatus(t, rec, status)
	return rec
}

func (a *app) create(t *testing.T, path, body string) string {
	t.Helper()
	return decode[struct{ ID string }](t, a.write(t, http.MethodPost, path, body, 201)).ID
}

func (a *app) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func (a *app) count(t *testing.T, query string) int {
	t.Helper()
	var n int
	if err := a.db.QueryRow(t.Context(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

type item struct {
	ID         string
	Type       string
	Source     string
	OccurredAt time.Time
	Day        string
	EntityType string
	EntityID   string
	EntityDate *string
	Title      string
	Mood       *int
	GoalID     *string
}

type page struct {
	Items      []item
	NextCursor *string
}

func (a *app) list(t *testing.T, token, query string) page {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, timelinePath+query, "")
	wantStatus(t, rec, 200)
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("personal timeline response can be cached")
	}
	got := decode[page](t, rec)
	if got.Items == nil {
		t.Fatal("expected an array of items")
	}
	return got
}

func wantTitles(t *testing.T, page page, want ...string) {
	t.Helper()
	got := make([]string, 0, len(page.Items))
	for _, entry := range page.Items {
		got = append(got, entry.Title)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("titles = %q, want %q", got, want)
	}
}

func (a *app) seed(t *testing.T, user, eventType, entityType string, entity int, entityDate *string, at time.Time, title string) {
	t.Helper()
	a.exec(t, `INSERT INTO timeline_events (user_id, occurred_at, event_type, source, entity_type, entity_id, entity_date, payload)
		SELECT id, $2, $3, 'app', $4, lpad(to_hex($5::integer), 32, '0')::uuid, $6, jsonb_build_object('title', $7::text)
		FROM users WHERE google_id = $1`, user, at, eventType, entityType, entity, entityDate, title)
}

func instant(t *testing.T, raw string) time.Time {
	t.Helper()
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t.Fatal(err)
	}
	return at
}

func TestSupersedingUsesAllDaysAndOccurrenceIdentity(t *testing.T) {
	a := newApp(t)
	first := instant(t, "2026-05-01T06:00:00Z")
	second := first.AddDate(0, 0, 1)
	yesterday, today := "2026-04-30", "2026-05-01"
	a.seed(t, "owner", "task.completed", "task", 1, nil, first, "old one-off")
	a.seed(t, "owner", "task.completed", "task", 1, &yesterday, first, "first occurrence")
	a.seed(t, "owner", "task.completed", "task", 1, &today, first, "second occurrence")
	a.seed(t, "owner", "milestone.completed", "milestone", 1, nil, first, "milestone")
	a.seed(t, "owner", "task.reopened", "task", 1, nil, second, "reopened one-off")
	a.seed(t, "owner", "task.reopened", "task", 1, &yesterday, second, "reopened occurrence")
	a.seed(t, "owner", "task.completed", "task", 1, &yesterday, second, "completed again")
	wantTitles(t, a.list(t, a.owner, "?from=2026-05-01&to=2026-05-01"), "milestone", "second occurrence")
	wantTitles(t, a.list(t, a.owner, ""), "completed again", "milestone", "second occurrence")
}

func TestSupersedingWithinOneTransaction(t *testing.T) {
	a := newApp(t)
	a.exec(t, "ALTER TABLE timeline_events ALTER COLUMN occurred_at SET DEFAULT '2026-05-01T06:00:00.123456Z'")
	var userID, entityID pgtype.UUID
	if err := a.db.QueryRow(t.Context(), "SELECT id, uuidv7() FROM users WHERE google_id = 'owner'").Scan(&userID, &entityID); err != nil {
		t.Fatal(err)
	}
	err := pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
		for _, event := range []timeline.Event{
			{Type: timeline.TaskCompleted, EntityID: entityID, Title: "first"},
			{Type: timeline.TaskReopened, EntityID: entityID, Title: "reopened"},
			{Type: timeline.TaskCompleted, EntityID: entityID, Title: "last"},
		} {
			if err := timeline.Append(t.Context(), tx, userID, event); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantTitles(t, a.list(t, a.owner, ""), "last")
}

func TestDayBounds(t *testing.T) {
	for _, tt := range []struct {
		zone, date, start, end string
	}{
		{"Asia/Jakarta", "2026-05-01", "2026-04-30T20:00:00Z", "2026-05-01T20:00:00Z"},
		// The previous day ends at the spring jump to 03:00 in New York.
		{"America/New_York", "2026-03-07", "2026-03-07T08:00:00Z", "2026-03-08T07:00:00Z"},
		// The autumn transition makes the preceding local day 25 hours long.
		{"America/New_York", "2026-10-31", "2026-10-31T07:00:00Z", "2026-11-01T08:00:00Z"},
	} {
		t.Run(tt.zone+"/"+tt.date, func(t *testing.T) {
			a := newApp(t)
			a.exec(t, "UPDATE users SET time_zone = $1 WHERE google_id = 'owner'", tt.zone)
			start, end := instant(t, tt.start), instant(t, tt.end)
			a.seed(t, "owner", "note.created", "note", 1, nil, start.Add(-time.Microsecond), "before")
			a.seed(t, "owner", "note.created", "note", 2, nil, start, "start")
			a.seed(t, "owner", "note.created", "note", 3, nil, end.Add(-time.Microsecond), "last")
			a.seed(t, "owner", "note.created", "note", 4, nil, end, "after")
			got := a.list(t, a.owner, "?from="+tt.date+"&to="+tt.date)
			wantTitles(t, got, "last", "start")
			for _, entry := range got.Items {
				if entry.Day != tt.date {
					t.Fatalf("day = %s, want %s", entry.Day, tt.date)
				}
			}
			wantTitles(t, a.list(t, a.owner, "?from="+tt.date), "after", "last", "start")
			wantTitles(t, a.list(t, a.owner, "?to="+tt.date), "last", "start", "before")
		})
	}
}

func TestPagingAndOwnership(t *testing.T) {
	a := newApp(t)
	other := a.signIn(t, "other")
	at := instant(t, "2026-05-01T06:00:00.123456Z")
	a.seed(t, "owner", "task.completed", "task", 1, nil, at, "first")
	a.seed(t, "owner", "note.created", "note", 2, nil, at, "second")
	a.seed(t, "owner", "note.created", "note", 3, nil, at, "third")
	a.seed(t, "other", "task.reopened", "task", 1, nil, at, "foreign reopen")
	a.seed(t, "other", "note.created", "note", 3, nil, at, "foreign note")
	query := url.Values{"limit": {"1"}}
	for i, title := range []string{"third", "second", "first"} {
		got := a.list(t, a.owner, "?"+query.Encode())
		wantTitles(t, got, title)
		if id := got.Items[0].ID; len(id) != 36 || id[14] != '7' || got.Items[0].Source != "app" || !got.Items[0].OccurredAt.Equal(at) {
			t.Fatalf("item metadata = %+v", got.Items[0])
		}
		if i == 2 {
			if got.NextCursor != nil {
				t.Fatal("last page has a cursor")
			}
			break
		}
		if got.NextCursor == nil {
			t.Fatal("missing next cursor")
		}
		query.Set("cursor", *got.NextCursor)
		wantTitles(t, a.list(t, other, "?"+query.Encode()))
	}
	wantTitles(t, a.list(t, other, ""), "foreign note")
}

func TestTimelineQueryErrorsAndSession(t *testing.T) {
	a := newApp(t)
	for query, code := range map[string]string{
		"?from=2026-02-29": "invalid_range", "?to=2026-5-1": "invalid_range",
		"?from=0000-01-01": "invalid_range", "?to=0000-12-31": "invalid_range",
		"?from=2026-05-02&to=2026-05-01": "invalid_range",
		"?limit=0":                       "invalid_limit", "?limit=101": "invalid_limit", "?cursor=%21": "invalid_cursor",
	} {
		rec := a.request(t, a.owner, http.MethodGet, timelinePath+query, "")
		wantStatus(t, rec, 422)
		if got := decode[map[string]string](t, rec)["error"]; got != code {
			t.Fatalf("%s: error = %s, want %s", query, got, code)
		}
	}
	rec := a.request(t, "", http.MethodGet, timelinePath+"?limit=0", "")
	wantStatus(t, rec, 401)
}

func TestAppendOnlyAndDeleteUser(t *testing.T) {
	a := newApp(t)
	a.signIn(t, "other")
	at := instant(t, "2026-05-01T06:00:00Z")
	a.seed(t, "owner", "note.created", "note", 1, nil, at, "owner")
	a.seed(t, "other", "note.created", "note", 2, nil, at, "other")
	for _, query := range []string{
		"UPDATE timeline_events SET occurred_at = occurred_at",
		"DELETE FROM timeline_events",
		"TRUNCATE timeline_events",
	} {
		_, err := a.db.Exec(t.Context(), query)
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != "55000" {
			t.Fatalf("%s: error = %v, want SQLSTATE 55000", query, err)
		}
	}
	a.exec(t, "DELETE FROM users WHERE google_id = 'owner'")
	if n := a.count(t, "SELECT count(*) FROM timeline_events WHERE payload->>'title' = 'other'"); n != 1 ||
		a.count(t, "SELECT count(*) FROM timeline_events") != 1 {
		t.Fatal("user deletion should remove only that user's events")
	}
}
