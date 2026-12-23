// Package webpush sends encrypted messages to the push services of browsers, as
// RFC 8030, 8188, 8291 and 8292 describe.
package webpush

import (
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"net/url"
	"slices"
	"strings"

	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const (
	// Real endpoints have a few hundred characters.
	maxEndpointLength = 2048
	authLength        = 16
)

var (
	ErrInvalidEndpoint = errors.New("not an endpoint of a known push service")
	ErrInvalidKeys     = errors.New("not the keys of a push subscription")
)

// The push services that browsers use, as their makers document them. The server
// calls whatever is accepted here, so nothing else may ever be. See ADR 0020.
var (
	serviceHosts = []string{
		"fcm.googleapis.com",                // Chrome and most browsers built on it.
		"updates.push.services.mozilla.com", // Firefox.
	}
	// Apple and Microsoft name only the domain, because the first label varies.
	serviceDomains = []string{
		".push.apple.com",     // Safari.
		".notify.windows.com", // Edge.
	}
)

// A Subscription is where and how one browser takes messages. Whoever knows the
// endpoint has the address of the device, so nothing in it is ever printed.
type Subscription struct {
	Endpoint secret.Text
	// P256dh is the browser's public key as an uncompressed point.
	P256dh secret.Text
	// Auth is the secret that the browser shares only with this server.
	Auth secret.Text
}

// NewSubscription checks what a browser sent. The keys are in base64url.
func NewSubscription(endpoint, p256dh, auth string) (Subscription, error) {
	if _, err := parseEndpoint(endpoint); err != nil {
		return Subscription{}, err
	}
	point, err := base64.RawURLEncoding.DecodeString(p256dh)
	if err != nil {
		return Subscription{}, ErrInvalidKeys
	}
	// This accepts only an uncompressed point that lies on the curve.
	if _, err := ecdh.P256().NewPublicKey(point); err != nil {
		return Subscription{}, ErrInvalidKeys
	}
	shared, err := base64.RawURLEncoding.DecodeString(auth)
	if err != nil || len(shared) != authLength {
		return Subscription{}, ErrInvalidKeys
	}
	return Subscription{Endpoint: secret.New(endpoint), P256dh: secret.New(string(point)), Auth: secret.New(string(shared))}, nil
}

// parseEndpoint returns the address to call. Requests are made from its result, so
// that no second parser can read the text in another way.
func parseEndpoint(endpoint string) (*url.URL, error) {
	if len(endpoint) > maxEndpointLength || strings.ContainsFunc(endpoint, func(r rune) bool { return r <= ' ' || r > '~' }) ||
		strings.ContainsAny(endpoint, `#\`) {
		return nil, ErrInvalidEndpoint
	}
	u, err := url.Parse(endpoint)
	// Host still has the port, so a known host in it means the default one.
	if err != nil || u.Scheme != "https" || u.User != nil || len(u.Path) < 2 || !isServiceHost(u.Host) {
		return nil, ErrInvalidEndpoint
	}
	return u, nil
}

func isServiceHost(host string) bool {
	return slices.Contains(serviceHosts, host) || slices.ContainsFunc(serviceDomains, func(domain string) bool {
		name, ok := strings.CutSuffix(host, domain)
		return ok && !slices.ContainsFunc(strings.Split(name, "."), notLabel)
	})
}

func notLabel(label string) bool {
	return label == "" || strings.ContainsFunc(label, func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-'
	})
}
