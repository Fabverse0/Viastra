package areas

import (
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

type areaError string

func (e areaError) Error() string { return string(e) }

const (
	errInvalidName   areaError = "invalid_name"
	errInvalidColor  areaError = "invalid_color"
	errInvalidIcon   areaError = "invalid_icon"
	errNameTaken     areaError = "name_taken"
	ErrNotFound      areaError = "not_found"
	errOrderOutdated areaError = "order_outdated"
	errHasOpenGoals  areaError = "area_has_open_goals"
	ErrArchived      areaError = "area_archived"
)

type areaFields struct {
	Name  request.Field[string] `json:"name"`
	Color request.Field[string] `json:"color"`
	Icon  request.Field[string] `json:"icon"`
}

type patchInput struct {
	areaFields
	Archived request.Field[bool] `json:"archived"`
}

func validateDetails(name, color, icon string) (string, error) {
	trimmed, ok := request.SingleLine(name, 50)
	if !ok {
		return "", errInvalidName
	}
	switch color {
	case "gray", "red", "orange", "yellow", "green", "teal", "blue", "purple", "pink":
	default:
		return "", errInvalidColor
	}
	switch icon {
	case "graduation-cap", "briefcase", "heart-pulse", "wallet", "users", "palette", "handshake", "circle":
	default:
		return "", errInvalidIcon
	}
	return trimmed, nil
}
