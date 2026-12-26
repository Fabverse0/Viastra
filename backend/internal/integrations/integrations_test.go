package integrations

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations/integrationsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
	"github.com/Fabverse0/viastra/backend/migrations"
)

const (
	accessText  = "access-token-plaintext"
	refreshText = "refresh-token-plaintext"
)

var (
	oldKey    = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32))
	newKey    = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, 32))
	expiresAt = time.Date(2027, 1, 2, 3, 4, 5, 0, time.UTC)
)

type testApp struct {
	db      *pgxpool.Pool
	auth    *auth.Service
	service *Service
	router  http.Handler
	// log holds everything the handlers wrote.
	log *bytes.Buffer
}

func newTestApp(t *testing.T, keys string) *testApp {
	t.Helper()
	db := dbtest.New(t)
	log := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(log, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(db, []string{"owner@example.com", "other@example.com"})
	a := &testApp{db: db, auth: authService, service: serviceWith(t, db, keys), router: router, log: log}
	NewHandler(a.service, logger).Register(router, auth.NewHandler(authService, nil, baseURL, logger).RequireUser)
	return a
}

func serviceWith(t *testing.T, db *pgxpool.Pool, list string) *Service {
	t.Helper()
	if list == "" {
		return NewService(db, nil)
	}
	keys, err := secret.ParseKeys(list)
	if err != nil {
		t.Fatal(err)
	}
	return NewService(db, keys)
}

func (a *testApp) signIn(t *testing.T, name string) (string, pgtype.UUID) {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := a.auth.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return token, user.ID
}

func (a *testApp) request(t *testing.T, session, method, path string) (int, string) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, nil)
	if session != "" {
		req.Header.Set("Cookie", "viastra_session="+session)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func (a *testApp) connect(t *testing.T, service *Service, user pgtype.UUID, provider string) Connection {
	t.Helper()
	if err := service.Connect(t.Context(), user, provider, []string{"read", "write"}, tokens()); err != nil {
		t.Fatal(err)
	}
	conn, err := service.Connection(t.Context(), user, provider)
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func (a *testApp) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (a *testApp) count(t *testing.T, where string, args ...any) int {
	t.Helper()
	var n int
	if err := a.db.QueryRow(t.Context(), "SELECT count(*) FROM integrations WHERE "+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func tokens() Tokens {
	return Tokens{Access: secret.New(accessText), Refresh: secret.New(refreshText), ExpiresAt: expiresAt}
}

func wantTokens(t *testing.T, got Tokens, access, refresh string) {
	t.Helper()
	if got.Access.Reveal() != access || got.Refresh.Reveal() != refresh {
		t.Errorf("tokens = %q and %q, want %q and %q", got.Access.Reveal(), got.Refresh.Reveal(), access, refresh)
	}
}

func TestConnectStoresOnlyCiphertext(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	_, user := a.signIn(t, "owner")
	conn := a.connect(t, a.service, user, "github")
	wantTokens(t, conn.Tokens, accessText, refreshText)
	if !conn.Tokens.ExpiresAt.Equal(expiresAt) || !slices.Equal(conn.Scopes, []string{"read", "write"}) {
		t.Errorf("connection = %+v", conn)
	}
	if output := fmt.Sprintf("%+v %#v", conn, conn); strings.Contains(output, "plaintext") {
		t.Errorf("printing a connection shows a token: %s", output)
	}

	var access, refresh []byte
	if err := a.db.QueryRow(t.Context(), "SELECT access_token, refresh_token FROM integrations").Scan(&access, &refresh); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(access, []byte("plaintext")) || bytes.Contains(refresh, []byte("plaintext")) {
		t.Error("a token is stored in plain text")
	}
}

func TestConnectWithoutRefreshTokenOrExpiry(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	_, user := a.signIn(t, "owner")
	if err := a.service.Connect(t.Context(), user, "wakatime", nil, Tokens{Access: secret.New(accessText)}); err != nil {
		t.Fatal(err)
	}
	conn, err := a.service.Connection(t.Context(), user, "wakatime")
	if err != nil {
		t.Fatal(err)
	}
	wantTokens(t, conn.Tokens, accessText, "")
	if !conn.Tokens.ExpiresAt.IsZero() || a.count(t, "refresh_token IS NULL AND access_token_expires_at IS NULL") != 1 {
		t.Errorf("connection = %+v", conn)
	}
	if err := a.service.Connect(t.Context(), user, "wakatime", nil, Tokens{}); !errors.Is(err, errNoAccessToken) {
		t.Errorf("connecting without a token: error = %v", err)
	}
}

func TestMovedCiphertextCannotBeRead(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	_, owner := a.signIn(t, "owner")
	_, other := a.signIn(t, "other")
	a.connect(t, a.service, owner, "github")
	a.connect(t, a.service, owner, "wakatime")
	a.connect(t, a.service, other, "github")

	const source = `(SELECT access_token FROM integrations WHERE user_id = $1 AND provider = 'github')`
	a.exec(t, `UPDATE integrations SET access_token = `+source+` WHERE user_id <> $1 OR provider = 'wakatime'`, owner)
	a.exec(t, `UPDATE integrations SET refresh_token = access_token WHERE user_id = $1 AND provider = 'github'`, owner)
	for _, row := range []struct {
		user     pgtype.UUID
		provider string
	}{{other, "github"}, {owner, "wakatime"}, {owner, "github"}} {
		conn, err := a.service.Connection(t.Context(), row.user, row.provider)
		if !errors.Is(err, secret.ErrInvalid) || !conn.Tokens.Access.IsEmpty() {
			t.Errorf("%s: error = %v, want secret.ErrInvalid", row.provider, err)
		}
	}
}

func TestWithoutKeys(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, "")
	session, user := a.signIn(t, "owner")
	if err := a.service.Connect(t.Context(), user, "github", nil, tokens()); !errors.Is(err, secret.ErrNoKey) {
		t.Errorf("Connect() error = %v, want secret.ErrNoKey", err)
	}
	if a.count(t, "true") != 0 {
		t.Error("a token was stored without a key")
	}

	// Someone who lost the key can still see and end the connection.
	conn := a.connect(t, serviceWith(t, a.db, newKey), user, "github")
	if _, err := a.service.Connection(t.Context(), user, "github"); !errors.Is(err, secret.ErrNoKey) {
		t.Errorf("Connection() error = %v, want secret.ErrNoKey", err)
	}
	if _, err := a.service.UpdateTokens(t.Context(), conn, tokens()); !errors.Is(err, secret.ErrNoKey) {
		t.Errorf("UpdateTokens() error = %v, want secret.ErrNoKey", err)
	}
	if err := a.service.ReencryptTokens(t.Context()); err != nil {
		t.Errorf("ReencryptTokens() error = %v", err)
	}
	if code, body := a.request(t, session, http.MethodGet, "/api/integrations"); code != http.StatusOK || !strings.Contains(body, `"connected"`) || !strings.Contains(body, `"available":false`) {
		t.Errorf("list = %d %s", code, body)
	}
	if code, body := a.request(t, session, http.MethodPost, "/api/integrations/github/disconnect"); code != http.StatusNoContent {
		t.Errorf("disconnect = %d %s", code, body)
	}
}

func TestUpdateTokens(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	_, user := a.signIn(t, "owner")
	_, other := a.signIn(t, "other")
	conn := a.connect(t, a.service, user, "google_calendar")
	a.connect(t, a.service, other, "google_calendar")
	a.connect(t, a.service, user, "github")

	conn, err := a.service.UpdateTokens(t.Context(), conn, Tokens{Access: secret.New("second")})
	if err != nil {
		t.Fatal(err)
	}
	wantTokens(t, conn.Tokens, "second", refreshText)
	stored, err := a.service.Connection(t.Context(), user, "google_calendar")
	if err != nil {
		t.Fatal(err)
	}
	wantTokens(t, stored.Tokens, "second", refreshText)
	conn, err = a.service.UpdateTokens(t.Context(), conn, Tokens{Access: secret.New("third"), Refresh: secret.New("rotated"), ExpiresAt: expiresAt})
	if err != nil {
		t.Fatal(err)
	}
	stored, err = a.service.Connection(t.Context(), user, "google_calendar")
	if err != nil {
		t.Fatal(err)
	}
	wantTokens(t, stored.Tokens, "third", "rotated")
	for _, untouched := range []struct {
		user     pgtype.UUID
		provider string
	}{{other, "google_calendar"}, {user, "github"}} {
		stored, err = a.service.Connection(t.Context(), untouched.user, untouched.provider)
		if err != nil {
			t.Fatal(err)
		}
		wantTokens(t, stored.Tokens, accessText, refreshText)
	}

	if _, err := a.service.UpdateTokens(t.Context(), conn, Tokens{}); !errors.Is(err, errNoAccessToken) {
		t.Errorf("updating to an empty token: error = %v", err)
	}
}

// A refresh that started before the user acted must not undo what they did.
func TestLateUpdateIsRefused(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	_, user := a.signIn(t, "owner")
	conn := a.connect(t, a.service, user, "github")
	if err := a.service.Disconnect(t.Context(), user, "github"); err != nil {
		t.Fatal(err)
	}
	late := Tokens{Access: secret.New("late")}
	if _, err := a.service.UpdateTokens(t.Context(), conn, late); !errors.Is(err, ErrTokensChanged) {
		t.Errorf("after disconnecting: error = %v, want ErrTokensChanged", err)
	}
	if _, err := a.service.Connection(t.Context(), user, "github"); !errors.Is(err, ErrNotConnected) {
		t.Errorf("reading again: error = %v, want ErrNotConnected", err)
	}
	a.connect(t, a.service, user, "github")
	if _, err := a.service.UpdateTokens(t.Context(), conn, late); !errors.Is(err, ErrTokensChanged) {
		t.Errorf("after connecting again: error = %v, want ErrTokensChanged", err)
	}
	conn = a.connect(t, a.service, user, "github")
	a.connect(t, a.service, user, "github")
	if _, err := a.service.UpdateTokens(t.Context(), conn, late); !errors.Is(err, ErrTokensChanged) {
		t.Errorf("after connecting twice: error = %v, want ErrTokensChanged", err)
	}
	stored, err := a.service.Connection(t.Context(), user, "github")
	if err != nil {
		t.Fatal(err)
	}
	wantTokens(t, stored.Tokens, accessText, refreshText)
}

func TestSlowerOfTwoRefreshesLoses(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	_, user := a.signIn(t, "owner")
	first := a.connect(t, a.service, user, "google_calendar")
	second, err := a.service.Connection(t.Context(), user, "google_calendar")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.service.UpdateTokens(t.Context(), first, Tokens{Access: secret.New("fast"), Refresh: secret.New("rotated")}); err != nil {
		t.Fatal(err)
	}
	slow := Tokens{Access: secret.New("slow")}
	if _, err := a.service.UpdateTokens(t.Context(), second, slow); !errors.Is(err, ErrTokensChanged) {
		t.Errorf("slower refresh: error = %v, want ErrTokensChanged", err)
	}
	second, err = a.service.Connection(t.Context(), user, "google_calendar")
	if err != nil {
		t.Fatal(err)
	}
	wantTokens(t, second.Tokens, "fast", "rotated")
	if _, err := a.service.UpdateTokens(t.Context(), second, slow); err != nil {
		t.Errorf("after reading again: %v", err)
	}
}

func TestConnectingAgainReplacesEverything(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	_, user := a.signIn(t, "owner")
	a.connect(t, a.service, user, "github")
	a.exec(t, "UPDATE integrations SET connected_at = '2020-01-01'")
	if err := a.service.Connect(t.Context(), user, "github", []string{"gist"}, Tokens{Access: secret.New("second")}); err != nil {
		t.Fatal(err)
	}
	conn, err := a.service.Connection(t.Context(), user, "github")
	if err != nil {
		t.Fatal(err)
	}
	wantTokens(t, conn.Tokens, "second", "")
	if !conn.Tokens.ExpiresAt.IsZero() || !slices.Equal(conn.Scopes, []string{"gist"}) {
		t.Errorf("connection = %+v, want nothing of the first one", conn)
	}
	if a.count(t, "connected_at > '2020-01-01'") != 1 {
		t.Error("connected_at is still that of the first connection")
	}
}

func TestListAndDisconnect(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	session, user := a.signIn(t, "owner")
	otherSession, other := a.signIn(t, "other")
	const disconnect = "/api/integrations/github/disconnect"
	if code, body := a.request(t, session, http.MethodGet, "/api/integrations"); code != http.StatusOK || body != `{"available":true,"integrations":[]}` {
		t.Errorf("empty list = %d %s", code, body)
	}
	a.connect(t, a.service, user, "github")
	a.connect(t, a.service, user, "wakatime")
	a.exec(t, `UPDATE integrations SET connected_at = '2027-01-01 10:00+07'`)

	const wakatime = `{"provider":"wakatime","status":"connected","reason":null,"account":null,"scopes":["read","write"],"connectedAt":"2027-01-01T03:00:00Z","disconnectedAt":null,"lastSyncedAt":null}`
	_, body := a.request(t, session, http.MethodGet, "/api/integrations")
	if want := `{"available":true,"integrations":[` + strings.Replace(wakatime, "wakatime", "github", 1) + `,` + wakatime + `]}`; body != want {
		t.Errorf("list = %s\nwant %s", body, want)
	}

	// The other user sees nothing and cannot end the connection.
	if _, body := a.request(t, otherSession, http.MethodGet, "/api/integrations"); body != `{"available":true,"integrations":[]}` {
		t.Errorf("list of another user = %s", body)
	}
	if code, body := a.request(t, otherSession, http.MethodPost, disconnect); code != http.StatusNotFound || body != `{"error":"not_found"}` {
		t.Errorf("disconnect of another user = %d %s", code, body)
	}
	if _, err := a.service.Connection(t.Context(), other, "github"); !errors.Is(err, ErrNotConnected) {
		t.Errorf("connection of another user: error = %v", err)
	}
	if a.count(t, "access_token IS NOT NULL") != 2 {
		t.Fatal("another user removed a token")
	}

	var first string
	for range 2 {
		if code, body := a.request(t, session, http.MethodPost, disconnect); code != http.StatusNoContent || body != "" {
			t.Errorf("disconnect = %d %s", code, body)
		}
		_, body = a.request(t, session, http.MethodGet, "/api/integrations")
		if first == "" {
			first = body
		}
		if body != first {
			t.Errorf("disconnecting again changed the list from %s to %s", first, body)
		}
	}
	var list struct{ Integrations []Integration }
	if err := json.Unmarshal([]byte(first), &list); err != nil {
		t.Fatal(err)
	}
	github := list.Integrations[0]
	if github.Status != "disconnected" || github.DisconnectedAt == nil || github.Scopes == nil || len(github.Scopes) != 0 {
		t.Errorf("after disconnecting = %s", first)
	}
	if a.count(t, `provider = 'github' AND num_nonnulls(access_token, refresh_token, access_token_expires_at) = 0`) != 1 {
		t.Error("the tokens are still stored")
	}
	if _, err := a.service.Connection(t.Context(), user, "github"); !errors.Is(err, ErrNotConnected) {
		t.Errorf("Connection() error = %v, want ErrNotConnected", err)
	}

	a.connect(t, a.service, user, "github")
	if a.count(t, "disconnected_at IS NULL") != 2 {
		t.Error("connecting again did not reuse the row")
	}
	if strings.Contains(a.log.String(), "plaintext") {
		t.Errorf("the log shows a token: %s", a.log)
	}
}

func TestRequestsThatFindNothing(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	session, _ := a.signIn(t, "owner")
	for _, name := range []string{"github", "GitHub", "%00", "%ff", "a%2Fb", strings.Repeat("a", 33)} {
		if code, body := a.request(t, session, http.MethodPost, "/api/integrations/"+name+"/disconnect"); code != http.StatusNotFound || body != `{"error":"not_found"}` {
			t.Errorf("%s: %d %s", name, code, body)
		}
	}
	for method, path := range map[string]string{http.MethodGet: "/api/integrations", http.MethodPost: "/api/integrations/github/disconnect"} {
		if code, body := a.request(t, "", method, path); code != http.StatusUnauthorized || body != `{"error":"unauthenticated"}` {
			t.Errorf("%s without a session = %d %s", method, code, body)
		}
	}
}

func TestReencryptTokens(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey+","+oldKey)
	_, owner := a.signIn(t, "owner")
	_, other := a.signIn(t, "other")
	before := serviceWith(t, a.db, oldKey)
	a.connect(t, before, owner, "github")
	a.connect(t, before, other, "github")
	if err := before.Connect(t.Context(), owner, "wakatime", nil, Tokens{Access: secret.New(accessText)}); err != nil {
		t.Fatal(err)
	}
	a.connect(t, before, owner, "telegram")
	if err := before.Disconnect(t.Context(), owner, "telegram"); err != nil {
		t.Fatal(err)
	}
	a.connect(t, a.service, other, "wakatime")

	// Enough rows for a second batch.
	var many pgtype.UUID
	for n := range reencryptBatch {
		if err := a.db.QueryRow(t.Context(), `INSERT INTO users (google_id, email, name) VALUES ($1, $1, $1) RETURNING id`, fmt.Sprint(n)).Scan(&many); err != nil {
			t.Fatal(err)
		}
		if err := before.Connect(t.Context(), many, "github", nil, tokens()); err != nil {
			t.Fatal(err)
		}
	}
	// A damaged row must not stop the others.
	a.exec(t, `UPDATE integrations SET access_token = set_byte(access_token, 30, get_byte(access_token, 30) # 1) WHERE user_id = $1 AND provider = 'github'`, owner)

	err := a.service.ReencryptTokens(t.Context())
	if !errors.Is(err, secret.ErrInvalid) || strings.Contains(err.Error(), "plaintext") {
		t.Errorf("ReencryptTokens() error = %v, want secret.ErrInvalid", err)
	}
	after := serviceWith(t, a.db, newKey)
	for _, row := range []struct {
		user              pgtype.UUID
		provider, refresh string
	}{{other, "github", refreshText}, {owner, "wakatime", ""}, {other, "wakatime", refreshText}, {many, "github", refreshText}} {
		conn, err := after.Connection(t.Context(), row.user, row.provider)
		if err != nil {
			t.Errorf("%s: %v", row.provider, err)
			continue
		}
		wantTokens(t, conn.Tokens, accessText, row.refresh)
	}
	if left := a.count(t, "substring(access_token FROM 1 FOR 9) <> $1", after.keys.Header()); left != 1 {
		t.Errorf("%d tokens are still under the old key, want only the damaged one", left)
	}

	// Connecting again repairs the damaged one.
	a.connect(t, a.service, owner, "github")
	if err := a.service.ReencryptTokens(t.Context()); err != nil {
		t.Errorf("second run: %v", err)
	}
}

// Re-encrypting must not bring back tokens that were refreshed after it read them,
// and must not make a refresh fail that started before.
func TestReencryptingDuringARefresh(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey+","+oldKey)
	_, user := a.signIn(t, "owner")
	conn := a.connect(t, serviceWith(t, a.db, oldKey), user, "github")
	read := func() integrationsdb.Integration {
		t.Helper()
		row, err := a.service.queries.GetConnection(t.Context(), integrationsdb.GetConnectionParams{UserID: user, Provider: "github"})
		if err != nil {
			t.Fatal(err)
		}
		return row
	}
	stale := read()
	if err := a.service.ReencryptTokens(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.service.UpdateTokens(t.Context(), conn, Tokens{Access: secret.New("second"), Refresh: secret.New("rotated")}); err != nil {
		t.Fatalf("refresh after re-encrypting: %v", err)
	}
	if err := a.service.reencrypt(t.Context(), stale); err != nil {
		t.Fatal(err)
	}
	// Nor may a row that was replaced meanwhile be marked for what it held before.
	stale.AccessToken = []byte("damaged")
	if err := a.service.reencrypt(t.Context(), stale); err != nil || read().UnreadableSince.Valid {
		t.Errorf("an old copy marked the row, error = %v", err)
	}
	stored, err := a.service.Connection(t.Context(), user, "github")
	if err != nil {
		t.Fatal(err)
	}
	wantTokens(t, stored.Tokens, "second", "rotated")
}

// After a refresh without a new refresh token, only the access token is under the new key.
func TestReencryptFindsAnOldRefreshToken(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey+","+oldKey)
	_, user := a.signIn(t, "owner")
	a.connect(t, serviceWith(t, a.db, oldKey), user, "github")
	conn, err := a.service.Connection(t.Context(), user, "github")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.service.UpdateTokens(t.Context(), conn, Tokens{Access: secret.New("second")}); err != nil {
		t.Fatal(err)
	}
	if err := a.service.ReencryptTokens(t.Context()); err != nil {
		t.Fatal(err)
	}
	conn, err = serviceWith(t, a.db, newKey).Connection(t.Context(), user, "github")
	if err != nil {
		t.Fatal(err)
	}
	wantTokens(t, conn.Tokens, "second", refreshText)
}

func TestUnreadableTokens(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, oldKey)
	session, user := a.signIn(t, "owner")
	withNewKey := serviceWith(t, a.db, newKey)
	wantStatus := func(when, want string) {
		t.Helper()
		_, body := a.request(t, session, http.MethodGet, "/api/integrations")
		if !strings.Contains(body, `"status":"`+want+`"`) {
			t.Errorf("%s: list = %s, want status %s", when, body, want)
		}
	}
	// The old key was removed too early. Only the first run reports it.
	loseKey := func() {
		t.Helper()
		a.connect(t, a.service, user, "github")
		wantStatus("connected", statusConnected)
		if err := withNewKey.ReencryptTokens(t.Context()); !errors.Is(err, secret.ErrUnknownKey) {
			t.Errorf("first run: error = %v, want secret.ErrUnknownKey", err)
		}
		if err := withNewKey.ReencryptTokens(t.Context()); err != nil {
			t.Errorf("second run: %v", err)
		}
		wantStatus("without the key", statusNeedsReconnect)
	}

	loseKey()
	if err := serviceWith(t, a.db, newKey+","+oldKey).ReencryptTokens(t.Context()); err != nil {
		t.Error(err)
	}
	wantStatus("old key added again", statusConnected)
	if _, err := withNewKey.Connection(t.Context(), user, "github"); err != nil {
		t.Errorf("the token did not move to the new key: %v", err)
	}

	loseKey()
	// Back to the old key alone, so the token already is under the first key.
	if err := a.service.ReencryptTokens(t.Context()); err != nil {
		t.Error(err)
	}
	wantStatus("only the old key", statusConnected)

	loseKey()
	a.connect(t, withNewKey, user, "github")
	wantStatus("connected again", statusConnected)

	loseKey()
	if err := withNewKey.Disconnect(t.Context(), user, "github"); err != nil {
		t.Fatal(err)
	}
	wantStatus("disconnected", statusDisconnected)
	if a.count(t, "unreadable_since IS NOT NULL") != 0 {
		t.Error("the mark is still there")
	}
}

func TestConstraints(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	_, user := a.signIn(t, "owner")
	a.connect(t, a.service, user, "github")
	for _, change := range []string{
		"access_token = NULL",
		"disconnected_at = now()",
		"disconnected_at = now(), access_token = NULL, refresh_token = NULL, access_token_expires_at = NULL",
		"disconnected_at = now(), access_token = NULL, access_token_expires_at = NULL, scopes = '{}'",
		"disconnected_at = now(), access_token = NULL, refresh_token = NULL, access_token_expires_at = NULL, scopes = '{}', unreadable_since = now()",
		"provider = 'GitHub'",
		"provider = ''",
	} {
		_, err := a.db.Exec(t.Context(), "UPDATE integrations SET "+change)
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != "23514" {
			t.Errorf("%s: error = %v, want a check violation", change, err)
		}
	}
	a.exec(t, "DELETE FROM users")
	if a.count(t, "true") != 0 {
		t.Error("deleting the user kept the integration")
	}
}

func TestMigrationDownAndUp(t *testing.T) {
	t.Parallel()
	a := newTestApp(t, newKey)
	_, user := a.signIn(t, "owner")
	a.connect(t, a.service, user, "github")
	db := stdlib.OpenDBFromPool(a.db)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(t.Context(), 16); err != nil {
		t.Fatal(err)
	}
	var removed, preserved bool
	err = a.db.QueryRow(t.Context(), "SELECT to_regclass('integrations') IS NULL, to_regclass('links') IS NOT NULL").Scan(&removed, &preserved)
	if err != nil || !removed || !preserved {
		t.Fatalf("down migration removed integrations=%t, preserved links=%t, err=%v", removed, preserved, err)
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	a.connect(t, a.service, user, "github")
}
