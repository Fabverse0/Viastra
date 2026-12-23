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
// Writing it also locks the user first. Until the transaction ends, no module can add
// a row for them, so what the other modules find empty stays empty.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	profile, _ := archive.ReadObject(in, archive.Table[exportedProfile]{
		Name: "profile", Nullable: []string{"archivedAt"},
	}, func(row *exportedProfile) error {
		if !validLocale(row.Locale) {
			return errInvalidLocale
		}
		zone, ok := loadTimeZone(row.TimeZone)
		if !ok {
			return errInvalidTimeZone
		}
		in.Zone = zone
		return nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := authdb.New(tx)
		if err := q.LockUser(ctx, userID); err != nil {
			return err
		}
		known, err := q.TimeZoneExists(ctx, profile.TimeZone)
		if err != nil {
			return err
		}
		if !known {
			in.Reject("profile", errInvalidTimeZone)
			return nil
		}
		_, err = q.UpdateProfile(ctx, authdb.UpdateProfileParams{
			ID:       userID,
			TimeZone: pgtype.Text{String: profile.TimeZone, Valid: true},
			Locale:   pgtype.Text{String: profile.Locale, Valid: true},
		})
		return err
	}
}

// HoldOffImport waits for an import of the user's data that is being written, and
// keeps one from starting until tx ends. Adding any row of a user does that too, but
// only after the row is in the unique indexes of its table. An import that adds the
// same key then waits for tx while tx waits for the import. So a transaction that adds
// a row whose key can also be in an export, such as a date, calls this first, unless
// it holds the lock of the areas, which an import takes as well.
func HoldOffImport(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) error {
	return authdb.New(tx).KeepUser(ctx, userID)
}
