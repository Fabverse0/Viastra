package live

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	laptop = "laptop-0123456789"
	phone  = "phone-0123456789a"
)

type userKey struct{}

// app is the real router and stream with a stand-in for accounts: the X-User
// header names the user, and sessions lists what the session check answers.
type app struct {
	t      *testing.T
	live   *Handler
	router *chi.Mux
	server *httptest.Server
	stop   context.CancelFunc
	mu     sync.Mutex
	ended  map[string]error
	checks int
}

func userID(name string) pgtype.UUID {
	id := pgtype.UUID{Valid: true}
	copy(id.Bytes[:], name)
	return id
}

func newApp(t *testing.T) *app {
	t.Helper()
	router, err := httpserver.NewRouter(slog.New(slog.DiscardHandler), nil, "http://localhost:5173")
	if err != nil {
		t.Fatal(err)
	}
	stopping, stop := context.WithCancel(t.Context())
	a := &app{t: t, router: router, stop: stop, ended: map[string]error{}}
	a.live = NewHandler(stopping, func(ctx context.Context) pgtype.UUID {
		return userID(ctx.Value(userKey{}).(string))
	}, a.sessionActive, slog.New(slog.DiscardHandler))
	a.live.Register(router, requireUser)
	a.server = httptest.NewTestServer(t, router)
	return a
}

func requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, r.Header.Get("X-User"))))
	})
}

var errSessionEnded = errors.New("ended")

func (a *app) sessionActive(r *http.Request) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.checks++
	switch err := a.ended[r.Header.Get("X-User")]; {
	case errors.Is(err, errSessionEnded):
		return false, nil
	default:
		return err == nil, err
	}
}

func (a *app) endSession(user string, err error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ended[user] = err
}

func (a *app) checked() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.checks
}

func (a *app) do(ctx context.Context, method, path, user string, header http.Header) *http.Response {
	a.t.Helper()
	scheme := "http"
	if a.server.EnableHTTP2 {
		scheme = "https"
	}
	req, err := http.NewRequestWithContext(ctx, method, scheme+"://viastra.example"+path, nil)
	if err != nil {
		a.t.Fatal(err)
	}
	for name, values := range header {
		req.Header[name] = values
	}
	req.Header.Set("X-User", user)
	res, err := a.server.Client().Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	return res
}

// refused opens a stream that must not start and returns its status and error code.
func (a *app) refused(user, query string, header http.Header) (int, string) {
	a.t.Helper()
	res := a.do(a.t.Context(), http.MethodGet, eventsPath+query, user, header)
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusOK {
		a.t.Fatal("the stream was opened")
	}
	var body map[string]string
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		a.t.Fatal(err)
	}
	return res.StatusCode, body["error"]
}

type client struct {
	header http.Header
	proto  int
	leave  context.CancelFunc
	mu     sync.Mutex
	buffer bytes.Buffer
	closed bool
}

// open connects a page of the user and reads what arrives in the background.
func (a *app) open(user, clientID string) *client {
	a.t.Helper()
	ctx, leave := context.WithCancel(a.t.Context())
	res := a.do(ctx, http.MethodGet, eventsPath+"?client="+clientID, user, nil)
	a.t.Cleanup(func() { _ = res.Body.Close() })
	if res.StatusCode != http.StatusOK {
		a.t.Fatalf("status = %d, want 200", res.StatusCode)
	}
	c := &client{header: res.Header, proto: res.ProtoMajor, leave: leave}
	go func() {
		chunk := make([]byte, 512)
		for {
			n, err := res.Body.Read(chunk)
			c.mu.Lock()
			c.buffer.Write(chunk[:n])
			c.closed = err != nil
			c.mu.Unlock()
			if err != nil {
				if !errors.Is(err, io.EOF) && ctx.Err() == nil {
					a.t.Errorf("the stream broke off: %v", err)
				}
				return
			}
		}
	}()
	return c
}

// received returns what arrived since the last call and whether the stream ended.
func (c *client) received() (string, bool) {
	synctest.Wait()
	c.mu.Lock()
	defer c.mu.Unlock()
	defer c.buffer.Reset()
	return c.buffer.String(), c.closed
}

func (c *client) want(t *testing.T, name, text string, closed bool) {
	t.Helper()
	got, gotClosed := c.received()
	if got != text || gotClosed != closed {
		t.Errorf("%s received %q, closed = %t, want %q, closed = %t", name, got, gotClosed, text, closed)
	}
}

func (a *app) openStreams() int {
	synctest.Wait()
	a.live.hub.mu.Lock()
	defer a.live.hub.mu.Unlock()
	if (a.live.hub.total == 0) != (len(a.live.hub.streams) == 0) {
		a.t.Errorf("total = %d with %d users", a.live.hub.total, len(a.live.hub.streams))
	}
	return a.live.hub.total
}

// afterGap passes the time in which a second event is held back.
func afterGap() { time.Sleep(minEventGap + time.Millisecond) }

func TestStreamStartsWithChanged(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		c := newApp(t).open("owner", "")
		c.want(t, "stream", "event: changed\ndata: {}\n\n", false)
		for name, want := range map[string]string{
			"Content-Type":      "text/event-stream",
			"Cache-Control":     "no-store, no-transform",
			"X-Accel-Buffering": "no",
			"Content-Encoding":  "",
			"Content-Length":    "",
		} {
			if got := c.header.Get(name); got != want {
				t.Errorf("%s = %q, want %q", name, got, want)
			}
		}
	})
}

func TestChangeReachesOnlyTheOtherPagesOfTheUser(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		a.router.With(requireUser, a.live.Announce).Post("/api/things", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusCreated)
		})
		post := func(user, clientID string) {
			t.Helper()
			res := a.do(t.Context(), http.MethodPost, "/api/things", user, http.Header{clientHeader: {clientID}})
			_ = res.Body.Close()
			if res.StatusCode != http.StatusCreated {
				t.Fatalf("status = %d", res.StatusCode)
			}
		}
		onLaptop, onPhone, unnamed := a.open("owner", laptop), a.open("owner", phone), a.open("owner", "")
		// The same client ID in another account must not matter.
		stranger := a.open("other", laptop)
		pages := []*client{onLaptop, onPhone, unnamed, stranger}
		reset := func() {
			afterGap()
			for _, page := range pages {
				_, _ = page.received()
			}
		}

		reset()
		post("owner", laptop)
		onLaptop.want(t, "sender", "", false)
		onPhone.want(t, "other device", changedEvent, false)
		unnamed.want(t, "page without an ID", changedEvent, false)
		stranger.want(t, "other user", "", false)

		for _, invalid := range []string{"", "short", "laptop 0123456789", strings.Repeat("a", 65), laptop + "\u00e9"} {
			reset()
			post("owner", invalid)
			for _, page := range pages[:3] {
				page.want(t, "page of the owner", changedEvent, false)
			}
			stranger.want(t, "other user", "", false)
		}
	})
}

func TestAnnounceOnlyAfterSuccessfulWrites(t *testing.T) {
	respond := func(status int) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("X-Custom", "kept")
			w.WriteHeader(status)
			if status != http.StatusNoContent {
				_, _ = io.WriteString(w, "body")
			}
		}
	}
	for _, tt := range []struct {
		name, method string
		handler      http.HandlerFunc
		status       int
		body         string
		announced    bool
	}{
		{"created", http.MethodPost, respond(201), 201, "body", true},
		{"no content", http.MethodPut, respond(204), 204, "", true},
		{"patched", http.MethodPatch, respond(200), 200, "body", true},
		{"deleted", http.MethodDelete, respond(200), 200, "body", true},
		{"nothing written", http.MethodPost, func(http.ResponseWriter, *http.Request) {}, 200, "", true},
		{"only a body", http.MethodPost, func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "body") }, 200, "body", true},
		{"redirect", http.MethodPost, respond(303), 303, "body", false},
		{"refused", http.MethodPost, respond(422), 422, "body", false},
		{"failed", http.MethodPost, respond(500), 500, "body", false},
		{"panic", http.MethodPost, func(http.ResponseWriter, *http.Request) { panic("boom") }, 500, "Internal Server Error\n", false},
		{"panic after success", http.MethodPost, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(201)
			panic("boom")
		}, 201, "Internal Server Error\n", true},
		{"preview", http.MethodPost, func(w http.ResponseWriter, r *http.Request) {
			Unchanged(r.Context())
			respond(200)(w, r)
		}, 200, "body", false},
		{"read", http.MethodGet, respond(200), 200, "body", false},
		{"head", http.MethodHead, respond(200), 200, "", false},
		{"options", http.MethodOptions, respond(200), 200, "body", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := newApp(t)
				a.router.With(requireUser, a.live.Announce).Method(tt.method, "/api/things", tt.handler)
				c := a.open("owner", phone)
				afterGap()
				_, _ = c.received()

				res := a.do(t.Context(), tt.method, "/api/things", "owner", nil)
				body, err := io.ReadAll(res.Body)
				_ = res.Body.Close()
				if err != nil || res.StatusCode != tt.status || string(body) != tt.body {
					t.Errorf("response = %d %q, %v, want %d %q", res.StatusCode, body, err, tt.status, tt.body)
				}
				want := ""
				if tt.announced {
					want = changedEvent
				}
				c.want(t, "stream", want, false)
			})
		})
	}
}

func TestQuickChangesBecomeOneEvent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		c := a.open("owner", phone)
		afterGap()
		_, _ = c.received()
		for range 50 {
			a.live.hub.Publish(userID("owner"), laptop)
		}
		c.want(t, "first change", changedEvent, false)
		for range 50 {
			a.live.hub.Publish(userID("owner"), laptop)
		}
		c.want(t, "changes in the gap", "", false)
		afterGap()
		c.want(t, "after the gap", changedEvent, false)
		afterGap()
		c.want(t, "later", "", false)
		// One for each event sent, not for each change.
		if got := a.checked(); got != 2 {
			t.Errorf("session checks = %d, want 2", got)
		}
	})
}

// A write deadline that stays set breaks a silent HTTP/2 stream off.
func TestStreamSurvivesSilenceOverHTTP2(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		a.server.EnableHTTP2 = true
		c := a.open("owner", "")
		if c.proto != 2 {
			t.Fatalf("HTTP version = %d, want 2", c.proto)
		}
		time.Sleep(heartbeatInterval + time.Second)
		c.want(t, "stream", changedEvent+heartbeat, false)
	})
}

func TestChangeRightAfterConnectingWaitsForTheGap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		c := a.open("owner", phone)
		a.live.hub.Publish(userID("owner"), laptop)
		// The page is still loading because of the first event.
		c.want(t, "in the gap", changedEvent, false)
		afterGap()
		c.want(t, "after the gap", changedEvent, false)
		afterGap()
		c.want(t, "later", "", false)
	})
}

// The other tests use the constants themselves, so they accept any value.
func TestTimesFitTheWorldOutside(t *testing.T) {
	for _, tt := range []struct {
		name            string
		value, min, max time.Duration
	}{
		// Cloudflare closes a connection after 100 silent seconds.
		{"heartbeatInterval", heartbeatInterval, 10 * time.Second, 50 * time.Second},
		// Each check wakes Neon, but an ended session must not stay connected for long.
		{"sessionCheckInterval", sessionCheckInterval, 30 * time.Minute, time.Hour},
		{"minEventGap", minEventGap, 500 * time.Millisecond, 5 * time.Second},
	} {
		if tt.value < tt.min || tt.value > tt.max {
			t.Errorf("%s = %v, want %v to %v", tt.name, tt.value, tt.min, tt.max)
		}
	}
}

func TestSilentStreamGetsHeartbeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		c := a.open("owner", "")
		_, _ = c.received()
		time.Sleep(2*heartbeatInterval + time.Second)
		c.want(t, "stream", ": keep-alive\n\n: keep-alive\n\n", false)
		if got := a.checked(); got != 0 {
			t.Errorf("session checks = %d, want none this early", got)
		}
	})
}

func TestEndedSessionClosesTheStream(t *testing.T) {
	for name, cause := range map[string]error{
		"ended":           errSessionEnded,
		"cannot be known": errors.New("database is down"),
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := newApp(t)
				c, other := a.open("owner", ""), a.open("other", "")
				afterGap()
				_, _ = c.received()
				_, _ = other.received()
				a.endSession("owner", cause)
				a.live.hub.Publish(userID("owner"), "")
				// It must not even learn that something changed.
				c.want(t, "stream", "", true)
				other.want(t, "other user", "", false)
				if got := a.openStreams(); got != 1 {
					t.Errorf("open streams = %d, want 1", got)
				}
			})
		})
	}
}

func TestIdleStreamNoticesAnEndedSession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		c := a.open("owner", "")
		time.Sleep(10 * sessionCheckInterval)
		if got := a.checked(); got < 9 || got > 10 {
			t.Errorf("session checks = %d in %v, want about 10", got, 10*sessionCheckInterval)
		}
		if _, closed := c.received(); closed {
			t.Fatal("a stream with a session was closed")
		}
		a.endSession("owner", errSessionEnded)
		time.Sleep(sessionCheckInterval + heartbeatInterval)
		if _, closed := c.received(); !closed {
			t.Error("the stream outlived its session")
		}
	})
}

func TestStreamLimits(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		first := a.open("owner", "")
		for range maxStreamsPerUser - 1 {
			a.open("owner", "")
		}
		if status, code := a.refused("owner", "", nil); status != 429 || code != "too_many_streams" {
			t.Errorf("one too many = %d %s", status, code)
		}
		a.open("other", "")

		first.leave()
		if got := a.openStreams(); got != maxStreamsPerUser {
			t.Fatalf("open streams = %d, want %d", got, maxStreamsPerUser)
		}
		a.open("owner", "")

		for i := a.openStreams(); i < maxStreams; i++ {
			a.open(fmt.Sprintf("user%d", i/maxStreamsPerUser), "")
		}
		if status, code := a.refused("last", "", nil); status != 503 || code != "live_unavailable" {
			t.Errorf("server full = %d %s", status, code)
		}
	})
}

func TestPageAtTheLimitReplacesItsOldestStream(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		stranger := a.open("other", phone)
		oldest, newer := a.open("owner", phone), a.open("owner", phone)
		others := []*client{a.open("owner", laptop)}
		for range maxStreamsPerUser - 3 {
			others = append(others, a.open("owner", ""))
		}
		// Below the limit nobody is replaced, or two streams of one page would
		// keep ending each other.
		for _, c := range append(others, stranger, oldest, newer) {
			c.want(t, "stream below the limit", changedEvent, false)
		}

		for _, query := range []string{"", "?client=tablet-0123456789"} {
			if status, code := a.refused("owner", query, nil); status != 429 || code != "too_many_streams" {
				t.Errorf("page %q without a stream = %d %s", query, status, code)
			}
		}
		a.open("owner", phone).want(t, "replacement", changedEvent, false)
		oldest.want(t, "oldest stream of the page", "", true)
		for _, c := range append(others, stranger, newer) {
			c.want(t, "other stream", "", false)
		}
		if got := a.openStreams(); got != maxStreamsPerUser+1 {
			t.Errorf("open streams = %d, want %d", got, maxStreamsPerUser+1)
		}
		a.open("owner", phone)
		newer.want(t, "next oldest stream of the page", "", true)
	})
}

func TestReplacingKeepsTheServerLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		for i := range maxStreams {
			a.open(fmt.Sprintf("user%d", i/maxStreamsPerUser), phone)
		}
		for range 3 {
			a.open("user0", phone)
			if got := a.openStreams(); got != maxStreams {
				t.Fatalf("open streams = %d, want %d", got, maxStreams)
			}
		}
		if status, code := a.refused("last", "?client="+phone, nil); status != 503 || code != "live_unavailable" {
			t.Errorf("server full = %d %s", status, code)
		}
	})
}

func TestStreamRefusesBadRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		for _, site := range []string{"cross-site", "same-site"} {
			status, code := a.refused("owner", "", http.Header{"Sec-Fetch-Site": {site}})
			if status != 403 || code != "cross_site_request" {
				t.Errorf("%s = %d %s", site, status, code)
			}
		}
		for _, id := range []string{"short", laptop + "%0a", strings.Repeat("a", 65), "%3Cscript%3E0123456789"} {
			if status, code := a.refused("owner", "?client="+id, nil); status != 400 || code != "invalid_client_id" {
				t.Errorf("client %s = %d %s", id, status, code)
			}
		}
		if got := a.openStreams(); got != 0 {
			t.Errorf("open streams = %d, want 0", got)
		}
	})
}

func TestStreamEndsWithItsClient(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		c := a.open("owner", "")
		if got := a.openStreams(); got != 1 {
			t.Fatalf("open streams = %d, want 1", got)
		}
		c.leave()
		// No time passes here, so this does not rely on a heartbeat.
		if got := a.openStreams(); got != 0 {
			t.Errorf("open streams = %d, want 0", got)
		}
	})
}

func TestShutdownDoesNotWaitForStreams(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		c := a.open("owner", "")
		_, _ = c.received()
		start := time.Now()
		a.stop()
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
		defer cancel()
		if err := a.server.Config.Shutdown(ctx); err != nil {
			t.Fatalf("Shutdown() error = %v", err)
		}
		if took := time.Since(start); took > time.Second {
			t.Errorf("shutdown took %v", took)
		}
		c.want(t, "stream", "", true)
	})
}

func TestNoNewStreamsWhileStopping(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		a.stop()
		if status, code := a.refused("owner", "", nil); status != 503 || code != "live_unavailable" {
			t.Errorf("answer = %d %s", status, code)
		}
	})
}

// A stuckWriter is a client that stops reading after the first event.
type stuckWriter struct {
	header   http.Header
	writes   int
	deadline time.Time
}

func (w *stuckWriter) Header() http.Header { return w.header }
func (w *stuckWriter) WriteHeader(int)     {}
func (w *stuckWriter) Flush()              {}

func (w *stuckWriter) SetWriteDeadline(deadline time.Time) error {
	w.deadline = deadline
	return nil
}

func (w *stuckWriter) Write(p []byte) (int, error) {
	if w.writes++; w.writes == 1 {
		return len(p), nil
	}
	if w.deadline.IsZero() {
		select {}
	}
	time.Sleep(time.Until(w.deadline))
	return 0, os.ErrDeadlineExceeded
}

func TestStuckClientHoldsUpNobody(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		healthy := a.open("owner", "")
		done := make(chan struct{})
		go func() {
			defer close(done)
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, eventsPath, nil)
			r.Header.Set("X-User", "owner")
			a.router.ServeHTTP(&stuckWriter{header: http.Header{}}, r)
		}()
		afterGap()
		_, _ = healthy.received()

		start := time.Now()
		for range 1000 {
			a.live.hub.Publish(userID("owner"), "")
		}
		healthy.want(t, "healthy client", changedEvent, false)
		if took := time.Since(start); took != 0 {
			t.Errorf("publishing waited %v for the stuck client", took)
		}
		<-done
		if took := time.Since(start); took != WriteTimeout {
			t.Errorf("gave up after %v, want %v", took, WriteTimeout)
		}
		if got := a.openStreams(); got != 1 {
			t.Errorf("open streams = %d, want only the healthy one", got)
		}
	})
}

// net/http writes the end of a response after the handler has returned.
func TestEndOfStreamHasADeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newApp(t)
		w := &stuckWriter{header: http.Header{}}
		done := make(chan struct{})
		go func() {
			defer close(done)
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, eventsPath, nil)
			r.Header.Set("X-User", "owner")
			a.router.ServeHTTP(w, r)
		}()
		time.Sleep(time.Second)
		a.stop()
		<-done
		if got := time.Until(w.deadline); got != WriteTimeout {
			t.Errorf("deadline is %v away, want %v", got, WriteTimeout)
		}
	})
}
