package inbox

import (
	"encoding/base64"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

const (
	maxContentRunes = 10_000
	// Fits the longest content even when every character is escaped in JSON.
	maxRequestBytes = 256 << 10
	maxTitleRunes   = 200
	defaultLimit    = 30
	maxLimit        = 100
)

// What an item can become.
const (
	TypeTask         = "task"
	TypeNote         = "note"
	TypeAchievement  = "achievement"
	TypeWishlistItem = "wishlist_item"
)

// An inboxError is a refused request. Its text is the code sent to the client.
type inboxError string

func (e inboxError) Error() string { return string(e) }

const (
	errInvalidContent   inboxError = "invalid_content"
	errInvalidTitle     inboxError = "invalid_title"
	errInvalidType      inboxError = "invalid_type"
	errInvalidTarget    inboxError = "invalid_target"
	errInvalidStatus    inboxError = "invalid_status"
	errInvalidLimit     inboxError = "invalid_limit"
	errInvalidCursor    inboxError = "invalid_cursor"
	errNotFound         inboxError = "not_found"
	errAlreadyProcessed inboxError = "already_processed"
	errArchived         inboxError = "item_archived"
)

type createInput struct {
	Content request.Field[string] `json:"content"`
}

type patchInput struct {
	Content  request.Field[string] `json:"content"`
	Archived request.Field[bool]   `json:"archived"`
}

type processInput struct {
	Type    request.Field[string] `json:"type"`
	Title   request.Field[string] `json:"title"`
	Content request.Field[string] `json:"content"`
}

// validate trims the title. Content may be empty here: it is the target's
// content, and leaving it out means the item's own content.
func (in processInput) validate() (processInput, error) {
	title, ok := request.SingleLine(in.Title.Value, maxTitleRunes)
	if !ok {
		return in, errInvalidTitle
	}
	in.Title.Value = title
	if !validText(in.Content.Value) {
		return in, errInvalidContent
	}
	return in, nil
}

// PostgreSQL text cannot hold the NUL character.
func validText(text string) bool {
	return utf8.RuneCountInString(text) <= maxContentRunes && !strings.ContainsRune(text, 0)
}

// cleanContent trims what was typed into the inbox. Line breaks inside stay.
func cleanContent(content string) (string, error) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" || !validText(trimmed) {
		return "", errInvalidContent
	}
	return trimmed, nil
}

// A position is the sort key of the last item on the previous page.
type position struct {
	createdAt pgtype.Timestamptz
	id        pgtype.UUID
}

// firstPage sorts before every stored item, so all pages share one query.
func firstPage() position {
	return position{
		createdAt: pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true},
		id:        pgtype.UUID{Valid: true},
	}
}

func encodeCursor(createdAt time.Time, id pgtype.UUID) string {
	// RFC 3339 with nanoseconds keeps the microseconds that PostgreSQL stores.
	return base64.RawURLEncoding.EncodeToString([]byte(createdAt.UTC().Format(time.RFC3339Nano) + " " + id.String()))
}

func decodeCursor(cursor string) (position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return position{}, errInvalidCursor
	}
	at, rawID, _ := strings.Cut(string(raw), " ")
	createdAt, err := time.Parse(time.RFC3339Nano, at)
	id, ok := request.ParseID(rawID)
	if err != nil || !ok {
		return position{}, errInvalidCursor
	}
	return position{createdAt: pgtype.Timestamptz{Time: createdAt, Valid: true}, id: id}, nil
}

type listQuery struct {
	archived  bool
	processed bool
	limit     int
	after     position
}

func parseListQuery(values url.Values) (listQuery, error) {
	query := listQuery{limit: defaultLimit, after: firstPage()}

	switch values.Get("status") {
	case "", "pending":
	case "processed":
		query.processed = true
	case "archived":
		query.archived = true
	default:
		return listQuery{}, errInvalidStatus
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
