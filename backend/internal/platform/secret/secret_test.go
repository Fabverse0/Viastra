package secret

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

const plaintext = "ya29.very-private-token"

// key returns a valid entry for ParseKeys that is different for every fill.
func key(fill byte) string {
	return base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, 32))
}

func keyring(t *testing.T, list string) *Keyring {
	t.Helper()
	keys, err := ParseKeys(list)
	if err != nil {
		t.Fatal(err)
	}
	return keys
}

func seal(t *testing.T, keys *Keyring, text string, binding ...string) []byte {
	t.Helper()
	sealed, err := keys.Seal(New(text), binding...)
	if err != nil {
		t.Fatal(err)
	}
	return sealed
}

func TestSealAndOpen(t *testing.T) {
	keys := keyring(t, key(1))
	for _, text := range []string{plaintext, "", strings.Repeat("panjang ", 10_000), "\x00\xff"} {
		sealed := seal(t, keys, text, "user", "github", "access_token")
		if text != "" && bytes.Contains(sealed, []byte(text)) {
			t.Error("the sealed value contains the text")
		}
		opened, err := keys.Open(sealed, "user", "github", "access_token")
		if err != nil || opened.Reveal() != text {
			t.Errorf("Open() of %d bytes does not return the text, error = %v", len(text), err)
		}
	}
}

func TestOpenRefusesAnotherOwner(t *testing.T) {
	keys := keyring(t, key(1))
	sealed := seal(t, keys, plaintext, "user", "github", "access_token")
	for _, binding := range [][]string{
		{"other", "github", "access_token"},
		{"user", "wakatime", "access_token"},
		{"user", "github", "refresh_token"},
		{"user", "github"},
		{},
		// The same letters, divided differently.
		{"userg", "ithub", "access_token"},
		{"user", "githubaccess_token"},
		{"user", "github", "access_token", ""},
	} {
		if opened, err := keys.Open(sealed, binding...); !errors.Is(err, ErrInvalid) || !opened.IsEmpty() {
			t.Errorf("Open(%q) error = %v, want ErrInvalid", binding, err)
		}
	}
}

func TestOpenRefusesEveryChangedByte(t *testing.T) {
	keys := keyring(t, key(1))
	sealed := seal(t, keys, plaintext, "user")
	for i := range sealed {
		changed := bytes.Clone(sealed)
		changed[i] ^= 1
		if opened, err := keys.Open(changed, "user"); err == nil || !opened.IsEmpty() {
			t.Errorf("byte %d changed: Open() error = nil", i)
		}
	}
	for length := range sealed {
		if _, err := keys.Open(sealed[:length], "user"); err == nil {
			t.Errorf("cut to %d bytes: Open() error = nil", length)
		}
	}
	if _, err := keys.Open(append(bytes.Clone(sealed), 0), "user"); err == nil {
		t.Error("byte added: Open() error = nil")
	}
}

func TestOpenWithAnotherKey(t *testing.T) {
	sealed := seal(t, keyring(t, key(1)), plaintext, "user")
	other := keyring(t, key(2))
	if _, err := other.Open(sealed, "user"); !errors.Is(err, ErrUnknownKey) {
		t.Errorf("Open() error = %v, want ErrUnknownKey", err)
	}
	// Naming the other key does not help either.
	copy(sealed, other.Header())
	if _, err := other.Open(sealed, "user"); !errors.Is(err, ErrInvalid) {
		t.Errorf("Open() with a forged key id, error = %v, want ErrInvalid", err)
	}
}

func TestKeyRotation(t *testing.T) {
	before := keyring(t, key(1))
	during := keyring(t, key(2)+", "+key(1))
	after := keyring(t, key(2))
	old := seal(t, before, plaintext, "user")

	opened, err := during.Open(old, "user")
	if err != nil || opened.Reveal() != plaintext {
		t.Errorf("the old key no longer opens: %v", err)
	}
	if bytes.HasPrefix(old, during.Header()) {
		t.Error("a value under the old key looks current")
	}
	renewed := seal(t, during, plaintext, "user")
	if !bytes.HasPrefix(renewed, during.Header()) {
		t.Error("a new value does not start with Header()")
	}
	if opened, err := after.Open(renewed, "user"); err != nil || opened.Reveal() != plaintext {
		t.Errorf("a new value was not written with the first key: %v", err)
	}
}

func TestNoncesDoNotRepeat(t *testing.T) {
	keys := keyring(t, key(1))
	seen := map[string]bool{}
	for range 10_000 {
		sealed := seal(t, keys, plaintext, "user")
		nonce := string(sealed[len(keys.Header()):][:12])
		if seen[nonce] {
			t.Fatal("a nonce was used twice")
		}
		seen[nonce] = true
	}
}

func TestWithoutKeys(t *testing.T) {
	var keys *Keyring
	if sealed, err := keys.Seal(New(plaintext), "user"); !errors.Is(err, ErrNoKey) || sealed != nil {
		t.Errorf("Seal() = %d bytes, %v, want ErrNoKey", len(sealed), err)
	}
	if _, err := keys.Open(seal(t, keyring(t, key(1)), plaintext), "user"); !errors.Is(err, ErrNoKey) {
		t.Errorf("Open() error = %v, want ErrNoKey", err)
	}
}

func TestParseKeysRefusesBadKeysWithoutQuotingThem(t *testing.T) {
	short := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 31))
	long := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 33))
	for _, list := range []string{
		"", " ", ",", key(1) + ",", "," + key(1), key(1) + "," + key(1),
		short, long, "correct-horse-battery-staple", key(1) + "," + short,
		strings.Repeat("ab", 32),
	} {
		keys, err := ParseKeys(list)
		if err == nil || keys != nil {
			t.Errorf("ParseKeys(%q) error = nil", list)
			continue
		}
		for part := range strings.SplitSeq(list, ",") {
			if part = strings.TrimSpace(part); part != "" && strings.Contains(err.Error(), part) {
				t.Errorf("the error quotes the key: %v", err)
			}
		}
	}
}

func TestTextStaysOutOfLogsAndJSON(t *testing.T) {
	text := New(plaintext)
	type exported struct{ Token Text }
	type unexported struct{ token Text }
	values := []any{
		text, &text, exported{text}, &exported{text}, unexported{text}, &unexported{text},
		[]Text{text}, map[string]Text{"token": text}, map[string]any{"nested": exported{text}},
	}

	check := func(how, output string) {
		t.Helper()
		if strings.Contains(output, plaintext) || strings.Contains(output, fmt.Sprintf("%x", plaintext)) {
			t.Errorf("%s shows the token: %s", how, output)
		}
	}
	for _, value := range values {
		for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%p", "%w"} {
			check(verb, fmt.Errorf(verb, value).Error())
		}
		check("Sprint", fmt.Sprint(value))

		encoded, err := json.Marshal(value)
		check(fmt.Sprintf("JSON of %T (%v)", value, err), string(encoded))
		encoded, err = jsonv2.Marshal(value)
		check(fmt.Sprintf("JSON v2 of %T (%v)", value, err), string(encoded))

		var log bytes.Buffer
		slog.New(slog.NewJSONHandler(&log, nil)).Info("test", "value", value)
		slog.New(slog.NewTextHandler(&log, nil)).Info("test", "value", value)
		check(fmt.Sprintf("slog of %T", value), log.String())
	}
	if got := fmt.Sprint(text); got != "[redacted]" {
		t.Errorf("Sprint() = %q", got)
	}
	if text.Reveal() != plaintext || text.IsEmpty() {
		t.Error("Reveal() does not return the text")
	}
	if zero := (Text{}); !zero.IsEmpty() || zero.Reveal() != "" || !New("").IsEmpty() {
		t.Error("an empty text is not empty")
	}
}

func TestKeysStayOutOfLogs(t *testing.T) {
	keys := keyring(t, key(7))
	holder := struct{ Keys *Keyring }{keys}
	for _, output := range []string{fmt.Sprintf("%v %+v %#v", keys, keys, *keys), fmt.Sprintf("%+v", holder)} {
		if strings.Contains(output, key(7)) || strings.Contains(output, "7 7 7") || strings.Contains(output, "0x7, 0x7") {
			t.Errorf("output shows the key: %s", output)
		}
	}
}
