package mcp

import (
	"net/url"
	"slices"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/mcp/gate"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

const (
	maxNameRunes = 100
	maxAreas     = 200
	defaultLimit = 30
	maxLimit     = 100
)

// An apiError is a refused request of the app. Its text is the code sent to the client.
type apiError string

func (e apiError) Error() string { return string(e) }

const (
	errNotFound       apiError = "not_found"
	errInvalidName    apiError = "invalid_name"
	errInvalidDays    apiError = "invalid_expires_in_days"
	errInvalidKinds   apiError = "invalid_kinds"
	errInvalidAreas   apiError = "invalid_area_ids"
	errInvalidStatus  apiError = "invalid_status"
	errInvalidTokenID apiError = "invalid_token_id"
	errInvalidLimit   apiError = "invalid_limit"
	errInvalidCursor  apiError = "invalid_cursor"
	errTooManyTokens  apiError = "too_many_tokens"
	errTokenInactive  apiError = "token_inactive"
	errAlreadyDecided apiError = "already_decided"
	errNotAccepted    apiError = "not_accepted"
	errAreaArchived   apiError = "area_archived"
	// errNoAccess is about a token at the MCP endpoint.
	errNoAccess apiError = "unauthenticated"
)

// access is what a token may do.
type access struct {
	name        string
	kinds       []string
	areaIDs     []pgtype.UUID
	withoutArea bool
	mayPropose  bool
}

type accessInput struct {
	Name        request.Field[string]   `json:"name"`
	Kinds       request.Field[[]string] `json:"kinds"`
	AreaIDs     request.Field[[]string] `json:"areaIds"`
	WithoutArea request.Field[bool]     `json:"withoutArea"`
	MayPropose  request.Field[bool]     `json:"mayPropose"`
}

type createInput struct {
	accessInput
	ExpiresInDays request.Field[int32] `json:"expiresInDays"`
}

// parse returns current with the fields that were sent. Everything stays closed that
// neither of them opens.
func (in accessInput) parse(current access) (access, error) {
	wanted := access{
		kinds: []string{}, areaIDs: []pgtype.UUID{},
		withoutArea: in.WithoutArea.Or(current.withoutArea), mayPropose: in.MayPropose.Or(current.mayPropose),
	}
	var ok bool
	if wanted.name, ok = request.SingleLine(in.Name.Or(current.name), maxNameRunes); !ok || hasHidden(wanted.name) {
		return access{}, errInvalidName
	}
	known := gate.Kinds()
	for _, kind := range in.Kinds.Or(current.kinds) {
		if !slices.Contains(known, kind) {
			return access{}, errInvalidKinds
		}
		if !slices.Contains(wanted.kinds, kind) {
			wanted.kinds = append(wanted.kinds, kind)
		}
	}
	// Such a token could do nothing at all.
	if len(wanted.kinds) == 0 && !wanted.mayPropose {
		return access{}, errInvalidKinds
	}
	if !in.AreaIDs.Set {
		wanted.areaIDs = append(wanted.areaIDs, current.areaIDs...)
		return wanted, nil
	}
	if len(in.AreaIDs.Value) > maxAreas {
		return access{}, errInvalidAreas
	}
	for _, raw := range in.AreaIDs.Value {
		id, ok := request.ParseID(raw)
		if !ok {
			return access{}, errInvalidAreas
		}
		if !slices.Contains(wanted.areaIDs, id) {
			wanted.areaIDs = append(wanted.areaIDs, id)
		}
	}
	return wanted, nil
}

func (in createInput) parse() (access, int32, error) {
	wanted, err := in.accessInput.parse(access{})
	if err != nil {
		return access{}, 0, err
	}
	days := in.ExpiresInDays.Value
	if days < 1 || days > maxTokenDays {
		return access{}, 0, errInvalidDays
	}
	return wanted, days, nil
}

// pageQuery is a page of a list that has the newest item first. The cursor is the ID of
// the last item before the page.
type pageQuery struct {
	before pgtype.UUID // Null for the first page.
	limit  int
}

func parsePage(values url.Values) (pageQuery, error) {
	page := pageQuery{limit: defaultLimit}
	if raw := values.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > maxLimit {
			return page, errInvalidLimit
		}
		page.limit = limit
	}
	if raw := values.Get("cursor"); raw != "" {
		id, ok := request.ParseID(raw)
		if !ok {
			return page, errInvalidCursor
		}
		page.before = id
	}
	return page, nil
}

// maxRows is one more than the page, which shows whether another page follows.
func (p pageQuery) maxRows() int32 { return int32(p.limit) + 1 } //nolint:gosec // At most maxLimit + 1.

// cut shortens rows to the page and returns the cursor of the next one, or nil.
func cut[T any](page pageQuery, rows []T, id func(T) pgtype.UUID) ([]T, *string) {
	if len(rows) <= page.limit {
		return rows, nil
	}
	rows = rows[:page.limit]
	next := id(rows[len(rows)-1]).String()
	return rows, &next
}
