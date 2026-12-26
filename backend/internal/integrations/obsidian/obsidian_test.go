package obsidian

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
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
	"github.com/Fabverse0/viastra/backend/internal/export"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

const base = "/api/integrations/obsidian"

var everyPart = []string{"goals", "notes", "dailyLog", "mood", "reviews", "achievements", "vision", "calendar"}

type app struct {
	t       *testing.T
	db      *pgxpool.Pool
	auth    *auth.Service
	router  http.Handler
	hub     *fakeGitHub
	syncer  *integrations.Syncer
	service *Service
	job     func(context.Context) error
	clock   time.Time
	log     *bytes.Buffer
	session string
	user    pgtype.UUID
}

func newApp(t *testing.T) *app {
	t.Helper()
	db := dbtest.New(t)
	a := &app{t: t, db: db, hub: newFake(t), clock: time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC), log: &bytes.Buffer{}}
	logger := slog.New(slog.NewTextHandler(a.log, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := secret.ParseKeys(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	a.auth = auth.NewService(db, []string{"owner@example.com", "other@example.com"})
	guard := auth.NewHandler(a.auth, nil, baseURL, logger).RequireUser
	now := func() time.Time { return a.clock }
	integrationService := integrations.NewService(db, keys)
	integrations.NewHandler(integrationService, logger).Register(router, guard)
	goalService := goals.NewService(db, areas.NewService(db, goals.HasOpenGoals), tasks.CountMilestoneTasks, achievements.Sync)
	exporter := export.NewService(db, export.MarkdownSources(goalService))
	a.service = NewService(db, integrationService, exporter.Markdown, a.hub, now, logger)
	a.syncer = integrations.NewSyncer(integrationService, a.auth.Users, now, logger)
	NewHandler(a.service, a.syncer, logger).Register(router, guard)
	a.job = a.syncer.Job(a.service.Source())
	a.router = router
	a.session, a.user = a.signIn("owner")
	return a
}

func (a *app) signIn(name string) (string, pgtype.UUID) {
	a.t.Helper()
	session, err := a.auth.SignIn(a.t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		a.t.Fatal(err)
	}
	user, _, err := a.auth.Authenticate(a.t.Context(), session)
	if err != nil {
		a.t.Fatal(err)
	}
	return session, user.ID
}

func (a *app) want(status int, method, path, body string, parts ...string) string {
	a.t.Helper()
	req := httptest.NewRequestWithContext(a.t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Cookie", "viastra_session="+a.session)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	got := strings.TrimSpace(rec.Body.String())
	if rec.Code != status {
		a.t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, got, status)
	}
	for _, part := range parts {
		if !strings.Contains(got, part) {
			a.t.Errorf("%s %s = %s, want %s", method, path, got, part)
		}
	}
	if strings.Contains(got, testToken) {
		a.t.Errorf("%s %s answers with the token", method, path)
	}
	return got
}

func connectBody(token, repository, folder string, parts ...string) string {
	body := map[string]any{"token": token, "repository": repository, "parts": append([]string{}, parts...)}
	if folder != "" {
		body["folder"] = folder
	}
	raw, _ := json.Marshal(body)
	return string(raw)
}

// connect connects, which syncs right away.
func (a *app) connect(parts ...string) {
	a.t.Helper()
	a.want(200, "POST", base+"/connect", connectBody(testToken, "octocat/vault", "", parts...), `"account":"octocat/vault"`, `"status":"connected"`)
}

func (a *app) choose(parts ...string) {
	a.t.Helper()
	raw, _ := json.Marshal(map[string]any{"parts": append([]string{}, parts...)})
	a.want(200, "PATCH", base+"/settings", string(raw))
}

// sync runs the job an hour later.
func (a *app) sync() {
	a.t.Helper()
	a.clock = a.clock.Add(time.Hour)
	a.hub.requests = nil
	if err := a.job(a.t.Context()); err != nil {
		a.t.Errorf("job: %v", err)
	}
}

func (a *app) exec(query string, args ...any) {
	a.t.Helper()
	if _, err := a.db.Exec(a.t.Context(), query, args...); err != nil {
		a.t.Fatalf("%s: %v", query, err)
	}
}

func (a *app) note(title, body string) {
	a.t.Helper()
	a.clock = a.clock.Add(time.Second)
	a.exec("INSERT INTO notes (user_id, title, body, created_at, updated_at) VALUES ($1, $2, $3, $4, $4)", a.user, title, body, a.clock)
}

// seed adds one row of everything, with a word that tells which part it is from.
func (a *app) seed(user pgtype.UUID, who string) {
	a.t.Helper()
	const at = "'2026-12-20 10:00:00+00'"
	var area, goal string
	row := func(into *string, query string, args ...any) {
		a.t.Helper()
		if err := a.db.QueryRow(a.t.Context(), query, args...).Scan(into); err != nil {
			a.t.Fatalf("%s: %v", query, err)
		}
	}
	row(&area, `INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, 'Finance', 'green', 'circle', 9) RETURNING id::text`, user)
	row(&goal, `INSERT INTO goals (user_id, area_id, title, description, start_date, end_date, status, progress_type, created_at, updated_at)
		VALUES ($1, $2, $3, '', '2027-01-01', '2027-12-31', 'active', 'manual', `+at+`, `+at+`) RETURNING id::text`, user, area, who+"goalword")
	for _, statement := range []string{
		`INSERT INTO tasks (user_id, title, notes, created_at, updated_at) VALUES ($1, $2 || 'taskword', '', ` + at + `, ` + at + `)`,
		`INSERT INTO notes (user_id, title, body, created_at, updated_at) VALUES ($1, $2 || 'noteword', 'x', ` + at + `, ` + at + `)`,
		`INSERT INTO daily_logs (user_id, log_date, mood, mood_tags, note, gratitude, created_at, updated_at)
			VALUES ($1, '2026-12-20', 4, ARRAY[$2 || 'moodword'], $2 || 'logword', '', ` + at + `, ` + at + `)`,
		`INSERT INTO daily_logs (user_id, log_date, mood, mood_tags, note, gratitude, created_at, updated_at)
			VALUES ($1, '2026-12-21', 2, ARRAY[$2 || 'moodword'], '', '', ` + at + `, ` + at + `)`,
		`INSERT INTO reviews (user_id, kind, period_start, content, next_focus, created_at, updated_at)
			VALUES ($1, 'monthly', '2026-12-01', $2 || 'reviewword', '', ` + at + `, ` + at + `)`,
		`INSERT INTO achievements (user_id, source, title, description, achieved_on, evidence, created_at, updated_at)
			VALUES ($1, 'manual', $2 || 'achievementword', '', '2026-12-20', '[]', ` + at + `, ` + at + `)`,
		`INSERT INTO vision_items (user_id, title, description, position, created_at, updated_at)
			VALUES ($1, $2 || 'visionword', '', 1, ` + at + `, ` + at + `)`,
		`INSERT INTO wishlist_items (user_id, title, description, created_at, updated_at)
			VALUES ($1, $2 || 'wishword', '', ` + at + `, ` + at + `)`,
		`INSERT INTO calendar_events (user_id, title, notes, start_date, end_date, created_at, updated_at)
			VALUES ($1, $2 || 'eventword', '', '2027-01-08', '2027-01-08', ` + at + `, ` + at + `)`,
		`INSERT INTO affirmations (user_id, content, created_at, updated_at) VALUES ($1, $2 || 'affirmationword', ` + at + `, ` + at + `)`,
		`INSERT INTO inbox_items (user_id, content, source, created_at, updated_at) VALUES ($1, $2 || 'inboxword', 'app', ` + at + `, ` + at + `)`,
	} {
		a.exec(statement, user, who)
	}
}

func (a *app) paths() []string {
	return slices.Sorted(maps.Keys(a.hub.synced("Viastra")))
}

func (a *app) everything() string {
	var b strings.Builder
	for path, content := range a.hub.synced("Viastra") {
		if path != "README.md" {
			b.WriteString(path + "\n" + content + "\n")
		}
	}
	return b.String()
}

func (a *app) status() (status, reason string) {
	a.t.Helper()
	var list struct {
		Integrations []struct {
			Provider, Status string
			Reason           *string
		}
	}
	req := httptest.NewRequestWithContext(a.t.Context(), "GET", "/api/integrations", nil)
	req.Header.Set("Cookie", "viastra_session="+a.session)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	if err := json.NewDecoder(rec.Body).Decode(&list); err != nil {
		a.t.Fatal(err)
	}
	for _, item := range list.Integrations {
		if item.Provider == "obsidian" {
			if item.Reason != nil {
				reason = *item.Reason
			}
			return item.Status, reason
		}
	}
	return "", ""
}

func wantOutsideUntouched(t *testing.T, hub *fakeGitHub) {
	t.Helper()
	files := hub.files()
	if files["README.md"] != "my vault" || files["Other/keep.md"] != "mine" {
		t.Errorf("files outside the folder = %q and %q", files["README.md"], files["Other/keep.md"])
	}
}

func TestConnectSendsNothingButTheReadmeUntilPartsAreChosen(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.seed(a.user, "own")
	a.connect()
	if got := a.paths(); !slices.Equal(got, []string{"README.md"}) {
		t.Errorf("files = %q", got)
	}
	a.want(200, "GET", base+"/settings", "", `"repository":"octocat/vault"`, `"folder":"Viastra"`, `"parts":[]`)
	wantOutsideUntouched(t, a.hub)
}

func TestEachPartHasItsFiles(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.seed(a.user, "own")
	_, otherID := a.signIn("other")
	a.seed(otherID, "foreign")
	a.connect(everyPart...)
	all := a.everything()
	for _, word := range []string{"goal", "task", "note", "log", "mood", "review", "achievement", "vision", "wish", "event"} {
		if !strings.Contains(all, "own"+word+"word") {
			t.Errorf("%s is missing", word)
		}
	}
	for _, word := range []string{"foreign", "affirmationword", "inboxword"} {
		if strings.Contains(all, word) {
			t.Errorf("%s was sent:\n%s", word, all)
		}
	}
	wantOutsideUntouched(t, a.hub)

	for part, word := range map[string]string{
		"goals": "goalword", "notes": "noteword", "dailyLog": "logword", "reviews": "reviewword",
		"achievements": "achievementword", "vision": "visionword", "calendar": "eventword",
	} {
		a.choose(part)
		a.sync()
		all := a.everything()
		if !strings.Contains(all, "own"+word) {
			t.Errorf("only %s: its own content is missing", part)
		}
		for _, other := range []string{"goalword", "noteword", "logword", "moodword", "reviewword", "achievementword", "visionword", "eventword"} {
			if other != word && strings.Contains(all, other) {
				t.Errorf("only %s: %s is there", part, other)
			}
		}
	}
	a.choose()
	a.sync()
	if got := a.paths(); !slices.Equal(got, []string{"README.md"}) {
		t.Errorf("without parts: %q", got)
	}
}

func TestMoodOnlyWhenChosen(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.seed(a.user, "own")
	withoutMood := slices.DeleteFunc(slices.Clone(everyPart), func(part string) bool { return part == "mood" })
	a.connect(withoutMood...)
	all := a.everything()
	for _, word := range []string{"mood", "daily-logs/2026-12-21"} {
		if strings.Contains(all, word) {
			t.Errorf("without mood, %q was sent:\n%s", word, all)
		}
	}
	a.choose("mood")
	a.sync()
	logs := a.hub.synced("Viastra")
	for _, path := range []string{"daily-logs/2026-12-20.md", "daily-logs/2026-12-21.md"} {
		if !strings.Contains(logs[path], "mood: ") || !strings.Contains(logs[path], "ownmoodword") {
			t.Errorf("%s = %q", path, logs[path])
		}
		if strings.Contains(logs[path], "ownlogword") || strings.Contains(logs[path], "updatedAt") {
			t.Errorf("only mood, but %s = %q", path, logs[path])
		}
	}
}

func TestNothingToDoMakesNoCommit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.seed(a.user, "own")
	a.connect(everyPart...)
	head := a.hub.head
	a.sync()
	if a.hub.head != head || a.hub.writes() != 0 {
		t.Errorf("a second run wrote: %q", a.hub.requests)
	}
	a.sync()
	if a.hub.writes() != 0 {
		t.Errorf("a third run wrote: %q", a.hub.requests)
	}
	message := a.hub.commits[head].message
	if !strings.HasPrefix(message, "Viastra sync 2026-12-26T") || strings.Contains(message, "own") {
		t.Errorf("message = %q", message)
	}
}

func TestOneCommitAndStableNames(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for _, title := range []string{"Same", "same", "a/../b", "CON", "Ends.", "Other"} {
		a.note(title, "body of "+title)
	}
	commits := len(a.hub.commits)
	a.connect("notes")
	if len(a.hub.commits) != commits+1 {
		t.Errorf("commits = %d, want one more than %d", len(a.hub.commits), commits)
	}
	paths := a.paths()
	for _, want := range []string{"notes/Same.md", "notes/a-..-b.md", "notes/_CON.md", "notes/Ends.md", "notes/Other.md"} {
		if !slices.Contains(paths, want) {
			t.Errorf("no %s in %q", want, paths)
		}
	}
	lower := map[string]bool{}
	for _, path := range paths {
		if lower[strings.ToLower(path)] {
			t.Errorf("%s differs only in case from another file: %q", path, paths)
		}
		lower[strings.ToLower(path)] = true
		if strings.Contains(path, "..") && path != "notes/a-..-b.md" {
			t.Errorf("path %q", path)
		}
	}

	a.exec("UPDATE notes SET title = 'Renamed' WHERE title = 'Other'")
	a.sync()
	got := a.paths()
	if slices.Contains(got, "notes/Other.md") || !slices.Contains(got, "notes/Renamed.md") || len(got) != len(paths) {
		t.Errorf("after a new title: %q", got)
	}
	// Only the renamed file changed: one upload, one commit, one move of the branch.
	if a.hub.writes() != 3 {
		t.Errorf("writes = %q", a.hub.requests)
	}

	a.exec("UPDATE notes SET archived_at = now() WHERE title = 'Renamed'")
	a.sync()
	if got := a.paths(); !slices.Contains(got, "notes/archived/Renamed.md") || slices.Contains(got, "notes/Renamed.md") {
		t.Errorf("after archiving: %q", got)
	}
}

func TestAPublicRepositoryGetsNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.seed(a.user, "own")
	for _, visibility := range []string{"public", "internal"} {
		a.hub.private, a.hub.visibility = visibility != "public", visibility
		a.want(422, "POST", base+"/connect", connectBody(testToken, "octocat/vault", "", "notes"), "repository_public")
		if status, _ := a.status(); status != "" || a.hub.writes() != 0 {
			t.Fatalf("%s: status %q, requests %q", visibility, status, a.hub.requests)
		}
	}
	a.hub.private, a.hub.visibility = true, "private"
	a.connect("notes")
	head := a.hub.head

	a.hub.private, a.hub.visibility = false, "public"
	a.note("Secret", "not for everybody")
	a.sync()
	if status, reason := a.status(); status != "needs_reconnect" || reason != "repository_public" {
		t.Errorf("status = %s %s", status, reason)
	}
	if a.hub.head != head || a.hub.writes() != 0 {
		t.Errorf("wrote to a public repository: %q", a.hub.requests)
	}
}

func TestConnectChecksWhatItIsGiven(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	refused := func(status int, code, body string) {
		t.Helper()
		a.want(status, "POST", base+"/connect", body, `"error":"`+code+`"`)
	}
	refused(422, "classic_token", connectBody("ghp_"+"0123456789", "octocat/vault", ""))
	refused(422, "invalid_token", connectBody("nonsense", "octocat/vault", ""))
	for _, repository := range []string{"", "vault", "../vault", "octocat/..", "octocat/.", "a/b/c", "octocat/va ult", "https://github.com/octocat/vault"} {
		refused(422, "invalid_repository", connectBody(testToken, repository, ""))
	}
	for _, folder := range []string{
		"..", "../x", "x/..", "/abs", "x/", "a//b", `a\b`, "C:/x", "CON", "nul.txt", "ends.", "ends ", ".git", ".obsidian", "x/.github", "a:b",
		strings.Repeat("x", 121),
	} {
		refused(422, "invalid_folder", connectBody(testToken, "octocat/vault", folder))
	}
	refused(422, "invalid_parts", connectBody(testToken, "octocat/vault", "", "inbox"))
	refused(422, "token_refused", connectBody(testToken+"x", "octocat/vault", ""))
	refused(422, "repository_not_found", connectBody(testToken, "octocat/elsewhere", ""))

	a.hub.answers["POST "+repoPath+"/git/blobs"] = func() *http.Response { return reply(403, map[string]string{"message": "Resource not accessible"}) }
	refused(422, "missing_permission", connectBody(testToken, "octocat/vault", ""))
	a.hub.answers["POST "+repoPath+"/git/blobs"] = func() *http.Response { return reply(502, nil) }
	refused(503, "service_unavailable", connectBody(testToken, "octocat/vault", ""))
	if status, _ := a.status(); status != "" {
		t.Errorf("status = %q after refusals", status)
	}
}

func TestAnEmptyRepositoryIsFilled(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.head = ""
	a.note("First", "hello")
	a.connect("notes")
	if got := a.paths(); !slices.Equal(got, []string{"README.md", "notes/First.md"}) {
		t.Errorf("files = %q", got)
	}
}

func TestAPersonsEditsInTheFolderAreOverwritten(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.note("Kept", "from viastra")
	a.connect("notes")
	a.hub.edit(map[string]string{
		"Viastra/notes/Kept.md": "changed in Obsidian", "Viastra/notes/Mine.md": "added", "Viastra/README.md": "",
		"Other/new.md": "outside",
	})
	a.sync()
	files := a.hub.synced("Viastra")
	if !strings.Contains(files["notes/Kept.md"], "from viastra") || files["notes/Mine.md"] != "" || files["README.md"] == "" {
		t.Errorf("files = %q", files)
	}
	if a.hub.files()["Other/new.md"] != "outside" {
		t.Error("a file outside the folder is gone")
	}
	wantOutsideUntouched(t, a.hub)
}

func TestAFolderWithOtherFilesIsNotTaken(t *testing.T) {
	t.Parallel()
	for name, files := range map[string]map[string]string{
		"own notes":      {"Viastra/diary.md": "mine"},
		"own readme":     {"Viastra/README.md": "about my things"},
		"other case":     {"viastra/diary.md": "mine"},
		"a file, no dir": {"Viastra": "mine"},
	} {
		a := newApp(t)
		a.hub.edit(files)
		head := a.hub.head
		a.note("N", "x")
		a.want(200, "POST", base+"/connect", connectBody(testToken, "octocat/vault", "", "notes"), "folder_taken")
		if a.hub.head != head {
			t.Errorf("%s: the folder was written to: %q", name, a.hub.files())
		}
	}
}

func TestAnotherFolderLeavesTheOldOne(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.note("N", "x")
	a.connect("notes")
	a.want(200, "PATCH", base+"/settings", `{"folder":"Data/Viastra"}`, `"folder":"Data/Viastra"`, `"parts":["notes"]`)
	a.sync()
	if a.hub.synced("Data/Viastra")["notes/N.md"] == "" || a.hub.synced("Viastra")["notes/N.md"] == "" {
		t.Errorf("files = %q", a.hub.files())
	}
	a.want(200, "PATCH", base+"/settings", `{"folder":"Other"}`)
	a.sync()
	if _, reason := a.status(); reason != "folder_taken" {
		t.Errorf("reason = %q", reason)
	}
	a.want(422, "PATCH", base+"/settings", `{"folder":".."}`, "invalid_folder")

	// Connecting again finds its own files.
	a.connect("notes")
}

func TestAMovedBranchIsTakenAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.connect("notes")
	a.note("N", "from viastra")
	moved := 0
	a.hub.during = func(request string, _ *http.Request) {
		if request == "PATCH "+repoPath+"/git/refs/heads/main" && moved == 0 {
			moved++
			a.hub.edit(map[string]string{"Other/meanwhile.md": "outside", "Viastra/notes/N.md": "a person's text"})
		}
	}
	a.sync()
	files := a.hub.files()
	if files["Other/meanwhile.md"] != "outside" || !strings.Contains(files["Viastra/notes/N.md"], "from viastra") {
		t.Errorf("files = %q", files)
	}
}

func TestAProtectedBranchIsReported(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.protected = true
	a.want(200, "POST", base+"/connect", connectBody(testToken, "octocat/vault", ""), "branch_refused")
}

func TestNothingIsSentAfterAChangeDuringASync(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]func(a *app){
		"disconnected": func(a *app) {
			a.exec(`UPDATE integrations SET disconnected_at = now(), access_token = NULL, scopes = '{}', account_name = NULL,
				token_version = token_version + 1`)
		},
		"switched off": func(a *app) { a.exec("UPDATE obsidian_settings SET parts = '{}', version = version + 1") },
	} {
		a := newApp(t)
		a.connect("notes")
		head := a.hub.head
		a.note("Private", "x")
		a.hub.during = func(request string, _ *http.Request) {
			if request == "POST "+repoPath+"/git/commits" {
				change(a)
			}
		}
		a.sync()
		if a.hub.head != head {
			t.Errorf("%s: the branch moved: %q", name, a.hub.files())
		}
	}
}

func TestWhatWasSentStaysWhenTimeRunsOut(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for i := range 250 {
		a.note(fmt.Sprintf("Note %03d", i), "x")
	}
	a.connect()
	a.choose("notes")
	uploads := 0
	a.hub.during = func(request string, r *http.Request) {
		if request != "POST "+repoPath+"/git/trees" {
			return
		}
		if uploads++; uploads == 2 {
			blockUntilDone(r.Context())
		}
	}
	if err := a.syncer.SyncNow(t.Context(), a.service.Source(), a.user, 3*time.Second); err != nil {
		t.Fatal(err)
	}
	if n := len(a.hub.synced("Viastra")); n <= 1 || n >= 251 {
		t.Fatalf("files after the first run = %d", n)
	}
	a.hub.during = nil
	a.sync()
	if n := len(a.hub.synced("Viastra")); n != 251 {
		t.Errorf("files after the second run = %d", n)
	}
}

func TestSendNowRespectsALimit(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.note("N", "x")
	a.connect()
	a.choose("notes")
	a.hub.answers["GET "+repoPath] = func() *http.Response { return reply(429, nil, "Retry-After", "600") }
	a.want(503, "POST", base+"/sync", "", "service_unavailable")
	a.hub.requests = nil
	a.want(503, "POST", base+"/sync", "", "service_unavailable")
	a.choose("notes")
	if err := a.job(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(a.hub.requests) != 0 {
		t.Errorf("asked while limited: %q", a.hub.requests)
	}
	delete(a.hub.answers, "GET "+repoPath)
	a.clock = a.clock.Add(11 * time.Minute)
	a.want(200, "POST", base+"/sync", "", `"status":"connected"`)
	if a.hub.synced("Viastra")["notes/N.md"] == "" {
		t.Error("not sent after the limit")
	}
}

func TestSendNowAndDisconnect(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.want(404, "POST", base+"/sync", "", "not_found")
	a.want(404, "PATCH", base+"/settings", `{"parts":[]}`, "not_found")
	a.want(200, "GET", base+"/settings", "", `"repository":""`, `"folder":"Viastra"`, `"parts":[]`)
	a.connect("notes")
	a.note("Later", "x")
	a.want(200, "POST", base+"/sync", "", `"status":"connected"`)
	if a.hub.synced("Viastra")["notes/Later.md"] == "" {
		t.Errorf("files = %q", a.paths())
	}
	head := a.hub.head
	a.want(204, "POST", "/api/integrations/obsidian/disconnect", "")
	a.want(404, "POST", base+"/sync", "", "not_found")
	a.note("After", "x")
	a.sync()
	if a.hub.head != head || len(a.hub.requests) != 0 {
		t.Errorf("after disconnecting: %q", a.hub.requests)
	}
	a.want(200, "GET", base+"/settings", "", `"repository":"octocat/vault"`, `"parts":["notes"]`)
}

func TestTheTokenAndTheNamesStayOutOfTheLog(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.note("Secretname", "x")
	a.connect("notes")
	for _, status := range []int{401, 403, 404, 500, 422, 200} {
		a.hub.answers["GET "+repoPath+"/git/ref/heads/main"] = func() *http.Response {
			return reply(status, map[string]string{"message": testToken + " Secretname"})
		}
		a.clock = a.clock.Add(25 * time.Hour)
		if err := a.job(t.Context()); err != nil {
			a.log.WriteString(err.Error())
		}
	}
	for _, secretText := range []string{testToken, "Secretname", "octocat"} {
		if strings.Contains(a.log.String(), secretText) {
			t.Errorf("the log holds %q:\n%s", secretText, a.log)
		}
	}
}
