package auth

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth/authdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedProfile struct {
	ID         pgtype.UUID        `json:"id"`
	Email      string             `json:"email"`
	Name       string             `json:"name"`
	TimeZone   string             `json:"timeZone"`
	Locale     string             `json:"locale"`
	CreatedAt  pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt  pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt pgtype.Timestamptz `json:"archivedAt"`
}

// Export writes the user's profile. Sessions and the Google id are credentials,
// not the user's own data, and stay out.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	row, err := authdb.New(tx).ExportProfile(ctx, userID)
	if err != nil {
		return err
	}
	return out.Value("profile", exportedProfile(row))
}
