package notifications

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/notifications/notificationsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedSettings struct {
	UserID             pgtype.UUID        `json:"-"`
	QuietStart         pgtype.Time        `json:"quietStart"`
	QuietEnd           pgtype.Time        `json:"quietEnd"`
	CheckInTime        pgtype.Time        `json:"checkInTime"`
	MorningSummaryTime pgtype.Time        `json:"morningSummaryTime"`
	TelegramEnabled    bool               `json:"telegramEnabled"`
	WebPushEnabled     bool               `json:"webPushEnabled"`
	CreatedAt          pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt          pgtype.Timestamptz `json:"updatedAt"`
}

// Export writes the user's settings, or null when they never changed any.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	row, err := notificationsdb.New(tx).GetSettings(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return out.Value("notificationSettings", nil)
	}
	if err != nil {
		return err
	}
	return out.Value("notificationSettings", exportedSettings(row))
}
