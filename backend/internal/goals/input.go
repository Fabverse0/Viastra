package goals

import (
	"encoding/json"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

type goalError string

func (e goalError) Error() string { return string(e) }

// A ValidationError is input that the goals API refuses. Its text is the code
// sent to the client.
type ValidationError = goalError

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
	errInvalidTarget  goalError = "invalid_target_value"
	errInvalidUnit    goalError = "invalid_unit"
)

func optionalDate(raw *string) (pgtype.Date, error) {
	if raw == nil {
		return pgtype.Date{}, nil
	}
	return parseDate(*raw)
}

type goalFields struct {
	AreaID         request.Field[string]          `json:"areaId"`
	Title          request.Field[string]          `json:"title"`
	Description    request.Field[string]          `json:"description"`
	StartDate      request.Field[string]          `json:"startDate"`
	EndDate        request.Field[string]          `json:"endDate"`
	ProgressType   request.Field[string]          `json:"progressType"`
	ManualProgress request.Field[int16]           `json:"manualProgress"`
	TargetValue    request.Field[json.RawMessage] `json:"targetValue"`
	Unit           request.Field[string]          `json:"unit"`
}

type goalPatch struct {
	goalFields
	Status   request.Field[string] `json:"status"`
	Archived request.Field[bool]   `json:"archived"`
}

type parsedGoalFields struct {
	goalFields
	areaID      pgtype.UUID
	startDate   pgtype.Date
	endDate     pgtype.Date
	targetValue pgtype.Numeric
}

func (f goalFields) parse() (parsedGoalFields, error) {
	parsed := parsedGoalFields{goalFields: f}
	if f.AreaID.Set {
		var ok bool
		parsed.areaID, ok = request.ParseID(f.AreaID.Value)
		if !ok {
			return parsedGoalFields{}, errInvalidArea
		}
	}
	if f.Title.Set {
		title, err := validateTitle(f.Title.Value)
		if err != nil {
			return parsedGoalFields{}, err
		}
		parsed.Title.Value = title
	}
	if utf8.RuneCountInString(f.Description.Value) > 10000 || strings.ContainsRune(f.Description.Value, 0) {
		return parsedGoalFields{}, errInvalidDesc
	}
	var err error
	if f.StartDate.Set {
		parsed.startDate, err = parseDate(f.StartDate.Value)
		if err != nil {
			return parsedGoalFields{}, err
		}
	}
	if f.EndDate.Set {
		parsed.endDate, err = parseDate(f.EndDate.Value)
		if err != nil {
			return parsedGoalFields{}, err
		}
	}
	if err := validateRange(parsed.startDate, parsed.endDate); err != nil {
		return parsedGoalFields{}, err
	}
	if f.ProgressType.Set && f.ProgressType.Value != "auto" && f.ProgressType.Value != "manual" && f.ProgressType.Value != "target" {
		return parsedGoalFields{}, errInvalidType
	}
	if f.ManualProgress.Value < 0 || f.ManualProgress.Value > 100 {
		return parsedGoalFields{}, errInvalidManual
	}
	if f.TargetValue.Set {
		var ok bool
		parsed.targetValue, ok = ParseAmount(string(f.TargetValue.Value))
		if !ok {
			return parsedGoalFields{}, errInvalidTarget
		}
	}
	parsed.Unit.Value, err = cleanUnit(f.Unit.Value)
	if err != nil {
		return parsedGoalFields{}, err
	}
	return parsed, nil
}

func cleanUnit(raw string) (string, error) {
	if raw == "" {
		return "", nil
	}
	unit, ok := request.SingleLine(raw, maxUnitRunes)
	if !ok {
		return "", errInvalidUnit
	}
	return unit, nil
}

// CleanImportUnit validates an explicitly written unit in an import.
func CleanImportUnit(raw string) (string, bool) {
	return request.SingleLine(raw, maxUnitRunes)
}

type milestoneFields struct {
	Title     request.Field[string]    `json:"title"`
	DueDate   request.Nullable[string] `json:"dueDate"`
	Celebrate request.Field[bool]      `json:"celebrate"`
}

type milestonePatch struct {
	milestoneFields
	Completed request.Field[bool] `json:"completed"`
	Archived  request.Field[bool] `json:"archived"`
}

func validateTitle(title string) (string, error) {
	title, ok := request.SingleLine(title, 200)
	if !ok {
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

func listParams(userID pgtype.UUID, query url.Values) (goalsdb.ListGoalsParams, error) {
	params := goalsdb.ListGoalsParams{UserID: userID}
	if raw := query.Get("areaId"); raw != "" {
		id, ok := request.ParseID(raw)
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
