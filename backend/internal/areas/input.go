package areas

import (
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
)

type areaError string

func (e areaError) Error() string { return string(e) }

const (
	errInvalidName   areaError = "invalid_name"
	errInvalidColor  areaError = "invalid_color"
	errInvalidIcon   areaError = "invalid_icon"
	errNameTaken     areaError = "name_taken"
	ErrNotFound      areaError = "not_found"
	errOrderOutdated areaError = "order_outdated"
	errHasOpenGoals  areaError = "area_has_open_goals"
	ErrArchived      areaError = "area_archived"
)

// A field distinguishes omission from an explicit zero value and rejects null.
type field[T any] struct {
	value T
	set   bool
}

func (f *field[T]) UnmarshalJSON(data []byte) error {
	var value *T
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	if value == nil {
		return errors.New("field must not be null")
	}
	*f = field[T]{value: *value, set: true}
	return nil
}

type areaFields struct {
	Name  field[string] `json:"name"`
	Color field[string] `json:"color"`
	Icon  field[string] `json:"icon"`
}

type patchInput struct {
	areaFields
	Archived field[bool] `json:"archived"`
}

func validateDetails(name, color, icon string) (string, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > 50 || strings.ContainsFunc(name, unicode.IsControl) {
		return "", errInvalidName
	}
	switch color {
	case "gray", "red", "orange", "yellow", "green", "teal", "blue", "purple", "pink":
	default:
		return "", errInvalidColor
	}
	switch icon {
	case "graduation-cap", "briefcase", "heart-pulse", "wallet", "users", "palette", "handshake", "circle":
	default:
		return "", errInvalidIcon
	}
	return trimmed, nil
}

func parseID(raw string) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if len(raw) != 36 || raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
		return id, false
	}
	err := id.Scan(raw)
	return id, err == nil && id.Valid
}
