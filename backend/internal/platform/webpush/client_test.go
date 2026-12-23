package webpush

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const (
	testEndpoint = "https://fcm.googleapis.com/fcm/send/device-secret"
	testSubject  = "mailto:me@example.com"
)

var testKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{7}, 32))

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func answer(status int, header http.Header, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: header, Body: io.NopCloser(strings.NewReader(body))}
}

// sent marks a request as written, as a network transport does.
func sent(r *http.Request) {
	httptrace.ContextClientTrace(r.Context()).WroteRequest(httptrace.WroteRequestInfo{})
}

func newClient(t *testing.T, f transport) (*Client, Subscription) {
	t.Helper()
	key, err := ParseKey(testKey)
	if err != nil {
		t.Fatal(err)
	}
	p256dh, auth := browserKeys(t)
	subscription, err := NewSubscription(testEndpoint, p256dh, auth)
	if err != nil {
		t.Fatal(err)
	}
	return NewClient(key, testSubject, f), subscription
}

func TestSendMakesTheRequestOfRFC8030(t *testing.T) {
	var got *http.Request
	client, to := newClient(t, func(r *http.Request) (*http.Response, error) {
		got = r
		return answer(http.StatusCreated, nil, ""), nil
	})
	message := Message{Payload: []byte("hello"), TTL: 90 * time.Minute, Urgency: UrgencyHigh, Topic: "check_in"}
	if err := client.Send(t.Context(), to, message); err != nil {
		t.Fatal(err)
	}
	if got.Method != http.MethodPost || got.URL.String() != testEndpoint {
		t.Errorf("request = %s %s", got.Method, got.URL)
	}
	for name, want := range map[string]string{
		"TTL": "5400", "Urgency": "high", "Topic": "check_in", "Content-Encoding": "aes128gcm",
	} {
		if value := got.Header.Get(name); value != want {
			t.Errorf("%s = %q, want %q", name, value, want)
		}
	}
	body, err := io.ReadAll(got.Body)
	if err != nil || int64(len(body)) != got.ContentLength || bytes.Contains(body, []byte("hello")) {
		t.Errorf("body of %d bytes, %v, want %d encrypted bytes", len(body), err, got.ContentLength)
	}
	// RFC 8292, section 3.2: the message must not reuse the key of the signature.
	if public := base64.RawURLEncoding.EncodeToString(body[21:86]); public == client.PublicKey() {
		t.Error("the message is encrypted with the key that signs")
	}
}

func TestAuthorizationIsSignedForOnePushService(t *testing.T) {
	client, _ := newClient(t, nil)
	now := time.Date(2027, 1, 4, 6, 30, 0, 0, time.UTC)
	client.signer.now = func() time.Time { return now }
	header, err := client.signer.authorization("https://web.push.apple.com")
	if err != nil {
		t.Fatal(err)
	}

	token, k, ok := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	parts := strings.Split(token, ".")
	if !ok || len(parts) != 3 || k != client.PublicKey() {
		t.Fatalf("header = %q", header)
	}
	var head struct{ Typ, Alg string }
	var claims struct {
		Aud, Sub string
		Exp      int64
	}
	if err := errors.Join(json.Unmarshal(decode(t, parts[0]), &head), json.Unmarshal(decode(t, parts[1]), &claims)); err != nil {
		t.Fatal(err)
	}
	if head.Typ != "JWT" || head.Alg != "ES256" || claims.Aud != "https://web.push.apple.com" || claims.Sub != testSubject {
		t.Errorf("token = %+v %+v", head, claims)
	}
	if life := time.Unix(claims.Exp, 0).Sub(now); life <= tokenReuse || life > 24*time.Hour {
		t.Errorf("the token lives %v", life)
	}

	// Only with what the header itself says, as a push service does it.
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), decode(t, k))
	if err != nil {
		t.Fatal(err)
	}
	signature := decode(t, parts[2])
	verify := func(signed string) bool {
		hash := sha256.Sum256([]byte(signed))
		return len(signature) == 64 && ecdsa.Verify(public, hash[:],
			new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:]))
	}
	if !verify(parts[0]+"."+parts[1]) || verify(parts[0]+"."+parts[1]+"x") {
		t.Error("the signature does not fit the token")
	}

	again, _ := client.signer.authorization("https://web.push.apple.com")
	other, _ := client.signer.authorization("https://fcm.googleapis.com")
	if again != header || other == header {
		t.Error("a token must be kept for its own push service only")
	}
	// The clock of the server was ahead and is right again.
	now = now.Add(-time.Hour)
	if corrected, _ := client.signer.authorization("https://web.push.apple.com"); corrected == header {
		t.Error("a token from the future is still used")
	} else {
		header = corrected
	}
	now = now.Add(tokenReuse)
	if renewed, _ := client.signer.authorization("https://web.push.apple.com"); renewed == header || len(client.signer.headers) != 1 {
		t.Errorf("%d tokens are kept after their time", len(client.signer.headers))
	}
}

func TestSendTellsFailuresApart(t *testing.T) {
	tests := []struct {
		status         int
		gone, rejected bool
	}{
		{status: 404, gone: true},
		{status: 410, gone: true},
		{status: 429},
		{status: 500},
		{status: 503},
		{status: 400, rejected: true},
		{status: 401, rejected: true},
		{status: 403, rejected: true},
		{status: 413, rejected: true},
		{status: 307, rejected: true},
	}
	for _, tt := range tests {
		var calls int
		client, to := newClient(t, func(*http.Request) (*http.Response, error) {
			calls++
			return answer(tt.status, http.Header{"Location": {"https://127.0.0.1/internal"}}, testEndpoint), nil
		})
		err := client.Send(t.Context(), to, Message{})
		_, rejected := errors.AsType[*RejectedError](err)
		if err == nil || errors.Is(err, ErrGone) != tt.gone || rejected != tt.rejected {
			t.Errorf("%d: error = %v", tt.status, err)
		}
		if calls != 1 {
			t.Errorf("%d: %d requests, want 1", tt.status, calls)
		}
		wantNoEndpoint(t, err)
	}
}

func TestSendHidesTheEndpointInErrors(t *testing.T) {
	client, to := newClient(t, func(*http.Request) (*http.Response, error) {
		return nil, errors.New("connection refused")
	})
	err := client.Send(t.Context(), to, Message{})
	if err == nil || !strings.Contains(err.Error(), "fcm.googleapis.com: connection refused") {
		t.Errorf("error = %v, want the host and the reason", err)
	}
	wantNoEndpoint(t, err)
	wantNoEndpoint(t, fmt.Errorf("%+v %#v %v", to, to, []Subscription{to}))
}

// A net/http client quotes a Location that it cannot parse.
func TestSendHidesWhatAnAnswerQuotes(t *testing.T) {
	client, to := newClient(t, func(*http.Request) (*http.Response, error) {
		return answer(http.StatusFound, http.Header{"Location": {testEndpoint + "%zz"}}, ""), nil
	})
	err := client.Send(t.Context(), to, Message{})
	if _, rejected := errors.AsType[*RejectedError](err); !rejected {
		t.Errorf("error = %v, want a refusal", err)
	}
	wantNoEndpoint(t, err)

	client, to = newClient(t, func(*http.Request) (*http.Response, error) {
		return nil, fmt.Errorf("malformed HTTP response %q", testEndpoint)
	})
	err = client.Send(t.Context(), to, Message{})
	if err == nil {
		t.Error("a malformed answer counts as success")
	}
	wantNoEndpoint(t, err)
}

// A request may have arrived once its content is on the way, unless writing it failed.
func TestSendTellsWhetherAMessageMayHaveArrived(t *testing.T) {
	for name, tt := range map[string]struct {
		transport   transport
		unconfirmed bool
	}{
		"no connection": {func(*http.Request) (*http.Response, error) { return nil, errors.New("refused") }, false},
		"no answer":     {func(r *http.Request) (*http.Response, error) { sent(r); return nil, context.DeadlineExceeded }, true},
		"overloaded":    {func(r *http.Request) (*http.Response, error) { sent(r); return answer(503, nil, ""), nil }, false},
		"too many":      {func(r *http.Request) (*http.Response, error) { sent(r); return answer(429, nil, ""), nil }, false},
		"given up before the end was reported": {func(r *http.Request) (*http.Response, error) {
			httptrace.ContextClientTrace(r.Context()).WroteHeaders()
			return nil, context.Canceled
		}, true},
		"failed to finish": {func(r *http.Request) (*http.Response, error) {
			httptrace.ContextClientTrace(r.Context()).WroteHeaders()
			httptrace.ContextClientTrace(r.Context()).WroteRequest(httptrace.WroteRequestInfo{Err: io.ErrClosedPipe})
			return nil, io.ErrClosedPipe
		}, false},
	} {
		client, to := newClient(t, tt.transport)
		if err := client.Send(t.Context(), to, Message{}); err == nil || errors.Is(err, ErrUnconfirmed) != tt.unconfirmed {
			t.Errorf("%s: error = %v, want unconfirmed = %t", name, err, tt.unconfirmed)
		}
	}
}

// The same with the transport of net/http, over both versions of HTTP.
func TestSendOverARealConnection(t *testing.T) {
	for _, http2 := range []bool{false, true} {
		received := make(chan struct{})
		silent := httptest.NewUnstartedServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			close(received)
			<-r.Context().Done()
			// Returning would send an empty answer, and that can still arrive.
			panic(http.ErrAbortHandler)
		}))
		silent.EnableHTTP2 = http2
		silent.StartTLS()
		t.Cleanup(silent.Close)
		network := &http.Transport{
			ForceAttemptHTTP2: http2,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // The certificate is for another name.
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return new(net.Dialer).DialContext(ctx, "tcp", silent.Listener.Addr().String())
			},
		}
		t.Cleanup(network.CloseIdleConnections)
		client, to := newClient(t, network.RoundTrip)
		ctx, cancel := context.WithCancel(t.Context())
		go func() { <-received; cancel() }()
		if err := client.Send(ctx, to, Message{Payload: []byte("hello")}); !errors.Is(err, ErrUnconfirmed) || !errors.Is(err, context.Canceled) {
			t.Errorf("http2 = %t: error without an answer = %v, want ErrUnconfirmed", http2, err)
		}
		if err := client.Send(ctx, to, Message{}); err == nil || errors.Is(err, ErrUnconfirmed) {
			t.Errorf("http2 = %t: error of a request that never left = %v", http2, err)
		}
	}
}

func TestNothingPrintsWhatIsSecret(t *testing.T) {
	client, to := newClient(t, nil)
	if _, err := client.signer.authorization("https://fcm.googleapis.com"); err != nil {
		t.Fatal(err)
	}
	header := client.signer.headers["https://fcm.googleapis.com"]
	var printed strings.Builder
	for _, value := range []any{to, &to, []Subscription{to}, client, client.signer, *client.signer.key, client.signer.headers, header} {
		fmt.Fprintf(&printed, "%v %+v %#v %s %x\n", value, value, value, value, value)
		encoded, err := json.Marshal(value)
		if err != nil && !strings.Contains(err.Error(), "unsupported type") {
			t.Fatal(err)
		}
		printed.Write(encoded)
		slog.New(slog.NewTextHandler(&printed, nil)).Info("text", "value", value)
		slog.New(slog.NewJSONHandler(&printed, nil)).Info("json", "value", value)
	}
	point, shared := []byte(to.P256dh.Reveal()), []byte(to.Auth.Reveal())
	for _, secret := range []string{
		"device-secret", fmt.Sprintf("%x", "device-secret"), "vapid t=", fmt.Sprintf("%x", "vapid t="), "eyJ",
		fmt.Sprintf("%v", point[:8])[1:20], fmt.Sprintf("%x", point), base64.StdEncoding.EncodeToString(point),
		fmt.Sprintf("%v", shared)[1:20], fmt.Sprintf("%x", shared), base64.StdEncoding.EncodeToString(shared),
	} {
		if strings.Contains(printed.String(), secret) {
			t.Errorf("%q was printed", secret)
		}
	}
}

// A server that was suspended must notice how much time really went by.
func TestTokensAreAgedByTheWallClock(t *testing.T) {
	client, _ := newClient(t, nil)
	if _, err := client.signer.authorization("https://fcm.googleapis.com"); err != nil {
		t.Fatal(err)
	}
	if signed := client.signer.headers["https://fcm.googleapis.com"].signed; signed != signed.Round(0) {
		t.Errorf("signed = %v has a monotonic reading", signed)
	}
}

func wantNoEndpoint(t *testing.T, err error) {
	t.Helper()
	for ; err != nil; err = errors.Unwrap(err) {
		if text := fmt.Sprintf("%v %+v %#v", err, err, err); strings.Contains(text, "device-secret") {
			t.Errorf("the error shows the endpoint: %s", text)
		}
	}
}

// An endpoint that was stored under older rules must not be called either.
func TestSendChecksTheEndpointAgain(t *testing.T) {
	client, to := newClient(t, func(*http.Request) (*http.Response, error) {
		t.Error("the endpoint was called")
		return answer(http.StatusCreated, nil, ""), nil
	})
	key, err := ecdh.P256().NewPublicKey([]byte(to.P256dh.Reveal()))
	if err != nil || len(key.Bytes()) != pointSize {
		t.Fatal(err)
	}
	stored := Subscription{P256dh: to.P256dh, Auth: to.Auth}
	if err := client.Send(t.Context(), stored, Message{}); !errors.Is(err, ErrInvalidEndpoint) {
		t.Errorf("error = %v, want ErrInvalidEndpoint", err)
	}
}

func TestSendGivesUpAndLimitsWhatItReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client, to := newClient(t, func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		})
		start := time.Now()
		if err := client.Send(t.Context(), to, Message{}); err == nil || time.Since(start) != requestTimeout {
			t.Errorf("gave up after %v with %v", time.Since(start), err)
		}
	})

	endless := &endlessBody{}
	client, to := newClient(t, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusCreated, Body: endless}, nil
	})
	if err := client.Send(t.Context(), to, Message{}); err != nil {
		t.Fatal(err)
	}
	if endless.read > maxAnswer || !endless.closed {
		t.Errorf("read %d bytes, closed = %t", endless.read, endless.closed)
	}
}

type endlessBody struct {
	read   int
	closed bool
}

func (b *endlessBody) Read(p []byte) (int, error) { b.read += len(p); return len(p), nil }
func (b *endlessBody) Close() error               { b.closed = true; return nil }

func TestSendLimitsParallelRequests(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var running, most atomic.Int32
		client, to := newClient(t, func(*http.Request) (*http.Response, error) {
			most.Store(max(most.Load(), running.Add(1)))
			defer running.Add(-1)
			time.Sleep(time.Second)
			return answer(http.StatusCreated, nil, ""), nil
		})
		for range 3 * maxParallel {
			go func() { _ = client.Send(t.Context(), to, Message{}) }()
		}
		time.Sleep(500 * time.Millisecond)
		impatient, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()
		if err := client.Send(impatient, to, Message{}); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("error = %v, want the caller's deadline", err)
		}
		time.Sleep(time.Minute)
		if most.Load() != maxParallel {
			t.Errorf("%d requests at once, want %d", most.Load(), maxParallel)
		}
	})
}

func TestParseKey(t *testing.T) {
	key, err := ParseKey(testKey)
	if err != nil {
		t.Fatal(err)
	}
	if public := decode(t, key.Public()); len(public) != pointSize || public[0] != 4 {
		t.Errorf("public key = %x, want an uncompressed point", public)
	}
	for _, output := range []string{fmt.Sprintf("%v %+v %#v %s", key, key, *key, key)} {
		if strings.Contains(output, "7, 7, 7") || strings.Contains(output, "0707") || !strings.Contains(output, "[redacted]") {
			t.Errorf("printing the key shows it: %s", output)
		}
	}
	order := elliptic.P256().Params().N.Bytes()
	for _, value := range []string{"", "secret words", testKey + "A", testKey[:40],
		base64.StdEncoding.EncodeToString(make([]byte, 32)), base64.StdEncoding.EncodeToString(order)} {
		if _, err := ParseKey(value); err == nil {
			t.Errorf("%q was accepted", value)
		} else if value != "" && strings.Contains(err.Error(), value) {
			t.Errorf("the error quotes the value: %v", err)
		}
	}
}

func TestWithoutKeyNothingIsAvailable(t *testing.T) {
	if client := NewClient(nil, "", nil); client.Available() || client.PublicKey() != "" {
		t.Error("a client without a key is available")
	}
}
