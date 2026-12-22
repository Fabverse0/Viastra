package export

import (
	"context"
	"errors"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

func TestFailedExportIsAnErrorResponse(t *testing.T) {
	var fail func(context.Context, pgx.Tx, *archive.Archive) error
	a := newTestApp(t, func(ctx context.Context, tx pgx.Tx, _ pgtype.UUID, out *archive.Archive) error {
		if fail == nil {
			return nil
		}
		return fail(ctx, tx, out)
	})
	token, user := a.signIn(t, "owner")
	a.seed(t, user, "1")
	for name, failure := range map[string]func(context.Context, pgx.Tx, *archive.Archive) error{
		"module": func(context.Context, pgx.Tx, *archive.Archive) error { return errors.New("broken") },
		"query": func(ctx context.Context, tx pgx.Tx, _ *archive.Archive) error {
			_, err := tx.Exec(ctx, "SELECT 1/0")
			return err
		},
		"write to the snapshot": func(ctx context.Context, tx pgx.Tx, _ *archive.Archive) error {
			_, err := tx.Exec(ctx, "DELETE FROM daily_focus")
			return err
		},
		"lost connection": func(ctx context.Context, tx pgx.Tx, _ *archive.Archive) error {
			return tx.Conn().Close(ctx)
		},
		"member used twice": func(_ context.Context, _ pgx.Tx, out *archive.Archive) error { return out.Table("notes") },
		"panic":             func(context.Context, pgx.Tx, *archive.Archive) error { panic("broken") },
	} {
		fail = failure
		rec := a.get(t, token)
		if name == "panic" {
			// The recovering middleware answers this one in plain text.
			if rec.Code != http.StatusInternalServerError {
				t.Errorf("%s: status = %d", name, rec.Code)
			}
			a.wantNoTempFiles(t)
			continue
		}
		t.Run(name, func(t *testing.T) { a.wantError(t, rec, http.StatusInternalServerError, "internal") })
	}
	// A failure does not take the user's turn away.
	fail = nil
	a.download(t, token)
}

func TestExportWithoutRoomForTemporaryFiles(t *testing.T) {
	a := newTestApp(t)
	token, _ := a.signIn(t, "owner")
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, a.tempDir+string(os.PathSeparator)+"missing")
	}
	a.wantError(t, a.get(t, token), http.StatusInternalServerError, "internal")
}

func TestExportReadsOneSnapshot(t *testing.T) {
	var a *testApp
	var user pgtype.UUID
	a = newTestApp(t)
	// Runs after the first module, so the snapshot exists. The rest must not see it.
	change := func(ctx context.Context, _ pgx.Tx, _ pgtype.UUID, _ *archive.Archive) error {
		_, err := a.db.Exec(ctx, `INSERT INTO notes (user_id, title) VALUES ($1, 'Too late')`, user)
		return err
	}
	a.service.sources = append([]Source{a.service.sources[0], change}, a.service.sources[1:]...)
	var token string
	token, user = a.signIn(t, "owner")
	if rows := a.download(t, token).rows(t, "notes"); len(rows) != 0 {
		t.Errorf("notes = %v, want none", rows)
	}
	if rows := a.download(t, token).rows(t, "notes"); len(rows) != 1 {
		t.Errorf("notes = %v, want the one of the first export", rows)
	}
}

func TestOneExportPerUserAtATime(t *testing.T) {
	started, release := make(chan struct{}), make(chan struct{})
	var owner pgtype.UUID
	a := newTestApp(t, func(_ context.Context, _ pgx.Tx, userID pgtype.UUID, _ *archive.Archive) error {
		if userID == owner {
			started <- struct{}{}
			<-release
		}
		return nil
	})
	token, id := a.signIn(t, "owner")
	owner = id
	otherToken, _ := a.signIn(t, "other")

	first := make(chan int)
	go func() {
		rec := httptest.NewRecorder()
		a.router.ServeHTTP(rec, newRequest(t, token, exportPath))
		first <- rec.Code
	}()
	<-started
	rec := a.get(t, token)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), `"export_in_progress"`) {
		t.Errorf("second export = %d %s", rec.Code, rec.Body)
	}
	if rec := a.get(t, otherToken); rec.Code != http.StatusOK {
		t.Errorf("another user's export = %d %s", rec.Code, rec.Body)
	}
	close(release)
	if code := <-first; code != http.StatusOK {
		t.Errorf("first export = %d", code)
	}
	go func() { <-started }()
	a.download(t, token)
}

func TestDisconnectedClientLeavesNothingBehind(t *testing.T) {
	building := make(chan struct{}, 1)
	block := true
	a := newTestApp(t, func(ctx context.Context, _ pgx.Tx, _ pgtype.UUID, _ *archive.Archive) error {
		if !block {
			return nil
		}
		building <- struct{}{}
		<-ctx.Done()
		return ctx.Err()
	})
	token, user := a.signIn(t, "owner")
	server := httptest.NewServer(a.router)
	defer server.Close()
	get := func(ctx context.Context) (*http.Response, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL+exportPath, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", "viastra_session="+token)
		return server.Client().Do(req)
	}
	// The handler ends on its own time after the client has gone.
	wantFinished := func(when string) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			entries, err := os.ReadDir(a.tempDir)
			if err != nil {
				t.Fatal(err)
			}
			if _, busy := a.handler.running.Load(user); len(entries) == 0 && !busy {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: files %v, still running", when, entries)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		<-building
		cancel()
	}()
	if resp, err := get(ctx); err == nil {
		_ = resp.Body.Close()
		t.Error("the cancelled request succeeded")
	}
	wantFinished("while building")

	// Random text does not compress, so the response is larger than any socket buffer.
	block = false
	random := make([]byte, 200*1024)
	for i := range random {
		random[i] = byte('0' + rand.IntN(75)) //nolint:gosec // Only filler.
	}
	a.exec(t, `INSERT INTO inbox_items (user_id, content) SELECT $1, $2 || n FROM generate_series(1, 100) n`, user, string(random))
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	resp, err := get(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if _, err := io.CopyN(io.Discard, resp.Body, 1024); err != nil || resp.ContentLength < 1<<20 {
		t.Fatalf("length = %d, %v", resp.ContentLength, err)
	}
	cancel()
	wantFinished("while sending")
}
