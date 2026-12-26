package export

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

type testApp struct {
	db      *pgxpool.Pool
	auth    *auth.Service
	router  http.Handler
	service *Service
	handler *Handler
	tempDir string
}

// newTestApp runs the real list of sources, followed by extra ones.
func newTestApp(t *testing.T, extra ...Source) *testApp {
	t.Helper()
	db := dbtest.New(t)
	tempDir := t.TempDir()
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, tempDir)
	}
	logger := slog.New(slog.DiscardHandler)
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(db, []string{"owner@example.com", "other@example.com"})
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	goalService := goals.NewService(db, areas.NewService(db, goals.HasOpenGoals), tasks.CountMilestoneTasks, achievements.Sync)
	service := NewService(db, append(Sources(goalService), extra...))
	// 01.30 in Jakarta on 24 December still belongs to the 23rd.
	now := func() time.Time { return time.Date(2026, 12, 23, 18, 30, 0, 0, time.UTC) }
	handler := NewHandler(service, now, logger)
	handler.Register(router, authHandler.RequireUser)
	return &testApp{db: db, auth: authService, router: router, service: service, handler: handler, tempDir: tempDir}
}

func (a *testApp) signIn(t *testing.T, name string) (string, pgtype.UUID) {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: "google-" + name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := a.auth.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return token, user.ID
}

func newRequest(t *testing.T, token, url string) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if token != "" {
		req.Header.Set("Cookie", "viastra_session="+token)
	}
	return req
}

func (a *testApp) get(t *testing.T, token string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, newRequest(t, token, exportPath))
	return rec
}

func (a *testApp) wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body %.80q is not JSON: %v", rec.Body, err)
	}
	if rec.Code != status || body["error"] != code || rec.Header().Get("Content-Disposition") != "" {
		t.Errorf("response = %d %s %v, want %d %s", rec.Code, rec.Body, rec.Header(), status, code)
	}
	a.wantNoTempFiles(t)
}

func (a *testApp) wantNoTempFiles(t *testing.T) {
	t.Helper()
	entries, err := os.ReadDir(a.tempDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) > 0 {
		t.Errorf("temporary files left behind: %v", entries)
	}
}

func (a *testApp) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

// download is an unpacked export.
type download struct {
	raw   []byte
	json  string
	data  map[string]json.RawMessage
	files map[string]string
}

func (a *testApp) download(t *testing.T, token string) download {
	t.Helper()
	rec := a.get(t, token)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	a.wantNoTempFiles(t)
	return unpack(t, rec.Body.Bytes())
}

func unpack(t *testing.T, raw []byte) download {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	d := download{raw: raw, files: map[string]string{}}
	for _, file := range reader.File {
		content, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(content)
		if err != nil {
			t.Fatal(err)
		}
		if _, twice := d.files[file.Name]; twice {
			t.Errorf("%s is in the archive twice", file.Name)
		}
		d.files[file.Name] = string(text)
	}
	d.json = d.files["data.json"]
	if err := json.Unmarshal([]byte(d.json), &d.data); err != nil {
		t.Fatalf("data.json: %v", err)
	}
	return d
}

func (d download) rows(t *testing.T, table string) []map[string]any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(d.data[table]))
	dec.UseNumber()
	var rows []map[string]any
	if err := dec.Decode(&rows); err != nil {
		t.Fatalf("%s: %v", table, err)
	}
	return rows
}

func (d download) names() []string {
	names := make([]string, 0, len(d.files))
	for name := range d.files {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

func wantText(t *testing.T, name, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s =\n%s\nwant\n%s", name, got, want)
	}
}

// seed gives the user at least one row in every table, with fixed IDs that
// start with the given digit.
func (a *testApp) seed(t *testing.T, user pgtype.UUID, digit string) {
	t.Helper()
	const at = "'2026-12-20 15:04:05.123456+00'"
	id := func(n string) string {
		return "'" + digit + "0000000-0000-7000-8000-0000000000" + n + "'"
	}
	for _, statement := range []string{
		`INSERT INTO areas (id, user_id, name, color, icon, position, created_at, updated_at, archived_at) VALUES
			(` + id("a1") + `, $1, 'Kesehatan', 'green', 'heart-pulse', 1, ` + at + `, ` + at + `, NULL),
			(` + id("a2") + `, $1, 'Old area', 'gray', 'circle', 2, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO goals (id, user_id, area_id, title, description, start_date, end_date, status, progress_type,
				target_value, unit, completed_at, created_at, updated_at, archived_at) VALUES
			(` + id("b1") + `, $1, ` + id("a1") + `, 'Lari 500 km', 'Pelan tapi *rutin*.', '2027-01-01', '2027-12-31', 'active', 'target',
				500, 'km', NULL, ` + at + `, ` + at + `, NULL),
			(` + id("b2") + `, $1, ` + id("a2") + `, 'Old goal', '', '2026-01-01', '2026-12-31', 'completed', 'auto',
				NULL, '', ` + at + `, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO milestones (id, user_id, goal_id, title, due_date, position, celebrate, completed_at, created_at, updated_at, archived_at) VALUES
			(` + id("c1") + `, $1, ` + id("b1") + `, 'First 100 km', '2027-03-31', 1, true, ` + at + `, ` + at + `, ` + at + `, NULL),
			(` + id("c2") + `, $1, ` + id("b1") + `, 'Dropped', NULL, 2, false, NULL, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO goal_progress_entries (id, user_id, goal_id, value, note, entry_date, created_at, updated_at, archived_at) VALUES
			(` + id("d1") + `, $1, ` + id("b1") + `, 12.50, E'Pagi\n\nHujan', '2027-01-05', ` + at + `, ` + at + `, NULL),
			(` + id("d2") + `, $1, ` + id("b1") + `, 999999999999.99, '', '2027-01-06', ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO achievements (id, user_id, source, goal_id, milestone_id, area_id, title, description, achieved_on, evidence,
				in_cv, in_portfolio, linkedin_posted_on, title_edited, withdrawn_at, created_at, updated_at, archived_at) VALUES
			(` + id("51") + `, $1, 'auto', ` + id("b1") + `, ` + id("c1") + `, ` + id("a1") + `, '100 km pertama', '', '2026-12-20', '[]',
				false, false, NULL, true, NULL, ` + at + `, ` + at + `, NULL),
			(` + id("52") + `, $1, 'manual', NULL, NULL, NULL, 'Juara lomba', 'Lomba *kota*.', '2026-12-19',
				'[{"label": "Foto [asli]", "url": "https://example.com/a?b=<c>&copy;=1"}]', true, true, '2026-12-20', false, NULL, ` + at + `, ` + at + `, NULL),
			(` + id("53") + `, $1, 'auto', ` + id("b1") + `, NULL, NULL, 'Withdrawn', '', '2026-12-18', '[]',
				false, false, NULL, false, ` + at + `, ` + at + `, ` + at + `, NULL),
			(` + id("54") + `, $1, 'auto', ` + id("b2") + `, NULL, ` + id("a2") + `, 'Old goal', '', '2026-12-20', '[]',
				false, false, NULL, false, NULL, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO affirmations (id, user_id, content, last_shown_at, created_at, updated_at, archived_at) VALUES
			(` + id("41") + `, $1, E'Aku tenang.\n\nAku *cukup*.', ` + at + `, ` + at + `, ` + at + `, NULL),
			(` + id("42") + `, $1, 'Old affirmation', ` + at + `, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO vision_items (id, user_id, area_id, title, description, image_url, position, created_at, updated_at, archived_at) VALUES
			(` + id("43") + `, $1, ` + id("a1") + `, 'Rumah [impian]', 'Dekat *laut*.', 'https://example.com/a.jpg?w=1&copy=2', 1, ` + at + `, ` + at + `, NULL),
			(` + id("44") + `, $1, NULL, 'Old vision', '', NULL, 1, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO wishlist_items (id, user_id, title, description, url, estimated_price, reward_goal_id, promoted_goal_id,
				fulfilled_at, created_at, updated_at, archived_at) VALUES
			(` + id("45") + `, $1, 'Jam lari', 'Yang *ringan*.', 'https://example.com/jam?a=1&b=2', 999999999999.90, ` + id("b2") + `, ` + id("b1") + `,
				` + at + `, ` + at + `, ` + at + `, NULL),
			(` + id("46") + `, $1, 'Old wish', '', NULL, NULL, NULL, NULL, NULL, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO tasks (id, user_id, area_id, milestone_id, title, notes, due_date, recurrence_rule, recurrence_start,
				completed_at, created_at, updated_at, archived_at) VALUES
			(` + id("e1") + `, $1, NULL, ` + id("c1") + `, 'Beli sepatu', 'Ukuran 42', '2027-01-10', NULL, NULL, NULL, ` + at + `, ` + at + `, NULL),
			(` + id("e2") + `, $1, ` + id("a1") + `, NULL, 'Peregangan', '', NULL, 'FREQ=DAILY', '2026-12-01', NULL, ` + at + `, ` + at + `, NULL),
			(` + id("e3") + `, $1, NULL, NULL, 'Daftar lomba', '', NULL, NULL, NULL, ` + at + `, ` + at + `, ` + at + `, NULL),
			(` + id("e4") + `, $1, NULL, NULL, 'Old task', '', NULL, NULL, NULL, NULL, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO task_occurrences (task_id, user_id, occurrence_date, status, completed_at, created_at, updated_at) VALUES
			(` + id("e2") + `, $1, '2026-12-19', 'done', ` + at + `, ` + at + `, ` + at + `),
			(` + id("e2") + `, $1, '2026-12-20', 'done', ` + at + `, ` + at + `, ` + at + `),
			(` + id("e2") + `, $1, '2026-12-21', 'skipped', NULL, ` + at + `, ` + at + `)`,
		`UPDATE tasks SET planned_date = '2027-01-09', planned_start = '23:00', planned_end = '01:30' WHERE user_id = $1 AND title = 'Beli sepatu'`,
		`INSERT INTO task_occurrences (task_id, user_id, occurrence_date, status, planned_date, created_at, updated_at) VALUES
			(` + id("e2") + `, $1, '2026-12-23', 'open', '2026-12-24', ` + at + `, ` + at + `)`,
		`UPDATE task_occurrences SET planned_date = '2026-12-22' WHERE user_id = $1 AND occurrence_date = '2026-12-21'`,
		`INSERT INTO calendar_events (id, user_id, area_id, title, notes, starts_at, ends_at, start_date, end_date, created_at, updated_at, archived_at) VALUES
			(` + id("31") + `, $1, ` + id("a1") + `, 'Rapat [penting]', E'Bawa *laptop*\n\n<!-- lalu', '2027-01-07 18:00:00+00', '2027-01-07 19:30:00+00', NULL, NULL, ` + at + `, ` + at + `, NULL),
			(` + id("32") + `, $1, NULL, 'Kemah', '', NULL, NULL, '2027-01-08', '2027-01-10', ` + at + `, ` + at + `, NULL),
			(` + id("33") + `, $1, NULL, 'Old event', '', NULL, NULL, '2027-01-08', '2027-01-08', ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO calendar_events (id, user_id, title, start_date, end_date, start_time, end_time, recurrence_rule, created_at, updated_at) VALUES
			(` + id("34") + `, $1, 'Kuliah', '2027-01-07', '2027-01-07', '08:00', '09:40', 'FREQ=WEEKLY;BYDAY=TH', ` + at + `, ` + at + `)`,
		`INSERT INTO calendar_event_occurrences (event_id, user_id, occurrence_date, cancelled, start_date, end_date, start_time, end_time, created_at, updated_at) VALUES
			(` + id("34") + `, $1, '2027-01-14', false, '2027-01-15', '2027-01-15', '10:00', '11:40', ` + at + `, ` + at + `),
			(` + id("34") + `, $1, '2027-01-21', true, NULL, NULL, NULL, NULL, ` + at + `, ` + at + `)`,
		`INSERT INTO daily_focus (user_id, focus_date, position, task_id, created_at) VALUES ($1, '2026-12-20', 1, ` + id("e1") + `, ` + at + `)`,
		`INSERT INTO notes (id, user_id, title, body, frontmatter, created_at, updated_at, archived_at) VALUES
			(` + id("f1") + `, $1, 'Ide', E'# Ide\r\n\nIsi tanpa baris akhir', '{"tags": ["work", "true"], "rating": 1.50, "big": 12345678901234567890, "draft": null}', ` + at + `, ` + at + `, NULL),
			(` + id("f2") + `, $1, 'Old note', '', '{}', ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO inbox_items (id, user_id, content, source, result_type, result_id, processed_at, created_at, updated_at, archived_at) VALUES
			(` + id("91") + `, $1, 'Beli kopi', 'app', NULL, NULL, NULL, ` + at + `, ` + at + `, NULL),
			(` + id("92") + `, $1, E'Ide\nbaru', 'telegram', 'note', ` + id("f1") + `, ` + at + `, ` + at + `, ` + at + `, NULL),
			(` + id("93") + `, $1, 'Old item', 'app', NULL, NULL, NULL, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO inbox_items (id, user_id, content, source, result_type, result_id, processed_at, created_at, updated_at) VALUES
			(` + id("94") + `, $1, 'Jam', 'app', 'wishlist_item', ` + id("45") + `, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO daily_logs (id, user_id, log_date, mood, mood_tags, note, gratitude, created_at, updated_at) VALUES
			(` + id("81") + `, $1, '2026-12-20', 4, '{produktif,"a, b"}', 'Hari yang baik', 'Kopi', ` + at + `, ` + at + `)`,
		`INSERT INTO reviews (id, user_id, kind, period_start, content, next_focus, completed_at, created_at, updated_at) VALUES
			(` + id("71") + `, $1, 'weekly', '2026-12-28', 'Lancar', 'Tidur cukup', ` + at + `, ` + at + `, ` + at + `),
			(` + id("72") + `, $1, 'monthly', '2026-12-01', '', '', NULL, ` + at + `, ` + at + `)`,
		`INSERT INTO github_repos (id, user_id, github_id, full_name, description, language, url, private, pushed_at, portfolio_candidate, in_timeline, counted_pushed_at, created_at, updated_at) VALUES
			(` + id("31") + `, $1, 42, 'octocat/app', 'An app', 'Go', 'https://github.com/octocat/app', true, ` + at + `, true, true, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO github_commit_days (repo_id, user_id, day, commits, last_commit_at, created_at, updated_at) VALUES (` + id("31") + `, $1, '2026-12-20', 3, ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO coding_days (id, user_id, day, last_active_at, created_at, updated_at) VALUES (` + id("32") + `, $1, '2026-12-20', ` + at + `, ` + at + `, ` + at + `)`,
		`INSERT INTO coding_times (coding_day_id, user_id, project, seconds) VALUES (` + id("32") + `, $1, 'viastra', 5400)`,
		`INSERT INTO timeline_events (id, user_id, occurred_at, event_type, entity_type, entity_id, entity_date, payload, created_at) VALUES
			(` + id("61") + `, $1, ` + at + `, 'mood.recorded', 'daily_log', ` + id("81") + `, '2026-12-20', '{"mood": 4}', ` + at + `),
			(` + id("62") + `, $1, ` + at + `, 'task.reopened', 'task', ` + id("e1") + `, NULL, '{"title": "Beli sepatu"}', ` + at + `)`,
		`INSERT INTO notification_settings (user_id, quiet_start, quiet_end, check_in_time, telegram_enabled, web_push_enabled, created_at, updated_at)
			VALUES ($1, '22:00', '06:00', '21:00', false, true, ` + at + `, ` + at + `)`,
	} {
		a.exec(t, statement, user)
	}
}
