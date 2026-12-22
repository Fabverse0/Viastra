package goals

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

const (
	errInvalidEntryValue goalError = "invalid_entry_value"
	errInvalidEntryNote  goalError = "invalid_entry_note"
	errFutureEntry       goalError = "future_entry_date"
	errGoalNotLoggable   goalError = "goal_not_loggable"
	errInvalidLimit      goalError = "invalid_limit"
	errInvalidCursor     goalError = "invalid_cursor"
)

type entryFields struct {
	Value request.Field[json.RawMessage] `json:"value"`
	Note  request.Field[string]          `json:"note"`
	Date  request.Field[string]          `json:"date"`
}

type entryPatch struct {
	entryFields
	Archived request.Field[bool] `json:"archived"`
}

func (f entryFields) parse(today time.Time) (goalsdb.UpdateEntryParams, error) {
	var params goalsdb.UpdateEntryParams
	if f.Value.Set {
		var ok bool
		params.Value, ok = parseAmount(string(f.Value.Value))
		if !ok {
			return params, errInvalidEntryValue
		}
	}
	if f.Note.Set {
		if utf8.RuneCountInString(f.Note.Value) > 10000 || strings.ContainsRune(f.Note.Value, 0) {
			return params, errInvalidEntryNote
		}
		params.Note = pgtype.Text{String: f.Note.Value, Valid: true}
	}
	if f.Date.Set {
		var err error
		params.EntryDate, err = parseDate(f.Date.Value)
		if err != nil {
			return params, err
		}
		if params.EntryDate.Time.After(today) {
			return params, errFutureEntry
		}
	}
	return params, nil
}

func entryListParams(userID, goalID pgtype.UUID, query url.Values) (goalsdb.ListEntriesParams, error) {
	params := goalsdb.ListEntriesParams{
		UserID: userID, GoalID: goalID, MaxRows: 31,
		BeforeDate: pgtype.Date{InfinityModifier: pgtype.Infinity, Valid: true},
		BeforeID:   pgtype.UUID{Valid: true},
	}
	switch query.Get("archived") {
	case "true":
		params.Archived = true
	case "", "false":
	default:
		return params, errInvalidArchive
	}
	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || limit < 1 || limit > 100 {
			return params, errInvalidLimit
		}
		params.MaxRows = int32(limit) + 1
	}
	if cursor := query.Get("cursor"); cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		if err != nil {
			return params, errInvalidCursor
		}
		date, id, _ := strings.Cut(string(raw), " ")
		beforeDate, dateErr := parseDate(date)
		beforeID, ok := request.ParseID(id)
		if dateErr != nil || !ok {
			return params, errInvalidCursor
		}
		params.BeforeDate, params.BeforeID = beforeDate, beforeID
	}
	return params, nil
}
