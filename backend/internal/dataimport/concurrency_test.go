package dataimport

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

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
	targets := writing(len(Targets()), func(context.Context, pgx.Tx) error {
		close(reached)
		select {
		case <-finish:
		case <-t.Context().Done():
		}
		return nil
	})
	service := NewService(a.areas, targets, time.Now)
	go func() {
		_, err := service.run(t.Context(), user.user, zipped, false)
		done <- err
	}()
	select {
	case <-reached:
	case err := <-done:
		t.Fatalf("the import ended before its first write: %v", err)
	}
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

// Each write begins while the import holds its locks and has not written the tables yet.
// A write that then waits with a key in a unique index makes the import wait for it in
// turn, and PostgreSQL ends one of the two.
func TestEveryWriteDuringImport(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner := a.signIn(t, "owner")
	owner.seed(t)
	zipped, _ := owner.export(t)
	keys, err := secret.ParseKeys(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}

	send := func(method, path, body string) func(account) (int, error) {
		return func(user account) (int, error) {
			req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
			req.Header.Set("Cookie", "viastra_session="+user.token)
			rec := httptest.NewRecorder()
			a.router.ServeHTTP(rec, req)
			return rec.Code, nil
		}
	}
	writes := map[string]func(account) (int, error){
		// The file has a row with the same key as each of the first four.
		"mood":          send(http.MethodPatch, "/api/daily-logs/2026-12-20", `{"mood":2}`),
		"log note":      send(http.MethodPatch, "/api/daily-logs/2026-12-21", `{"note":"Mine"}`),
		"review":        send(http.MethodPatch, "/api/reviews/weekly/2026-12-21", `{"nextFocus":"Mine"}`),
		"settings":      send(http.MethodPatch, "/api/settings/notifications", `{"checkInTime":"08:00"}`),
		"area":          send(http.MethodPost, "/api/areas", `{"name":"Mine","color":"blue","icon":"circle"}`),
		"default areas": send(http.MethodGet, "/api/areas", ""),
		"goal document": send(http.MethodPost, "/api/goals/import", `{"markdown":"---\nformat: viastra-goals/v1\nperiod: 2027\n---\n## Area: Mine\n### Goal: Read\n","dryRun":false}`),
		"task":          send(http.MethodPost, "/api/tasks", `{"title":"Mine"}`),
		"achievement":   send(http.MethodPost, "/api/achievements", `{"title":"Mine"}`),
		"affirmation":   send(http.MethodPost, "/api/affirmations", `{"content":"Mine"}`),
		"today":         send(http.MethodGet, "/api/affirmations/today", ""),
		"vision item":   send(http.MethodPost, "/api/vision-items", `{"title":"Mine"}`),
		"wish":          send(http.MethodPost, "/api/wishlist", `{"title":"Mine"}`),
		"note":          send(http.MethodPost, "/api/notes", `{"title":"Mine","body":"[[goal:`+id(201)+`]]"}`),
		"inbox":         send(http.MethodPost, "/api/inbox", `{"content":"Mine"}`),
		"profile":       send(http.MethodPatch, "/api/me", `{"locale":"id"}`),
		"sign-in": func(user account) (int, error) {
			_, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: "google-" + user.name, Email: user.name + "@example.com", Name: "New"})
			return http.StatusOK, err
		},
		"old session": func(user account) (int, error) {
			if _, err := a.db.Exec(t.Context(), "UPDATE sessions SET expires_at = now() + interval '1 day' WHERE user_id = $1", user.user); err != nil {
				return 0, err
			}
			return send(http.MethodGet, "/api/notes", "")(user)
		},
		"integration": func(user account) (int, error) {
			return http.StatusOK, integrations.NewService(a.db, keys).Connect(t.Context(), user.user, "google", nil, integrations.Tokens{Access: secret.New("a"), Refresh: secret.New("b")})
		},
	}
	n := 0
	for name, write := range writes {
		user := a.signIn(t, fmt.Sprintf("user%d", n))
		n++
		type result struct {
			code int
			err  error
		}
		done := make(chan result, 1)
		targets := writing(1, func(ctx context.Context, tx pgx.Tx) error {
			var pid uint32
			if err := tx.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
				return err
			}
			go func() {
				code, err := write(user)
				done <- result{code, err}
			}()
			for len(done) == 0 && !a.blocks(t, pid) {
				time.Sleep(5 * time.Millisecond)
			}
			return nil
		})
		if _, err := NewService(a.areas, targets, time.Now).run(t.Context(), user.user, zipped, false); err != nil {
			// The write may not have begun, so nothing would ever arrive in done.
			t.Fatalf("%s: the import failed: %v", name, err)
		}
		if got := <-done; got.err != nil || got.code != http.StatusOK && got.code != http.StatusCreated {
			t.Errorf("%s: the write failed: %d %v", name, got.code, got.err)
		}
		switch name {
		case "mood":
			// It came after the import, so it changes the log of the file.
			if log := user.get(t, "/api/daily-logs/2026-12-20"); !strings.Contains(log, `"mood":2`) || !strings.Contains(log, "Hari yang baik") {
				t.Errorf("log = %s", log)
			}
		case "review":
			if review := user.get(t, "/api/reviews/weekly/2026-12-21"); !strings.Contains(review, "Mine") || !strings.Contains(review, "Lancar") {
				t.Errorf("review = %s", review)
			}
		}
	}
	if text := a.logs.String(); text != "" {
		t.Errorf("logged %s", text)
	}
}

// blocks reports whether a query waits for the backend.
func (a *testApp) blocks(t *testing.T, pid uint32) bool {
	t.Helper()
	var waiting bool
	if err := a.db.QueryRow(t.Context(), "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1::integer = ANY (pg_blocking_pids(pid)))", pid).Scan(&waiting); err != nil {
		t.Error(err)
		return true
	}
	return waiting
}

// A change to areas, goals or tasks holds the lock of the areas before it adds a row.
// The import has to wait there too, before it locks the user.
func TestImportWaitsForTheLockOfTheAreas(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, user := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	zipped, _ := owner.export(t)
	done := make(chan error, 1)
	err := a.areas.WithLock(t.Context(), user.user, func(tx pgx.Tx) error {
		var pid uint32
		if err := tx.QueryRow(t.Context(), "SELECT pg_backend_pid()").Scan(&pid); err != nil {
			return err
		}
		go func() {
			_, err := a.service.run(t.Context(), user.user, zipped, false)
			done <- err
		}()
		for !a.blocks(t, pid) {
			if len(done) > 0 {
				t.Fatal("the import did not wait")
			}
			time.Sleep(5 * time.Millisecond)
		}
		_, err := tx.Exec(t.Context(), "INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, 'Mine', 'blue', 'circle', 1)", user.user)
		return err
	})
	if err != nil {
		t.Errorf("the change: %v", err)
	}
	if err := <-done; !errors.Is(err, archive.ErrNotEmpty) {
		t.Errorf("the import: %v", err)
	}
}

// A file with a problem must not make anyone wait.
func TestFileIsCheckedBeforeTheLock(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, user := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	_, data := owner.export(t)
	// The change that the user is making right now never ends.
	tx, err := a.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if err := auth.HoldOffImport(t.Context(), tx, user.user); err != nil {
		t.Fatal(err)
	}
	body := edited(t, data, func(f file) { f.rows("timelineEvents")[0].(row)["source"] = "nowhere" })
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	_, err = a.service.run(ctx, user.user, body, false)
	if invalid, ok := errors.AsType[invalidFile](err); !ok || invalid.problems[0].Field != "source" {
		t.Errorf("error = %v", err)
	}
}

// Every import that is running keeps its file in memory.
func TestServerRunsFewImportsAtOnce(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner := a.signIn(t, "owner")
	owner.seed(t)
	zipped, _ := owner.export(t)
	var wg sync.WaitGroup
	var uploads []*io.PipeWriter
	for i := range maxRunning {
		user := a.signIn(t, fmt.Sprintf("user%d", i))
		body, upload := io.Pipe()
		uploads = append(uploads, upload)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/import", body)
		req.Header.Set("Cookie", "viastra_session="+user.token)
		wg.Go(func() {
			rec := httptest.NewRecorder()
			a.router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Errorf("import %d = %d %s", i, rec.Code, rec.Body)
			}
		})
		// It is read once the import has its slot.
		if _, err := upload.Write(zipped[:1]); err != nil {
			t.Fatal(err)
		}
	}
	other := a.signIn(t, "other")
	other.wantRefused(t, zipped, http.StatusServiceUnavailable, "server_busy")
	for _, upload := range uploads {
		if _, err := io.Copy(upload, bytes.NewReader(zipped[1:])); err != nil {
			t.Fatal(err)
		}
		if err := upload.Close(); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
	other.restore(t, zipped)
}

func TestImportTakesLimitedTime(t *testing.T) {
	t.Parallel()
	a := newTestApp(t)
	owner, user := a.signIn(t, "owner"), a.signIn(t, "other")
	owner.seed(t)
	zipped, _ := owner.export(t)

	// A stuck database.
	stuck := writing(len(Targets()), func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT pg_sleep(10)")
		return err
	})
	limited := user.importing(stuck, func(h *Handler) { h.importTimeout = 2 * time.Second })
	limited.wantRefused(t, zipped, http.StatusServiceUnavailable, "import_timeout")
	if text := a.logs.String(); text != "" {
		t.Errorf("logged %s", text)
	}

	// Only a real connection has a deadline.
	post := func(app account, body io.Reader) (int, string) {
		server := httptest.NewServer(app.router)
		defer server.Close()
		defer server.CloseClientConnections()
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/api/import?dryRun=false", body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", "viastra_session="+user.token)
		resp, err := server.Client().Do(req)
		if err != nil {
			return 0, err.Error()
		}
		defer func() { _ = resp.Body.Close() }()
		text, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(text)
	}
	hasty := func(h *Handler) { h.uploadTimeout = time.Second }
	stalled, upload := io.Pipe()
	defer func() { _ = upload.Close() }()
	go func() { _, _ = upload.Write(zipped[:1]) }()
	if code, text := post(user.importing(Targets(), hasty), stalled); code != http.StatusBadRequest || !strings.Contains(text, "upload_failed") {
		t.Errorf("stalled upload = %d %s", code, text)
	}
	// The deadline is only for the upload, not for the import that follows.
	slow := writing(len(Targets()), func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "SELECT pg_sleep(2)")
		return err
	})
	if code, text := post(user.importing(slow, hasty), bytes.NewReader(zipped)); code != http.StatusOK {
		t.Errorf("slow import = %d %s", code, text)
	}
}

func TestRefusedByDatabase(t *testing.T) {
	for code, refused := range map[string]bool{
		"22003": true, "23514": true, "54000": true, // The value is too large, breaks a rule or exceeds a limit.
		"40P01": false, "53100": false, "57014": false, "08006": false, // Not the fault of the file.
	} {
		_, ok := errors.AsType[invalidFile](refusedByDatabase(&pgconn.PgError{Code: code}))
		if ok != refused {
			t.Errorf("%s: refused = %v", code, ok)
		}
	}
}
