package webpush

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

func TestNewSubscriptionChecksTheEndpoint(t *testing.T) {
	p256dh, auth := browserKeys(t)
	accepted := []string{
		"https://fcm.googleapis.com/fcm/send/abc:APA91b-x_y",
		"https://updates.push.services.mozilla.com/wpush/v2/gAAAA",
		"https://web.push.apple.com/QGuQyavXutnMH",
		"https://wns2-sg2p.notify.windows.com/w/?token=BQYAAAC%2bx",
	}
	for _, endpoint := range accepted {
		if _, err := NewSubscription(endpoint, p256dh, auth); err != nil {
			t.Errorf("%s: %v", endpoint, err)
		}
	}

	refused := map[string]string{
		"empty":                   "",
		"plain http":              "http://fcm.googleapis.com/fcm/send/abc",
		"other scheme":            "ftp://fcm.googleapis.com/fcm/send/abc",
		"no scheme":               "//fcm.googleapis.com/fcm/send/abc",
		"opaque":                  "https:fcm.googleapis.com/fcm/send/abc",
		"unknown host":            "https://push.example.com/abc",
		"loopback":                "https://127.0.0.1/abc",
		"IPv6 loopback":           "https://[::1]/abc",
		"cloud metadata":          "https://169.254.169.254/latest/meta-data",
		"localhost":               "https://localhost/abc",
		"other port":              "https://fcm.googleapis.com:8443/fcm/send/abc",
		"explicit default port":   "https://fcm.googleapis.com:443/fcm/send/abc",
		"empty port":              "https://fcm.googleapis.com:/fcm/send/abc",
		"user info":               "https://user@fcm.googleapis.com/fcm/send/abc",
		"empty user info":         "https://@fcm.googleapis.com/fcm/send/abc",
		"host as user info":       "https://fcm.googleapis.com@evil.example/abc",
		"backslash":               `https://evil.example\@fcm.googleapis.com/abc`,
		"host as subdomain":       "https://fcm.googleapis.com.evil.example/abc",
		"subdomain of exact host": "https://a.fcm.googleapis.com/abc",
		"suffix without a dot":    "https://evilpush.apple.com/abc",
		"suffix alone":            "https://push.apple.com/abc",
		"empty label":             "https://.push.apple.com/abc",
		"double dot":              "https://a..push.apple.com/abc",
		"trailing dot":            "https://web.push.apple.com./abc",
		"upper case":              "https://FCM.googleapis.com/fcm/send/abc", // Browsers never send it.
		"other google host":       "https://storage.googleapis.com/abc",
		"no path":                 "https://fcm.googleapis.com",
		"root path":               "https://fcm.googleapis.com/",
		"fragment":                "https://fcm.googleapis.com/fcm/send/abc#x",
		"space":                   "https://fcm.googleapis.com/fcm/send/a b",
		"line break":              "https://fcm.googleapis.com/fcm/send/abc\r\nX: y",
		"non-ASCII host":          "https://fcm.googleapi\u017f.com/fcm/send/abc",
		"non-ASCII path":          "https://fcm.googleapis.com/fcm/send/\u00e9",
		"too long":                "https://fcm.googleapis.com/" + strings.Repeat("a", maxEndpointLength),
	}
	for name, endpoint := range refused {
		_, err := NewSubscription(endpoint, p256dh, auth)
		if !errors.Is(err, ErrInvalidEndpoint) {
			t.Errorf("%s: error = %v, want ErrInvalidEndpoint", name, err)
		}
	}
}

func TestNewSubscriptionChecksTheKeys(t *testing.T) {
	const endpoint = "https://fcm.googleapis.com/fcm/send/abc"
	p256dh, auth := browserKeys(t)
	point, err := base64.RawURLEncoding.DecodeString(p256dh)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	offCurve := append([]byte{}, point...)
	offCurve[64] ^= 1
	compressed := append([]byte{2 + point[64]&1}, point[1:33]...)
	for name, keys := range map[string][2]string{
		"no key":              {"", auth},
		"not base64":          {"***", auth},
		"point off the curve": {encode(offCurve), auth},
		"compressed point":    {encode(compressed), auth},
		"point at infinity":   {encode([]byte{0}), auth},
		"point too long":      {encode(append(append([]byte{}, point...), 0)), auth},
		"no secret":           {p256dh, ""},
		"secret too short":    {p256dh, encode(make([]byte, 15))},
		"secret too long":     {p256dh, encode(make([]byte, 17))},
	} {
		if _, err := NewSubscription(endpoint, keys[0], keys[1]); !errors.Is(err, ErrInvalidKeys) {
			t.Errorf("%s: error = %v, want ErrInvalidKeys", name, err)
		}
	}
	if _, err := NewSubscription(endpoint, p256dh, auth); err != nil {
		t.Errorf("the real keys are refused: %v", err)
	}
}

func browserKeys(t *testing.T) (p256dh, auth string) {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	secret := make([]byte, authLength)
	_, _ = rand.Read(secret)
	return base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()), base64.RawURLEncoding.EncodeToString(secret)
}
