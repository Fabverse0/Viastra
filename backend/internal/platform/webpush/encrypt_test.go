package webpush

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"strings"
	"testing"
)

// The example of RFC 8291, section 5 and appendix A.
const (
	rfcPlaintext  = "When I grow up, I want to be a watermelon"
	rfcServerKey  = "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"
	rfcBrowserKey = "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"
	rfcAuth       = "BTBZMqHH6r4Tts7J_aSIgg"
	rfcSalt       = "DGv6ra1nlYgDCS1FRnbzlw"
	rfcBody       = "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIg" +
		"Dll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
)

func TestEncryptMatchesRFC8291(t *testing.T) {
	key, err := ecdh.P256().NewPrivateKey(decode(t, rfcServerKey))
	if err != nil {
		t.Fatal(err)
	}
	got, err := encryptWith(key, decode(t, rfcSalt), decode(t, rfcBrowserKey), decode(t, rfcAuth), []byte(rfcPlaintext))
	if err != nil {
		t.Fatal(err)
	}
	if encoded := base64.RawURLEncoding.EncodeToString(got); encoded != rfcBody {
		t.Errorf("body =\n%s, want\n%s", encoded, rfcBody)
	}
}

func TestEncryptNeverRepeatsItself(t *testing.T) {
	seen := map[string]bool{}
	for range 3 {
		body, err := encrypt(decode(t, rfcBrowserKey), decode(t, rfcAuth), []byte("same"))
		if err != nil {
			t.Fatal(err)
		}
		salt, serverKey := string(body[:16]), string(body[21:86])
		if seen[salt] || seen[serverKey] {
			t.Error("a salt or a key was used twice")
		}
		seen[salt], seen[serverKey] = true, true
	}
}

func TestEncryptRefusesWhatPushServicesDoNotTake(t *testing.T) {
	browser, auth := decode(t, rfcBrowserKey), decode(t, rfcAuth)
	body, err := encrypt(browser, auth, bytes.Repeat([]byte("a"), maxPlaintext))
	if err != nil || len(body) != 4096 {
		t.Errorf("longest message = %d bytes, %v, want 4096", len(body), err)
	}
	if _, err := encrypt(browser, auth, []byte(strings.Repeat("a", maxPlaintext+1))); err == nil {
		t.Error("a message that is too long was encrypted")
	}
}

func decode(t *testing.T, value string) []byte {
	t.Helper()
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
