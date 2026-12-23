// Package request holds the input types and checks that every module shares.
package request

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
)

// A Field distinguishes omission from an explicit zero value and rejects null.
type Field[T any] struct {
	Value T
	Set   bool
}

func (f *Field[T]) UnmarshalJSON(data []byte) error {
	var value *T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value == nil {
		return errors.New("field must not be null")
	}
	*f = Field[T]{Value: *value, Set: true}
	return nil
}

// Sent is a field with a value, for code that checks input of its own.
func Sent[T any](value T) Field[T] { return Field[T]{Value: value, Set: true} }

// Or returns the sent value, or current when the field was omitted.
func (f Field[T]) Or(current T) T {
	if f.Set {
		return f.Value
	}
	return current
}

// A Nullable field also accepts null, which clears the stored value.
type Nullable[T any] struct {
	Value *T
	Set   bool
}

func (f *Nullable[T]) UnmarshalJSON(data []byte) error {
	f.Set = true
	return json.Unmarshal(data, &f.Value)
}

// SentOrNull is Sent for a field that can be null.
func SentOrNull[T any](value *T) Nullable[T] { return Nullable[T]{Value: value, Set: true} }

// ParseID accepts only the canonical UUID form with dashes.
func ParseID(raw string) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if len(raw) != 36 || raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
		return id, false
	}
	err := id.Scan(raw)
	return id, err == nil && id.Valid
}

// SingleLine trims a name or title. It reports false for text that is empty,
// longer than limit characters, or holds line breaks or other control characters.
func SingleLine(text string, limit int) (string, bool) {
	trimmed := strings.TrimSpace(text)
	ok := trimmed != "" && utf8.RuneCountInString(trimmed) <= limit && !strings.ContainsFunc(text, breaksLine)
	return trimmed, ok
}

const maxAddressRunes = 2000

// WebAddress trims an address and accepts only http and https, because clients
// turn it into a link or an image. One with a user name or password is refused,
// so that no credentials are stored.
func WebAddress(raw string) (string, bool) {
	address, ok := SingleLine(raw, maxAddressRunes)
	if !ok || strings.ContainsFunc(address, unicode.IsSpace) {
		return "", false
	}
	parsed, err := url.Parse(address)
	ok = err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != "" && parsed.User == nil
	return address, ok
}

func breaksLine(r rune) bool {
	return unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp)
}
