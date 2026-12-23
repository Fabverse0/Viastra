package notifications

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/webpush"
)

const (
	iPhone  = "Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1"
	windows = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36"
)

// pushServices stands in for the push services. It answers 201 unless told otherwise.
type pushServices struct {
	mu       sync.Mutex
	statuses map[string]int // By endpoint. 0 is a network error.
	received []*http.Request
	bodies   [][]byte
	// before runs while a request is on its way.
	before func()
}

func (s *pushServices) RoundTrip(r *http.Request) (*http.Response, error) {
	body, _ := io.ReadAll(r.Body)
	if s.before != nil {
		s.before()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.received = append(s.received, r)
	s.bodies = append(s.bodies, body)
	status, ok := s.statuses[r.URL.String()]
	if !ok {
		status = http.StatusCreated
	}
	if status == 0 {
		return nil, errors.New("connection reset")
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: http.NoBody}, nil
}

func (s *pushServices) answer(endpoint string, status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.statuses[endpoint] = status
}

// take returns the endpoints that were called since the last time, sorted.
func (s *pushServices) take() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	endpoints := []string{}
	for _, r := range s.received {
		endpoints = append(endpoints, r.URL.String())
	}
	s.received, s.bodies = nil, nil
	slices.Sort(endpoints)
	return endpoints
}

type pushApp struct {
	db       *pgxpool.Pool
	auth     *auth.Service
	router   http.Handler
	push     *Push
	services *pushServices
	content  *content
	log      *bytes.Buffer
	now      time.Time
}

func newPushApp(t *testing.T) *pushApp {
	t.Helper()
	key, err := webpush.ParseKey(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	return newPushAppWithKey(t, key)
}

func newPushAppWithKey(t *testing.T, key *webpush.Key) *pushApp {
	t.Helper()
	a := &pushApp{
		db: dbtest.New(t), services: &pushServices{statuses: map[string]int{}}, content: newContent(),
		log: &bytes.Buffer{}, now: time.Now(),
	}
	logger := slog.New(slog.NewTextHandler(a.log, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, a.db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	a.auth = auth.NewService(a.db, []string{"owner@example.com", "other@example.com", "third@example.com"})
	authHandler := auth.NewHandler(a.auth, nil, baseURL, logger)
	client := webpush.NewClient(key, "https://viastra.example", a.services)
	a.push = NewPush(a.db, client, a.auth, a.content, a.content, a.content, func() time.Time { return a.now }, logger)
	NewPushHandler(a.push, authHandler.SessionID, logger).Register(router, authHandler.RequireUser)
	NewHandler(NewService(a.db), logger).Register(router, authHandler.RequireUser)
	a.router = router
	return a
}

func (a *pushApp) signIn(t *testing.T, name string) string {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (a *pushApp) request(t *testing.T, token, method, path, body, userAgent string) (int, string) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("User-Agent", userAgent)
	if token != "" {
		req.Header.Set("Cookie", "viastra_session="+token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func (a *pushApp) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (a *pushApp) count(t *testing.T, from string, args ...any) (n int) {
	t.Helper()
	if err := a.db.QueryRow(t.Context(), "SELECT count(*) FROM "+from, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A browser is the side of a subscription that can read the messages.
type browser struct {
	endpoint string
	key      *ecdh.PrivateKey
	secret   []byte
}

func newBrowser(t *testing.T, name string) browser {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return browser{endpoint: "https://fcm.googleapis.com/fcm/send/" + name, key: key, secret: bytes.Repeat([]byte{3}, 16)}
}

func (b browser) subscription() string {
	encode := base64.RawURLEncoding.EncodeToString
	return fmt.Sprintf(`{"endpoint":%q,"keys":{"p256dh":%q,"auth":%q}}`, b.endpoint, encode(b.key.PublicKey().Bytes()), encode(b.secret))
}

// read decrypts a message the way a browser does.
func (b browser) read(t *testing.T, body []byte) (got payload) {
	t.Helper()
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	salt, sender, sealed := body[:16], body[21:86], body[86:]
	senderKey, err := ecdh.P256().NewPublicKey(sender)
	must(err)
	shared, err := b.key.ECDH(senderKey)
	must(err)
	ikm, err := hkdf.Key(sha256.New, shared, b.secret, "WebPush: info\x00"+string(b.key.PublicKey().Bytes())+string(sender), 32)
	must(err)
	key, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	must(err)
	nonce, err := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	must(err)
	block, err := aes.NewCipher(key)
	must(err)
	gcm, err := cipher.NewGCM(block)
	must(err)
	plain, err := gcm.Open(nil, nonce, sealed, nil)
	must(err)
	must(json.Unmarshal(bytes.TrimRight(plain, "\x00\x02"), &got))
	return got
}

// register signs a browser up and returns the ID of the device.
func (a *pushApp) register(t *testing.T, token string, b browser, want int) (id string) {
	t.Helper()
	status, body := a.request(t, token, http.MethodPost, "/api/push/devices", b.subscription(), windows)
	var device struct{ ID string }
	_ = json.Unmarshal([]byte(body), &device)
	if status != want || device.ID == "" {
		t.Fatalf("register = %d %s, want %d", status, body, want)
	}
	return device.ID
}

func (a *pushApp) devices(t *testing.T, token string) []Device {
	t.Helper()
	status, body := a.request(t, token, http.MethodGet, "/api/push", "", windows)
	var got pushStatus
	if err := json.Unmarshal([]byte(body), &got); status != http.StatusOK || err != nil {
		t.Fatalf("GET /api/push = %d %s", status, body)
	}
	return got.Devices
}

func TestPushRequiresSession(t *testing.T) {
	a := newPushApp(t)
	b := newBrowser(t, "one")
	for _, route := range [][3]string{
		{http.MethodGet, "/api/push", ""},
		{http.MethodPost, "/api/push/devices", b.subscription()},
		{http.MethodPost, "/api/push/devices/019b0000-0000-7000-8000-000000000000/remove", ""},
		{http.MethodPost, "/api/push/test", ""},
	} {
		if status, body := a.request(t, "", route[0], route[1], route[2], ""); status != http.StatusUnauthorized || body != `{"error":"unauthenticated"}` {
			t.Errorf("%s %s = %d %s", route[0], route[1], status, body)
		}
	}
	if n := a.count(t, "push_subscriptions"); n != 0 {
		t.Errorf("devices = %d, want none", n)
	}
}

func TestDeviceLifecycle(t *testing.T) {
	a := newPushApp(t)
	token := a.signIn(t, "owner")
	b := newBrowser(t, "secret-one")

	status, body := a.request(t, token, http.MethodGet, "/api/push", "", "")
	if want := `{"available":true,"publicKey":"` + a.push.client.PublicKey() + `","devices":[]}`; status != http.StatusOK || body != want {
		t.Errorf("without devices = %d %s, want %s", status, body, want)
	}

	status, body = a.request(t, token, http.MethodPost, "/api/push/devices", b.subscription(), iPhone)
	var fields map[string]any
	if err := json.Unmarshal([]byte(body), &fields); err != nil || status != http.StatusCreated {
		t.Fatalf("register = %d %s", status, body)
	}
	if fields["browser"] != "safari" || fields["platform"] != "ios" || fields["current"] != true || fields["status"] != "active" || len(fields) != 6 {
		t.Errorf("device = %v", fields)
	}
	id := fields["id"].(string)

	// The same browser again, with new keys.
	renewed := newBrowser(t, "secret-one")
	if again := a.register(t, token, renewed, http.StatusOK); again != id {
		t.Errorf("registered again as %s, want %s", again, id)
	}
	if n := a.count(t, "push_subscriptions WHERE p256dh = $1", renewed.key.PublicKey().Bytes()); n != 1 {
		t.Error("the new keys were not saved")
	}
	// The browser replaced its subscription during the same session.
	if replaced := a.register(t, token, newBrowser(t, "secret-two"), http.StatusCreated); replaced == id {
		t.Error("a new endpoint kept the old ID")
	}
	// The same user on another device.
	second := a.signIn(t, "owner")
	secondID := a.register(t, second, newBrowser(t, "secret-three"), http.StatusCreated)
	devices := a.devices(t, second)
	if len(devices) != 2 || devices[0].Current || !devices[1].Current {
		t.Errorf("devices = %+v, want the second one to be current", devices)
	}

	for _, step := range []struct {
		id     string
		status int
	}{{secondID, http.StatusNoContent}, {secondID, http.StatusNotFound}, {"x", http.StatusNotFound}} {
		if status, body := a.request(t, token, http.MethodPost, "/api/push/devices/"+step.id+"/remove", "", ""); status != step.status {
			t.Errorf("remove %s = %d %s, want %d", step.id, status, body, step.status)
		}
	}
	if n := a.count(t, "push_subscriptions"); n != 1 {
		t.Errorf("devices = %d, want 1", n)
	}
	if strings.Contains(a.log.String(), "secret-") {
		t.Errorf("the log has an endpoint: %s", a.log)
	}
}

func TestRegisterRefuses(t *testing.T) {
	a := newPushApp(t)
	token := a.signIn(t, "owner")
	good := newBrowser(t, "one").subscription()
	for _, tt := range []struct {
		body   string
		status int
		code   string
	}{
		{"", http.StatusBadRequest, "invalid_json"},
		{`{"endpoint":"x","expirationTime":null}`, http.StatusBadRequest, "invalid_json"},
		{strings.Replace(good, "fcm.googleapis.com", "169.254.169.254", 1), http.StatusUnprocessableEntity, "invalid_endpoint"},
		{strings.Replace(good, "https", "http", 1), http.StatusUnprocessableEntity, "invalid_endpoint"},
		{strings.Replace(good, `"p256dh":"B`, `"p256dh":"C`, 1), http.StatusUnprocessableEntity, "invalid_keys"},
	} {
		status, body := a.request(t, token, http.MethodPost, "/api/push/devices", tt.body, "")
		if want := `{"error":"` + tt.code + `"}`; status != tt.status || body != want {
			t.Errorf("register %s = %d %s, want %d %s", tt.body, status, body, tt.status, want)
		}
	}
	if n := a.count(t, "push_subscriptions"); n != 0 {
		t.Errorf("devices = %d, want none", n)
	}
}

func TestDevicesHaveAMaximum(t *testing.T) {
	a := newPushApp(t)
	var tokens []string
	for i := range maxDevices {
		tokens = append(tokens, a.signIn(t, "owner"))
		a.register(t, tokens[i], newBrowser(t, fmt.Sprint("device-", i)), http.StatusCreated)
	}
	last, extra := a.signIn(t, "owner"), newBrowser(t, "extra")
	status, body := a.request(t, last, http.MethodPost, "/api/push/devices", extra.subscription(), "")
	if status != http.StatusConflict || body != `{"error":"too_many_devices"}` {
		t.Errorf("one too many = %d %s", status, body)
	}
	// One that is registered already is not one more, and another user has their own.
	a.register(t, tokens[3], newBrowser(t, "device-3"), http.StatusOK)
	a.register(t, a.signIn(t, "other"), newBrowser(t, "others"), http.StatusCreated)
	// A device whose session ended makes room.
	if err := a.auth.SignOut(t.Context(), tokens[0]); err != nil {
		t.Fatal(err)
	}
	a.register(t, last, extra, http.StatusCreated)
	if n := a.count(t, "push_subscriptions"); n != maxDevices+1 {
		t.Errorf("devices = %d, want %d", n, maxDevices+1)
	}
}

func TestDevicesBelongToOneUser(t *testing.T) {
	a := newPushApp(t)
	owner, other := a.signIn(t, "owner"), a.signIn(t, "other")
	shared := newBrowser(t, "shared")
	id := a.register(t, owner, shared, http.StatusCreated)

	if devices := a.devices(t, other); len(devices) != 0 {
		t.Errorf("the other user sees %+v", devices)
	}
	if status, _ := a.request(t, other, http.MethodPost, "/api/push/devices/"+id+"/remove", "", ""); status != http.StatusNotFound {
		t.Errorf("removing someone else's device = %d, want 404", status)
	}
	if status, body := a.request(t, other, http.MethodPost, "/api/push/test", "", ""); status != http.StatusConflict || body != `{"error":"no_devices"}` {
		t.Errorf("test without devices = %d %s", status, body)
	}
	if got := a.services.take(); len(got) != 0 {
		t.Errorf("the other user's test reached %q", got)
	}

	// Someone else signs in on the same browser.
	if taken := a.register(t, other, shared, http.StatusCreated); taken == id {
		t.Error("the device kept its ID under another account")
	}
	if devices := a.devices(t, owner); len(devices) != 0 {
		t.Errorf("the first user still has %+v", devices)
	}
	if devices := a.devices(t, other); len(devices) != 1 || !devices[0].Current {
		t.Errorf("the other user has %+v", devices)
	}
}

func TestSendTest(t *testing.T) {
	a := newPushApp(t)
	token := a.signIn(t, "owner")
	a.exec(t, "UPDATE users SET locale = 'en'")
	statuses := map[string]int{"sent": 201, "removed": 410, "rejected": 403, "failed": 503}
	ids, browsers := map[string]string{}, map[string]browser{}
	for name, status := range statuses {
		browsers[name] = newBrowser(t, "secret-"+name)
		a.services.answer(browsers[name].endpoint, status)
		ids[name] = a.register(t, a.signIn(t, "owner"), browsers[name], http.StatusCreated)
	}
	ended := a.signIn(t, "owner")
	a.register(t, ended, newBrowser(t, "secret-ended"), http.StatusCreated)
	if err := a.auth.SignOut(t.Context(), ended); err != nil {
		t.Fatal(err)
	}

	send := func() map[string]string {
		status, body := a.request(t, token, http.MethodPost, "/api/push/test", "", "")
		var got struct {
			Results []struct{ DeviceID, Status string }
		}
		if err := json.Unmarshal([]byte(body), &got); status != http.StatusOK || err != nil {
			t.Fatalf("test = %d %s", status, body)
		}
		results := map[string]string{}
		for _, result := range got.Results {
			results[result.DeviceID] = result.Status
		}
		return results
	}
	got := send()
	for name, id := range ids {
		if got[id] != name {
			t.Errorf("result of %s = %q", name, got[id])
		}
	}
	if len(got) != len(ids) {
		t.Errorf("results = %v, want none for the ended session", got)
	}
	for i, r := range a.services.received {
		if strings.HasSuffix(r.URL.Path, "secret-sent") {
			want := payload{Title: "Test notification", Body: "Viastra notifications reach this device.", Tag: "test", URL: "/settings", Lang: "en"}
			if text := browsers["sent"].read(t, a.services.bodies[i]); text != want {
				t.Errorf("message = %+v, want %+v", text, want)
			}
		}
	}

	status := func() map[string]string {
		found := map[string]string{}
		for _, device := range a.devices(t, token) {
			found[device.ID.String()] = device.Status
		}
		return found
	}
	if got := status(); got[ids["rejected"]] != "rejected" || got[ids["sent"]] != "active" || got[ids["failed"]] != "active" || len(got) != 3 {
		t.Errorf("devices after the test = %v", got)
	}
	// The user fixed it and tries again.
	a.services.answer(browsers["rejected"].endpoint, 201)
	send()
	if got := status(); got[ids["rejected"]] != "active" {
		t.Errorf("devices after a successful test = %v", got)
	}
	if strings.Contains(a.log.String(), "secret-") {
		t.Errorf("the log has an endpoint: %s", a.log)
	}
}

func TestPushWithoutKey(t *testing.T) {
	a := newPushAppWithKey(t, nil)
	token := a.signIn(t, "owner")
	if status, body := a.request(t, token, http.MethodGet, "/api/push", "", ""); status != http.StatusOK || body != `{"available":false,"publicKey":null,"devices":[]}` {
		t.Errorf("status = %d %s", status, body)
	}
	for path, body := range map[string]string{"/api/push/devices": newBrowser(t, "one").subscription(), "/api/push/test": ""} {
		if status, got := a.request(t, token, http.MethodPost, path, body, ""); status != http.StatusServiceUnavailable || got != `{"error":"push_unavailable"}` {
			t.Errorf("POST %s = %d %s", path, status, got)
		}
	}
	// Any query would fail.
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := a.push.SendDue(cancelled); err != nil {
		t.Errorf("SendDue() = %v, want nothing to happen, not even in the database", err)
	}
}

func TestDescribe(t *testing.T) {
	for _, tt := range []struct{ userAgent, browser, platform string }{
		{iPhone, "safari", "ios"},
		{windows, "chrome", "windows"},
		{windows + " Edg/143.0.0.0", "edge", "windows"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Mobile/15E148", "safari", "ios"},
		{"Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/28.0 Chrome/130.0.0.0 Mobile Safari/537.36", "samsung", "android"},
		{"Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0", "firefox", "linux"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15", "safari", "macos"},
		{"<script>", "other", "other"},
		{"", "other", "other"},
	} {
		if browser, platform := describe(tt.userAgent); browser != tt.browser || platform != tt.platform {
			t.Errorf("describe(%q) = %s, %s, want %s, %s", tt.userAgent, browser, platform, tt.browser, tt.platform)
		}
	}
}

func userID(t *testing.T, a *pushApp, name string) (id pgtype.UUID) {
	t.Helper()
	if err := a.db.QueryRow(t.Context(), "SELECT id FROM users WHERE google_id = $1", name).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
