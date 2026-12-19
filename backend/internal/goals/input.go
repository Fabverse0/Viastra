package goals

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
)

type goalError string

func (e goalError) Error() string { return string(e) }

const (
	errNotFound       goalError = "not_found"
	errOrderOutdated  goalError = "order_outdated"
	errInvalidArea    goalError = "invalid_area_id"
	errInvalidTitle   goalError = "invalid_title"
	errInvalidDesc    goalError = "invalid_description"
	errInvalidDate    goalError = "invalid_date"
	errInvalidRange   goalError = "invalid_date_range"
	errInvalidStatus  goalError = "invalid_status"
	errInvalidType    goalError = "invalid_progress_type"
	errInvalidManual  goalError = "invalid_manual_progress"
	errInvalidArchive goalError = "invalid_archived"
)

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

func (f field[T]) or(current T) T {
	if f.set {
		return f.value
	}
	return current
}

type dueDateField struct {
	value *string
	set   bool
}

func (f *dueDateField) UnmarshalJSON(data []byte) error {
	f.set = true
	return json.Unmarshal(data, &f.value)
}

func (f dueDateField) date() (pgtype.Date, error) {
	if f.value == nil {
		return pgtype.Date{}, nil
	}
	return parseDate(*f.value)
}

type goalFields struct {
	AreaID         field[string] `json:"areaId"`
	Title          field[string] `json:"title"`
	Description    field[string] `json:"description"`
	StartDate      field[string] `json:"startDate"`
	EndDate        field[string] `json:"endDate"`
	ProgressType   field[string] `json:"progressType"`
	ManualProgress field[int16]  `json:"manualProgress"`
}

type goalPatch struct {
	goalFields
	Status   field[string] `json:"status"`
	Archived field[bool]   `json:"archived"`
}

type parsedGoalFields struct {
	goalFields
	areaID    pgtype.UUID
	startDate pgtype.Date
	endDate   pgtype.Date
}

func (f goalFields) parse() (parsedGoalFields, error) {
	parsed := parsedGoalFields{goalFields: f}
	if f.AreaID.set {
		var ok bool
		parsed.areaID, ok = parseID(f.AreaID.value)
		if !ok {
			return parsedGoalFields{}, errInvalidArea
		}
	}
	if f.Title.set {
		title, err := validateTitle(f.Title.value)
		if err != nil {
			return parsedGoalFields{}, err
		}
		parsed.Title.value = title
	}
	if utf8.RuneCountInString(f.Description.value) > 10000 || strings.ContainsRune(f.Description.value, 0) {
		return parsedGoalFields{}, errInvalidDesc
	}
	var err error
	if f.StartDate.set {
		parsed.startDate, err = parseDate(f.StartDate.value)
		if err != nil {
			return parsedGoalFields{}, err
		}
	}
	if f.EndDate.set {
		parsed.endDate, err = parseDate(f.EndDate.value)
		if err != nil {
			return parsedGoalFields{}, err
		}
	}
	if err := validateRange(parsed.startDate, parsed.endDate); err != nil {
		return parsedGoalFields{}, err
	}
	if f.ProgressType.set && f.ProgressType.value != "auto" && f.ProgressType.value != "manual" {
		return parsedGoalFields{}, errInvalidType
	}
	if f.ManualProgress.value < 0 || f.ManualProgress.value > 100 {
		return parsedGoalFields{}, errInvalidManual
	}
	return parsed, nil
}

type milestoneFields struct {
	Title     field[string] `json:"title"`
	DueDate   dueDateField  `json:"dueDate"`
	Celebrate field[bool]   `json:"celebrate"`
}

type milestonePatch struct {
	milestoneFields
	Completed field[bool] `json:"completed"`
	Archived  field[bool] `json:"archived"`
}

func validateTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || utf8.RuneCountInString(title) > 200 || strings.ContainsRune(title, 0) {
		return "", errInvalidTitle
	}
	return title, nil
}

func parseDate(raw string) (pgtype.Date, error) {
	date, err := time.Parse(time.DateOnly, raw)
	if err != nil || date.Year() < 1 || date.Format(time.DateOnly) != raw {
		return pgtype.Date{}, errInvalidDate
	}
	return pgtype.Date{Time: date, Valid: true}, nil
}

func validateRange(start, end pgtype.Date) error {
	if start.Valid && end.Valid && end.Time.Before(start.Time) {
		return errInvalidRange
	}
	return nil
}

func validStatus(status string) bool {
	switch status {
	case "active", "paused", "completed", "cancelled":
		return true
	default:
		return false
	}
}

func openStatus(status string) bool {
	return status == "active" || status == "paused"
}

func parseID(raw string) (pgtype.UUID, bool) {
	var id pgtype.UUID
	if len(raw) != 36 || raw[8] != '-' || raw[13] != '-' || raw[18] != '-' || raw[23] != '-' {
		return id, false
	}
	err := id.Scan(raw)
	return id, err == nil && id.Valid
}

func listParams(userID pgtype.UUID, query url.Values) (goalsdb.ListGoalsParams, error) {
	params := goalsdb.ListGoalsParams{UserID: userID}
	if raw := query.Get("areaId"); raw != "" {
		id, ok := parseID(raw)
		if !ok {
			return params, errInvalidArea
		}
		params.AreaID = id
	}
	if status := query.Get("status"); status != "" {
		if !validStatus(status) {
			return params, errInvalidStatus
		}
		params.Status = pgtype.Text{String: status, Valid: true}
	}
	switch query.Get("archived") {
	case "true":
		params.Archived = true
	case "", "false":
	default:
		return params, errInvalidArchive
	}
	return params, nil
}
