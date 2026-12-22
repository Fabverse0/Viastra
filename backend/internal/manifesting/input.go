package manifesting

import (
	"encoding/json"
	"errors"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

const (
	// Room for the longest description, which exceeds the default when escaped.
	maxRequestBytes     = 128 * 1024
	maxTitleRunes       = 200
	maxDescriptionRunes = 10000
	maxContentRunes     = 500
)

// ErrInvalidInput matches every error of CreateWishlistItemInTx that is about its input.
var ErrInvalidInput = errors.New("invalid wishlist item")

type manifestingError string

func (e manifestingError) Error() string { return string(e) }

const (
	errNotFound           manifestingError = "not_found"
	errInvalidContent     manifestingError = "invalid_content"
	errInvalidTitle       manifestingError = "invalid_title"
	errInvalidDescription manifestingError = "invalid_description"
	errInvalidArea        manifestingError = "invalid_area_id"
	errInvalidImageURL    manifestingError = "invalid_image_url"
	errInvalidURL         manifestingError = "invalid_url"
	errInvalidPrice       manifestingError = "invalid_estimated_price"
	errInvalidRewardGoal  manifestingError = "invalid_reward_goal_id"
	errInvalidArchived    manifestingError = "invalid_archived"
	errInvalidFulfilled   manifestingError = "invalid_fulfilled"
	errOrderOutdated      manifestingError = "order_outdated"
	errGoalArchived       manifestingError = "goal_archived"
	errGoalCancelled      manifestingError = "goal_cancelled"
	errRewardLocked       manifestingError = "reward_locked"
	errAlreadyPromoted    manifestingError = "already_promoted"
	errFulfilled          manifestingError = "item_fulfilled"
	errArchived           manifestingError = "item_archived"
	errInvalidTarget      manifestingError = "invalid_target_value"
)

type affirmationInput struct {
	Content request.Field[string] `json:"content"`
}

type affirmationPatch struct {
	affirmationInput
	Archived request.Field[bool] `json:"archived"`
}

// cleanContent trims an affirmation. Line breaks inside stay.
func cleanContent(content string) (string, error) {
	content = strings.TrimSpace(content)
	if content == "" || !validText(content, maxContentRunes) {
		return "", errInvalidContent
	}
	return content, nil
}

type visionFields struct {
	Title       request.Field[string]    `json:"title"`
	Description request.Field[string]    `json:"description"`
	AreaID      request.Nullable[string] `json:"areaId"`
	ImageURL    request.Nullable[string] `json:"imageUrl"`
}

type visionPatch struct {
	visionFields
	Archived request.Field[bool] `json:"archived"`
}

func (in visionPatch) empty() bool {
	return !in.Title.Set && !in.Description.Set && !in.AreaID.Set && !in.ImageURL.Set && !in.Archived.Set
}

// parse leaves fields that were not sent null.
func (f visionFields) parse() (manifestingdb.UpdateVisionItemParams, error) {
	params := manifestingdb.UpdateVisionItemParams{SetArea: f.AreaID.Set, SetImageUrl: f.ImageURL.Set}
	var err error
	if params.Title, err = parseTitle(f.Title); err != nil {
		return params, err
	}
	if params.Description, err = parseDescription(f.Description); err != nil {
		return params, err
	}
	if params.AreaID, err = optionalID(f.AreaID, errInvalidArea); err != nil {
		return params, err
	}
	params.ImageUrl, err = optionalURL(f.ImageURL, errInvalidImageURL)
	return params, err
}

type wishlistFields struct {
	Title          request.Field[string]             `json:"title"`
	Description    request.Field[string]             `json:"description"`
	URL            request.Nullable[string]          `json:"url"`
	EstimatedPrice request.Nullable[json.RawMessage] `json:"estimatedPrice"`
	RewardGoalID   request.Nullable[string]          `json:"rewardGoalId"`
}

type wishlistPatch struct {
	wishlistFields
	Fulfilled request.Field[bool] `json:"fulfilled"`
	Archived  request.Field[bool] `json:"archived"`
}

func (in wishlistPatch) empty() bool {
	return !in.Title.Set && !in.Description.Set && !in.URL.Set && !in.EstimatedPrice.Set && !in.RewardGoalID.Set &&
		!in.Fulfilled.Set && !in.Archived.Set
}

// parse leaves fields that were not sent null.
func (f wishlistFields) parse() (manifestingdb.UpdateWishlistItemParams, error) {
	params := manifestingdb.UpdateWishlistItemParams{
		SetUrl: f.URL.Set, SetEstimatedPrice: f.EstimatedPrice.Set, SetRewardGoal: f.RewardGoalID.Set,
	}
	var err error
	if params.Title, err = parseTitle(f.Title); err != nil {
		return params, err
	}
	if params.Description, err = parseDescription(f.Description); err != nil {
		return params, err
	}
	if params.Url, err = optionalURL(f.URL, errInvalidURL); err != nil {
		return params, err
	}
	if f.EstimatedPrice.Value != nil {
		var ok bool
		params.EstimatedPrice, ok = goals.ParseAmount(string(*f.EstimatedPrice.Value))
		if !ok {
			return params, errInvalidPrice
		}
	}
	params.RewardGoalID, err = optionalID(f.RewardGoalID, errInvalidRewardGoal)
	return params, err
}

// promoteInput has the fields of a new goal. The title and description default to
// those of the wish, and the target value to its estimated price.
type promoteInput struct {
	AreaID       request.Field[string]          `json:"areaId"`
	Title        request.Field[string]          `json:"title"`
	Description  request.Field[string]          `json:"description"`
	StartDate    request.Field[string]          `json:"startDate"`
	EndDate      request.Field[string]          `json:"endDate"`
	ProgressType request.Field[string]          `json:"progressType"`
	TargetValue  request.Field[json.RawMessage] `json:"targetValue"`
	Unit         request.Field[string]          `json:"unit"`
}

func (in promoteInput) goal(wish manifestingdb.WishlistItem) (goals.NewGoal, error) {
	areaID, ok := request.ParseID(in.AreaID.Value)
	if !ok {
		return goals.NewGoal{}, errInvalidArea
	}
	goal := goals.NewGoal{
		AreaID: areaID, Title: wish.Title, Description: wish.Description,
		StartDate: in.StartDate.Value, EndDate: in.EndDate.Value, ProgressType: in.ProgressType.Value, Unit: in.Unit.Value,
	}
	if in.Title.Set {
		goal.Title = in.Title.Value
	}
	if in.Description.Set {
		goal.Description = in.Description.Value
	}
	if in.TargetValue.Set {
		if goal.TargetValue, ok = goals.ParseAmount(string(in.TargetValue.Value)); !ok {
			return goals.NewGoal{}, errInvalidTarget
		}
	} else if goal.ProgressType == "target" {
		goal.TargetValue = wish.EstimatedPrice
	}
	return goal, nil
}

func parseTitle(field request.Field[string]) (pgtype.Text, error) {
	if !field.Set {
		return pgtype.Text{}, nil
	}
	title, ok := request.SingleLine(field.Value, maxTitleRunes)
	if !ok {
		return pgtype.Text{}, errInvalidTitle
	}
	return pgtype.Text{String: title, Valid: true}, nil
}

func parseDescription(field request.Field[string]) (pgtype.Text, error) {
	if !validText(field.Value, maxDescriptionRunes) {
		return pgtype.Text{}, errInvalidDescription
	}
	return pgtype.Text{String: field.Value, Valid: field.Set}, nil
}

// PostgreSQL text cannot hold the NUL character.
func validText(text string, maxRunes int) bool {
	return utf8.RuneCountInString(text) <= maxRunes && !strings.ContainsRune(text, 0)
}

func optionalID(field request.Nullable[string], invalid manifestingError) (pgtype.UUID, error) {
	if field.Value == nil {
		return pgtype.UUID{}, nil
	}
	id, ok := request.ParseID(*field.Value)
	if !ok {
		return pgtype.UUID{}, invalid
	}
	return id, nil
}

func optionalURL(field request.Nullable[string], invalid manifestingError) (pgtype.Text, error) {
	if field.Value == nil {
		return pgtype.Text{}, nil
	}
	address, ok := request.WebAddress(*field.Value)
	if !ok {
		return pgtype.Text{}, invalid
	}
	return pgtype.Text{String: address, Valid: true}, nil
}

func optionalBool(field request.Field[bool]) pgtype.Bool {
	return pgtype.Bool{Bool: field.Value, Valid: field.Set}
}

func sent(value string) request.Field[string] {
	return request.Field[string]{Value: value, Set: true}
}

// boolFilter reads a query parameter that is null when it was not sent.
func boolFilter(query url.Values, name string, invalid manifestingError) (pgtype.Bool, error) {
	switch query.Get(name) {
	case "":
		return pgtype.Bool{}, nil
	case "true":
		return pgtype.Bool{Bool: true, Valid: true}, nil
	case "false":
		return pgtype.Bool{Valid: true}, nil
	default:
		return pgtype.Bool{}, invalid
	}
}

func visionListParams(userID pgtype.UUID, query url.Values) (manifestingdb.ListVisionItemsParams, error) {
	params := manifestingdb.ListVisionItemsParams{UserID: userID}
	archived, err := boolFilter(query, "archived", errInvalidArchived)
	if err != nil {
		return params, err
	}
	params.Archived = archived.Bool
	if raw := query.Get("areaId"); raw != "" {
		id, ok := request.ParseID(raw)
		if !ok {
			return params, errInvalidArea
		}
		params.AreaID = id
	}
	return params, nil
}

func wishlistListParams(userID pgtype.UUID, query url.Values) (manifestingdb.ListWishlistItemsParams, error) {
	params := manifestingdb.ListWishlistItemsParams{UserID: userID}
	archived, err := boolFilter(query, "archived", errInvalidArchived)
	if err != nil {
		return params, err
	}
	params.Archived = archived.Bool
	params.Fulfilled, err = boolFilter(query, "fulfilled", errInvalidFulfilled)
	return params, err
}
