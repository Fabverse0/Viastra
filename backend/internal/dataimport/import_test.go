package dataimport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/migrations"
)

func TestDryRunAndRequests(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	zipped, data := owner.export(t)

	before := target.dump(t)
	for _, path := range []string{"/api/import", "/api/import?dryRun=true"} {
		rec := target.send(t, http.MethodPost, path, zipped)
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Body.String(), `{"dryRun":true,"counts":{"achievements":5,`) {
			t.Errorf("%s = %d %s", path, rec.Code, rec.Body)
		}
	}
	if after := target.dump(t); after != before {
		t.Errorf("a dry run wrote %s", after)
	}
	if rec := target.send(t, http.MethodPost, "/api/import?dryRun=no", zipped); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("unknown dryRun = %d %s", rec.Code, rec.Body)
	}
	target.wantRefused(t, []byte("hello"), http.StatusUnprocessableEntity, "invalid_file")
	target.wantRefused(t, []byte(`{"format": "viastra-export/v2"}`), http.StatusUnprocessableEntity, "unsupported_format")
	target.wantRefused(t, []byte(data[:len(data)/2]), http.StatusUnprocessableEntity, "invalid_data")
	target.wantRefused(t, make([]byte, maxUploadBytes+1), http.StatusRequestEntityTooLarge, "file_too_large")

	if rec := (account{testApp: a, token: "wrong"}).send(t, http.MethodPost, "/api/import", zipped); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a session = %d", rec.Code)
	}
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/import?dryRun=false", strings.NewReader(data))
	req.Header.Set("Cookie", "viastra_session="+target.token)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("from another site = %d", rec.Code)
	}

	// The document alone works too.
	target.restore(t, []byte(data))
	target.wantRefused(t, zipped, http.StatusConflict, "account_not_empty")
}

// Anything of the user's own counts, in every table.
func TestImportRefusesAccountWithData(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner := a.signIn(t, "owner")
	owner.seed(t)
	zipped, _ := owner.export(t)

	const (
		area = `INSERT INTO areas (id, user_id, name, color, icon, position) VALUES ('ID', $1, 'Mine', 'blue', 'circle', 1);`
		goal = area + `INSERT INTO goals (id, user_id, area_id, title, start_date, end_date, progress_type)
			VALUES ('ID', $1, 'ID', 'Mine', '2026-01-01', '2026-12-31', 'auto');`
		task = `INSERT INTO tasks (id, user_id, title) VALUES ('ID', $1, 'Mine');`
		repo = `INSERT INTO github_repos (id, user_id, github_id, full_name, url, private, fork) VALUES ('ID', $1, 1, 'a/b', 'https://github.com/a/b', false, false);`

		coding = `INSERT INTO coding_days (id, user_id, day, last_active_at) VALUES ('ID', $1, '2026-12-01', now());`
	)
	inserts := map[string]string{
		"areas":                 area,
		"goals":                 goal,
		"milestones":            goal + `INSERT INTO milestones (user_id, goal_id, title, position) VALUES ($1, 'ID', 'Mine', 1);`,
		"goal_progress_entries": goal + `INSERT INTO goal_progress_entries (user_id, goal_id, value, entry_date) VALUES ($1, 'ID', 1, '2026-12-01');`,
		"achievements":          `INSERT INTO achievements (user_id, source, title, achieved_on) VALUES ($1, 'manual', 'Mine', '2026-12-01');`,
		"affirmations":          `INSERT INTO affirmations (user_id, content, archived_at) VALUES ($1, 'Mine', now());`,
		"vision_items":          `INSERT INTO vision_items (user_id, title, position) VALUES ($1, 'Mine', 1);`,
		"wishlist_items":        `INSERT INTO wishlist_items (user_id, title) VALUES ($1, 'Mine');`,
		"tasks":                 task,
		"task_occurrences":      task + `INSERT INTO task_occurrences (user_id, task_id, occurrence_date, status) VALUES ($1, 'ID', '2026-12-01', 'open');`,
		"daily_focus":           task + `INSERT INTO daily_focus (user_id, task_id, focus_date, position) VALUES ($1, 'ID', '2026-12-01', 1);`,
		"calendar_events":       `INSERT INTO calendar_events (user_id, title, start_date, end_date, archived_at) VALUES ($1, 'Mine', '2027-01-07', '2027-01-07', now());`,
		"calendar_event_occurrences": `INSERT INTO calendar_events (id, user_id, title, start_date, end_date, recurrence_rule) VALUES ('ID', $1, 'Mine', '2027-01-07', '2027-01-07', 'FREQ=DAILY');
			INSERT INTO calendar_event_occurrences (user_id, event_id, occurrence_date, cancelled) VALUES ($1, 'ID', '2027-01-08', true);`,
		"notes":              `INSERT INTO notes (user_id, title, archived_at) VALUES ($1, 'Mine', now());`,
		"inbox_items":        `INSERT INTO inbox_items (user_id, content) VALUES ($1, 'Mine');`,
		"daily_logs":         `INSERT INTO daily_logs (user_id, log_date) VALUES ($1, '2026-12-01');`,
		"reviews":            `INSERT INTO reviews (user_id, kind, period_start) VALUES ($1, 'monthly', '2026-12-01');`,
		"github_repos":       repo,
		"github_commit_days": repo + `INSERT INTO github_commit_days (user_id, repo_id, day, commits, last_commit_at) VALUES ($1, 'ID', '2026-12-01', 1, now());`,
		"coding_days":        coding,
		"coding_times":       coding + `INSERT INTO coding_times (user_id, coding_day_id, project, seconds) VALUES ($1, 'ID', 'Mine', 1);`,
		"timeline_events":    `INSERT INTO timeline_events (user_id, event_type, entity_type, entity_id, payload) VALUES ($1, 'note.created', 'note', uuidv7(), '{"title": "Mine"}');`,
	}
	// Settings are replaced, and links follow from the texts.
	replaced := map[string]bool{"notification_settings": true, "links": true}
	for i, table := range a.userTables(t) {
		insert, ok := inserts[table]
		if replaced[table] || notRestored[table] {
			continue
		}
		if !ok {
			t.Errorf("%s has no case here", table)
			continue
		}
		user := a.signIn(t, fmt.Sprintf("user%d", i))
		for statement := range strings.SplitSeq(strings.TrimSuffix(insert, ";"), ";") {
			a.exec(t, strings.ReplaceAll(statement, "'ID'", "'"+id(5000+i)+"'"), user.user)
		}
		user.wantRefused(t, zipped, http.StatusConflict, "account_not_empty")
	}
}

// Opening the list of areas creates seven of them. They do not stand in the way until
// the user does something with one.
func TestImportReplacesOnlyUntouchedDefaults(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner := a.signIn(t, "owner")
	owner.seed(t)
	zipped, _ := owner.export(t)
	open := func(name, locale string) account {
		user := a.signIn(t, name)
		a.exec(t, "UPDATE users SET locale = $2 WHERE id = $1", user.user, locale)
		user.get(t, "/api/areas")
		return user
	}
	const first = " (SELECT id FROM areas WHERE user_id = $1 ORDER BY position LIMIT 1)"
	for i, change := range []string{
		"UPDATE areas SET name = 'Kampus', updated_at = clock_timestamp() WHERE id =" + first,
		"UPDATE areas SET updated_at = clock_timestamp() WHERE id =" + first,
		"UPDATE areas SET archived_at = now() WHERE id =" + first,
		"UPDATE areas SET position = 8 WHERE id =" + first,
		"DELETE FROM areas WHERE id =" + first,
		"INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, 'Eighth', 'blue', 'circle', 8)",
		"INSERT INTO tasks (user_id, title, area_id) VALUES ($1, 'Mine'," + first + ")",
	} {
		user := open(fmt.Sprintf("user%d", i), "id")
		a.exec(t, change, user.user)
		user.wantRefused(t, zipped, http.StatusConflict, "account_not_empty")
	}
	for i, locale := range []string{"id", "en"} {
		user := open(fmt.Sprintf("user%d", 20+i), locale)
		// Settings do not count as data either. The file's replace them.
		if rec := user.send(t, http.MethodPatch, "/api/settings/notifications", []byte(`{"checkInTime":"08:00"}`)); rec.Code != http.StatusOK {
			t.Fatal(rec.Body)
		}
		user.restore(t, zipped)
		wantSame(t, "areas", original(t, user.get(t, "/api/areas"), user.goalID(t), id(201)), owner.get(t, "/api/areas"))
		wantSame(t, "settings", user.get(t, "/api/settings/notifications"), owner.get(t, "/api/settings/notifications"))
	}

	// No settings in the file means that they were never changed.
	a.exec(t, "DELETE FROM notification_settings WHERE user_id = $1", owner.user)
	zipped, _ = owner.export(t)
	user := open("user30", "id")
	if rec := user.send(t, http.MethodPatch, "/api/settings/notifications", []byte(`{"checkInTime":"08:00"}`)); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	user.restore(t, zipped)
	wantSame(t, "settings", user.get(t, "/api/settings/notifications"), owner.get(t, "/api/settings/notifications"))
}

// The file cannot tell what other users have, nor use it.
func TestImportNextToOtherUsers(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	_, data := owner.export(t)
	stored := owner.dump(t)

	// A reference to a row of another user gets the same answer as one to nothing.
	refer := func(area string) invalidResponse {
		return target.wantRefused(t, edited(t, data, func(f file) {
			f["areas"] = f.rows("areas")[1:]
			_, goal := f.find("goals", 203)
			goal["areaId"] = area
		}), http.StatusUnprocessableEntity, "invalid_data")
	}
	if theirs, nobodys := refer(id(101)), refer(id(999)); !reflect.DeepEqual(theirs.Problems, nobodys.Problems) {
		t.Errorf("their area: %+v, no area: %+v", theirs.Problems, nobodys.Problems)
	}

	// The identity in the file has no effect.
	target.restore(t, edited(t, data, func(f file) {
		profile := f["profile"].(row)
		profile["id"], profile["email"], profile["name"] = owner.user.String(), "evil@example.com", "Evil"
	}))
	var email, name string
	if err := a.db.QueryRow(t.Context(), "SELECT email, name FROM users WHERE id = $1", target.user).Scan(&email, &name); err != nil {
		t.Fatal(err)
	}
	if email != "other@example.com" || name != "other" {
		t.Errorf("profile = %s %s", email, name)
	}
	if owner.dump(t) != stored {
		t.Error("the import changed the account of another user")
	}
}

func TestImportKeepsTextThatIsNoLink(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	_, data := owner.export(t)
	code := "`[[goal:" + id(201) + "]]` dan [[Ide]] dan https://example.com/" + id(201)
	target.restore(t, edited(t, data, func(f file) {
		_, note := f.find("notes", 603)
		note["body"] = code
	}))
	var body string
	if err := a.db.QueryRow(t.Context(), "SELECT body FROM notes WHERE user_id = $1 AND title = 'Same' AND body <> ''", target.user).Scan(&body); err != nil {
		t.Fatal(err)
	}
	if body != code {
		t.Errorf("body = %q, want %q", body, code)
	}
}

// Two names can differ only in how they write an ID. Both stay as they are.
func TestImportKeepsNamesInFrontmatter(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	_, data := owner.export(t)
	lower, upper := "[[goal:"+id(201)+"]]", "[[goal:"+strings.ToUpper(id(201))+"]]"
	target.restore(t, edited(t, data, func(f file) {
		_, note := f.find("notes", 603)
		note["title"] = "Names"
		note["frontmatter"] = row{lower: lower, upper: row{lower: []any{1, lower}}}
	}))
	var frontmatter string
	if err := a.db.QueryRow(t.Context(), "SELECT frontmatter::text FROM notes WHERE user_id = $1 AND title = 'Names'", target.user).Scan(&frontmatter); err != nil {
		t.Fatal(err)
	}
	link := "[[goal:" + target.goalID(t) + "]]"
	var got row
	if err := json.Unmarshal([]byte(frontmatter), &got); err != nil {
		t.Fatal(err)
	}
	if want := (row{lower: link, upper: row{lower: []any{1.0, link}}}); !reflect.DeepEqual(got, want) {
		t.Errorf("frontmatter = %v, want %v", got, want)
	}
}

// The limit holds for the whole file, whichever texts the links are in. It is checked
// before anything is written, because the index of so many links is large.
func TestImportLimitsLinks(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	_, data := owner.export(t)
	links := func(n int) string {
		var b strings.Builder
		for i := range n {
			b.WriteString("[[task:" + id(1000+i) + "]]")
		}
		return b.String()
	}
	// The seed has 6 links in notes, 2 in logs and 1 in a review.
	var row int
	body := edited(t, data, func(f file) {
		row, _ = f.find("reviews", 801)
		_, sample := f.find("notes", 603)
		notes := f.rows("notes")
		for i := range 500 {
			note := maps.Clone(sample)
			note["id"], note["body"] = id(2000+i), links(200)
			if i == 0 {
				note["body"] = links(192)
			}
			notes = append(notes, note)
		}
		f["notes"] = notes
	})
	response := target.wantRefused(t, body, http.StatusUnprocessableEntity, "invalid_data")
	want := []archive.Problem{{Table: "reviews", Row: row, ID: id(801), Code: "too_many_links"}}
	if !reflect.DeepEqual(response.Problems, want) {
		t.Errorf("problems = %+v, want %+v", response.Problems, want)
	}
}

func TestFailureLeavesNothing(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	zipped, _ := owner.export(t)
	target.get(t, "/api/areas")
	before := target.dump(t)

	broken := errors.New("disk full")
	for i := range len(Targets()) + 1 {
		service := NewService(a.areas, writing(i, func(context.Context, pgx.Tx) error { return broken }), time.Now)
		if _, err := service.run(t.Context(), target.user, zipped, false); !errors.Is(err, broken) {
			t.Errorf("after %d modules: %v", i, err)
		}
	}
	// A value that only the database refuses is a problem of the file.
	twice := writing(len(Targets()), func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "INSERT INTO areas SELECT * FROM areas WHERE user_id = $1", target.user)
		return err
	})
	_, err := NewService(a.areas, twice, time.Now).run(t.Context(), target.user, zipped, false)
	if invalid, ok := errors.AsType[invalidFile](err); !ok || invalid.problems[0].Code != "refused_by_database" {
		t.Errorf("error = %v", err)
	}
	// A module that nobody calls makes its tables unknown.
	for i := range Targets() {
		targets := append(Targets()[:i:i], Targets()[i+1:]...)
		_, err := NewService(a.areas, targets, time.Now).run(t.Context(), target.user, zipped, false)
		invalid, ok := errors.AsType[invalidFile](err)
		if !ok || invalid.problems[len(invalid.problems)-1].Code != "unknown_table" {
			t.Errorf("without module %d: %v", i, err)
		}
	}
	if after := target.dump(t); after != before {
		t.Errorf("left behind %s", after)
	}
}

// Connections to other services belong to this server, like sessions.
func TestImportKeepsConnections(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	zipped, _ := owner.export(t)
	a.exec(t, "INSERT INTO integrations (user_id, provider, scopes, access_token) VALUES ($1, 'google', '{}', 'x')", target.user)
	target.restore(t, zipped)
	var kept bool
	if err := a.db.QueryRow(t.Context(), "SELECT EXISTS (SELECT 1 FROM integrations WHERE user_id = $1)", target.user).Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if !kept {
		t.Error("the import removed a connection")
	}
}

// A file from before achievements gets those that migration 00013 gave the data that
// was in the database.
func TestImportCreatesMissingAchievements(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	_, data := owner.export(t)
	older := edited(t, data, func(f file) {
		beforeAchievements(f)
		// 03.30 on the 21st in Tokyo, where the user is, but still the 20th in UTC.
		_, goal := f.find("goals", 204)
		goal["completedAt"] = "2026-12-20T18:30:00Z"
	})
	if result := target.restore(t, older); result.Counts["achievements"] != 3 {
		t.Errorf("counts = %v, want 3 achievements", result.Counts)
	}
	list := func() string {
		var text string
		if err := a.db.QueryRow(t.Context(), `
			SELECT string_agg(concat_ws('|', a.source, a.title, g.title, m.title, r.name, a.achieved_on, a.withdrawn_at, a.evidence), E'\n' ORDER BY a.title)
			FROM achievements a LEFT JOIN goals g ON g.id = a.goal_id LEFT JOIN milestones m ON m.id = a.milestone_id LEFT JOIN areas r ON r.id = a.area_id
			WHERE a.user_id = $1`, target.user).Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	const want = `auto|First 100 km|Lari 500 km|First 100 km|Kesehatan|2026-12-20|[]
auto|Old goal|Old goal|Old area|2026-12-20|[]
auto|Tidur cukup|Tidur cukup|Kesehatan|2026-12-21|[]`
	wantSame(t, "achievements", list(), want)

	// The migration agrees.
	a.exec(t, "DELETE FROM achievements WHERE user_id = $1", target.user)
	migration, err := migrations.FS.ReadFile("00013_create_achievements.sql")
	if err != nil {
		t.Fatal(err)
	}
	_, backfill, _ := strings.Cut(string(migration), "INSERT INTO achievements")
	backfill, _, _ = strings.Cut(backfill, "ORDER BY")
	a.exec(t, "INSERT INTO achievements"+backfill+" WHERE u.id = '"+target.user.String()+"'")
	wantSame(t, "achievements of the migration", list(), want)

	// A file that has the table is taken at its word.
	other := a.signIn(t, "user1")
	other.restore(t, edited(t, data, func(f file) {
		f["achievements"] = []any{}
		f["inboxItems"] = f.rows("inboxItems")[:1]
		f["timelineEvents"] = []any{}
	}))
	var n int
	if err := a.db.QueryRow(t.Context(), "SELECT count(*) FROM achievements WHERE user_id = $1", other.user).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("%d achievements, want none", n)
	}
}

// The file never changes. A column that is added to an export without
// archive.Table.Added makes it unreadable, and this test fails.
func TestImportReadsOldExport(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	text, err := os.ReadFile("testdata/export-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	for table, n := range a.signIn(t, "owner").restore(t, text).Counts {
		// It lacks the tables that are younger.
		if n == 0 && bytes.Contains(text, []byte(`"`+table+`"`)) {
			t.Errorf("no row in %s", table)
		}
	}
}

func TestLargeImport(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	a.exec(t, `INSERT INTO timeline_events (user_id, event_type, entity_type, entity_id, payload, occurred_at)
		SELECT $1, 'task.completed', 'task', '`+id(703)+`', '{"title": "Daftar lomba"}', '2026-01-01'::timestamptz + n * interval '10 minutes'
		FROM generate_series(1, 45000) n`, owner.user)
	a.exec(t, `INSERT INTO notes (user_id, title, body)
		SELECT $1, 'Catatan ' || n, repeat('Isi catatan yang cukup panjang untuk hari ini. ', 40) || '[[goal:`+id(201)+`]]'
		FROM generate_series(1, 5000) n`, owner.user)
	zipped, data := owner.export(t)
	start := time.Now()
	result := target.restore(t, zipped)
	took := time.Since(start)
	rows := 0
	for _, n := range result.Counts {
		rows += n
	}
	t.Logf("%d rows, %d MB of JSON in a %d MB zip: %s", rows, len(data)>>20, len(zipped)>>20, took.Round(10*time.Millisecond))
	if rows < 50_000 {
		t.Errorf("rows = %d", rows)
	}
	// One query per row would take far longer.
	if took > 3*time.Minute {
		t.Errorf("the import took %s", took)
	}
}
