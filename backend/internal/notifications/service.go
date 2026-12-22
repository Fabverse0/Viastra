// Package notifications keeps each user's notification preferences. It only
// stores them and sends nothing. It owns the notification_settings table.
package notifications

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/notifications/notificationsdb"
)

const clockLayout = "15:04"

// Settings holds wall-clock times as "HH:MM" in the user's time zone.
type Settings struct {
	// QuietHours is nil when off. It crosses midnight when End is before Start.
	QuietHours  *QuietHours `json:"quietHours"`
	CheckInTime string      `json:"checkInTime"`
	// MorningSummaryTime is nil when the summary is off.
	MorningSummaryTime *string `json:"morningSummaryTime"`
	TelegramEnabled    bool    `json:"telegramEnabled"`
	WebPushEnabled     bool    `json:"webPushEnabled"`
}

type QuietHours struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// defaults is what a user without a stored row has.
func defaults() notificationsdb.NotificationSetting {
	return notificationsdb.NotificationSetting{
		QuietStart:         clock(22, 0),
		QuietEnd:           clock(6, 0),
		CheckInTime:        clock(21, 0),
		MorningSummaryTime: clock(6, 30),
	}
}

type Service struct {
	queries *notificationsdb.Queries
}

func NewService(db notificationsdb.DBTX) *Service {
	return &Service{queries: notificationsdb.New(db)}
}

// Get returns the stored settings, or the defaults. It never creates a row.
func (s *Service) Get(ctx context.Context, userID pgtype.UUID) (Settings, error) {
	row, err := s.queries.GetSettings(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return fromRow(defaults()), nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("get notification settings: %w", err)
	}
	return fromRow(row), nil
}

func (s *Service) patch(ctx context.Context, userID pgtype.UUID, input patchInput) (Settings, error) {
	// Nothing was sent, so there is nothing to create or change.
	if input == (patchInput{}) {
		return s.Get(ctx, userID)
	}
	params, err := input.params()
	if err != nil {
		return Settings{}, err
	}
	params.UserID = userID
	row, err := s.queries.UpsertSettings(ctx, params)
	if err != nil {
		return Settings{}, fmt.Errorf("save notification settings: %w", err)
	}
	return fromRow(row), nil
}

func fromRow(row notificationsdb.NotificationSetting) Settings {
	settings := Settings{
		CheckInTime:     formatClock(row.CheckInTime),
		TelegramEnabled: row.TelegramEnabled,
		WebPushEnabled:  row.WebPushEnabled,
	}
	if row.QuietStart.Valid {
		settings.QuietHours = &QuietHours{Start: formatClock(row.QuietStart), End: formatClock(row.QuietEnd)}
	}
	if row.MorningSummaryTime.Valid {
		summary := formatClock(row.MorningSummaryTime)
		settings.MorningSummaryTime = &summary
	}
	return settings
}

func clock(hour, minute int) pgtype.Time {
	sinceMidnight := time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute
	return pgtype.Time{Microseconds: sinceMidnight.Microseconds(), Valid: true}
}

func formatClock(value pgtype.Time) string {
	return time.Time{}.Add(time.Duration(value.Microseconds) * time.Microsecond).Format(clockLayout)
}
