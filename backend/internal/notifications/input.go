package notifications

import (
	jsonv2 "encoding/json/v2"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/notifications/notificationsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// A settingsError is a refused request. Its text is the code sent to the client.
type settingsError string

func (e settingsError) Error() string { return string(e) }

const (
	errInvalidQuietHours         settingsError = "invalid_quiet_hours"
	errInvalidCheckInTime        settingsError = "invalid_check_in_time"
	errInvalidMorningSummaryTime settingsError = "invalid_morning_summary_time"
)

type patchInput struct {
	QuietHours         request.Nullable[quietHoursInput] `json:"quietHours"`
	CheckInTime        request.Field[string]             `json:"checkInTime"`
	MorningSummaryTime request.Nullable[string]          `json:"morningSummaryTime"`
	TelegramEnabled    request.Field[bool]               `json:"telegramEnabled"`
	WebPushEnabled     request.Field[bool]               `json:"webPushEnabled"`
}

type quietHoursInput QuietHours

// UnmarshalJSON refuses unknown members, which request.Nullable would ignore.
func (q *quietHoursInput) UnmarshalJSON(data []byte) error {
	return jsonv2.Unmarshal(data, (*QuietHours)(q), jsonv2.RejectUnknownMembers(true))
}

// params validates the sent fields. Unsent ones hold the values of a new row,
// and their false Set flags keep an existing row as it is.
func (in patchInput) params() (notificationsdb.UpsertSettingsParams, error) {
	row := defaults()
	params := notificationsdb.UpsertSettingsParams{
		QuietStart:            row.QuietStart,
		QuietEnd:              row.QuietEnd,
		CheckInTime:           row.CheckInTime,
		MorningSummaryTime:    row.MorningSummaryTime,
		TelegramEnabled:       in.TelegramEnabled.Or(row.TelegramEnabled),
		WebPushEnabled:        in.WebPushEnabled.Or(row.WebPushEnabled),
		SetQuietHours:         in.QuietHours.Set,
		SetCheckInTime:        in.CheckInTime.Set,
		SetMorningSummaryTime: in.MorningSummaryTime.Set,
		SetTelegramEnabled:    in.TelegramEnabled.Set,
		SetWebPushEnabled:     in.WebPushEnabled.Set,
	}
	if in.QuietHours.Set {
		params.QuietStart, params.QuietEnd = pgtype.Time{}, pgtype.Time{}
		if hours := in.QuietHours.Value; hours != nil {
			start, startOK := parseClock(hours.Start)
			end, endOK := parseClock(hours.End)
			if !startOK || !endOK || start == end {
				return params, errInvalidQuietHours
			}
			params.QuietStart, params.QuietEnd = start, end
		}
	}
	if in.CheckInTime.Set {
		at, ok := parseClock(in.CheckInTime.Value)
		if !ok {
			return params, errInvalidCheckInTime
		}
		params.CheckInTime = at
	}
	if in.MorningSummaryTime.Set {
		params.MorningSummaryTime = pgtype.Time{}
		if raw := in.MorningSummaryTime.Value; raw != nil {
			at, ok := parseClock(*raw)
			if !ok {
				return params, errInvalidMorningSummaryTime
			}
			params.MorningSummaryTime = at
		}
	}
	return params, nil
}

// parseClock accepts exactly "HH:MM". The length check refuses "9:00", which
// time.Parse accepts.
func parseClock(raw string) (pgtype.Time, bool) {
	at, err := time.Parse(clockLayout, raw)
	if err != nil || len(raw) != len(clockLayout) {
		return pgtype.Time{}, false
	}
	return clock(at.Hour(), at.Minute()), true
}
