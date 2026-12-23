package dataimport

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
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
		"notes":                 `INSERT INTO notes (user_id, title, archived_at) VALUES ($1, 'Mine', now());`,
		"inbox_items":           `INSERT INTO inbox_items (user_id, content) VALUES ($1, 'Mine');`,
		"daily_logs":            `INSERT INTO daily_logs (user_id, log_date) VALUES ($1, '2026-12-01');`,
		"reviews":               `INSERT INTO reviews (user_id, kind, period_start) VALUES ($1, 'monthly', '2026-12-01');`,
		"timeline_events":       `INSERT INTO timeline_events (user_id, event_type, entity_type, entity_id, payload) VALUES ($1, 'note.created', 'note', uuidv7(), '{"title": "Mine"}');`,
	}
	// Settings are replaced, sessions stay, and links follow from the texts.
	replaced := map[string]bool{"notification_settings": true, "sessions": true, "links": true}
	for i, table := range a.userTables(t) {
		insert, ok := inserts[table]
		if replaced[table] {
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
		targets := append(Targets()[:i:i], func(context.Context, pgx.Tx, pgtype.UUID, *archive.Reader) error { return broken })
		service := NewService(a.areas, targets, func() time.Time { return testNow })
		if _, err := service.run(t.Context(), target.user, zipped, false); !errors.Is(err, broken) {
			t.Errorf("after %d modules: %v", i, err)
		}
	}
	// A value that only the database refuses is a problem of the file.
	twice := append(Targets(), func(ctx context.Context, tx pgx.Tx, user pgtype.UUID, _ *archive.Reader) error {
		_, err := tx.Exec(ctx, "INSERT INTO areas SELECT * FROM areas WHERE user_id = $1", user)
		return err
	})
	_, err := NewService(a.areas, twice, func() time.Time { return testNow }).run(t.Context(), target.user, zipped, false)
	if invalid, ok := errors.AsType[invalidFile](err); !ok || invalid.problems[0].Code != "refused_by_database" {
		t.Errorf("error = %v", err)
	}
	// A module that nobody calls makes its tables unknown.
	for i := range Targets() {
		targets := append(Targets()[:i:i], Targets()[i+1:]...)
		_, err := NewService(a.areas, targets, func() time.Time { return testNow }).run(t.Context(), target.user, zipped, false)
		invalid, ok := errors.AsType[invalidFile](err)
		if !ok || invalid.problems[len(invalid.problems)-1].Code != "unknown_table" {
			t.Errorf("without module %d: %v", i, err)
		}
	}
	if after := target.dump(t); after != before {
		t.Errorf("left behind %s", after)
	}
}

func TestConcurrentImports(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, target := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	zipped, _ := owner.export(t)

	// Past the check of the handler, which only one server would share.
	var wg sync.WaitGroup
	results := make([]error, 4)
	for i := range results {
		wg.Go(func() { _, results[i] = a.service.run(t.Context(), target.user, zipped, false) })
	}
	wg.Wait()
	imported := 0
	for _, err := range results {
		if err == nil {
			imported++
		} else if !errors.Is(err, archive.ErrNotEmpty) {
			t.Error(err)
		}
	}
	if imported != 1 {
		t.Errorf("%d imports went through, want 1", imported)
	}

	// The handler refuses the second before it reads the body.
	user := a.signIn(t, "user1")
	body, upload := io.Pipe()
	first := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/import", body)
	first.Header.Set("Cookie", "viastra_session="+user.token)
	rec := httptest.NewRecorder()
	wg.Go(func() { a.router.ServeHTTP(rec, first) })
	if _, err := upload.Write(zipped[:1]); err != nil {
		t.Fatal(err)
	}
	user.wantRefused(t, zipped, http.StatusConflict, "import_in_progress")
	if _, err := upload.Write(zipped[1:]); err != nil {
		t.Fatal(err)
	}
	if err := upload.Close(); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if rec.Code != http.StatusOK {
		t.Errorf("first = %d %s", rec.Code, rec.Body)
	}
}

// Notes and logs do not take the lock of the areas, so the lock on the user has to
// keep them out.
func TestImportNextToOtherWrites(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner := a.signIn(t, "owner")
	owner.seed(t)
	zipped, _ := owner.export(t)

	// A write that has begun first is seen.
	user := a.signIn(t, "user1")
	tx, err := a.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// A failure must not leave a transaction open, because the cleanup waits for it.
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "INSERT INTO notes (user_id, title) VALUES ($1, 'Mine')", user.user); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := a.service.run(t.Context(), user.user, zipped, false)
		done <- err
	}()
	a.waitForLock(t)
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, archive.ErrNotEmpty) {
		t.Errorf("import after a write: %v", err)
	}

	// A write that begins during the import waits for its end.
	user = a.signIn(t, "user2")
	reached, finish := make(chan struct{}), make(chan struct{})
	targets := append(Targets(), func(context.Context, pgx.Tx, pgtype.UUID, *archive.Reader) error {
		close(reached)
		select {
		case <-finish:
		case <-t.Context().Done():
		}
		return nil
	})
	service := NewService(a.areas, targets, func() time.Time { return testNow })
	go func() {
		_, err := service.run(t.Context(), user.user, zipped, false)
		done <- err
	}()
	<-reached
	wrote := make(chan int, 1)
	go func() { wrote <- user.send(t, http.MethodPost, "/api/notes", []byte(`{"title":"Mine"}`)).Code }()
	a.waitForLock(t)
	close(finish)
	if err := <-done; err != nil {
		t.Errorf("import during a write: %v", err)
	}
	if code := <-wrote; code != http.StatusCreated {
		t.Errorf("write after the import = %d", code)
	}
}

// waitForLock returns when a query of this test waits for another one.
func (a *testApp) waitForLock(t *testing.T) {
	t.Helper()
	for range 500 {
		var waiting bool
		if err := a.db.QueryRow(t.Context(), `
			SELECT EXISTS (SELECT 1 FROM pg_locks l JOIN pg_stat_activity s USING (pid)
			               WHERE NOT l.granted AND pg_blocking_pids(s.pid) <> '{}' AND EXISTS (
			                   SELECT 1 FROM pg_locks held WHERE held.pid = ANY (pg_blocking_pids(s.pid))
			                     AND held.relation = to_regclass('users')))`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("nothing waits for a lock")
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
	if took > time.Minute {
		t.Errorf("the import took %s", took)
	}
}
