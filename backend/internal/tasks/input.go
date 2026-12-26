package tasks

import (
	"encoding/base64"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/recurrence"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

const (
	maxRequestBytes = 1 << 20
	maxNotesBytes   = 200 * 1024
	maxTitleRunes   = 200
	defaultLimit    = 30
	maxLimit        = 100
	maxFocus        = 3

	defaultConsistencyDays = 7
	maxConsistencyDays     = 366
)

// ValidationError carries a machine-readable code for invalid task input.
type ValidationError string

func (e ValidationError) Error() string { return string(e) }

const (
	errInvalidTitle      ValidationError = "invalid_title"
	errInvalidNotes      ValidationError = "invalid_notes"
	errInvalidArea       ValidationError = "invalid_area_id"
	errInvalidMilestone  ValidationError = "invalid_milestone_id"
	errInvalidLink       ValidationError = "invalid_task_link"
	errInvalidDate       ValidationError = "invalid_date"
	errInvalidRule       ValidationError = "invalid_recurrence_rule"
	errInvalidRecurrence ValidationError = "invalid_recurrence"
	errInvalidStatus     ValidationError = "invalid_status"
	errInvalidLimit      ValidationError = "invalid_limit"
	errInvalidCursor     ValidationError = "invalid_cursor"
	errInvalidArchived   ValidationError = "invalid_archived"
	errInvalidOccurrence ValidationError = "invalid_occurrence"
	errDateInFuture      ValidationError = "date_in_future"
	errInvalidFocus      ValidationError = "invalid_focus"
	errInvalidFocusTask  ValidationError = "invalid_focus_task"
	errInvalidFocusDate  ValidationError = "invalid_focus_date"
	errInvalidDays       ValidationError = "invalid_days"
	errInvalidRange      ValidationError = "invalid_range"
	errInvalidPlan       ValidationError = "invalid_plan"
	errInvalidUnschedule ValidationError = "invalid_unscheduled"
)

var (
	errNotFound         = errors.New("not_found")
	errTaskArchived     = errors.New("task_archived")
	errOccurrenceExists = errors.New("occurrence_exists")
)

type taskFields struct {
	Title           request.Field[string]    `json:"title"`
	Notes           request.Field[string]    `json:"notes"`
	AreaID          request.Nullable[string] `json:"areaId"`
	MilestoneID     request.Nullable[string] `json:"milestoneId"`
	DueDate         request.Nullable[string] `json:"dueDate"`
	RecurrenceRule  request.Nullable[string] `json:"recurrenceRule"`
	RecurrenceStart request.Nullable[string] `json:"recurrenceStart"`
	Completed       request.Field[bool]      `json:"completed"`

	Plan request.Nullable[planInput] `json:"plan"`
}

type patchInput struct {
	taskFields
	Archived request.Field[bool] `json:"archived"`
}

type occurrenceInput struct {
	Status request.Field[string] `json:"status"`
}

type focusInput struct {
	TaskIDs request.Field[[]string] `json:"taskIds"`
}

func (in focusInput) ids() ([]pgtype.UUID, error) {
	if !in.TaskIDs.Set || len(in.TaskIDs.Value) > maxFocus {
		return nil, errInvalidFocus
	}
	ids := make([]pgtype.UUID, 0, len(in.TaskIDs.Value))
	seen := make(map[pgtype.UUID]bool)
	for _, raw := range in.TaskIDs.Value {
		id, ok := request.ParseID(raw)
		if !ok || seen[id] {
			return nil, errInvalidFocus
		}
		seen[id] = true
		ids = append(ids, id)
	}
	return ids, nil
}

func taskText(title, notes string) (string, error) {
	trimmed, ok := request.SingleLine(title, maxTitleRunes)
	if !ok || !utf8.ValidString(title) {
		return "", errInvalidTitle
	}
	if len(notes) > maxNotesBytes || strings.ContainsRune(notes, 0) || !utf8.ValidString(notes) {
		return "", errInvalidNotes
	}
	return trimmed, nil
}

// parseDate accepts the years 2000 to 2099. That refuses mistyped years and
// keeps every rule with COUNT inside the recurrence package's search limit.
func parseDate(raw string) (time.Time, bool) {
	date, err := time.Parse(time.DateOnly, raw)
	return date, err == nil && date.Year() >= 2000 && date.Year() < 2100
}

const maxFocusRange = 366 // days, both ends included

func focusRange(query url.Values) (from, to time.Time, err error) {
	from, fromOK := parseDate(query.Get("from"))
	to, toOK := parseDate(query.Get("to"))
	if !fromOK || !toOK || to.Before(from) || !to.Before(from.AddDate(0, 0, maxFocusRange)) {
		return from, to, errInvalidRange
	}
	return from, to, nil
}

func pgDate(date time.Time) pgtype.Date {
	return pgtype.Date{Time: date, Valid: true}
}

func pgTime(at time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: at.UTC(), Valid: true}
}

func parseNullableDate(raw *string) (pgtype.Date, error) {
	if raw == nil {
		return pgtype.Date{}, nil
	}
	date, ok := parseDate(*raw)
	if !ok {
		return pgtype.Date{}, errInvalidDate
	}
	return pgDate(date), nil
}

func parseNullableRule(raw *string) (pgtype.Text, error) {
	if raw == nil {
		return pgtype.Text{}, nil
	}
	rule, err := recurrence.Parse(*raw)
	if err != nil {
		return pgtype.Text{}, errInvalidRule
	}
	return pgtype.Text{String: rule.String(), Valid: true}, nil
}

func parseNullableID(raw *string, invalid ValidationError) (pgtype.UUID, error) {
	if raw == nil {
		return pgtype.UUID{}, nil
	}
	id, ok := request.ParseID(*raw)
	if !ok {
		return pgtype.UUID{}, invalid
	}
	return id, nil
}

func applyNullable[T, V any](field request.Nullable[T], dst *V, parse func(*T) (V, error)) error {
	if !field.Set {
		return nil
	}
	value, err := parse(field.Value)
	if err != nil {
		return err
	}
	*dst = value
	return nil
}

func (in taskFields) apply(row taskRow, now time.Time) (taskRow, error) {
	var err error
	row.Notes = in.Notes.Or(row.Notes)
	row.Title, err = taskText(in.Title.Or(row.Title), row.Notes)
	if err != nil {
		return row, err
	}
	if err := applyNullable(in.AreaID, &row.AreaID, func(raw *string) (pgtype.UUID, error) {
		return parseNullableID(raw, errInvalidArea)
	}); err != nil {
		return row, err
	}
	if err := applyNullable(in.MilestoneID, &row.MilestoneID, func(raw *string) (pgtype.UUID, error) {
		return parseNullableID(raw, errInvalidMilestone)
	}); err != nil {
		return row, err
	}
	if row.AreaID.Valid && row.MilestoneID.Valid {
		return row, errInvalidLink
	}
	if err := applyNullable(in.DueDate, &row.DueDate, parseNullableDate); err != nil {
		return row, err
	}
	planned := taskPlan(row)
	if err := applyNullable(in.Plan, &planned, parseTaskPlan); err != nil {
		return row, err
	}
	row = withPlan(row, planned)
	if in.Completed.Set {
		switch {
		case !in.Completed.Value:
			row.CompletedAt = pgtype.Timestamptz{}
		case !row.CompletedAt.Valid:
			row.CompletedAt = pgTime(now)
		}
	}
	return row, nil
}

func consistencyDays(query url.Values) (int, error) {
	raw := query.Get("days")
	if raw == "" {
		return defaultConsistencyDays, nil
	}
	days, err := strconv.Atoi(raw)
	if err != nil || days < 1 || days > maxConsistencyDays {
		return 0, errInvalidDays
	}
	return days, nil
}

// unscheduledOnly reports whether only tasks without a plan ahead are asked for.
func unscheduledOnly(query url.Values) (bool, error) {
	switch query.Get("unscheduled") {
	case "true":
		return true, nil
	case "", "false":
		return false, nil
	}
	return false, errInvalidUnschedule
}

func listParams(userID pgtype.UUID, query url.Values) (tasksdb.ListTasksParams, error) {
	params := tasksdb.ListTasksParams{
		UserID: userID, PageSize: defaultLimit + 1,
		AfterUpdatedAt: pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true},
		AfterID:        pgtype.UUID{Valid: true},
	}
	for _, filter := range []struct {
		key     string
		id      *pgtype.UUID
		invalid ValidationError
	}{
		{"areaId", &params.AreaID, errInvalidArea},
		{"milestoneId", &params.MilestoneID, errInvalidMilestone},
	} {
		if raw := query.Get(filter.key); raw != "" {
			var err error
			*filter.id, err = parseNullableID(&raw, filter.invalid)
			if err != nil {
				return params, err
			}
		}
	}
	switch query.Get("archived") {
	case "true":
		params.Archived = true
	case "", "false":
	default:
		return params, errInvalidArchived
	}
	switch query.Get("status") {
	case "open":
		params.Completed = pgtype.Bool{Valid: true}
	case "completed":
		params.Completed = pgtype.Bool{Bool: true, Valid: true}
	case "":
	default:
		return params, errInvalidStatus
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
