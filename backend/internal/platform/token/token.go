// Package token makes random tokens that the server recognises without the database.
package token

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"strings"
)

const (
	alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	// tagBytes is 80 bits, which nobody can guess over a network.
	tagBytes = 10
)

// randomLength is the length of what rand.Text returns.
var randomLength = len(rand.Text())

// Issuer signs tokens, so that a made-up one is refused before it costs a query. A
// free database that strangers can wake at will runs out of its monthly compute.
// The signature is no proof of access: the caller still looks the token up.
// The zero Issuer signs nothing and only checks the form.
type Issuer struct{ key []byte }

// NewIssuer derives its key from a secret of the server. Tokens end when it changes.
func NewIssuer(secret string) Issuer {
	if secret == "" {
		return Issuer{}
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte("viastra token v1"))
	return Issuer{key: mac.Sum(nil)}
}

// New returns a new random token.
func (i Issuer) New() string {
	random := rand.Text()
	return random + i.tag(random)
}

// Issued reports whether text can come from New.
func (i Issuer) Issued(text string) bool {
	if len(text) < randomLength || strings.Trim(text, alphabet) != "" {
		return false
	}
	random, tag := text[:randomLength], text[randomLength:]
	return hmac.Equal([]byte(tag), []byte(i.tag(random)))
}

func (i Issuer) tag(random string) string {
	if i.key == nil {
		return ""
	}
	mac := hmac.New(sha256.New, i.key)
	mac.Write([]byte(random))
	return base32.StdEncoding.EncodeToString(mac.Sum(nil)[:tagBytes])
}
