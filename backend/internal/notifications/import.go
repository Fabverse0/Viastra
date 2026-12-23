package notifications

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/notifications/notificationsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

// Import replaces the user's settings. They do not count as data, because opening an
// account and choosing a language or quiet hours is no reason to refuse a restore.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	settings, ok := archive.ReadObject(in, archive.Table[exportedSettings]{
		Name:     "notificationSettings",
		Nullable: []string{"notificationSettings", "quietStart", "quietEnd", "morningSummaryTime"},
	}, func(row *exportedSettings) error {
		if row.QuietStart.Valid != row.QuietEnd.Valid || row.QuietStart.Valid && row.QuietStart == row.QuietEnd {
			return errInvalidQuietHours
		}
		return nil
	})
	settings.UserID = userID
	return func(ctx context.Context, tx pgx.Tx) error {
		q := notificationsdb.New(tx)
		if err := q.DeleteSettings(ctx, userID); err != nil || !ok {
			return err
		}
		return q.RestoreSettings(ctx, notificationsdb.RestoreSettingsParams(settings))
	}
}
