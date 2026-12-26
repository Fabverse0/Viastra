package integrations

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations/outbound"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const testInterval = time.Hour

type syncTest struct {
	*testApp
	t      *testing.T
	syncer *Syncer
	clock  time.Time
	// answer is how the next syncs end.
	answer func(ctx context.Context, conn Connection) (string, error)
	synced []pgtype.UUID
}

func newSyncTest(t *testing.T) *syncTest {
	a := &syncTest{testApp: newTestApp(t, newKey), t: t, clock: time.Now().Add(time.Second)}
	a.syncer = NewSyncer(a.service, a.auth.Users, func() time.Time { return a.clock }, slog.New(slog.NewTextHandler(a.log, nil)))
	a.answer = func(context.Context, Connection) (string, error) { return "", nil }
	return a
}

func (a *syncTest) run(ctx context.Context) error {
	return a.syncer.Job(Source{Provider: "github", Interval: testInterval, Sync: func(ctx context.Context, conn Connection, user auth.User) (string, error) {
		if user.ID != conn.UserID || user.TimeZone == "" {
			a.t.Errorf("user = %+v for the connection of %s", user, conn.UserID)
		}
		a.synced = append(a.synced, conn.UserID)
		return a.answer(ctx, conn)
	}})(ctx)
}

// wantRuns runs the job and checks how many connections it asked.
func (a *syncTest) wantRuns(when string, want int) {
	a.t.Helper()
	a.synced = nil
	if err := a.run(a.t.Context()); err != nil {
		a.t.Errorf("%s: error = %v", when, err)
	}
	if len(a.synced) != want {
		a.t.Errorf("%s: %d syncs, want %d", when, len(a.synced), want)
	}
}

func (a *syncTest) list(session string) string {
	a.t.Helper()
	_, body := a.request(a.t, session, http.MethodGet, "/api/integrations")
	return body
}

func (a *syncTest) wantList(when, session string, parts ...string) {
	a.t.Helper()
	body := a.list(session)
	for _, part := range parts {
		if !strings.Contains(body, part) {
			a.t.Errorf("%s: list = %s, want %s", when, body, part)
		}
	}
}

func TestSyncWaitsForTheInterval(t *testing.T) {
	t.Parallel()
	a := newSyncTest(t)
	session, user := a.signIn(t, "owner")
	a.connect(t, a.service, user, "github")
	a.connect(t, a.service, user, "wakatime")
	a.wantList("before", session, `"lastSyncedAt":null`)
	a.answer = func(context.Context, Connection) (string, error) { return "octocat", nil }
	a.wantRuns("first", 1)
	a.wantRuns("right after", 0)
	a.wantList("after", session, `"account":"octocat"`, `"lastSyncedAt":"20`)
	a.clock = a.clock.Add(testInterval)
	a.answer = func(context.Context, Connection) (string, error) { return "", nil }
	a.wantRuns("an hour later", 1)
	a.wantList("without a name", session, `"account":"octocat"`)

	// Connecting again makes it due at once.
	a.connect(t, a.service, user, "github")
	a.clock = a.clock.Add(time.Minute)
	a.wantRuns("after connecting again", 1)
	if err := a.service.Disconnect(t.Context(), user, "github"); err != nil {
		t.Fatal(err)
	}
	a.clock = a.clock.Add(testInterval)
	a.wantRuns("after disconnecting", 0)
	a.wantList("after disconnecting", session, `"status":"disconnected","reason":null,"account":null`)
}

func TestRefusedToken(t *testing.T) {
	t.Parallel()
	a := newSyncTest(t)
	session, user := a.signIn(t, "owner")
	a.connect(t, a.service, user, "github")
	for _, reason := range []string{ReasonTokenRefused, ReasonMissingPermission} {
		a.answer = func(context.Context, Connection) (string, error) {
			return "", fmt.Errorf("list: %w", RefusedError{Reason: reason})
		}
		a.wantRuns(reason, 1)
		a.wantList(reason, session, `"status":"needs_reconnect","reason":"`+reason+`"`)
		a.clock = a.clock.Add(refusedInterval - time.Minute)
		a.wantRuns("within a day", 0)
		a.clock = a.clock.Add(time.Minute)
	}
	// It was only a fault of the service.
	a.answer = func(context.Context, Connection) (string, error) { return "", nil }
	a.wantRuns("a day later", 1)
	a.wantList("a day later", session, `"status":"connected","reason":null`)

	a.answer = func(context.Context, Connection) (string, error) { return "", RefusedError{Reason: ReasonTokenRefused} }
	a.clock = a.clock.Add(testInterval)
	a.wantRuns("refused again", 1)
	a.connect(t, a.service, user, "github")
	a.wantList("connected again", session, `"status":"connected","reason":null`)
}

func TestTroubleOfOneUserDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	a := newSyncTest(t)
	_, owner := a.signIn(t, "owner")
	_, other := a.signIn(t, "other")
	a.connect(t, a.service, owner, "github")
	a.connect(t, a.service, other, "github")
	broken := errors.New("unexpected")
	a.answer = func(_ context.Context, conn Connection) (string, error) {
		if conn.UserID == owner {
			return "", broken
		}
		return "", nil
	}
	if err := a.run(t.Context()); !errors.Is(err, broken) || len(a.synced) != 2 {
		t.Errorf("error = %v after %d syncs", err, len(a.synced))
	}
	if left := a.count(t, "next_sync_at <= $1", a.clock); left != 0 {
		t.Errorf("%d connections are due at once again", left)
	}

	// A fault or a limit of the service is no reason to wake up whoever runs the server.
	for name, tt := range map[string]struct {
		err  error
		wait time.Duration
	}{
		"temporary": {fmt.Errorf("x: %w", outbound.ErrTemporary), troubledInterval},
		"limited":   {LimitedError{}, 0},
	} {
		a.clock = a.clock.Add(testInterval)
		until := a.clock.Add(42 * time.Minute)
		if tt.wait == 0 {
			tt.err, tt.wait = LimitedError{until}, 42*time.Minute
		}
		a.answer = func(context.Context, Connection) (string, error) { return "", tt.err }
		a.wantRuns(name, 2)
		if due := a.count(t, "abs(extract(epoch FROM next_sync_at - $1::timestamptz)) < 1", a.clock.Add(tt.wait)); due != 2 {
			t.Errorf("%s: %d connections wait %v, want 2", name, due, tt.wait)
		}
	}
	if strings.Contains(a.log.String(), "plaintext") {
		t.Errorf("the log shows a token: %s", a.log)
	}
}

func TestSyncStopsInTimeAndGoesOn(t *testing.T) {
	t.Parallel()
	a := newSyncTest(t)
	a.syncer.workTime = 100 * time.Millisecond
	_, owner := a.signIn(t, "owner")
	_, other := a.signIn(t, "other")
	a.connect(t, a.service, owner, "github")
	a.connect(t, a.service, other, "github")
	a.answer = func(ctx context.Context, _ Connection) (string, error) {
		<-ctx.Done()
		return "", ErrUnfinished
	}
	a.wantRuns("first", 1)
	first := a.synced[0]
	a.clock = a.clock.Add(time.Second)
	a.wantRuns("second", 1)
	if a.synced[0] == first {
		t.Error("the same connection was first again, so the other one never gets its turn")
	}
}

func TestSyncOfUnusableConnections(t *testing.T) {
	t.Parallel()
	a := newSyncTest(t)
	_, owner := a.signIn(t, "owner")
	_, other := a.signIn(t, "other")
	a.connect(t, a.service, owner, "github")
	a.connect(t, a.service, other, "github")
	a.exec(t, "UPDATE users SET archived_at = now() WHERE id = $1", other)
	a.wantRuns("one is archived", 1)
	a.clock = a.clock.Add(testInterval)
	a.exec(t, "UPDATE integrations SET access_token = 'damaged' WHERE user_id = $1", owner)
	// Whoever runs the server hears of it once, see TestDamagedTokenIsShown.
	if err := a.run(t.Context()); !errors.Is(err, secret.ErrInvalid) {
		t.Errorf("one is damaged: error = %v, want secret.ErrInvalid", err)
	}
	a.syncer.service = serviceWith(t, a.db, "")
	a.wantRuns("without a key", 0)
}

func TestLateNewsIsDropped(t *testing.T) {
	t.Parallel()
	a := newSyncTest(t)
	_, user := a.signIn(t, "owner")
	conn := a.connect(t, a.service, user, "github")
	hold := func(conn Connection) error {
		return pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
			if err := a.service.Hold(t.Context(), tx, conn); err != nil {
				return err
			}
			return a.service.SetMarker(t.Context(), tx, conn, "etag")
		})
	}
	if err := hold(conn); err != nil {
		t.Fatal(err)
	}
	if stored, err := a.service.Connection(t.Context(), user, "github"); err != nil || stored.Marker != "etag" {
		t.Errorf("marker = %q, %v", stored.Marker, err)
	}
	again := a.connect(t, a.service, user, "github")
	if again.Marker != "" {
		t.Error("the marker of the previous connection is still there")
	}
	if err := hold(conn); !errors.Is(err, ErrTokensChanged) {
		t.Errorf("after connecting again: %v", err)
	}
	a.answer = func(ctx context.Context, conn Connection) (string, error) {
		if err := a.service.Disconnect(ctx, user, "github"); err != nil {
			t.Fatal(err)
		}
		return "late", hold(conn)
	}
	a.wantRuns("disconnected meanwhile", 1)
	if a.count(t, "account_name IS NULL AND synced_at IS NULL") != 1 {
		t.Error("a sync that ended too late left something behind")
	}
}

// Two syncs of one connection wait for each other. Neither is given up by the database.
func TestTwoSyncsAtOnce(t *testing.T) {
	t.Parallel()
	a := newSyncTest(t)
	_, user := a.signIn(t, "owner")
	conn := a.connect(t, a.service, user, "github")
	held := make(chan struct{}, 2)
	store := func() error {
		return pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
			if err := a.service.Hold(t.Context(), tx, conn); err != nil {
				return err
			}
			held <- struct{}{}
			// Leaves the other one the time to hold it as well.
			for deadline := time.Now().Add(500 * time.Millisecond); len(held) < 2 && time.Now().Before(deadline); {
				time.Sleep(10 * time.Millisecond)
			}
			return a.service.SetMarker(t.Context(), tx, conn, "etag")
		})
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- store() }()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
}

func TestDamagedTokenIsShown(t *testing.T) {
	t.Parallel()
	a := newSyncTest(t)
	session, user := a.signIn(t, "owner")
	a.connect(t, a.service, user, "github")
	a.exec(t, "UPDATE integrations SET access_token = set_byte(access_token, 30, get_byte(access_token, 30) # 1)")
	if err := a.run(t.Context()); !errors.Is(err, secret.ErrInvalid) {
		t.Errorf("first run: error = %v, want secret.ErrInvalid", err)
	}
	a.wantList("damaged", session, `"status":"needs_reconnect","reason":"token_unreadable"`)
	a.wantRuns("reported once", 0)
}

func TestLastingLimitIsShown(t *testing.T) {
	t.Parallel()
	a := newSyncTest(t)
	session, user := a.signIn(t, "owner")
	a.connect(t, a.service, user, "github")
	limited := func(context.Context, Connection) (string, error) { return "", LimitedError{a.clock.Add(time.Minute)} }
	a.answer = limited
	a.wantRuns("first", 1)
	a.wantList("first", session, `"status":"connected"`)
	if !strings.Contains(a.log.String(), "limits the requests") {
		t.Errorf("log = %s", a.log)
	}
	a.clock = a.clock.Add(23 * time.Hour)
	a.wantRuns("almost a day", 1)
	a.wantList("almost a day", session, `"status":"connected"`)
	a.clock = a.clock.Add(2 * time.Hour)
	a.wantRuns("more than a day", 1)
	a.wantList("more than a day", session, `"status":"needs_reconnect","reason":"service_blocked"`)
	a.clock = a.clock.Add(time.Hour)
	a.answer = func(context.Context, Connection) (string, error) { return "", nil }
	a.wantRuns("over", 1)
	a.wantList("over", session, `"status":"connected","reason":null`)
	a.clock = a.clock.Add(testInterval)
	a.answer = limited
	a.wantRuns("again", 1)
	a.wantList("again", session, `"status":"connected"`)
}
