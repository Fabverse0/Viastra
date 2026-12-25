package summaries_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/inbox"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/reviews"
	"github.com/Fabverse0/viastra/backend/internal/summaries"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

// Wednesday 23 December 2026, 06.30 in Jakarta.
var morning = instant("2026-12-22T23:30:00Z")

func instant(value string) time.Time {
	at, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return at
}

type testApp struct {
	pool    *pgxpool.Pool
	auth    *auth.Service
	service *summaries.Service
	http    http.Handler
	now     time.Time
}

func newApp(t *testing.T) *testApp {
	t.Helper()
	pool := dbtest.New(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, pool, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	a := &testApp{pool: pool, auth: auth.NewService(pool, []string{"owner@example.com", "other@example.com"}), http: router, now: morning}
	now := func() time.Time { return a.now }
	authHandler := auth.NewHandler(a.auth, nil, baseURL, logger)
	areaService := areas.NewService(pool, goals.HasOpenGoals)
	goalService := goals.NewService(pool, areaService, tasks.CountMilestoneTasks, achievements.Sync)
	taskService := tasks.NewService(pool, areaService, now)
	manifestingService := manifesting.NewService(pool, areaService, now)
	reviewService := reviews.NewService(pool, now, areaService, goalService, timeline.NewService(pool, goalService.MilestoneGoals), dailylog.NewService(pool, now),
		taskService, achievements.NewService(pool, areaService, now), manifestingService)
	a.service = summaries.NewService(taskService, goalService, inbox.NewService(pool, nil, nil), manifestingService, reviewService)
	summaries.NewHandler(a.service, now, logger).Register(router, authHandler.RequireUser)
	goals.NewHandler(goalService, logger).Register(router, authHandler.RequireUser)
	manifesting.NewHandler(manifestingService, logger).Register(router, authHandler.RequireUser)
	reviews.NewHandler(reviewService, logger).Register(router, authHandler.RequireUser)
	return a
}

func (a *testApp) signIn(t *testing.T, name string) (auth.User, string) {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := a.auth.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return user, token
}

func (a *testApp) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (a *testApp) insert(t *testing.T, sql string, args ...any) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	if err := a.pool.QueryRow(t.Context(), sql+" RETURNING id", args...).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (a *testApp) dueTask(t *testing.T, user auth.User, title, due string) pgtype.UUID {
	t.Helper()
	return a.insert(t, "INSERT INTO tasks (user_id, title, due_date) VALUES ($1, $2, $3::text::date)", user.ID, title, due)
}

func (a *testApp) dailyTask(t *testing.T, user auth.User, title, start string) pgtype.UUID {
	t.Helper()
	return a.insert(t, `INSERT INTO tasks (user_id, title, recurrence_rule, recurrence_start)
		VALUES ($1, $2, 'FREQ=DAILY', $3::text::date)`, user.ID, title, start)
}

func (a *testApp) occurrence(t *testing.T, user auth.User, task pgtype.UUID, date, status string) {
	t.Helper()
	a.exec(t, `INSERT INTO task_occurrences (user_id, task_id, occurrence_date, status, completed_at)
		VALUES ($1, $2, $3::text::date, $4::text, CASE WHEN $4::text = 'done' THEN now() END)`, user.ID, task, date, status)
}

func (a *testApp) focus(t *testing.T, user auth.User, date string, ids ...pgtype.UUID) {
	t.Helper()
	for i, id := range ids {
		a.exec(t, "INSERT INTO daily_focus (user_id, focus_date, position, task_id) VALUES ($1, $2::text::date, $3, $4)",
			user.ID, date, i+1, id)
	}
}

func (a *testApp) area(t *testing.T, user auth.User, name string) pgtype.UUID {
	t.Helper()
	return a.insert(t, "INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, $2, 'blue', 'test', 1)", user.ID, name)
}

func (a *testApp) goal(t *testing.T, user auth.User, area pgtype.UUID, title, end, status string, progress int) pgtype.UUID {
	t.Helper()
	return a.insert(t, `INSERT INTO goals (user_id, area_id, title, start_date, end_date, status, progress_type, manual_progress)
		VALUES ($1, $2, $3, '2026-01-01', $4::text::date, $5, 'manual', $6)`, user.ID, area, title, end, status, progress)
}

func (a *testApp) event(t *testing.T, user auth.User, entity, kind, at, title string) {
	t.Helper()
	a.exec(t, `INSERT INTO timeline_events (user_id, entity_type, event_type, occurred_at, entity_id, payload)
		VALUES ($1, $2, $3, $4, uuidv7(), jsonb_build_object('title', $5::text))`, user.ID, entity, kind, instant(at), title)
}

func (a *testApp) morning(t *testing.T, user auth.User, at time.Time) summaries.Morning {
	t.Helper()
	summary, err := a.service.Morning(t.Context(), user, at)
	if err != nil {
		t.Fatal(err)
	}
	return summary
}

func (a *testApp) weekly(t *testing.T, user auth.User, at time.Time) summaries.Weekly {
	t.Helper()
	summary, err := a.service.Weekly(t.Context(), user, at)
	if err != nil {
		t.Fatal(err)
	}
	return summary
}

func (a *testApp) get(t *testing.T, token, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Cookie", "viastra_session="+token)
	}
	rec := httptest.NewRecorder()
	a.http.ServeHTTP(rec, req)
	return rec
}

func (a *testApp) getJSON(t *testing.T, token, path string) map[string]any {
	t.Helper()
	rec := a.get(t, token, path)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d, body = %s", path, rec.Code, rec.Body)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func titles(list []tasks.PlanTask) []string {
	result := []string{}
	for _, task := range list {
		result = append(result, task.Title)
	}
	return result
}

func wantMessage(t *testing.T, got summaries.Message, title, body, short string) {
	t.Helper()
	if got.Title != title {
		t.Errorf("title = %q, want %q", got.Title, title)
	}
	if got.Body != body {
		t.Errorf("body =\n%s\n--- want ---\n%s", got.Body, body)
	}
	if got.Short != short {
		t.Errorf("short = %q, want %q", got.Short, short)
	}
}

// fullDay gives the user one of everything a morning summary shows, and things it
// must leave out.
func fullDay(t *testing.T, a *testApp, user auth.User) {
	t.Helper()
	report := a.dueTask(t, user, "Tulis laporan", "2026-12-23")
	run := a.dailyTask(t, user, "Lari pagi", "2026-12-01")
	a.occurrence(t, user, run, "2026-12-23", "done")
	a.focus(t, user, "2026-12-23", report, run)
	a.dueTask(t, user, "Bayar kos", "2026-12-23")
	a.dailyTask(t, user, "Baca 10 halaman", "2026-12-01")
	a.dueTask(t, user, "Kirim berkas", "2026-12-20")
	a.dueTask(t, user, "Besok", "2026-12-24")
	completed := a.dueTask(t, user, "Sudah beres", "2026-12-23")
	a.exec(t, "UPDATE tasks SET completed_at = $2 WHERE id = $1", completed, morning.Add(-time.Hour))
	archived := a.dueTask(t, user, "Diarsipkan", "2026-12-23")
	a.exec(t, "UPDATE tasks SET archived_at = now() WHERE id = $1", archived)

	area := a.area(t, user, "Kesehatan")
	a.goal(t, user, area, "Dua minggu lagi", "2027-01-06", "active", 0)
	a.goal(t, user, area, "Lari 500 km", "2026-12-31", "active", 60)
	a.goal(t, user, area, "Ditunda", "2026-12-25", "paused", 10)
	a.goal(t, user, area, "Terlalu jauh", "2027-01-07", "active", 10)
	a.goal(t, user, area, "Lewat kemarin", "2026-12-22", "active", 10)
	gone := a.goal(t, user, area, "Goal diarsipkan", "2026-12-25", "active", 10)
	a.exec(t, "UPDATE goals SET archived_at = now() WHERE id = $1", gone)

	a.exec(t, `INSERT INTO inbox_items (user_id, content, archived_at)
		VALUES ($1, 'a', NULL), ($1, 'b', NULL), ($1, 'c', NULL), ($1, 'archived', now())`, user.ID)
	a.exec(t, `INSERT INTO inbox_items (user_id, content, result_type, result_id, processed_at)
		VALUES ($1, 'sorted', 'note', uuidv7(), now())`, user.ID)

	a.exec(t, `INSERT INTO affirmations (user_id, content, created_at, archived_at)
		VALUES ($1, 'Saya cukup.', '2026-12-01', NULL), ($1, 'Lebih baru', '2026-12-10', NULL),
		       ($1, 'Lama tapi diarsipkan', '2026-11-01', now())`, user.ID)
}

func TestMorning(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	fullDay(t, a, user)

	got := a.morning(t, user, morning)
	if got.Empty || got.Data.Date != "2026-12-23" || got.Data.InboxPending != 3 {
		t.Errorf("empty = %v, date = %q, inbox = %d", got.Empty, got.Data.Date, got.Data.InboxPending)
	}
	if focus := titles(got.Data.Focus); !slices.Equal(focus, []string{"Tulis laporan", "Lari pagi"}) {
		t.Errorf("focus = %v", focus)
	} else if got.Data.Focus[0].Status != "open" || got.Data.Focus[1].Status != "done" {
		t.Errorf("focus = %+v", got.Data.Focus)
	}
	if list := titles(got.Data.Tasks); !slices.Equal(list, []string{"Bayar kos", "Baca 10 halaman"}) {
		t.Errorf("tasks = %v", list)
	}
	if list := titles(got.Data.Overdue); !slices.Equal(list, []string{"Kirim berkas"}) {
		t.Errorf("overdue = %v", list)
	}
	wantMessage(t, got.Message, "Rangkuman pagi: Rabu, 23 Desember", `Fokus hari ini
1. Tulis laporan
2. Lari pagi (selesai)

Tugas lain (2)
• Bayar kos
• Baca 10 halaman

Terlambat (1)
• Kirim berkas (sejak 20 Des)

Tenggat goal dalam 14 hari
• Lari 500 km: 31 Des, 60%
• Dua minggu lagi: 6 Jan, 0%

Inbox belum dipilah: 3

Afirmasi hari ini
Saya cukup.`, "Hari ini: 2 fokus, 2 tugas lain, 1 terlambat. Fokus pertama: Tulis laporan")

	user.Locale = "en"
	wantMessage(t, a.morning(t, user, morning).Message, "Morning summary: Wednesday, 23 December", `Today's focus
1. Tulis laporan
2. Lari pagi (done)

Other tasks (2)
• Bayar kos
• Baca 10 halaman

Overdue (1)
• Kirim berkas (since 20 Dec)

Goals due within 14 days
• Lari 500 km: 31 Dec, 60%
• Dua minggu lagi: 6 Jan, 0%

Inbox to sort: 3

Today's affirmation
Saya cukup.`, "Today: 2 focus items, 2 other tasks, 1 overdue. First focus: Tulis laporan")
}

func TestMorningWithoutFocus(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	a.dueTask(t, user, "Bayar kos", "2026-12-23")

	got := a.morning(t, user, morning)
	wantMessage(t, got.Message, "Rangkuman pagi: Rabu, 23 Desember", `Fokus belum dipilih.

Tugas hari ini (1)
• Bayar kos`, "Hari ini: 1 tugas.")

	user.Locale = "en"
	if short := a.morning(t, user, morning).Short; short != "Today: 1 task." {
		t.Errorf("short = %q", short)
	}
}

func TestMorningDayBoundary(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	a.dueTask(t, user, "Untuk Selasa", "2026-12-22")

	// 02.59 and 03.00 on Wednesday in Jakarta.
	before := a.morning(t, user, instant("2026-12-22T19:59:59Z"))
	if before.Data.Date != "2026-12-22" || len(before.Data.Tasks) != 1 || len(before.Data.Overdue) != 0 {
		t.Errorf("before 03.00 = %+v", before.Data)
	}
	after := a.morning(t, user, instant("2026-12-22T20:00:00Z"))
	if after.Data.Date != "2026-12-23" || len(after.Data.Tasks) != 0 || len(after.Data.Overdue) != 1 {
		t.Errorf("after 03.00 = %+v", after.Data)
	}

	// The same instant is still Tuesday afternoon in New York.
	user.TimeZone = "America/New_York"
	if got := a.morning(t, user, instant("2026-12-22T20:00:00Z")); got.Data.Date != "2026-12-22" || len(got.Data.Tasks) != 1 {
		t.Errorf("New York = %+v", got.Data)
	}
}

func TestMorningOccurrenceStates(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	skipped := a.dailyTask(t, user, "Dilewati", "2026-12-23")
	reopened := a.dailyTask(t, user, "Dibuka lagi", "2026-12-23")
	done := a.dailyTask(t, user, "Selesai", "2026-12-23")
	a.dailyTask(t, user, "Belum disentuh", "2026-12-23")
	// Missed yesterday, which a recurring task never carries over.
	a.dailyTask(t, user, "Terlewat kemarin", "2026-12-01")
	a.occurrence(t, user, skipped, "2026-12-23", "skipped")
	a.occurrence(t, user, reopened, "2026-12-23", "open")
	a.occurrence(t, user, done, "2026-12-23", "done")

	got := a.morning(t, user, morning)
	if list := titles(got.Data.Tasks); !slices.Equal(list, []string{"Dibuka lagi", "Belum disentuh", "Terlewat kemarin"}) {
		t.Errorf("tasks = %v", list)
	}
	if len(got.Data.Overdue) != 0 {
		t.Errorf("overdue = %v", titles(got.Data.Overdue))
	}

	a.focus(t, user, "2026-12-23", skipped)
	got = a.morning(t, user, morning)
	if len(got.Data.Focus) != 1 || got.Data.Focus[0].Status != "skipped" || !strings.Contains(got.Body, "1. Dilewati (dilewati)") {
		t.Errorf("focus = %+v, body = %s", got.Data.Focus, got.Body)
	}
	if strings.Contains(got.Short, "Dilewati") {
		t.Errorf("short points at a skipped focus: %q", got.Short)
	}
}

// A focused task is listed once, whichever list it would otherwise be in.
func TestMorningFocusedTasksAreListedOnce(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	late := a.dueTask(t, user, "Terlambat", "2026-12-20")
	daily := a.dailyTask(t, user, "Harian", "2026-12-01")
	done := a.dueTask(t, user, "Sudah selesai", "2026-12-23")
	a.exec(t, "UPDATE tasks SET completed_at = $2 WHERE id = $1", done, morning.Add(-time.Hour))
	a.focus(t, user, "2026-12-23", late, daily, done)

	got := a.morning(t, user, morning)
	if len(got.Data.Tasks) != 0 || len(got.Data.Overdue) != 0 {
		t.Errorf("tasks = %v, overdue = %v", titles(got.Data.Tasks), titles(got.Data.Overdue))
	}
	var statuses []string
	for _, task := range got.Data.Focus {
		statuses = append(statuses, task.Status)
	}
	if !slices.Equal(statuses, []string{"open", "open", "done"}) {
		t.Errorf("statuses = %v", statuses)
	}
}

func TestMorningEmptyIgnoresArchivedAndOtherUsers(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	other, _ := a.signIn(t, "other")
	fullDay(t, a, other)
	fullDay(t, a, user)
	a.exec(t, "UPDATE tasks SET archived_at = now() WHERE user_id = $1", user.ID)
	a.exec(t, "UPDATE goals SET archived_at = now() WHERE user_id = $1", user.ID)
	a.exec(t, "UPDATE inbox_items SET archived_at = now() WHERE user_id = $1", user.ID)
	a.exec(t, "UPDATE affirmations SET archived_at = now() WHERE user_id = $1", user.ID)

	got := a.morning(t, user, morning)
	if !got.Empty {
		t.Errorf("not empty: %+v", got.Data)
	}
	wantMessage(t, got.Message, "Rangkuman pagi: Rabu, 23 Desember",
		"Tidak ada tugas yang masih terbuka hari ini.", "Tidak ada tugas yang masih terbuka hari ini.")
	encoded, err := json.Marshal(got.Data)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"focus":[]`, `"tasks":[]`, `"overdue":[]`, `"goals":[]`, `"affirmation":null`} {
		if !strings.Contains(string(encoded), field) {
			t.Errorf("data = %s, want %s", encoded, field)
		}
	}
}

func TestMorningWithOnlyInboxOrAffirmation(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	a.exec(t, "INSERT INTO affirmations (user_id, content) VALUES ($1, 'Saya cukup.')", user.ID)
	got := a.morning(t, user, morning)
	if got.Empty || got.Short != "Saya cukup." {
		t.Errorf("empty = %v, short = %q", got.Empty, got.Short)
	}
	a.exec(t, "INSERT INTO inbox_items (user_id, content) VALUES ($1, 'a')", user.ID)
	got = a.morning(t, user, morning)
	if got.Short != "Tidak ada tugas yang masih terbuka hari ini. Inbox belum dipilah: 1" {
		t.Errorf("short = %q", got.Short)
	}
}

// Saying that there are no tasks would be wrong once all of them are done.
func TestMorningWhenEverythingIsDone(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	done := a.dueTask(t, user, "Bayar kos", "2026-12-23")
	a.exec(t, "UPDATE tasks SET completed_at = $2 WHERE id = $1", done, morning.Add(-time.Hour))
	for locale, want := range map[string]string{
		"id": "Tidak ada tugas yang masih terbuka hari ini.", "en": "No open tasks today.",
	} {
		user.Locale = locale
		if got := a.morning(t, user, morning); !got.Empty || got.Body != want || got.Short != want {
			t.Errorf("empty = %v, body = %q, short = %q", got.Empty, got.Body, got.Short)
		}
	}
}

func TestMorningWithOnlyAGoal(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	area := a.area(t, user, "Kesehatan")
	a.goal(t, user, area, "Besok", "2026-12-24", "active", 10)
	a.goal(t, user, area, "Hari terakhir", "2026-12-23", "active", 60)
	a.exec(t, "INSERT INTO inbox_items (user_id, content) VALUES ($1, 'a')", user.ID)

	got := a.morning(t, user, morning)
	if got.Empty || len(got.Data.Goals) != 2 || got.Data.Goals[0].Title != "Hari terakhir" {
		t.Errorf("empty = %v, goals = %+v", got.Empty, got.Data.Goals)
	}
	if want := "Tidak ada tugas yang masih terbuka hari ini. Tenggat goal terdekat: Hari terakhir (23 Des)"; got.Short != want {
		t.Errorf("short = %q, want %q", got.Short, want)
	}
	user.Locale = "en"
	if short := a.morning(t, user, morning).Short; short != "No open tasks today. Next goal deadline: Hari terakhir (23 Dec)" {
		t.Errorf("short = %q", short)
	}
}

func TestMorningAffirmationLength(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	id := a.insert(t, "INSERT INTO affirmations (user_id, content) VALUES ($1, $2)", user.ID, strings.Repeat("a", 500))
	got := a.morning(t, user, morning)
	if body := lines(t, got.Message); body[len(body)-1] != strings.Repeat("a", 500) {
		t.Errorf("an affirmation that fits was changed: %q", body[len(body)-1])
	}
	if want := strings.Repeat("a", 179) + "…"; got.Short != want {
		t.Errorf("short = %q", got.Short)
	}
	a.exec(t, "UPDATE affirmations SET content = $2 WHERE id = $1", id, strings.Repeat("a", 501))
	if body := lines(t, a.morning(t, user, morning).Message); body[len(body)-1] != strings.Repeat("a", 499)+"…" {
		t.Errorf("affirmation = %q", body[len(body)-1])
	}
}

// Text of only characters that are taken out must not leave a blank line or an
// empty notification.
func TestMorningInvisibleText(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	a.exec(t, "INSERT INTO affirmations (user_id, content) VALUES ($1, $2)", user.ID, "\ufeff\u202e")
	const nothing = "Tidak ada tugas yang masih terbuka hari ini."
	if got := a.morning(t, user, morning); got.Body != nothing || got.Short != nothing {
		t.Errorf("body = %q, short = %q", got.Body, got.Short)
	}
	a.dueTask(t, user, "\u202e", "2026-12-23")
	if got := a.morning(t, user, morning); !strings.HasSuffix(got.Body, "\n• (tanpa judul)") {
		t.Errorf("body = %q", got.Body)
	}
}

func TestMorningAffirmationMatchesTheApp(t *testing.T) {
	a := newApp(t)
	user, token := a.signIn(t, "owner")
	a.exec(t, `INSERT INTO affirmations (user_id, content, created_at, last_shown_at)
		VALUES ($1, 'Kemarin', '2026-12-01', '2026-12-22T00:00:00Z'),
		       ($1, 'Paling lama menunggu', '2026-12-02', '2026-12-20T00:00:00Z'),
		       ($1, 'Baru dibuat', '2026-12-22T01:00:00Z', NULL)`, user.ID)

	peeked := a.morning(t, user, morning).Data.Affirmation
	if peeked == nil || peeked.Content != "Paling lama menunggu" {
		t.Fatalf("affirmation = %+v", peeked)
	}
	// Added after the summary, so it waits at the back.
	a.exec(t, "INSERT INTO affirmations (user_id, content, created_at) VALUES ($1, 'Menyusul', $2)", user.ID, morning)
	app := a.getJSON(t, token, "/api/affirmations/today")
	if shown := app["affirmation"].(map[string]any)["content"]; shown != peeked.Content {
		t.Errorf("app shows %q, summary %q", shown, peeked.Content)
	}
	// Once the app has shown it, the summary keeps to it for the rest of the day.
	if again := a.morning(t, user, morning.Add(20*time.Hour)).Data.Affirmation; again == nil || again.Content != peeked.Content {
		t.Errorf("later that day = %+v", again)
	}
	if next := a.morning(t, user, morning.Add(24*time.Hour)).Data.Affirmation; next == nil || next.Content != "Kemarin" {
		t.Errorf("next day = %+v", next)
	}
}

// lines returns a message's lines and checks what every message must satisfy.
func lines(t *testing.T, message summaries.Message) []string {
	t.Helper()
	for _, part := range []string{message.Title, message.Body, message.Short} {
		if !utf8.ValidString(part) {
			t.Errorf("invalid UTF-8: %q", part)
		}
		if strings.ContainsFunc(part, func(r rune) bool {
			return (unicode.IsControl(r) && r != '\n') || r == '\u2028' || r == '\u2029' || r == '\u202e' || r == '\u2066'
		}) {
			t.Errorf("control characters in %q", part)
		}
	}
	if strings.Contains(message.Title, "\n") || strings.Contains(message.Short, "\n") {
		t.Errorf("title and short must be one line: %q, %q", message.Title, message.Short)
	}
	if units := len(utf16.Encode([]rune(message.Title + "\n\n" + message.Body))); units > 4096 {
		t.Errorf("message has %d units", units)
	}
	if units := len(utf16.Encode([]rune(message.Short))); units > 180 {
		t.Errorf("short has %d units", units)
	}
	return strings.Split(message.Body, "\n")
}

func TestMorningMessyAndLongText(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	const family = "\U0001F468\u200d\U0001F469\u200d\U0001F467" // Eight UTF-16 units, one character.
	messy := a.dueTask(t, user, "  Satu\r\ndua\ttiga\x01empat\u2028lima\u202eenam  ", "2026-12-23")
	long := a.dueTask(t, user, strings.Repeat("a", 95)+strings.Repeat(family, 20), "2026-12-23")
	third := a.dueTask(t, user, strings.Repeat("\U0001F642", 200), "2026-12-23")
	a.focus(t, user, "2026-12-23", messy, long, third)
	for range 7 {
		a.dueTask(t, user, strings.Repeat("\U0001F642", 200), "2026-12-23")
		a.dueTask(t, user, strings.Repeat("w", 200), "2026-12-01")
	}
	area := a.area(t, user, "Kesehatan")
	for range 7 {
		a.goal(t, user, area, strings.Repeat("\U0001F642", 200), "2026-12-31", "active", 100)
	}
	a.exec(t, "INSERT INTO affirmations (user_id, content) VALUES ($1, $2)",
		user.ID, "Baris satu\n\nBaris dua "+strings.Repeat("\U0001F642", 480))

	got := a.morning(t, user, morning)
	body := lines(t, got.Message)
	for _, want := range []string{
		"1. Satu dua tiga empat limaenam",     // A direction control leaves no space.
		"2. " + strings.Repeat("a", 95) + "…", // The emoji would not fit, so none of it stays.
		"3. " + strings.Repeat("\U0001F642", 49) + "…",
		"Tugas lain (7)",
		"Terlambat (7)",
		"dan 2 lagi",
	} {
		if !slices.Contains(body, want) {
			t.Errorf("no line %q in\n%s", want, got.Body)
		}
	}
	if last := body[len(body)-1]; !strings.HasPrefix(last, "Baris satu Baris dua \U0001F642") || !strings.HasSuffix(last, "\U0001F642…") {
		t.Errorf("affirmation = %q", last)
	}
	// Data keeps what was stored. Only the text is tidied.
	if got.Data.Focus[0].Title != "  Satu\r\ndua\ttiga\x01empat\u2028lima\u202eenam  " || len(got.Data.Tasks) != 7 {
		t.Errorf("data = %+v", got.Data.Focus[0])
	}
}

// fullWeek is the week of Monday 14 December 2026.
func fullWeek(t *testing.T, a *testApp, user auth.User) {
	t.Helper()
	a.event(t, user, "task", "task.completed", "2026-12-14T05:00:00Z", "Satu")
	a.event(t, user, "task", "task.completed", "2026-12-18T05:00:00Z", "Dua")
	a.event(t, user, "milestone", "milestone.completed", "2026-12-15T05:00:00Z", "Selesai MVP")
	a.event(t, user, "goal", "goal.completed", "2026-12-16T05:00:00Z", "Goal A")
	a.event(t, user, "note", "note.created", "2026-12-17T05:00:00Z", "Catatan")
	run := a.dailyTask(t, user, "Lari", "2026-12-14")
	for _, date := range []string{"2026-12-14", "2026-12-15", "2026-12-16", "2026-12-17", "2026-12-18"} {
		a.occurrence(t, user, run, date, "done")
	}
	a.occurrence(t, user, run, "2026-12-19", "skipped")
	a.exec(t, `INSERT INTO daily_logs (user_id, log_date, mood) VALUES
		($1, '2026-12-14', 3), ($1, '2026-12-15', 4), ($1, '2026-12-16', 4), ($1, '2026-12-17', 4), ($1, '2026-12-18', 4)`, user.ID)
	a.exec(t, `INSERT INTO achievements (user_id, source, title, achieved_on) VALUES ($1, 'manual', 'Juara lomba', '2026-12-18')`, user.ID)
	a.exec(t, `INSERT INTO wishlist_items (user_id, title, fulfilled_at) VALUES ($1, 'Keyboard', '2026-12-19T05:00:00Z')`, user.ID)
	area := a.area(t, user, "Karier")
	a.goal(t, user, area, "Lari 500 km", "2027-12-31", "active", 60)
	a.goal(t, user, area, "Ditunda", "2027-12-31", "paused", 10)
}

func TestWeekly(t *testing.T) {
	a := newApp(t)
	user, token := a.signIn(t, "owner")
	fullWeek(t, a, user)

	got := a.weekly(t, user, morning)
	if got.Empty || got.Data.ReviewCompleted || got.Data.PeriodStart != "2026-12-14" || got.Data.PeriodEnd != "2026-12-20" {
		t.Errorf("empty = %v, data = %+v", got.Empty, got.Data)
	}
	wantMessage(t, got.Message, "Rangkuman mingguan: 14 Des sampai 20 Des", `Tugas selesai: 2
Konsistensi tugas berulang: 5 dari 6 (83%)
Mood tercatat: 5 dari 7 hari, rata-rata 3,8 dari 5
Catatan baru: 1

Goal selesai (1)
• Goal A

Milestone selesai (1)
• Selesai MVP

Pencapaian (1)
• Juara lomba

Wishlist terwujud (1)
• Keyboard

Progres goal saat ini
• Lari 500 km: 60%

Review mingguan belum selesai. Kalau sempat, tulis di Viastra.`,
		"Minggu lalu: 2 tugas selesai, 1 milestone selesai, 1 goal selesai. Review mingguan menunggu diisi.")

	// The numbers are those of the week's review.
	encoded, err := json.Marshal(got.Data.Summary)
	if err != nil {
		t.Fatal(err)
	}
	var summary any
	if err := json.Unmarshal(encoded, &summary); err != nil {
		t.Fatal(err)
	}
	if review := a.getJSON(t, token, "/api/reviews/weekly/2026-12-14")["summary"]; !reflect.DeepEqual(summary, review) {
		t.Errorf("summary = %v\nreview  = %v", summary, review)
	}

	user.Locale = "en"
	wantMessage(t, a.weekly(t, user, morning).Message, "Weekly summary: 14 Dec to 20 Dec", `Tasks completed: 2
Recurring task consistency: 5 of 6 (83%)
Mood logged: 5 of 7 days, average 3.8 of 5
New notes: 1

Goals completed (1)
• Goal A

Milestones completed (1)
• Selesai MVP

Achievements (1)
• Juara lomba

Wishes fulfilled (1)
• Keyboard

Goal progress now
• Lari 500 km: 60%

The weekly review is not finished yet. Write it in Viastra when you can.`,
		"Last week: 2 tasks completed, 1 milestone completed, 1 goal completed. The weekly review is waiting.")

	a.exec(t, `INSERT INTO reviews (user_id, kind, period_start, completed_at) VALUES ($1, 'weekly', '2026-12-14', now())`, user.ID)
	user.Locale = "id"
	done := a.weekly(t, user, morning)
	if !done.Data.ReviewCompleted || !strings.HasSuffix(done.Body, "\n\nReview mingguan sudah selesai.") ||
		done.Short != "Minggu lalu: 2 tugas selesai, 1 milestone selesai, 1 goal selesai." {
		t.Errorf("completed = %v, short = %q, body = %s", done.Data.ReviewCompleted, done.Short, done.Body)
	}
}

func TestWeeklyListsTheRest(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	for range 23 {
		a.event(t, user, "goal", "goal.completed", "2026-12-16T05:00:00Z", strings.Repeat("\U0001F642", 200))
		a.event(t, user, "milestone", "milestone.completed", "2026-12-16T05:00:00Z", strings.Repeat("\U0001F642", 200))
		a.exec(t, `INSERT INTO achievements (user_id, source, title, achieved_on) VALUES ($1, 'manual', $2, '2026-12-18')`,
			user.ID, strings.Repeat("\U0001F642", 200))
		a.exec(t, `INSERT INTO wishlist_items (user_id, title, fulfilled_at) VALUES ($1, $2, '2026-12-19T05:00:00Z')`,
			user.ID, strings.Repeat("\U0001F642", 200))
	}
	area := a.area(t, user, "Kesehatan")
	for range 23 {
		a.goal(t, user, area, strings.Repeat("\U0001F642", 200), "2027-12-31", "active", 100)
	}

	got := a.weekly(t, user, morning)
	body := lines(t, got.Message)
	more := 0
	for _, line := range body {
		if line == "dan 18 lagi" {
			more++
		}
	}
	// Goals, milestones, achievements, wishes and goal progress.
	if more != 5 || !slices.Contains(body, "Goal selesai (23)") || !slices.Contains(body, "Pencapaian (23)") {
		t.Errorf("%d rest lines in\n%s", more, got.Body)
	}
}

func TestWeeklyBoundaries(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	// Sunday 20 December at 23.00 and Monday 21 December at 03.00 in Jakarta.
	a.event(t, user, "task", "task.completed", "2026-12-20T16:00:00Z", "Minggu malam")
	a.event(t, user, "task", "task.completed", "2026-12-20T20:00:00Z", "Senin dini hari")

	tests := []struct {
		zone, at, from, to string
		done               int64
	}{
		{"Asia/Jakarta", "2026-12-20T19:59:59Z", "2026-12-07", "2026-12-13", 0},
		{"Asia/Jakarta", "2026-12-20T20:00:00Z", "2026-12-14", "2026-12-20", 1},
		// Monday 02.59 and 03.00 in New York, where both events fell on Sunday.
		{"America/New_York", "2026-12-21T07:59:59Z", "2026-12-07", "2026-12-13", 0},
		{"America/New_York", "2026-12-21T08:00:00Z", "2026-12-14", "2026-12-20", 2},
		{"Asia/Jakarta", "2027-01-04T00:00:00Z", "2026-12-28", "2027-01-03", 0},
		// 1 January belongs to the week that has not finished yet.
		{"Asia/Jakarta", "2027-01-01T05:00:00Z", "2026-12-21", "2026-12-27", 1},
	}
	for _, test := range tests {
		user.TimeZone = test.zone
		got := a.weekly(t, user, instant(test.at))
		if got.Data.PeriodStart != test.from || got.Data.PeriodEnd != test.to || got.Data.Summary.Activity.TasksCompleted != test.done {
			t.Errorf("%s at %s = %s to %s with %d done, want %s to %s with %d", test.zone, test.at,
				got.Data.PeriodStart, got.Data.PeriodEnd, got.Data.Summary.Activity.TasksCompleted, test.from, test.to, test.done)
		}
	}
	user.TimeZone = "Asia/Jakarta"
	if title := a.weekly(t, user, instant("2027-01-04T00:00:00Z")).Title; title != "Rangkuman mingguan: 28 Des sampai 3 Jan" {
		t.Errorf("title = %q", title)
	}
}

func TestWeeklyEmpty(t *testing.T) {
	a := newApp(t)
	user, _ := a.signIn(t, "owner")
	other, _ := a.signIn(t, "other")
	fullWeek(t, a, other)
	// Scheduled all week and never done. There is still nothing to report.
	a.dailyTask(t, user, "Lari", "2026-12-14")
	// Archived records do not count.
	a.exec(t, `INSERT INTO achievements (user_id, source, title, achieved_on, archived_at)
		VALUES ($1, 'manual', 'Diarsipkan', '2026-12-18', now())`, user.ID)

	got := a.weekly(t, user, morning)
	if !got.Empty {
		t.Errorf("not empty: %+v", got.Data.Summary)
	}
	wantMessage(t, got.Message, "Rangkuman mingguan: 14 Des sampai 20 Des", `Tidak ada yang bisa dirangkum dari minggu lalu.

Review mingguan belum selesai. Kalau sempat, tulis di Viastra.`,
		"Tidak ada yang bisa dirangkum dari minggu lalu. Review mingguan menunggu diisi.")
}

// Each of these alone is worth a message, and the notification has to say it even
// when the review is done and there is nothing else to mention.
func TestWeeklyWithOnlyOneThing(t *testing.T) {
	tests := []struct {
		name   string
		record func(*testing.T, *testApp, auth.User)
		id, en string
	}{
		{"mood", func(t *testing.T, a *testApp, user auth.User) {
			a.exec(t, "INSERT INTO daily_logs (user_id, log_date, mood) VALUES ($1, '2026-12-14', 3)", user.ID)
		}, "mood tercatat 1 hari", "mood logged on 1 day"},
		// Checked off in a later week, so that week has the event and this one has the day.
		{"recurring task", func(t *testing.T, a *testApp, user auth.User) {
			run := a.dailyTask(t, user, "Lari", "2026-12-16")
			a.occurrence(t, user, run, "2026-12-16", "done")
			a.event(t, user, "task", "task.completed", "2026-12-21T05:00:00Z", "Lari")
		}, "1 dari 5 tugas berulang selesai", "1 of 5 recurring tasks completed"},
		{"achievement", func(t *testing.T, a *testApp, user auth.User) {
			a.exec(t, `INSERT INTO achievements (user_id, source, title, achieved_on) VALUES ($1, 'manual', 'Juara', '2026-12-18')`, user.ID)
		}, "1 pencapaian", "1 achievement"},
		{"wish", func(t *testing.T, a *testApp, user auth.User) {
			a.exec(t, `INSERT INTO wishlist_items (user_id, title, fulfilled_at) VALUES ($1, 'Keyboard', '2026-12-19T05:00:00Z')`, user.ID)
		}, "1 wishlist terwujud", "1 wish fulfilled"},
		{"note", func(t *testing.T, a *testApp, user auth.User) {
			a.event(t, user, "note", "note.created", "2026-12-17T05:00:00Z", "Catatan")
		}, "1 catatan baru", "1 new note"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			a := newApp(t)
			user, _ := a.signIn(t, "owner")
			test.record(t, a, user)
			got := a.weekly(t, user, morning)
			if got.Empty || got.Short != "Minggu lalu: "+test.id+". Review mingguan menunggu diisi." {
				t.Errorf("empty = %v, short = %q", got.Empty, got.Short)
			}
			a.exec(t, `INSERT INTO reviews (user_id, kind, period_start, completed_at) VALUES ($1, 'weekly', '2026-12-14', now())`, user.ID)
			user.Locale = "en"
			if short := a.weekly(t, user, morning).Short; short != "Last week: "+test.en+"." {
				t.Errorf("short = %q", short)
			}
		})
	}
}

// Completing a goal also makes an achievement of it. The message names it once.
func TestWeeklyNamesACompletedGoalOnce(t *testing.T) {
	a := newApp(t)
	user, token := a.signIn(t, "owner")
	goal := a.goal(t, user, a.area(t, user, "Karier"), "Rilis Viastra", "2027-12-31", "active", 100)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPatch, "/api/goals/"+goal.String(), strings.NewReader(`{"status":"completed"}`))
	req.Header.Set("Cookie", "viastra_session="+token)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	a.http.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH = %d, body = %s", rec.Code, rec.Body)
	}

	var completed goals.Goal
	if err := json.Unmarshal(rec.Body.Bytes(), &completed); err != nil || completed.CompletedAt == nil {
		t.Fatalf("missing completion time: %s (%v)", rec.Body, err)
	}
	nextWeek := completed.CompletedAt.AddDate(0, 0, 7)
	got := a.weekly(t, user, nextWeek)
	if got.Data.Summary.Achievements.Count != 1 {
		t.Fatalf("achievements = %+v, want the automatic one", got.Data.Summary.Achievements)
	}
	if strings.Count(got.Body, "Rilis Viastra") != 1 || !strings.Contains(got.Body, "Goal selesai (1)\n• Rilis Viastra") {
		t.Errorf("body = %s", got.Body)
	}
	if got.Short != "Minggu lalu: 1 goal selesai. Review mingguan menunggu diisi." {
		t.Errorf("short = %q", got.Short)
	}

	a.exec(t, `INSERT INTO achievements (user_id, source, title, achieved_on)
		SELECT user_id, 'manual', 'Juara lomba', achieved_on FROM achievements`)
	got = a.weekly(t, user, nextWeek)
	if !strings.Contains(got.Body, "Pencapaian (1)\n• Juara lomba") || got.Short != "Minggu lalu: 1 goal selesai, 1 pencapaian. Review mingguan menunggu diisi." {
		t.Errorf("short = %q, body = %s", got.Short, got.Body)
	}
}

// Notes, daily logs and reviews may hold links and are private writing. If a
// summary ever shows their text, links have to appear as their labels and the
// U+0004 that strip_link_markers adds must not leave the database.
func TestSummariesLeaveOutWriting(t *testing.T) {
	a := newApp(t)
	user, token := a.signIn(t, "owner")
	written := "rahasia [[goal:01900000-0000-7000-8000-000000000001|rahasia]] \x04"
	a.dueTask(t, user, "Bayar kos", "2026-12-23")
	a.exec(t, "INSERT INTO notes (user_id, title, body) VALUES ($1, 'Catatan', $2)", user.ID, written)
	a.exec(t, `INSERT INTO daily_logs (user_id, log_date, mood, note, gratitude)
		VALUES ($1, '2026-12-15', 3, $2, $2), ($1, '2026-12-23', 3, $2, $2)`, user.ID, written)
	a.exec(t, `INSERT INTO reviews (user_id, kind, period_start, content, next_focus)
		VALUES ($1, 'weekly', '2026-12-14', $2, $2), ($1, 'weekly', '2026-12-21', $2, $2)`, user.ID, written)

	for _, path := range []string{"/api/summaries/morning", "/api/summaries/weekly"} {
		rec := a.get(t, token, path)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, body = %s", path, rec.Code, rec.Body)
		}
		for _, leaked := range []string{"rahasia", "[[", `\u0004`} {
			if strings.Contains(rec.Body.String(), leaked) {
				t.Errorf("GET %s holds %q: %s", path, leaked, rec.Body)
			}
		}
	}
}

func TestEndpoints(t *testing.T) {
	a := newApp(t)
	user, token := a.signIn(t, "owner")
	fullDay(t, a, user)
	for _, path := range []string{"/api/summaries/morning", "/api/summaries/weekly"} {
		if rec := a.get(t, "", path); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s without a session = %d", path, rec.Code)
		}
	}
	got := a.getJSON(t, token, "/api/summaries/morning")
	data, _ := got["data"].(map[string]any)
	if got["empty"] != false || got["title"] != "Rangkuman pagi: Rabu, 23 Desember" || got["short"] == "" || got["body"] == "" ||
		data["date"] != "2026-12-23" || data["inboxPending"] != float64(3) {
		t.Errorf("morning = %v", got)
	}
	got = a.getJSON(t, token, "/api/summaries/weekly")
	data, _ = got["data"].(map[string]any)
	if got["empty"] != true || data["periodStart"] != "2026-12-14" || data["reviewCompleted"] != false || data["summary"] == nil {
		t.Errorf("weekly = %v", got)
	}
}

func TestReadingWritesNothing(t *testing.T) {
	a := newApp(t)
	user, token := a.signIn(t, "owner")
	other, _ := a.signIn(t, "other") // No areas yet, and reading must not add the default ones.
	fullDay(t, a, user)
	fullWeek(t, a, user)

	before := a.snapshot(t)
	for _, reader := range []auth.User{user, other} {
		a.morning(t, reader, morning)
		a.weekly(t, reader, morning)
	}
	a.getJSON(t, token, "/api/summaries/morning")
	a.getJSON(t, token, "/api/summaries/weekly")
	if after := a.snapshot(t); !reflect.DeepEqual(before, after) {
		for table := range after {
			if after[table] != before[table] {
				t.Errorf("table %s changed", table)
			}
		}
	}
}

// snapshot describes every row of every table. xmin changes even when a row is
// rewritten with the values it had.
func (a *testApp) snapshot(t *testing.T) map[string]string {
	t.Helper()
	rows, err := a.pool.Query(t.Context(), "SELECT tablename FROM pg_tables WHERE schemaname = current_schema()")
	if err != nil {
		t.Fatal(err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(names) < 10 {
		t.Fatalf("tables = %v, error = %v", names, err)
	}
	tables := make(map[string]string, len(names))
	for _, name := range names {
		var content string
		sql := "SELECT COALESCE(string_agg(r.xmin::text || r::text, ';' ORDER BY r::text), '') FROM " +
			pgx.Identifier{name}.Sanitize() + " AS r"
		if err := a.pool.QueryRow(t.Context(), sql).Scan(&content); err != nil {
			t.Fatal(err)
		}
		tables[name] = content
	}
	return tables
}

// failing stands in for every module. The one named by at returns an error.
type failing struct{ at string }

var errModule = errors.New("module failed")

func (f failing) err(module string) error {
	if f.at == module {
		return errModule
	}
	return nil
}

func (f failing) PlanDay(context.Context, auth.User, time.Time) (tasks.DayPlan, error) {
	return tasks.DayPlan{}, f.err("tasks")
}

func (f failing) ListOverlapping(context.Context, pgtype.UUID, time.Time, time.Time) (goals.PeriodGoals, error) {
	return goals.PeriodGoals{}, f.err("goals")
}

func (f failing) CountPending(context.Context, pgtype.UUID) (int64, error) {
	return 0, f.err("inbox")
}

func (f failing) PeekAffirmation(context.Context, auth.User, time.Time) (*manifesting.Affirmation, error) {
	return nil, f.err("manifesting")
}

func (f failing) ReadWeek(context.Context, auth.User, time.Time, time.Time) (reviews.Detail, error) {
	return reviews.Detail{}, f.err("reviews")
}

// A summary that silently lacks a part would be taken for the truth.
func TestModuleErrorsAreReported(t *testing.T) {
	user := auth.User{TimeZone: "Asia/Jakarta"}
	service := func(at string) *summaries.Service {
		f := failing{at}
		return summaries.NewService(f, f, f, f, f)
	}
	for _, module := range []string{"tasks", "goals", "inbox", "manifesting"} {
		if _, err := service(module).Morning(t.Context(), user, morning); !errors.Is(err, errModule) {
			t.Errorf("Morning() with a failing %s module: error = %v", module, err)
		}
	}
	if _, err := service("reviews").Weekly(t.Context(), user, morning); !errors.Is(err, errModule) {
		t.Errorf("Weekly() error = %v", err)
	}
	if _, err := service("").Morning(t.Context(), user, morning); err != nil {
		t.Errorf("Morning() error = %v", err)
	}
}
