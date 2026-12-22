package achievements

import (
	"encoding/base64"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/achievements/achievementsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

const (
	// Room for a full description and full evidence, which exceed the default.
	maxRequestBytes     = 128 * 1024
	maxTitleRunes       = 200
	maxDescriptionRunes = 10000
	maxEvidence         = 10
	maxLabelRunes       = 100
	maxURLRunes         = 2000
	defaultLimit        = 30
	maxLimit            = 100
)

type achievementError string

func (e achievementError) Error() string { return string(e) }

const (
	errNotFound           achievementError = "not_found"
	errInvalidTitle       achievementError = "invalid_title"
	errInvalidDescription achievementError = "invalid_description"
	errInvalidDate        achievementError = "invalid_date"
	errDateInFuture       achievementError = "date_in_future"
	errInvalidArea        achievementError = "invalid_area_id"
	errInvalidEvidence    achievementError = "invalid_evidence"
	errInvalidPostedOn    achievementError = "invalid_linkedin_posted_on" // Also for a future date.
	errInvalidYear        achievementError = "invalid_year"
	errInvalidSource      achievementError = "invalid_source"
	errInvalidInCV        achievementError = "invalid_in_cv"
	errInvalidPortfolio   achievementError = "invalid_in_portfolio"
	errInvalidPosted      achievementError = "invalid_posted"
	errInvalidArchived    achievementError = "invalid_archived"
	errInvalidLimit       achievementError = "invalid_limit"
	errInvalidCursor      achievementError = "invalid_cursor"
)

type achievementFields struct {
	Title            request.Field[string]          `json:"title"`
	Description      request.Field[string]          `json:"description"`
	Date             request.Field[string]          `json:"date"`
	AreaID           request.Nullable[string]       `json:"areaId"`
	Evidence         request.Field[json.RawMessage] `json:"evidence"`
	InCV             request.Field[bool]            `json:"inCv"`
	InPortfolio      request.Field[bool]            `json:"inPortfolio"`
	LinkedInPostedOn request.Nullable[string]       `json:"linkedinPostedOn"`
}

type patchInput struct {
	achievementFields
	Archived request.Field[bool] `json:"archived"`
}

func (in patchInput) empty() bool {
	return !in.Title.Set && !in.Description.Set && !in.Date.Set && !in.AreaID.Set && !in.Evidence.Set &&
		!in.InCV.Set && !in.InPortfolio.Set && !in.LinkedInPostedOn.Set && !in.Archived.Set
}

// parse leaves fields that were not sent null.
func (f achievementFields) parse() (achievementsdb.UpdateAchievementParams, error) {
	params := achievementsdb.UpdateAchievementParams{
		InCv: optionalBool(f.InCV), InPortfolio: optionalBool(f.InPortfolio),
		SetArea: f.AreaID.Set, SetLinkedinPostedOn: f.LinkedInPostedOn.Set,
	}
	var ok bool
	if f.Title.Set {
		params.Title.String, ok = request.SingleLine(f.Title.Value, maxTitleRunes)
		if !ok {
			return params, errInvalidTitle
		}
		params.Title.Valid = true
	}
	if f.Description.Set {
		if utf8.RuneCountInString(f.Description.Value) > maxDescriptionRunes || strings.ContainsRune(f.Description.Value, 0) {
			return params, errInvalidDescription
		}
		params.Description = pgtype.Text{String: f.Description.Value, Valid: true}
	}
	if f.Date.Set {
		date, ok := parseDate(f.Date.Value)
		if !ok {
			return params, errInvalidDate
		}
		params.AchievedOn = pgDate(date)
	}
	if f.AreaID.Value != nil {
		params.AreaID, ok = request.ParseID(*f.AreaID.Value)
		if !ok {
			return params, errInvalidArea
		}
	}
	if f.Evidence.Set {
		var err error
		params.Evidence, err = parseEvidence(f.Evidence.Value)
		if err != nil {
			return params, err
		}
	}
	if f.LinkedInPostedOn.Value != nil {
		date, ok := parseDate(*f.LinkedInPostedOn.Value)
		if !ok {
			return params, errInvalidPostedOn
		}
		params.LinkedinPostedOn = pgDate(date)
	}
	return params, nil
}

// refuseFuture allows a stored date. It can be ahead of today when the user has
// moved to an earlier time zone, and sending it again is not a change.
func refuseFuture(params achievementsdb.UpdateAchievementParams, current achievementsdb.Achievement, today time.Time) error {
	isNew := func(date, stored pgtype.Date) bool {
		return date.Valid && date.Time.After(today) && !date.Time.Equal(stored.Time)
	}
	switch {
	case isNew(params.AchievedOn, current.AchievedOn):
		return errDateInFuture
	case isNew(params.LinkedinPostedOn, current.LinkedinPostedOn):
		return errInvalidPostedOn
	}
	return nil
}

type evidenceLink struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

func parseEvidence(raw json.RawMessage) ([]byte, error) {
	var links []evidenceLink
	if err := jsonv2.Unmarshal(raw, &links, jsonv2.RejectUnknownMembers(true)); err != nil || len(links) > maxEvidence {
		return nil, errInvalidEvidence
	}
	for i, link := range links {
		label, labelOK := request.SingleLine(link.Label, maxLabelRunes)
		address, addressOK := cleanURL(link.URL)
		if !labelOK || !addressOK {
			return nil, errInvalidEvidence
		}
		links[i] = evidenceLink{Label: label, URL: address}
	}
	return json.Marshal(links)
}

// cleanURL accepts only web addresses, because clients turn them into links. One
// with a user name or password is refused, so that no credentials are stored.
func cleanURL(raw string) (string, bool) {
	address, ok := request.SingleLine(raw, maxURLRunes)
	if !ok || strings.ContainsFunc(address, unicode.IsSpace) {
		return "", false
	}
	parsed, err := url.Parse(address)
	ok = err == nil && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.Hostname() != "" && parsed.User == nil
	return address, ok
}

func parseDate(raw string) (time.Time, bool) {
	date, err := time.Parse(time.DateOnly, raw)
	return date, err == nil && date.Year() > 0 && date.Format(time.DateOnly) == raw
}

func optionalBool(field request.Field[bool]) pgtype.Bool {
	return pgtype.Bool{Bool: field.Value, Valid: field.Set}
}

// listParams sets MaxRows to the requested page size.
func listParams(userID pgtype.UUID, query url.Values) (achievementsdb.ListAchievementsParams, error) {
	params := achievementsdb.ListAchievementsParams{
		UserID: userID, MaxRows: defaultLimit,
		FromDate:   pgtype.Date{InfinityModifier: pgtype.NegativeInfinity, Valid: true},
		ToDate:     pgtype.Date{InfinityModifier: pgtype.Infinity, Valid: true},
		BeforeDate: pgtype.Date{InfinityModifier: pgtype.Infinity, Valid: true},
		BeforeID:   pgtype.UUID{Valid: true},
	}
	if raw := query.Get("year"); raw != "" {
		year, err := time.Parse("2006", raw)
		if err != nil || year.Year() < 1 {
			return params, errInvalidYear
		}
		params.FromDate, params.ToDate = pgDate(year), pgDate(year.AddDate(1, 0, -1))
	}
	if raw := query.Get("areaId"); raw != "" {
		id, ok := request.ParseID(raw)
		if !ok {
			return params, errInvalidArea
		}
		params.AreaID = id
	}
	switch source := query.Get("source"); source {
	case "":
	case "auto", "manual":
		params.Source = pgtype.Text{String: source, Valid: true}
	default:
		return params, errInvalidSource
	}
	var archived pgtype.Bool
	for _, filter := range []struct {
		name    string
		value   *pgtype.Bool
		refused achievementError
	}{
		{"inCv", &params.InCv, errInvalidInCV},
		{"inPortfolio", &params.InPortfolio, errInvalidPortfolio},
		{"posted", &params.Posted, errInvalidPosted},
		{"archived", &archived, errInvalidArchived},
	} {
		switch query.Get(filter.name) {
		case "":
		case "true":
			*filter.value = pgtype.Bool{Bool: true, Valid: true}
		case "false":
			*filter.value = pgtype.Bool{Valid: true}
		default:
			return params, filter.refused
		}
	}
	params.Archived = archived.Bool
	if raw := query.Get("limit"); raw != "" {
		limit, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || limit < 1 || limit > maxLimit {
			return params, errInvalidLimit
		}
		params.MaxRows = int32(limit)
	}
	if cursor := query.Get("cursor"); cursor != "" {
		date, id, ok := decodeCursor(cursor)
		if !ok {
			return params, errInvalidCursor
		}
		params.BeforeDate, params.BeforeID = pgDate(date), id
	}
	return params, nil
}

func encodeCursor(date time.Time, id pgtype.UUID) string {
	return base64.RawURLEncoding.EncodeToString([]byte(date.Format(time.DateOnly) + " " + id.String()))
}

func decodeCursor(cursor string) (time.Time, pgtype.UUID, bool) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, pgtype.UUID{}, false
	}
	rawDate, rawID, _ := strings.Cut(string(raw), " ")
	date, dateOK := parseDate(rawDate)
	id, idOK := request.ParseID(rawID)
	return date, id, dateOK && idOK
}
