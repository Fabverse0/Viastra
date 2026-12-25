package auth

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/coreos/go-oidc/v3/oidc/oidctest"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
)

const (
	clientID     = "test-client"
	allowedEmail = "me@example.com"
	secondEmail  = "second@example.com"
)

// fakeGoogle signs ID tokens and checks PKCE the way Google does.
type fakeGoogle struct {
	config oidc.ProviderConfig
	claims map[string]any
	// challenge is the PKCE value from the last authorization request.
	challenge string
	// tokenRequests counts calls to the token endpoint.
	tokenRequests int
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	keys := &oidctest.Server{PublicKeys: []oidctest.PublicKey{
		{PublicKey: key.Public(), KeyID: "key", Algorithm: oidc.RS256},
	}}
	fake := &fakeGoogle{}

	mux := http.NewServeMux()
	mux.Handle("/", keys)
	mux.HandleFunc("POST /fake-token", func(w http.ResponseWriter, r *http.Request) {
		fake.tokenRequests++
		if r.FormValue("client_secret") != "secret" {
			http.Error(w, `{"error":"invalid_client"}`, http.StatusUnauthorized)
			return
		}
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if base64.RawURLEncoding.EncodeToString(sum[:]) != fake.challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		claims, err := json.Marshal(fake.claims)
		if err != nil {
			t.Errorf("encode claims: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token": "unused",
			"token_type":   "Bearer",
			"id_token":     oidctest.SignIDToken(key, "key", oidc.RS256, string(claims)),
		})
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	keys.SetIssuer(server.URL)

	discovery, err := oidc.NewProvider(t.Context(), server.URL)
	if err != nil {
		t.Fatalf("discover fake provider: %v", err)
	}
	if err := discovery.Claims(&fake.config); err != nil {
		t.Fatalf("read fake provider: %v", err)
	}
	fake.config.TokenURL = server.URL + "/fake-token"
	fake.claims = map[string]any{
		"iss":            server.URL,
		"aud":            clientID,
		"sub":            "google-1",
		"exp":            time.Now().Add(time.Hour).Unix(),
		"email":          allowedEmail,
		"email_verified": true,
		"name":           "Test User",
	}
	return fake
}

type app struct {
	t      *testing.T
	url    string
	google *fakeGoogle
	db     *pgxpool.Pool
}

func newApp(t *testing.T) *app {
	t.Helper()
	db := dbtest.New(t)
	google := newFakeGoogle(t)

	router := chi.NewRouter()
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	NewHandler(
		NewService(db, []string{allowedEmail, secondEmail}),
		newGoogle(google.config, clientID, "secret", server.URL),
		server.URL,
		slog.New(slog.DiscardHandler),
	).Register(router)

	return &app{t: t, url: server.URL, google: google, db: db}
}

// browser keeps cookies but does not follow redirects, so tests can inspect them.
func (a *app) browser() *http.Client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		a.t.Fatalf("create cookie jar: %v", err)
	}
	return &http.Client{
		Jar:           jar,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// do returns the status, the redirect target and the decoded JSON body, if any.
func (a *app) do(client *http.Client, method, path string) (int, string, map[string]any) {
	a.t.Helper()
	req, err := http.NewRequestWithContext(a.t.Context(), method, a.url+path, nil)
	if err != nil {
		a.t.Fatalf("build request: %v", err)
	}
	res, err := client.Do(req)
	if err != nil {
		a.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() { _ = res.Body.Close() }()
	var body map[string]any
	_ = json.NewDecoder(res.Body).Decode(&body)
	return res.StatusCode, res.Header.Get("Location"), body
}

// startLogin opens the login route and returns the state sent to Google.
func (a *app) startLogin(client *http.Client) string {
	a.t.Helper()
	code, location, _ := a.do(client, http.MethodGet, "/api/auth/google/login")
	if code != http.StatusSeeOther {
		a.t.Fatalf("login status = %d, want %d", code, http.StatusSeeOther)
	}
	target, err := url.Parse(location)
	if err != nil {
		a.t.Fatalf("parse redirect: %v", err)
	}
	query := target.Query()
	if got := query.Get("redirect_uri"); got != a.url+CallbackPath {
		a.t.Errorf("redirect_uri = %q", got)
	}
	a.google.claims["nonce"] = query.Get("nonce")
	a.google.challenge = query.Get("code_challenge")
	return query.Get("state")
}

func (a *app) signIn(client *http.Client) string {
	a.t.Helper()
	state := a.startLogin(client)
	_, location, _ := a.do(client, http.MethodGet, CallbackPath+"?code=abc&state="+url.QueryEscape(state))
	return location
}

func (a *app) wantStatus(client *http.Client, want int) {
	a.t.Helper()
	if code, _, _ := a.do(client, http.MethodGet, "/api/me"); code != want {
		a.t.Errorf("GET /api/me status = %d, want %d", code, want)
	}
}

func (a *app) exec(sql string) {
	a.t.Helper()
	if _, err := a.db.Exec(a.t.Context(), sql); err != nil {
		a.t.Fatalf("exec %q: %v", sql, err)
	}
}

func (a *app) count(sql string) int {
	a.t.Helper()
	var n int
	if err := a.db.QueryRow(a.t.Context(), sql).Scan(&n); err != nil {
		a.t.Fatalf("query %q: %v", sql, err)
	}
	return n
}

func TestSignInAndOut(t *testing.T) {
	a := newApp(t)
	client := a.browser()
	a.wantStatus(client, http.StatusUnauthorized)

	if location := a.signIn(client); location != "/" {
		t.Fatalf("redirect after login = %q, want /", location)
	}
	if a.google.tokenRequests != 1 {
		t.Errorf("token requests = %d, want 1", a.google.tokenRequests)
	}
	code, _, me := a.do(client, http.MethodGet, "/api/me")
	if code != http.StatusOK || me["email"] != allowedEmail || me["name"] != "Test User" ||
		me["locale"] != "id" || me["timeZone"] != "Asia/Jakarta" || me["id"] == nil {
		t.Errorf("GET /api/me = %d %v", code, me)
	}

	base, err := url.Parse(a.url)
	if err != nil {
		t.Fatal(err)
	}
	stolen := client.Jar.Cookies(base)
	if code, _, _ := a.do(client, http.MethodPost, "/api/auth/logout"); code != http.StatusNoContent {
		t.Errorf("logout status = %d", code)
	}
	a.wantStatus(client, http.StatusUnauthorized)

	// The old cookie must be dead on the server, not only removed from the browser.
	client.Jar.SetCookies(base, stolen)
	a.wantStatus(client, http.StatusUnauthorized)
}

func TestSecondSignInUpdatesTheSameUser(t *testing.T) {
	a := newApp(t)
	a.signIn(a.browser())
	a.google.claims["name"] = "New Name"
	client := a.browser()
	a.signIn(client)

	if n := a.count("SELECT count(*) FROM users"); n != 1 {
		t.Errorf("users = %d, want 1", n)
	}
	if _, _, me := a.do(client, http.MethodGet, "/api/me"); me["name"] != "New Name" {
		t.Errorf("name = %v, want New Name", me["name"])
	}
}

func TestSigningInAgainRevokesTheReplacedSession(t *testing.T) {
	a := newApp(t)
	laptop, phone := a.browser(), a.browser()
	a.signIn(laptop)
	a.signIn(phone)
	base, err := url.Parse(a.url)
	if err != nil {
		t.Fatal(err)
	}
	replaced := laptop.Jar.Cookies(base)

	a.signIn(laptop)
	a.wantStatus(laptop, http.StatusOK)
	a.wantStatus(phone, http.StatusOK)

	laptop.Jar.SetCookies(base, replaced)
	a.wantStatus(laptop, http.StatusUnauthorized)
}

func TestAllowListIgnoresCaseButNotUnicodeLookalikes(t *testing.T) {
	service := NewService(nil, []string{"mike@example.com"})
	tests := map[string]bool{
		"mike@example.com":      true,
		"Mike@Example.com":      true,
		"mi\u212Ae@example.com": false, // Kelvin sign
		"m\u0130ke@example.com": false, // dotted capital I
	}
	for email, want := range tests {
		if got := service.allowed(email); got != want {
			t.Errorf("allowed(%q) = %t, want %t", email, got, want)
		}
	}
}

func TestSignOutEverywhere(t *testing.T) {
	a := newApp(t)
	phone, laptop := a.browser(), a.browser()
	a.signIn(phone)
	a.signIn(laptop)
	a.wantStatus(laptop, http.StatusOK)

	if code, _, _ := a.do(phone, http.MethodPost, "/api/auth/logout-all"); code != http.StatusNoContent {
		t.Errorf("logout-all status = %d", code)
	}
	a.wantStatus(phone, http.StatusUnauthorized)
	a.wantStatus(laptop, http.StatusUnauthorized)
}

func TestSessionStopsWorking(t *testing.T) {
	tests := map[string]string{
		"expired":       "UPDATE sessions SET expires_at = now() - interval '1 second'",
		"user archived": "UPDATE users SET archived_at = now()",
		"email removed": "UPDATE users SET email = 'other@example.com'",
	}
	for name, sql := range tests {
		t.Run(name, func(t *testing.T) {
			a := newApp(t)
			client := a.browser()
			a.signIn(client)
			a.wantStatus(client, http.StatusOK)
			a.exec(sql)
			a.wantStatus(client, http.StatusUnauthorized)
		})
	}
}

func TestSessionIsExtendedAtMostDaily(t *testing.T) {
	const nearlyFull = "SELECT count(*) FROM sessions WHERE expires_at > now() + interval '29 days 23 hours'"
	a := newApp(t)
	client := a.browser()
	a.signIn(client)

	a.exec("UPDATE sessions SET expires_at = now() + interval '29 days 12 hours'")
	a.wantStatus(client, http.StatusOK)
	if a.count(nearlyFull) != 0 {
		t.Error("session was extended within a day")
	}

	a.exec("UPDATE sessions SET expires_at = now() + interval '1 day'")
	a.wantStatus(client, http.StatusOK)
	if a.count(nearlyFull) != 1 {
		t.Error("session was not extended")
	}
}

func TestSessionActive(t *testing.T) {
	db := dbtest.New(t)
	service := NewService(db, []string{allowedEmail})
	handler := NewHandler(service, nil, "http://localhost:5173", slog.New(slog.DiscardHandler))
	token, err := service.SignIn(t.Context(), Identity{GoogleID: "google-1", Email: allowedEmail})
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	r.Header.Set("Cookie", sessionCookie+"="+token)
	want := func(want bool) {
		t.Helper()
		if active, err := handler.SessionActive(r); err != nil || active != want {
			t.Errorf("SessionActive() = %t, %v, want %t", active, err, want)
		}
	}

	if _, err := db.Exec(t.Context(), "UPDATE sessions SET expires_at = now() + interval '1 day'"); err != nil {
		t.Fatal(err)
	}
	want(true)
	// The next request has to extend it, because only a response can renew the cookie.
	if _, extended, err := service.Authenticate(t.Context(), token); err != nil || !extended {
		t.Errorf("extended = %t, %v, want the check to leave that to a request", extended, err)
	}

	service.allowedEmails = nil
	want(false)
	service.allowedEmails = []string{allowedEmail}
	if err := service.SignOut(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	want(false)

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if active, err := handler.SessionActive(r.WithContext(cancelled)); err == nil || active {
		t.Errorf("SessionActive() that cannot ask the database = %t, %v, want an error", active, err)
	}
}

// Routes that are registered before the middleware would silently go without it.
func TestUseSignedInHasToComeFirst(t *testing.T) {
	pass := func(next http.Handler) http.Handler { return next }
	handler := NewHandler(nil, nil, "http://localhost:5173", slog.New(slog.DiscardHandler))
	handler.UseSignedIn(pass)
	handler.Register(chi.NewRouter())
	defer func() {
		if recover() == nil {
			t.Error("UseSignedIn() after a route was registered did not panic")
		}
	}()
	handler.UseSignedIn(pass)
}

func TestRejectedSignIn(t *testing.T) {
	tests := []struct {
		name  string
		setup func(a *app)
		query func(state string) string
		want  string
	}{
		{
			name:  "email not on the allow list",
			setup: func(a *app) { a.google.claims["email"] = "stranger@example.com" },
			want:  loginNotAllowed,
		},
		{
			name:  "unverified email",
			setup: func(a *app) { a.google.claims["email_verified"] = false },
			want:  loginFailed,
		},
		{
			name:  "token for another app",
			setup: func(a *app) { a.google.claims["aud"] = "other-client" },
			want:  loginFailed,
		},
		{
			name:  "wrong nonce",
			setup: func(a *app) { a.google.claims["nonce"] = "replayed" },
			want:  loginFailed,
		},
		{
			name:  "wrong PKCE verifier",
			setup: func(a *app) { a.google.challenge = "other" },
			want:  loginFailed,
		},
		{
			name:  "forged state",
			query: func(string) string { return "?code=abc&state=forged" },
			want:  loginExpired,
		},
		{
			name:  "cancelled at Google",
			query: func(state string) string { return "?error=access_denied&state=" + state },
			want:  loginCancelled,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := newApp(t)
			client := a.browser()
			state := a.startLogin(client)
			if tt.setup != nil {
				tt.setup(a)
			}
			query := "?code=abc&state=" + state
			if tt.query != nil {
				query = tt.query(state)
			}

			_, location, _ := a.do(client, http.MethodGet, CallbackPath+query)
			if want := "/login?error=" + tt.want; location != want {
				t.Errorf("redirect = %q, want %q", location, want)
			}
			a.wantStatus(client, http.StatusUnauthorized)
			if n := a.count("SELECT count(*) FROM users"); n != 0 {
				t.Errorf("users = %d, want 0", n)
			}
		})
	}
}

func TestCallbackWithoutLoginCookie(t *testing.T) {
	a := newApp(t)
	// An empty state must not match a missing cookie.
	_, location, _ := a.do(a.browser(), http.MethodGet, CallbackPath+"?code=abc")
	if location != "/login?error="+loginExpired {
		t.Errorf("redirect = %q", location)
	}
}

func TestArchivedUserCannotSignIn(t *testing.T) {
	a := newApp(t)
	a.signIn(a.browser())
	a.exec("UPDATE users SET archived_at = now()")

	if location := a.signIn(a.browser()); location != "/login?error="+loginNotAllowed {
		t.Errorf("redirect = %q", location)
	}
}

func TestCookieAttributes(t *testing.T) {
	for _, secure := range []bool{true, false} {
		rec := httptest.NewRecorder()
		cookieJar{secure: secure}.set(rec, sessionCookie, "token", time.Hour)

		header := rec.Header().Get("Set-Cookie")
		for _, want := range []string{"HttpOnly", "SameSite=Lax", "Path=/", "Max-Age=3600"} {
			if !strings.Contains(header, want) {
				t.Errorf("cookie %q is missing %s", header, want)
			}
		}
		if strings.HasPrefix(header, "__Host-") != secure || strings.Contains(header, "; Secure") != secure {
			t.Errorf("secure = %t gives cookie %q", secure, header)
		}
	}
}

func TestRequestsStayWithPageOwner(t *testing.T) {
	a := newApp(t)
	client := a.browser()
	a.signIn(client)
	for _, endpoint := range []struct{ method, path string }{
		{http.MethodGet, "/api/me"},
		{http.MethodPatch, "/api/me"},
		{http.MethodPost, "/api/auth/logout"},
	} {
		req, err := http.NewRequestWithContext(t.Context(), endpoint.method, a.url+endpoint.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Viastra-User", "00000000-0000-0000-0000-000000000001")
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != http.StatusUnauthorized {
			t.Errorf("%s %s: got %d, want 401", endpoint.method, endpoint.path, res.StatusCode)
		}
	}
	a.wantStatus(client, http.StatusOK)
}
