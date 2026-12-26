package dataimport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/calendar"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/export"
	"github.com/Fabverse0/viastra/backend/internal/goalimport"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/inbox"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/notifications"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/reviews"
	"github.com/Fabverse0/viastra/backend/internal/search"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

// testNow is 01.30 in Jakarta on 24 December, which still belongs to the 23rd.
var testNow = time.Date(2026, 12, 23, 18, 30, 0, 0, time.UTC)

type testApp struct {
	db      *pgxpool.Pool
	auth    *auth.Service
	areas   *areas.Service
	guard   func(http.Handler) http.Handler
	router  http.Handler
	service *Service
	logs    *bytes.Buffer
}

// newTestApp runs the import next to the modules that use its result.
func newTestApp(t *testing.T) *testApp {
	t.Helper()
	db := dbtest.New(t)
	logs := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(logs, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(slog.New(slog.DiscardHandler), db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	now := func() time.Time { return testNow }
	emails := []string{"owner@example.com", "other@example.com"}
	for i := range 40 {
		emails = append(emails, fmt.Sprintf("user%d@example.com", i))
	}
	authService := auth.NewService(db, emails)
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	guard := authHandler.RequireUser
	authHandler.Register(router)
	areaService := areas.NewService(db, goals.HasOpenGoals)
	areas.NewHandler(areaService, logger).Register(router, guard)
	goalService := goals.NewService(db, areaService, tasks.CountMilestoneTasks, achievements.Sync)
	goals.NewHandler(goalService, logger).Register(router, guard)
	achievementService := achievements.NewService(db, areaService, now)
	achievements.NewHandler(achievementService, logger).Register(router, guard)
	taskService := tasks.NewService(db, areaService, now)
	tasks.NewHandler(taskService, logger).Register(router, guard)
	calendarService := calendar.NewService(db, areaService, authService.Location)
	calendar.NewHandler(calendarService, logger).Register(router, guard)
	noteService := notes.NewService(db)
	notes.NewHandler(noteService, logger).Register(router, guard)
	manifestingService := manifesting.NewService(db, areaService, now)
	manifesting.NewHandler(manifestingService, logger).Register(router, guard)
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
	inbox.NewHandler(inboxService, logger).Register(router, guard)
	logService := dailylog.NewService(db, now)
	dailylog.NewHandler(logService, logger).Register(router, guard)
	timelineService := timeline.NewService(db, goalService.MilestoneGoals)
	timeline.NewHandler(timelineService, logger).Register(router, guard, func(ctx context.Context) (pgtype.UUID, string) {
		user := auth.CurrentUser(ctx)
		return user.ID, user.TimeZone
	})
	reviewService := reviews.NewService(db, now, areaService, goalService, timelineService, logService, taskService, achievementService, manifestingService)
	reviews.NewHandler(reviewService, logger).Register(router, guard)
	search.NewHandler(search.NewService(db, map[string]search.Source{
		search.TypeNote:         noteService.Search,
		search.TypeGoal:         goalService.Search,
		search.TypeMilestone:    goalService.SearchMilestones,
		search.TypeTask:         taskService.Search,
		search.TypeInboxItem:    inboxService.Search,
		search.TypeDailyLog:     logService.Search,
		search.TypeReview:       reviewService.Search,
		search.TypeAchievement:  achievementService.Search,
		search.TypeAffirmation:  manifestingService.SearchAffirmations,
		search.TypeVisionItem:   manifestingService.SearchVisionItems,
		search.TypeWishlistItem: manifestingService.SearchWishlist,
		search.TypeEvent:        calendarService.Search,
	}), logger).Register(router, guard)
	links.NewHandler(links.NewService(db, map[string]links.Lookup{
		links.TypeNote:         noteService.LookUp,
		links.TypeGoal:         goalService.LookUp,
		links.TypeMilestone:    goalService.LookUpMilestones,
		links.TypeTask:         taskService.LookUp,
		links.TypeDailyLog:     logService.LookUp,
		links.TypeReview:       reviewService.LookUp,
		links.TypeAchievement:  achievementService.LookUp,
		links.TypeVisionItem:   manifestingService.LookUpVisionItems,
		links.TypeWishlistItem: manifestingService.LookUpWishlist,
		links.TypeEvent:        calendarService.LookUp,
	}), logger).Register(router, guard)
	notifications.NewHandler(notifications.NewService(db), logger).Register(router, guard)
	goalimport.NewHandler(goalimport.NewService(areaService), logger).Register(router, guard)
	export.NewHandler(export.NewService(db, export.Sources(goalService)), now, logger).Register(router, guard)
	// The database gives rows the real time, and a file with rows from the future is refused.
	service := NewService(areaService, Targets(), time.Now)
	NewHandler(service, logger).Register(router, guard)
	return &testApp{db: db, auth: authService, areas: areaService, guard: guard, router: router, service: service, logs: logs}
}

// notRestored lists the tables that neither count as data nor come from a file. They
// belong to this server and to the sessions on it.
var notRestored = map[string]bool{
	"sessions": true, "integrations": true, "obsidian_settings": true, "push_subscriptions": true, "notification_deliveries": true, "github_counts": true,
	"ai_tokens": true, "ai_token_areas": true, "ai_proposals": true, "ai_activity": true,
}

// importing replaces the import by one with other targets or limits.
func (a account) importing(targets []Target, change func(h *Handler)) account {
	app := *a.testApp
	handler := NewHandler(NewService(a.areas, targets, time.Now), slog.New(slog.NewTextHandler(a.logs, nil)))
	if change != nil {
		change(handler)
	}
	router := chi.NewRouter()
	handler.Register(router, a.guard)
	app.router = router
	return account{testApp: &app, name: a.name, token: a.token, user: a.user}
}

// writing returns the targets with a write added after the first n.
func writing(n int, write archive.Write) []Target {
	return slices.Insert(Targets(), n, func(pgtype.UUID, *archive.Reader) archive.Write { return write })
}

type account struct {
	*testApp
	name  string
	token string
	user  pgtype.UUID
}

func (a *testApp) signIn(t *testing.T, name string) account {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: "google-" + name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := a.auth.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return account{testApp: a, name: name, token: token, user: user.ID}
}

func (a *testApp) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (a account) send(t *testing.T, method, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewReader(body))
	req.Header.Set("Cookie", "viastra_session="+a.token)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func (a account) get(t *testing.T, path string) string {
	t.Helper()
	rec := a.send(t, http.MethodGet, path, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

// export returns the zip and the data.json inside it.
func (a account) export(t *testing.T) (zipped []byte, data string) {
	t.Helper()
	rec := a.send(t, http.MethodGet, "/api/export", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("export = %d %s", rec.Code, rec.Body)
	}
	zipped = rec.Body.Bytes()
	reader, err := zip.NewReader(bytes.NewReader(zipped), int64(len(zipped)))
	if err != nil {
		t.Fatal(err)
	}
	file, err := reader.Open("data.json")
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(file)
	if err := errors.Join(err, file.Close()); err != nil {
		t.Fatal(err)
	}
	return zipped, string(text)
}

func (a account) restore(t *testing.T, body []byte) Result {
	t.Helper()
	rec := a.send(t, http.MethodPost, "/api/import?dryRun=false", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("import = %d %s", rec.Code, rec.Body)
	}
	var result Result
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

// wantRefused also checks that nothing was written.
func (a account) wantRefused(t *testing.T, body []byte, status int, code string) invalidResponse {
	t.Helper()
	before := a.dump(t)
	rec := a.send(t, http.MethodPost, "/api/import?dryRun=false", body)
	var response invalidResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("body %.200q: %v", rec.Body, err)
	}
	if rec.Code != status || response.Error != code {
		t.Errorf("import = %d %.500s, want %d %s", rec.Code, rec.Body, status, code)
	}
	if after := a.dump(t); after != before {
		t.Errorf("a refused import changed the account\nbefore: %s\nafter: %s", before, after)
	}
	return response
}

// userTables returns every table with a user_id.
func (a *testApp) userTables(t *testing.T) []string {
	t.Helper()
	var tables []string
	if err := a.db.QueryRow(t.Context(), `
		SELECT array_agg(c.relname::text ORDER BY c.relname)
		FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'user_id'
		WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind IN ('r', 'p')`).Scan(&tables); err != nil {
		t.Fatal(err)
	}
	return tables
}

// dump returns every stored value of the user, including those that no export has.
// Events get their rank instead of a number that all users share.
func (a account) dump(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, table := range append(a.userTables(t), "users") {
		if notRestored[table] {
			continue
		}
		// The database computes search vectors from the other columns, IDs in links included.
		row, owner, order := "to_jsonb(t) - 'user_id' - 'search'", "user_id", "(to_jsonb(t) - 'user_id')::text"
		switch table {
		case "users":
			row, owner = "to_jsonb(t) - '{id,google_id,email,name,created_at,updated_at}'::text[]", "id"
		case "timeline_events":
			row, order = "jsonb_set("+row+", '{event_order}', to_jsonb(rank() OVER (ORDER BY event_order)))", "event_order"
		case "links":
			order = "source_type, source_id, position"
		default:
			if strings.Contains(" areas goals milestones goal_progress_entries achievements affirmations vision_items wishlist_items tasks calendar_events notes inbox_items daily_logs reviews github_repos coding_days ", " "+table+" ") {
				order = "id"
			}
		}
		var text string
		query := fmt.Sprintf("SELECT COALESCE(string_agg(r::text, E'\n'), '') FROM (SELECT %s AS r FROM %s t WHERE %s = $1 ORDER BY %s) rows",
			row, table, owner, order)
		if err := a.db.QueryRow(t.Context(), query, a.user).Scan(&text); err != nil {
			t.Fatalf("%s: %v", table, err)
		}
		b.WriteString("== " + table + "\n" + text + "\n")
	}
	return b.String()
}

var uuidPattern = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// original gives a text of an imported account the IDs of the file again. Every
// new ID differs from the old one in the same bits.
func original(t *testing.T, text, newID, oldID string) string {
	t.Helper()
	bits := func(id string) []byte {
		raw, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	mask := bits(newID)
	for i, b := range bits(oldID) {
		mask[i] ^= b
	}
	return uuidPattern.ReplaceAllStringFunc(text, func(id string) string {
		var raw pgtype.UUID
		for i, b := range bits(id) {
			raw.Bytes[i] = b ^ mask[i]
		}
		raw.Valid = true
		return raw.String()
	})
}

// goalID returns the new ID of the seeded goal.
func (a account) goalID(t *testing.T) string {
	t.Helper()
	var id string
	if err := a.db.QueryRow(t.Context(), "SELECT id::text FROM goals WHERE user_id = $1 AND title = 'Lari 500 km'", a.user).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// wantSame compares line by line, because the texts are long.
func wantSame(t *testing.T, name, got, want string) {
	t.Helper()
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := range max(len(gotLines), len(wantLines)) {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			t.Errorf("%s, line %d =\n%s\nwant\n%s", name, i+1, g, w)
			return
		}
	}
}
