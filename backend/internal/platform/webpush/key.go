package webpush

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

const keyLength = 32

// Key identifies this server to push services. Browsers tie a subscription to its
// public half, so with another key every device has to register again.
type Key struct {
	private *ecdsa.PrivateKey
	public  string
}

// ParseKey reads 32 random bytes in base64. Its error never quotes them.
func ParseKey(encoded string) (*Key, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) != keyLength {
		return nil, errors.New("must be 32 bytes in base64")
	}
	private, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		// About one in four billion random values is zero or too large.
		return nil, errors.New("cannot be used as a key, make another one")
	}
	public, err := private.PublicKey.Bytes()
	if err != nil {
		return nil, errors.New("cannot be used as a key, make another one")
	}
	return &Key{private: private, public: base64.RawURLEncoding.EncodeToString(public)}, nil
}

// Public is what a browser needs to subscribe, in base64url.
func (k *Key) Public() string { return k.public }

// Format covers every verb of fmt, so that printing a key does not reveal it.
func (*Key) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, "[redacted]") }
