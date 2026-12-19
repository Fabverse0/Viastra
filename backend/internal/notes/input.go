package notes

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	maxRequestBytes     = 1 << 20
	maxTitleRunes       = 200
	maxBodyBytes        = 200 * 1024
	maxFrontmatterBytes = 16 * 1024
	maxQueryRunes       = 200
	defaultLimit        = 30
	maxLimit            = 100
)

type noteError string

func (e noteError) Error() string { return string(e) }

const (
	errInvalidTitle       noteError = "invalid_title"
	errInvalidBody        noteError = "invalid_body"
	errInvalidFrontmatter noteError = "invalid_frontmatter"
	errInvalidQuery       noteError = "invalid_query"
	errInvalidLimit       noteError = "invalid_limit"
	errInvalidCursor      noteError = "invalid_cursor"
	errNotFound           noteError = "not_found"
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

type noteFields struct {
	Title       field[string]          `json:"title"`
	Body        field[string]          `json:"body"`
	Frontmatter field[json.RawMessage] `json:"frontmatter"`
}

type patchInput struct {
	noteFields
	Archived field[bool] `json:"archived"`
}

// PostgreSQL text and jsonb cannot hold the NUL character.
func hasNUL(s string) bool { return strings.IndexByte(s, 0) >= 0 }

func validateTitle(title string) (string, error) {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" || utf8.RuneCountInString(trimmed) > maxTitleRunes || hasNUL(trimmed) {
		return "", errInvalidTitle
	}
	return trimmed, nil
}

func validateBody(body string) error {
	if len(body) > maxBodyBytes || hasNUL(body) {
		return errInvalidBody
	}
	return nil
}

// validateFrontmatter returns the object without insignificant whitespace.
func validateFrontmatter(raw json.RawMessage) ([]byte, error) {
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil || !bytes.HasPrefix(compact.Bytes(), []byte("{")) {
		return nil, errInvalidFrontmatter
	}
	size := compact.Len()
	decoder := jsontext.NewDecoder(bytes.NewReader(compact.Bytes()))
	for {
		token, err := decoder.ReadToken()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, errInvalidFrontmatter
		}
		switch token.Kind() {
		case '"':
			if hasNUL(token.String()) {
				return nil, errInvalidFrontmatter
			}
		case '0':
			literal := token.String()
			length, ok := storedNumberLength(literal)
			if !ok {
				return nil, errInvalidFrontmatter
			}
			size += length - len(literal)
		}
	}
	if size > maxFrontmatterBytes {
		return nil, errInvalidFrontmatter
	}
	return compact.Bytes(), nil
}

// storedNumberLength bounds the length of a number as jsonb prints it. jsonb
// writes numbers in full, so the six bytes of 1e9000 come back as 9001.
func storedNumberLength(literal string) (int, bool) {
	mantissa, exponent, found := strings.Cut(strings.ToLower(literal), "e")
	if !found {
		return len(literal), true
	}
	e, err := strconv.Atoi(exponent)
	if err != nil || e > maxFrontmatterBytes || e < -maxFrontmatterBytes {
		return 0, false
	}
	whole, fraction, _ := strings.Cut(strings.TrimPrefix(mantissa, "-"), ".")
	const signAndPoint = 2
	return signAndPoint + max(len(whole)+e, 1) + max(len(fraction)-e, 0), true
}

// A position is the sort key of the last note on the previous page.
type position struct {
	updatedAt pgtype.Timestamptz
	id        pgtype.UUID
}

// firstPage sorts before every stored note, so all pages share one query.
func firstPage() position {
	return position{
		updatedAt: pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true},
		id:        pgtype.UUID{Valid: true},
	}
}

func encodeCursor(updatedAt time.Time, id pgtype.UUID) string {
	// RFC 3339 with nanoseconds keeps the microseconds that PostgreSQL stores.
	return base64.RawURLEncoding.EncodeToString([]byte(updatedAt.UTC().Format(time.RFC3339Nano) + " " + id.String()))
}

func decodeCursor(cursor string) (position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return position{}, errInvalidCursor
	}
	at, rawID, _ := strings.Cut(string(raw), " ")
	updatedAt, err := time.Parse(time.RFC3339Nano, at)
	id, ok := parseID(rawID)
	if err != nil || !ok {
		return position{}, errInvalidCursor
	}
	return position{updatedAt: pgtype.Timestamptz{Time: updatedAt, Valid: true}, id: id}, nil
}

type listQuery struct {
	search   string
	archived bool
	limit    int
	after    position
}

func parseListQuery(values url.Values) (listQuery, error) {
	query := listQuery{archived: values.Get("archived") == "true", limit: defaultLimit, after: firstPage()}

	if search := strings.TrimSpace(values.Get("q")); search != "" {
		if !utf8.ValidString(search) || hasNUL(search) || utf8.RuneCountInString(search) > maxQueryRunes {
			return listQuery{}, errInvalidQuery
		}
		query.search = search
	}
	if raw := values.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > maxLimit {
			return listQuery{}, errInvalidLimit
		}
		query.limit = limit
	}
	if cursor := values.Get("cursor"); cursor != "" {
		after, err := decodeCursor(cursor)
		if err != nil {
			return listQuery{}, err
		}
		query.after = after
	}
	return query, nil
}

func parseID(raw string) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if len(raw) != 36 || raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
		return id, false
	}
	err := id.Scan(raw)
	return id, err == nil && id.Valid
}
