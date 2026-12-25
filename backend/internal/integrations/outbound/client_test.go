package outbound

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const token = "very-secret-token"

type transport func(*http.Request) (*http.Response, error)

func (t transport) RoundTrip(r *http.Request) (*http.Response, error) { return t(r) }

func answer(status int, body string, header ...string) *http.Response {
	return &http.Response{StatusCode: status, Header: headers(header...), Body: io.NopCloser(strings.NewReader(body))}
}

func headers(pairs ...string) http.Header {
	header := http.Header{}
	for pair := range slices.Chunk(pairs, 2) {
		header.Set(pair[0], pair[1])
	}
	return header
}

func TestOnlyTheOneHostIsCalled(t *testing.T) {
	calls := 0
	c := New("api.example.com", 10, transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("User-Agent") == "" || r.URL.String() != "https://api.example.com/a?b=1" {
			t.Errorf("request = %v %v", r.URL, r.Header)
		}
		return answer(http.StatusFound, "", "Location", "https://evil.example/"), nil
	}))
	for _, address := range []string{
		"http://api.example.com/a", "https://evil.example/a", "https://api.example.com:444/a", "https://api.example.com.evil.example/a",
		"https://api.example.com@evil.example/a", "https://u:p@api.example.com/a", "//api.example.com/a", "/a", "", "https://api.example.com/%zz",
	} {
		if _, err := c.Get(t.Context(), address, secret.New(token), nil); !errors.Is(err, ErrOtherHost) {
			t.Errorf("%s: error = %v", address, err)
		}
	}
	got, err := c.Get(t.Context(), "https://api.example.com/a?b=1", secret.New(token), nil)
	if err != nil || got.Status != http.StatusFound || calls != 1 {
		t.Errorf("a redirect = %+v, %v after %d calls, want it unfollowed", got.Status, err, calls)
	}
}

func TestErrorsHoldNoSecret(t *testing.T) {
	private := errors.New(`malformed response "` + token + ` private-repo"`)
	for name, reply := range map[string]transport{
		"network":   func(*http.Request) (*http.Response, error) { return nil, private },
		"too large": func(*http.Request) (*http.Response, error) { return answer(200, token+"private-repo"), nil },
		"broken body": func(*http.Request) (*http.Response, error) {
			res := answer(200, "")
			res.Body = io.NopCloser(io.MultiReader(strings.NewReader("x"), errorReader{private}))
			return res, nil
		},
	} {
		_, err := New("api.example.com", 10, reply).Get(t.Context(), "https://api.example.com/private-repo", secret.New(token), nil)
		if err == nil || strings.Contains(err.Error(), "private-repo") || strings.Contains(err.Error(), token) || !strings.Contains(err.Error(), "api.example.com") {
			t.Errorf("%s: error = %v", name, err)
		}
	}
	var into []int
	if err := (Answer{body: []byte(`{"private-repo":1}`)}).Decode(&into); !errors.Is(err, ErrUnreadable) || strings.Contains(err.Error(), "private") {
		t.Errorf("decode error = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	waiting := transport(func(r *http.Request) (*http.Response, error) { return nil, r.Context().Err() })
	if _, err := New("a.example", 1, waiting).Get(ctx, "https://a.example/", secret.New(token), nil); !errors.Is(err, ErrTemporary) {
		t.Errorf("cancelled: %v", err)
	}
}

type errorReader struct{ err error }

func (r errorReader) Read([]byte) (int, error) { return 0, r.err }

func TestRetryAt(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	for _, tt := range []struct {
		header []string
		want   time.Duration
	}{
		{nil, time.Minute},
		{[]string{"Retry-After", "120"}, 2 * time.Minute},
		{[]string{"Retry-After", "5"}, time.Minute},
		{[]string{"Retry-After", "Wed, 21 Oct 2026 07:28:00 GMT"}, time.Minute},
		{[]string{"Retry-After", "9999999"}, 24 * time.Hour},
		{[]string{"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", "1800001800"}, 30 * time.Minute},
		{[]string{"X-RateLimit-Remaining", "7", "X-RateLimit-Reset", "1800001800"}, time.Minute},
		{[]string{"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", "9900001800"}, 24 * time.Hour},
		{[]string{"X-RateLimit-Remaining", "0", "X-RateLimit-Reset", "1"}, time.Minute},
	} {
		if got := (Answer{Header: headers(tt.header...)}).RetryAt(now).Sub(now); got != tt.want {
			t.Errorf("%v = %v, want %v", tt.header, got, tt.want)
		}
	}
}

func TestNext(t *testing.T) {
	for link, want := range map[string]string{
		"": "",
		`<https://a.example/?page=1>; rel="prev", <https://a.example/?page=3>; rel="next"`: "https://a.example/?page=3",
		`<https://a.example/?page=9>; rel="last"`:                                          "",
		`nonsense`: "",
	} {
		if got := (Answer{Header: headers("Link", link)}).Next(); got != want {
			t.Errorf("%s = %q, want %q", link, got, want)
		}
	}
}
