package calendar

import (
	"encoding/base64"
	jsonv2 "encoding/json/v2"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/calendar/calendardb"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/recurrence"
)

const (
	maxRequestBytes = 128 * 1024 // Notes of 10,000 characters that JSON escapes.
	maxTitleRunes   = 200
	maxNotesRunes   = 10_000
	maxRangeDays    = 62
	maxEventDays    = 366
	defaultLimit    = 30
	maxLimit        = 100
)

// errArchived is a conflict and not a value that breaks a rule.
var errArchived = errors.New("event_archived")

// A calendarError is a refused request. Its text is the code sent to the client.
type calendarError string

func (e calendarError) Error() string { return string(e) }

const (
	errNotFound        calendarError = "not_found"
	errInvalidTitle    calendarError = "invalid_title"
	errInvalidNotes    calendarError = "invalid_notes"
	errInvalidArea     calendarError = "invalid_area_id"
	errInvalidDate     calendarError = "invalid_date"
	errInvalidTime     calendarError = "invalid_time"
	errInvalidSchedule calendarError = "invalid_schedule"
	errInvalidRule     calendarError = "invalid_recurrence_rule"
	errInvalidRepeat   calendarError = "invalid_recurrence"
	errInvalidOccur    calendarError = "invalid_occurrence"
	errInvalidRange    calendarError = "invalid_range"
	errInvalidArchived calendarError = "invalid_archived"
	errInvalidLimit    calendarError = "invalid_limit"
	errInvalidCursor   calendarError = "invalid_cursor"
)

// scheduleFields hold when something is, on the user's own days and clock.
type scheduleFields struct {
	StartDate request.Field[string]    `json:"startDate"`
	StartTime request.Nullable[string] `json:"startTime"`
	EndDate   request.Field[string]    `json:"endDate"`
	EndTime   request.Nullable[string] `json:"endTime"`
}

type eventFields struct {
	Title  request.Field[string]    `json:"title"`
	Notes  request.Field[string]    `json:"notes"`
	AreaID request.Nullable[string] `json:"areaId"`
	AllDay request.Field[bool]      `json:"allDay"`
	scheduleFields
	RecurrenceRule request.Nullable[string] `json:"recurrenceRule"`
}

type eventPatch struct {
	eventFields
	Archived request.Field[bool] `json:"archived"`
}

type occurrencePatch struct {
	Cancelled request.Field[bool]          `json:"cancelled"`
	Move      request.Nullable[moveFields] `json:"move"`
}

type moveFields struct{ scheduleFields }

// UnmarshalJSON refuses unknown members, which request.Nullable would ignore.
func (in *moveFields) UnmarshalJSON(data []byte) error {
	return jsonv2.Unmarshal(data, &in.scheduleFields, jsonv2.RejectUnknownMembers(true))
}

func parseRule(raw *string) (string, error) {
	if raw == nil {
		return "", nil
	}
	rule, err := recurrence.Parse(*raw)
	if err != nil {
		return "", errInvalidRule
	}
	return rule.String(), nil
}

func cleanText(title, notes string) (string, error) {
	trimmed, ok := request.SingleLine(title, maxTitleRunes)
	if !ok || !utf8.ValidString(title) {
		return "", errInvalidTitle
	}
	if utf8.RuneCountInString(notes) > maxNotesRunes || strings.ContainsRune(notes, 0) || !utf8.ValidString(notes) {
		return "", errInvalidNotes
	}
	return trimmed, nil
}

func parseArea(raw *string) (pgtype.UUID, error) {
	if raw == nil {
		return pgtype.UUID{}, nil
	}
	id, ok := request.ParseID(*raw)
	if !ok {
		return pgtype.UUID{}, errInvalidArea
	}
	return id, nil
}

// parseDate accepts the years 2000 to 2099, as tasks do.
func parseDate(raw string) (time.Time, bool) {
	date, err := time.Parse(time.DateOnly, raw)
	return date, err == nil && date.Year() >= 2000 && date.Year() < 2100
}

func calendarRange(query url.Values) (from, to time.Time, err error) {
	from, fromOK := parseDate(query.Get("from"))
	to, toOK := parseDate(query.Get("to"))
	if !fromOK || !toOK || to.Before(from) || !to.Before(from.AddDate(0, 0, maxRangeDays)) {
		return from, to, errInvalidRange
	}
	return from, to, nil
}

func listParams(userID pgtype.UUID, query url.Values) (calendardb.ListEventsParams, error) {
	params := calendardb.ListEventsParams{
		UserID: userID, PageSize: defaultLimit + 1,
		AfterUpdatedAt: pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true},
		AfterID:        pgtype.UUID{Valid: true},
	}
	switch query.Get("archived") {
	case "true":
		params.Archived = true
	case "", "false":
	default:
		return params, errInvalidArchived
	}
	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > maxLimit {
			return params, errInvalidLimit
		}
		params.PageSize = int32(limit + 1)
	}
	if cursor := query.Get("cursor"); cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(cursor)
		at, key, _ := strings.Cut(string(raw), " ")
		updatedAt, timeErr := time.Parse(time.RFC3339Nano, at)
		id, ok := request.ParseID(key)
		if err != nil || timeErr != nil || !ok {
			return params, errInvalidCursor
		}
		params.AfterUpdatedAt, params.AfterID = pgTime(updatedAt), id
	}
	return params, nil
}

func cursorFor(row calendardb.CalendarEvent) string {
	value := row.UpdatedAt.Time.UTC().Format(time.RFC3339Nano) + " " + row.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}
