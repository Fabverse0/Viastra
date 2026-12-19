package auth

import (
	"crypto/rand"
	"net/http"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

const flowLifetime = 10 * time.Minute

// flow holds the one-time values that tie a callback to the browser that started it.
type flow struct {
	state, nonce, verifier string
}

func newFlow() flow {
	return flow{state: rand.Text(), nonce: rand.Text(), verifier: oauth2.GenerateVerifier()}
}

func (f flow) encode() string {
	return strings.Join([]string{f.state, f.nonce, f.verifier}, ".")
}

func decodeFlow(value string) (flow, bool) {
	parts := strings.Split(value, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return flow{}, false
	}
	return flow{state: parts[0], nonce: parts[1], verifier: parts[2]}, true
}

type cookieJar struct {
	secure bool
}

// name adds the __Host- prefix over https, so other subdomains cannot set the cookie.
// Browsers reject that prefix over plain http.
func (j cookieJar) name(base string) string {
	if j.secure {
		return "__Host-" + base
	}
	return base
}

func (j cookieJar) set(w http.ResponseWriter, base, value string, lifetime time.Duration) {
	j.write(w, base, value, int(lifetime.Seconds()))
}

func (j cookieJar) clear(w http.ResponseWriter, base string) {
	j.write(w, base, "", -1)
}

func (j cookieJar) write(w http.ResponseWriter, base, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure is off only for http, which config rejects in production.
		Name:     j.name(base),
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   j.secure,
		HttpOnly: true,
		// Lax, because the callback is a navigation that starts at Google.
		SameSite: http.SameSiteLaxMode,
	})
}

func (j cookieJar) get(r *http.Request, base string) string {
	cookie, err := r.Cookie(j.name(base))
	if err != nil {
		return ""
	}
	return cookie.Value
}
