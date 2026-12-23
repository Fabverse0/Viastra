// Package secret encrypts values that are stored in the database, and keeps
// them out of logs and responses while they are in memory.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"strings"
)

const redacted = "[redacted]"

// Text is a secret such as a token. Printing, logging or encoding it shows only
// a placeholder, so Reveal is the single way to read it.
type Text struct {
	// A pointer, because fmt cannot call Format on an unexported field of another
	// struct. It then prints an address instead of the text.
	value *string
}

func New(value string) Text { return Text{value: &value} }

// Reveal returns the text itself. Never pass it to a log or an error.
func (t Text) Reveal() string {
	if t.value == nil {
		return ""
	}
	return *t.value
}

func (t Text) IsEmpty() bool { return t.Reveal() == "" }

// Format covers every verb of fmt.
func (Text) Format(f fmt.State, _ rune) { _, _ = io.WriteString(f, redacted) }

// MarshalText covers JSON and slog.
func (Text) MarshalText() ([]byte, error) { return []byte(redacted), nil }

var (
	ErrNoKey = errors.New("no encryption key is configured")
	// ErrUnknownKey means that the key was removed from the configuration too early.
	ErrUnknownKey = errors.New("encrypted with a key that is not configured")
	// ErrInvalid means that the value was changed or belongs somewhere else.
	ErrInvalid = errors.New("encrypted value is damaged or belongs to something else")
)

// A sealed value is a header, which holds the format version and the id of the
// key, followed by the nonce, the ciphertext and the tag.
const (
	formatVersion = 1
	headerSize    = 1 + 8
)

type header [headerSize]byte

// Keyring encrypts with its first key and decrypts with any of them. A nil
// Keyring has no keys and refuses both.
type Keyring struct {
	current header
	ciphers map[header]cipher.AEAD
}

// ParseKeys reads comma-separated keys of 32 bytes in base64. Its errors never
// quote a key.
func ParseKeys(list string) (*Keyring, error) {
	keys := &Keyring{ciphers: map[header]cipher.AEAD{}}
	for i, entry := range strings.Split(list, ",") {
		key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(entry))
		if err != nil || len(key) != 32 {
			return nil, fmt.Errorf("key %d must be 32 bytes in base64", i+1)
		}
		block, err := aes.NewCipher(key)
		if err != nil {
			return nil, fmt.Errorf("key %d: %w", i+1, err)
		}
		aead, err := cipher.NewGCMWithRandomNonce(block)
		if err != nil {
			return nil, fmt.Errorf("key %d: %w", i+1, err)
		}
		id := headerFor(key)
		if keys.ciphers[id] != nil {
			return nil, fmt.Errorf("key %d is listed twice", i+1)
		}
		if i == 0 {
			keys.current = id
		}
		keys.ciphers[id] = aead
	}
	return keys, nil
}

// headerFor derives the id from the key, so nobody has to number keys by hand.
// Keys are random, so a piece of their hash reveals nothing useful.
func headerFor(key []byte) header {
	sum := sha256.Sum256(append([]byte("viastra key id"), key...))
	id := header{formatVersion}
	copy(id[1:], sum[:])
	return id
}

// Header is what every value sealed with the first key starts with. A stored
// value with another start still needs an older key.
func (k *Keyring) Header() []byte { return k.current[:] }

// Seal encrypts text. The binding says whose it is and what it is for, and Open
// fails without the same one. This way a value copied to another row is useless.
func (k *Keyring) Seal(text Text, binding ...string) ([]byte, error) {
	if k == nil {
		return nil, ErrNoKey
	}
	data := additionalData(k.current, binding)
	return k.ciphers[k.current].Seal(k.Header(), nil, []byte(text.Reveal()), data), nil //nolint:gosec // This cipher adds a random nonce itself.
}

// Open decrypts what Seal returned.
func (k *Keyring) Open(sealed []byte, binding ...string) (Text, error) {
	if k == nil {
		return Text{}, ErrNoKey
	}
	if len(sealed) < headerSize || sealed[0] != formatVersion {
		return Text{}, ErrInvalid
	}
	id := header(sealed[:headerSize])
	aead := k.ciphers[id]
	if aead == nil {
		return Text{}, ErrUnknownKey
	}
	text, err := aead.Open(nil, nil, sealed[headerSize:], additionalData(id, binding))
	if err != nil {
		return Text{}, ErrInvalid
	}
	return New(string(text)), nil
}

// additionalData writes the length before each part, so that "ab", "c" and
// "a", "bc" are different bindings.
func additionalData(id header, binding []string) []byte {
	data := id[:]
	for _, part := range binding {
		data = binary.BigEndian.AppendUint64(data, uint64(len(part)))
		data = append(data, part...)
	}
	return data
}
