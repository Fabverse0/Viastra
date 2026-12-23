package webpush

import (
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"sync"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const (
	// Push services refuse a token that is valid for more than a day.
	tokenLifetime = 12 * time.Hour
	// Apple asks for a new token at most once an hour.
	tokenReuse = 6 * time.Hour
)

// signer makes the Authorization header of RFC 8292 and keeps it for a while.
type signer struct {
	key     *Key
	subject string
	now     func() time.Time

	mu      sync.Mutex
	headers map[string]signedHeader
}

type signedHeader struct {
	value secret.Text // A push service lets whoever has it send.
	// Without a monotonic reading, which stands still while a server is suspended.
	signed time.Time
}

func (h signedHeader) usable(now time.Time) bool {
	age := now.Sub(h.signed)
	return age >= 0 && age < tokenReuse
}

// authorization returns the header for one push service, such as
// "https://fcm.googleapis.com". A token for one is of no use at another.
func (s *signer) authorization(origin string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().Round(0)
	if header, ok := s.headers[origin]; ok && header.usable(now) {
		return header.value.Reveal(), nil
	}
	// Microsoft and Apple have many hosts, so old entries must not pile up.
	for other, header := range s.headers {
		if !header.usable(now) {
			delete(s.headers, other)
		}
	}
	token, err := s.sign(origin, now.Add(tokenLifetime))
	if err != nil {
		return "", err
	}
	value := "vapid t=" + token + ", k=" + s.key.Public()
	s.headers[origin] = signedHeader{value: secret.New(value), signed: now}
	return value, nil
}

func (s *signer) sign(origin string, expires time.Time) (string, error) {
	claims, err := json.Marshal(struct {
		Audience string `json:"aud"`
		Expires  int64  `json:"exp"`
		Subject  string `json:"sub"`
	}{origin, expires.Unix(), s.subject})
	if err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	signed := encode([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + encode(claims)
	hash := sha256.Sum256([]byte(signed))
	r, v, err := ecdsa.Sign(rand.Reader, s.key.private, hash[:])
	if err != nil {
		return "", err
	}
	// ES256 is the two numbers side by side, not the usual ASN.1 form.
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	v.FillBytes(signature[32:])
	return signed + "." + encode(signature), nil
}
