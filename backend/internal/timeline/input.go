package timeline

import (
	"encoding/base64"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

const (
	defaultLimit = 30
	maxLimit     = 100
)

type timelineError string

func (e timelineError) Error() string { return string(e) }

const (
	errInvalidRange  timelineError = "invalid_range"
	errInvalidLimit  timelineError = "invalid_limit"
	errInvalidCursor timelineError = "invalid_cursor"
)

type position struct {
	occurredAt pgtype.Timestamptz
	id         pgtype.UUID
}

func encodeCursor(at time.Time, id pgtype.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(at.UTC().Format(time.RFC3339Nano) + " " + id.String()))
}

func decodeCursor(cursor string) (position, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return position{}, errInvalidCursor
	}
	rawAt, rawID, _ := strings.Cut(string(raw), " ")
	at, err := time.Parse(time.RFC3339Nano, rawAt)
	id, ok := request.ParseID(rawID)
	if err != nil || !ok {
		return position{}, errInvalidCursor
	}
	return position{occurredAt: pgtype.Timestamptz{Time: at, Valid: true}, id: id}, nil
}

type listQuery struct {
	from, to *time.Time
	limit    int
	after    position
}

func parseListQuery(values url.Values) (listQuery, error) {
	query := listQuery{limit: defaultLimit, after: position{
		occurredAt: pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true},
		id:         pgtype.UUID{Valid: true},
	}}
	var err error
	query.from, err = optionalDate(values.Get("from"))
	if err != nil {
		return listQuery{}, err
	}
	query.to, err = optionalDate(values.Get("to"))
	if err != nil {
		return listQuery{}, err
	}
	if query.from != nil && query.to != nil && query.to.Before(*query.from) {
		return listQuery{}, errInvalidRange
	}
	if raw := values.Get("limit"); raw != "" {
		query.limit, err = strconv.Atoi(raw)
		if err != nil || query.limit < 1 || query.limit > maxLimit {
			return listQuery{}, errInvalidLimit
		}
	}
	if cursor := values.Get("cursor"); cursor != "" {
		query.after, err = decodeCursor(cursor)
		if err != nil {
			return listQuery{}, err
		}
	}
	return query, nil
}

func optionalDate(raw string) (*time.Time, error) {
	if raw == "" {
		return nil, nil
	}
	date, err := time.Parse(time.DateOnly, raw)
	if err != nil || date.Year() < 1 || date.Format(time.DateOnly) != raw {
		return nil, errInvalidRange
	}
	return &date, nil
}
