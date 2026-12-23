package auth

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth/authdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

// Import takes the time zone and the language of an exported profile. The account
// stays who it is, so the name, the address and the ID in the file are ignored.
//
// It also locks the user first. Until the transaction ends, no module can add a row
// for them, so what the other modules find empty stays empty.
func Import(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, in *archive.Reader) error {
	q := authdb.New(tx)
	if err := q.LockUser(ctx, userID); err != nil {
		return err
	}
	profile, ok := archive.ReadObject(in, archive.Table[exportedProfile]{
		Name: "profile", Nullable: []string{"archivedAt"},
	}, func(row *exportedProfile) error {
		if !validLocale(row.Locale) {
			return errInvalidLocale
		}
		return nil
	})
	if !ok {
		return nil
	}
	valid, err := validTimeZone(ctx, q, profile.TimeZone)
	if err != nil {
		return err
	}
	if !valid {
		in.Reject("profile", errInvalidTimeZone)
	}
	if !in.OK() {
		return nil
	}
	_, err = q.UpdateProfile(ctx, authdb.UpdateProfileParams{
		ID:       userID,
		TimeZone: pgtype.Text{String: profile.TimeZone, Valid: true},
		Locale:   pgtype.Text{String: profile.Locale, Valid: true},
	})
	return err
}
