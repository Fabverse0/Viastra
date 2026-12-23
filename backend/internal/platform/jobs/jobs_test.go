package jobs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const (
	token  = "test-token-that-is-long-enough-1234"
	bearer = "Bearer " + token
)

// syncBuffer is a log that an abandoned job may still write to.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func newRunner(db *pgxpool.Pool, jobs ...Job) (*Runner, *syncBuffer) {
	log := &syncBuffer{}
	return NewRunner(db, slog.New(slog.NewTextHandler(log, nil)), jobs...), log
}

func succeed(context.Context) error { return nil }

func wantStatuses(t *testing.T, results []Result, want ...string) {
	t.Helper()
	got := make([]string, len(results))
	for i, result := range results {
		got[i] = result.Name + " " + result.Status
	}
	if strings.Join(got, ", ") != strings.Join(want, ", ") {
		t.Errorf("results = %q, want %q", got, want)
	}
}

func TestOneBadJobDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	runner, log := newRunner(dbtest.New(t),
		Job{"fails", func(context.Context) error { return errors.New("private detail") }},
		Job{"panics", func(context.Context) error { panic("panic detail") }},
		Job{"works", succeed},
	)
	// The second run shows that no lock was left behind.
	for range 2 {
		wantStatuses(t, runner.Run(t.Context()), "fails failed", "panics failed", "works ok")
	}
	for _, detail := range []string{"private detail", "panic detail", "job=fails", "job=panics", "jobs_test.go"} {
		if !strings.Contains(log.String(), detail) {
			t.Errorf("the log does not mention %q", detail)
		}
	}
}

// The short limit also covers "works", which is fine: it never looks at its
// context, and the long grace gives it time to report on a busy machine.
func TestJobThatRunsTooLong(t *testing.T) {
	t.Parallel()
	runner, _ := newRunner(dbtest.New(t),
		Job{"slow", func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		}},
		Job{"works", succeed},
	)
	runner.timeout, runner.grace = time.Millisecond, time.Minute
	for range 2 {
		wantStatuses(t, runner.Run(t.Context()), "slow timed_out", "works ok")
	}
}

func TestDefaultTimeLimit(t *testing.T) {
	t.Parallel()
	before := time.Now()
	runner, _ := newRunner(dbtest.New(t), Job{"checks", func(ctx context.Context) error {
		deadline, ok := ctx.Deadline()
		if !ok || deadline.Before(before.Add(time.Minute)) || deadline.After(time.Now().Add(time.Minute)) {
			t.Errorf("the deadline is %v after the start, want one minute", deadline.Sub(before))
		}
		return nil
	}})
	wantStatuses(t, runner.Run(t.Context()), "checks ok")
}

// A job that ignores its context cannot be stopped from the outside.
func TestStuckJobIsReportedUntilItEnds(t *testing.T) {
	t.Parallel()
	release := make(chan struct{})
	var runs atomic.Int32
	stuck := Job{"stuck", func(context.Context) error {
		runs.Add(1)
		<-release
		return nil
	}}
	db := dbtest.New(t)
	runner, _ := newRunner(db, stuck)
	runner.timeout, runner.grace = time.Millisecond, time.Millisecond
	wantStatuses(t, runner.Run(t.Context()), "stuck timed_out")

	runner.jobs = []Job{stuck, {"works", succeed}}
	runner.timeout, runner.grace = time.Minute, time.Minute
	// The database may end the lock early, and that must not start a second run.
	if _, err := db.Exec(t.Context(), `SELECT pg_terminate_backend(pid) FROM pg_locks
		WHERE locktype = 'advisory' AND pid IN (SELECT pid FROM pg_stat_activity WHERE state = 'idle in transaction')
		  AND (classid::bigint << 32 | objid::bigint) = hashtextextended('jobs:' || current_schema() || ':stuck', 0)`); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		wantStatuses(t, runner.Run(t.Context()), "stuck stuck", "works ok")
	}
	close(release)
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(10 * time.Millisecond) {
		if _, unfinished := runner.unfinished.Load("stuck"); !unfinished {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the job is still marked as unfinished")
		}
	}
	if runs.Load() != 1 {
		t.Errorf("the stuck job ran %d times at once", runs.Load())
	}
	wantStatuses(t, runner.Run(t.Context()), "stuck ok", "works ok")
}

func TestServersDoNotRunTheSameJobTwice(t *testing.T) {
	t.Parallel()
	db := dbtest.New(t)
	started, release := make(chan struct{}, 1), make(chan struct{})
	var runs atomic.Int32
	job := Job{"once", func(context.Context) error {
		runs.Add(1)
		started <- struct{}{}
		<-release
		return nil
	}}
	first, _ := newRunner(db, job)
	// Another server has its own Runner. Only the database connects the two.
	second, _ := newRunner(db, job, Job{"other", succeed})

	done := make(chan []Result, 1)
	go func() { done <- first.Run(t.Context()) }()
	<-started
	wantStatuses(t, second.Run(t.Context()), "once skipped", "other ok")
	if runs.Load() != 1 {
		t.Errorf("the job ran %d times, want once", runs.Load())
	}
	close(release)
	wantStatuses(t, <-done, "once ok")
	wantStatuses(t, second.Run(t.Context()), "once ok", "other ok")
}

// The job holds both connections of the pool. A second call that wanted one of
// them, even for a job that is free, would have to wait.
func TestSecondCallTakesNoConnection(t *testing.T) {
	t.Parallel()
	cfg := dbtest.New(t).Config()
	cfg.MaxConns = 2
	db, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	started, release := make(chan struct{}), make(chan struct{})
	runner, _ := newRunner(db,
		Job{"busy", func(ctx context.Context) error {
			return db.AcquireFunc(ctx, func(*pgxpool.Conn) error {
				close(started)
				<-release
				return nil
			})
		}},
		Job{"free", succeed},
	)
	done := make(chan []Result, 1)
	go func() { done <- runner.Run(t.Context()) }()
	<-started
	wantStatuses(t, runner.Run(t.Context()), "busy skipped", "free skipped")
	close(release)
	wantStatuses(t, <-done, "busy ok", "free ok")
}

func TestUnreachableDatabase(t *testing.T) {
	t.Parallel()
	db := dbtest.New(t)
	closed, err := pgxpool.NewWithConfig(t.Context(), db.Config())
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	runner, _ := newRunner(closed, Job{"never", func(context.Context) error {
		t.Error("the job ran without its lock")
		return nil
	}})
	wantStatuses(t, runner.Run(t.Context()), "never failed")
}

// endpoint returns the real router with the jobs endpoint on it.
func endpoint(t *testing.T, stopping context.Context, runner *Runner, token string) http.Handler {
	t.Helper()
	router, err := httpserver.NewRouter(slog.New(slog.DiscardHandler), nil, "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}
	NewHandler(stopping, runner, secret.New(token)).Register(router)
	return router
}

func call(ctx context.Context, router http.Handler, method string, headers map[string]string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, method, "/api/internal/jobs/run", nil)
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func TestEndpointChecksTheToken(t *testing.T) {
	t.Parallel()
	var runs atomic.Int32
	runner, _ := newRunner(dbtest.New(t), Job{"count", func(context.Context) error {
		runs.Add(1)
		return nil
	}})
	router := endpoint(t, t.Context(), runner, token)
	for _, authorization := range []string{
		"", "Bearer", "Bearer ", "Bearer wrong", token, "Basic " + token, bearer + "x", bearer[:len(bearer)-1], bearer + " ", "Bearer  " + token,
	} {
		rec := call(t.Context(), router, http.MethodPost, map[string]string{"Authorization": authorization})
		if rec.Code != http.StatusUnauthorized || strings.TrimSpace(rec.Body.String()) != `{"error":"unauthenticated"}` {
			t.Errorf("Authorization %q = %d %s", authorization, rec.Code, rec.Body)
		}
	}
	// A browser on another site is refused even with the right token.
	for name, value := range map[string]string{"Origin": "https://evil.example", "Sec-Fetch-Site": "cross-site"} {
		if rec := call(t.Context(), router, http.MethodPost, map[string]string{"Authorization": bearer, name: value}); rec.Code != http.StatusForbidden {
			t.Errorf("%s: status = %d, want 403", name, rec.Code)
		}
	}
	if rec := call(t.Context(), router, http.MethodGet, map[string]string{"Authorization": bearer}); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET = %d, want 405", rec.Code)
	}
	if runs.Load() != 0 {
		t.Fatalf("the job ran %d times without permission", runs.Load())
	}

	// A caller that is not a browser sends neither Origin nor Sec-Fetch-Site.
	for _, authorization := range []string{bearer, "bearer " + token} {
		rec := call(t.Context(), router, http.MethodPost, map[string]string{"Authorization": authorization})
		var body struct{ Jobs []Result }
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("run = %d %s", rec.Code, rec.Body)
		}
		wantStatuses(t, body.Jobs, "count ok")
	}
	if runs.Load() != 2 {
		t.Errorf("the job ran %d times, want 2", runs.Load())
	}
}

func TestEndpointWithoutTokenDoesNotExist(t *testing.T) {
	t.Parallel()
	runner, _ := newRunner(nil, Job{"never", succeed})
	router := endpoint(t, t.Context(), runner, "")
	unknown := httptest.NewRecorder()
	router.ServeHTTP(unknown, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/unknown", nil))
	for _, method := range []string{http.MethodPost, http.MethodGet} {
		for _, authorization := range []string{"", "Bearer ", bearer} {
			rec := call(t.Context(), router, method, map[string]string{"Authorization": authorization})
			if rec.Code != http.StatusNotFound || rec.Body.String() != unknown.Body.String() {
				t.Errorf("%s with %q = %d %s", method, authorization, rec.Code, rec.Body)
			}
		}
	}
}

func TestEndpointReportsFailureWithoutDetails(t *testing.T) {
	t.Parallel()
	runner, _ := newRunner(dbtest.New(t),
		Job{"fails", func(context.Context) error { return errors.New("private detail") }},
		Job{"works", succeed},
	)
	rec := call(t.Context(), endpoint(t, t.Context(), runner, token), http.MethodPost, map[string]string{"Authorization": bearer})
	if rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "detail") {
		t.Errorf("response = %d %s", rec.Code, rec.Body)
	}
	var body struct{ Jobs []Result }
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	wantStatuses(t, body.Jobs, "fails failed", "works ok")
}

func TestStatusCode(t *testing.T) {
	t.Parallel()
	for status, want := range map[string]int{
		statusOK: 200, statusSkipped: 200, statusFailed: 500, statusTimedOut: 500, statusStuck: 500,
	} {
		if got := statusCode([]Result{{Status: statusOK}, {Status: status}, {Status: statusOK}}); got != want {
			t.Errorf("%s = %d, want %d", status, got, want)
		}
	}
}

// A cron service gives up waiting long before a slow job is done.
func TestJobsOutliveTheCallerButNotTheServer(t *testing.T) {
	t.Parallel()
	var finish func(ctx context.Context) error
	runner, _ := newRunner(dbtest.New(t), Job{"slow", func(ctx context.Context) error { return finish(ctx) }})
	runner.grace = time.Minute
	stopping, stop := context.WithCancel(t.Context())
	router := endpoint(t, stopping, runner, token)

	caller, hangUp := context.WithCancel(t.Context())
	finish = func(ctx context.Context) error {
		hangUp()
		return ctx.Err()
	}
	if rec := call(caller, router, http.MethodPost, map[string]string{"Authorization": bearer}); rec.Code != http.StatusOK {
		t.Errorf("after the caller left = %d %s", rec.Code, rec.Body)
	}

	finish = func(ctx context.Context) error {
		stop()
		<-ctx.Done()
		return ctx.Err()
	}
	// It says "failed" and not "timed_out", so it did not wait for the time limit.
	rec := call(t.Context(), router, http.MethodPost, map[string]string{"Authorization": bearer})
	if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), `"failed"`) {
		t.Errorf("while the server stops = %d %s", rec.Code, rec.Body)
	}
}
