package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/live"
	"github.com/Fabverse0/viastra/backend/internal/platform/config"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const eventLine = "event: changed"

type app struct {
	t      *testing.T
	pool   *pgxpool.Pool
	router chi.Router
	server *httptest.Server
	auth   *auth.Service
	stop   context.CancelFunc
}

// newApp serves the same routes as the real program.
func newApp(t *testing.T) *app {
	t.Helper()
	emails := []string{"owner@example.com", "other@example.com"}
	for i := range 100 {
		emails = append(emails, fmt.Sprintf("user%d@example.com", i))
	}
	cfg := config.Config{
		BaseURL: "http://localhost:5173", AllowedEmails: emails,
		JobsToken: secret.New(strings.Repeat("x", 32)),
	}
	pool := dbtest.New(t)
	stopping, stop := context.WithCancel(t.Context())
	router, err := newRouter(stopping, cfg, slog.New(slog.DiscardHandler), pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	return &app{
		t: t, pool: pool, router: router, stop: stop,
		server: httptest.NewTestServer(t, router), auth: auth.NewService(pool, emails),
	}
}

func (a *app) signIn(name string) string {
	a.t.Helper()
	token, err := a.auth.SignIn(a.t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		a.t.Fatal(err)
	}
	return token
}

type response struct {
	status int
	body   io.ReadCloser // Closed when the test ends.
}

func (a *app) send(method, path, token, body string) response {
	a.t.Helper()
	// Only a stream that fails to do what a test expects reaches this limit.
	ctx, cancel := context.WithTimeout(a.t.Context(), time.Minute)
	a.t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, method, "http://viastra.example"+path, strings.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	req.Header.Set("Cookie", "viastra_session="+token)
	res, err := a.server.Client().Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	a.t.Cleanup(func() { _ = res.Body.Close() })
	return response{status: res.StatusCode, body: res.Body}
}

type stream struct {
	t     *testing.T
	lines *bufio.Scanner
	leave func() error
}

// open connects a page and reads the event that every stream starts with.
func (a *app) open(token string) stream {
	a.t.Helper()
	res := a.send(http.MethodGet, "/api/events", token, "")
	if res.status != http.StatusOK {
		a.t.Fatalf("status = %d, want 200", res.status)
	}
	s := stream{t: a.t, lines: bufio.NewScanner(res.body), leave: res.body.Close}
	s.wantChanged()
	return s
}

func (s stream) wantChanged() {
	s.t.Helper()
	if !s.next() {
		s.t.Fatalf("the stream ended without an event: %v", s.lines.Err())
	}
}

func (s stream) wantEnd() {
	s.t.Helper()
	if s.next() {
		s.t.Fatal("received an event, want the end of the stream")
	}
	if err := s.lines.Err(); err != nil {
		s.t.Fatalf("the stream did not end by itself: %v", err)
	}
}

// next reports whether another event arrives before the stream ends.
func (s stream) next() bool {
	for s.lines.Scan() {
		if s.lines.Text() == eventLine {
			return true
		}
	}
	return false
}

// settle leaves an event that should not exist the time to arrive, which is more
// than the second in which a stream holds events back.
func settle() { time.Sleep(1300 * time.Millisecond) }

// Writes that no open page is told about. They run without a signed-in user.
var unannounced = []string{
	"POST /api/auth/logout",       // Its streams end with the session.
	"POST /api/internal/jobs/run", // A job that changes what a user sees has to publish it itself.
	"POST /api/mcp",               // Only a new proposal changes something, and that is announced on its own.
}

// Every route that can change data has to reach the other devices, including the
// routes that do not exist yet. Each is called with its own middleware and an
// endpoint that always succeeds.
func TestEveryWriteIsAnnounced(t *testing.T) {
	a := newApp(t)
	var open []string
	// Each route has its own user, so that all pages wait for their event together.
	pages := map[string]stream{}
	err := chi.Walk(a.router, func(method, route string, _ http.Handler, middlewares ...func(http.Handler) http.Handler) error {
		if slices.Contains([]string{http.MethodGet, http.MethodHead, http.MethodOptions}, method) {
			return nil
		}
		name := method + " " + route
		handler := chi.Chain(middlewares...).HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
		call := func(cookie string) int {
			rec := httptest.NewRecorder()
			r := httptest.NewRequestWithContext(t.Context(), method, "/api/any", nil)
			r.Header.Set("Cookie", cookie)
			handler.ServeHTTP(rec, r)
			return rec.Code
		}
		if call("") != http.StatusUnauthorized {
			open = append(open, name)
			return nil
		}
		token := a.signIn(fmt.Sprintf("user%d", len(pages)))
		pages[name] = a.open(token)
		if status := call("viastra_session=" + token); status != http.StatusNoContent {
			t.Fatalf("%s: status = %d, want 204", name, status)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, page := range pages {
		if !page.next() {
			t.Fatalf("%s changes data without telling the other devices", name)
		}
	}
	slices.Sort(open)
	if !slices.Equal(open, unannounced) {
		t.Errorf("writes outside RequireUser = %q, want %q", open, unannounced)
	}
	if len(pages) < 20 {
		t.Errorf("checked %d writes, which cannot be all of them", len(pages))
	}
}

func TestChangeReachesTheOtherDevice(t *testing.T) {
	a := newApp(t)
	owner, other := a.open(a.signIn("owner")), a.open(a.signIn("other"))
	res := a.send(http.MethodPost, "/api/notes", a.signIn("owner"), `{"title":"Secret title"}`)
	if res.status != http.StatusCreated {
		body, _ := io.ReadAll(res.body)
		t.Fatalf("status = %d, %s", res.status, body)
	}
	owner.wantChanged()
	settle()
	a.stop()
	other.wantEnd()
}

func TestOnlyARealImportIsAnnounced(t *testing.T) {
	a := newApp(t)
	exported, err := io.ReadAll(a.send(http.MethodGet, "/api/export", a.signIn("other"), "").body)
	if err != nil {
		t.Fatal(err)
	}
	goals := func(dryRun string) string {
		return `{"markdown":"---\nformat: viastra-goals/v1\nperiod: 2027\n---\n\n## Area: Hobi\n### Goal: Lari\n",` + dryRun + `}`
	}
	for _, tt := range []struct{ name, preview, previewBody, write, writeBody string }{
		// The data import comes first, because it needs an empty account.
		{"data", "/api/import", string(exported), "/api/import?dryRun=false", string(exported)},
		{"goals", "/api/goals/import", goals(`"dryRun":true`), "/api/goals/import", goals(`"dryRun":false`)},
		{"notion", "/api/import/notion", string(docsNotionExport(t)), "/api/import/notion?dryRun=false", string(docsNotionExport(t))},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sender := a.signIn("owner")
			post := func(path, body string) {
				t.Helper()
				res := a.send(http.MethodPost, path, sender, body)
				if text, _ := io.ReadAll(res.body); res.status != http.StatusOK {
					t.Fatalf("%s = %d %s", path, res.status, text)
				}
			}
			token := a.signIn("owner")
			quiet, page := a.open(token), a.open(sender)
			post(tt.preview, tt.previewBody)
			settle()
			// The next event ends this stream instead of reaching it.
			a.send(http.MethodPost, "/api/auth/logout", token, "")
			post(tt.write, tt.writeBody)
			quiet.wantEnd()
			page.wantChanged()
		})
	}
}

func TestStreamEndsWithItsSession(t *testing.T) {
	a := newApp(t)
	end := func(sql string) func(string) {
		return func(string) {
			if _, err := a.pool.Exec(t.Context(), sql); err != nil {
				t.Fatal(err)
			}
		}
	}
	for _, tt := range []struct {
		name string
		end  func(token string)
	}{
		{"signed out", func(token string) { a.send(http.MethodPost, "/api/auth/logout", token, "") }},
		{"revoked", end("UPDATE sessions SET revoked_at = now()")},
		{"expired", end("UPDATE sessions SET expires_at = now()")},
		{"deleted", end("DELETE FROM sessions")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			token := a.signIn("owner")
			page := a.open(token)
			tt.end(token)
			a.send(http.MethodPost, "/api/notes", a.signIn("owner"), `{"title":"After"}`)
			page.wantEnd()
			if res := a.send(http.MethodGet, "/api/events", token, ""); res.status != http.StatusUnauthorized {
				t.Errorf("connecting again = %d, want 401", res.status)
			}
		})
	}
}

func TestSignOutEverywhereEndsAllStreams(t *testing.T) {
	a := newApp(t)
	laptop, phone := a.signIn("owner"), a.signIn("owner")
	pages := []stream{a.open(laptop), a.open(phone)}
	a.send(http.MethodPost, "/api/auth/logout-all", laptop, "")
	for _, page := range pages {
		page.wantEnd()
	}
}

// A stream that is stuck in a write holds the shutdown up until the write times out.
func TestShutdownOutlastsAStuckStream(t *testing.T) {
	if live.WriteTimeout < time.Second || live.WriteTimeout > shutdownTimeout/2 {
		t.Errorf("live.WriteTimeout = %v, want 1s to %v", live.WriteTimeout, shutdownTimeout/2)
	}
}

func TestShutdownEndsStreams(t *testing.T) {
	a := newApp(t)
	page := a.open(a.signIn("owner"))
	start := time.Now()
	a.stop()
	ctx, cancel := context.WithTimeout(t.Context(), shutdownTimeout)
	defer cancel()
	if err := a.server.Config.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown() error = %v", err)
	}
	if took := time.Since(start); took > shutdownTimeout/3 {
		t.Errorf("shutdown took %v", took)
	}
	page.wantEnd()
}

// An open stream must leave the connections of the pool to other requests.
func TestStreamHoldsNoDatabaseConnection(t *testing.T) {
	a := newApp(t)
	token := a.signIn("owner")
	for range 5 {
		a.open(token)
	}
	if got := a.pool.Stat().AcquiredConns(); got != 0 {
		t.Errorf("connections in use = %d, want 0", got)
	}
}

// The other tests of notifications call the job directly, so they miss one that is not
// scheduled.
func TestJobsSendNotifications(t *testing.T) {
	pool := dbtest.New(t)
	doc := docsLoad(t)
	session, _ := docsSignIn(t, pool, docsEmails[0])
	p := docsPerson{&docsApp{router: docsRouter(t.Context(), t, pool), doc: doc, coverage: docsExpect(t, doc)}, session}
	now := time.Now()
	zone := docsToday(t, now).zone
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	p.ok(t, "PATCH", "/api/me", fmt.Sprintf(`{"timeZone":%q}`, zone))
	p.ok(t, "PATCH", "/api/settings/notifications",
		fmt.Sprintf(`{"quietHours":null,"checkInTime":%q,"morningSummaryTime":null,"webPushEnabled":true}`, now.In(loc).Format("15:04")))
	p.add(t, "/api/push/devices", "%s", docsSubscription(t, "201"))

	run := docsCall{method: "POST", path: "/api/internal/jobs/run", header: http.Header{"Authorization": {"Bearer " + docsJobsToken}}}
	if got := p.send(t, run); got.Code != http.StatusOK {
		t.Fatalf("running the jobs = %d %s", got.Code, got.Body)
	}
	var sent int
	err = pool.QueryRow(t.Context(), "SELECT count(*) FROM notification_deliveries WHERE kind = 'check_in' AND outcome = 'sent'").Scan(&sent)
	if err != nil || sent != 1 {
		t.Errorf("%d check-ins sent, %v, want 1", sent, err)
	}
}
