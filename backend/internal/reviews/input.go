package reviews

import (
	"encoding/base64"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/reviews/reviewsdb"
)

const (
	maxRequestBytes = 1 << 20
	maxContentBytes = 200 * 1024
	maxFocusRunes   = 200
	defaultLimit    = 30
	maxLimit        = 100
)

type reviewError string

func (e reviewError) Error() string { return string(e) }

const (
	errDateInFuture     reviewError = "date_in_future"
	errInvalidKind      reviewError = "invalid_kind"
	errInvalidContent   reviewError = "invalid_content"
	errInvalidNextFocus reviewError = "invalid_next_focus"
	errInvalidLimit     reviewError = "invalid_limit"
	errInvalidCursor    reviewError = "invalid_cursor"
	errStaleEdit        reviewError = "stale_edit"
)

type patchInput struct {
	Content           request.Field[string]       `json:"content"`
	NextFocus         request.Field[string]       `json:"nextFocus"`
	Completed         request.Field[bool]         `json:"completed"`
	ExpectedUpdatedAt request.Nullable[time.Time] `json:"expectedUpdatedAt"`
}

func (in patchInput) empty() bool {
	return !in.Content.Set && !in.NextFocus.Set && !in.Completed.Set
}

func (in patchInput) params() (reviewsdb.UpsertReviewParams, error) {
	if len(in.Content.Value) > maxContentBytes || strings.ContainsRune(in.Content.Value, 0) {
		return reviewsdb.UpsertReviewParams{}, errInvalidContent
	}
	var focus string
	if in.NextFocus.Value != "" {
		var ok bool
		focus, ok = request.SingleLine(in.NextFocus.Value, maxFocusRunes)
		if !ok {
			return reviewsdb.UpsertReviewParams{}, errInvalidNextFocus
		}
	}
	return reviewsdb.UpsertReviewParams{
		Content: in.Content.Value, NextFocus: focus, Completed: in.Completed.Value,
		SetContent: in.Content.Set, SetNextFocus: in.NextFocus.Set, SetCompleted: in.Completed.Set,
	}, nil
}

type listQuery struct {
	kind   string
	limit  int
	before pgtype.Date
}

func parseListQuery(values url.Values) (listQuery, error) {
	query := listQuery{
		kind: values.Get("kind"), limit: defaultLimit,
		before: pgtype.Date{InfinityModifier: pgtype.Infinity, Valid: true},
	}
	if !validKind(query.kind) {
		return listQuery{}, errInvalidKind
	}
	if raw := values.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > maxLimit {
			return listQuery{}, errInvalidLimit
		}
		query.limit = limit
	}
	if cursor := values.Get("cursor"); cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return listQuery{}, errInvalidCursor
		}
		kind, rawDate, _ := strings.Cut(string(raw), " ")
		date, ok := parseDate(rawDate)
		if kind != query.kind || !ok || !periodFor(kind, date).start.Equal(date) {
			return listQuery{}, errInvalidCursor
		}
		query.before = pgDate(date)
	}
	return query, nil
}

func parseDate(raw string) (time.Time, bool) {
	date, err := time.Parse(time.DateOnly, raw)
	return date, err == nil && date.Year() > 0 && date.Format(time.DateOnly) == raw
}
