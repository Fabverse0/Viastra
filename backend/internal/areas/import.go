package areas

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/areas/areasdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

// Import writes the areas of an export to an account that has none of its own. The
// default areas do not count while nobody has touched them, because opening the list
// of areas is enough to get them.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	active := map[string]bool{}
	rows := archive.Read(in, archive.Table[exportedArea]{
		Name: "areas", Kind: "area", Nullable: []string{"archivedAt"},
	}, func(row *exportedArea) (stored areasdb.RestoreAreasParams, err error) {
		if row.Name, err = validateDetails(row.Name, row.Color, row.Icon); err != nil {
			return stored, err
		}
		if !archive.ValidPosition(row.Position) {
			return stored, archive.Invalid("position")
		}
		if !row.ArchivedAt.Valid {
			name := strings.ToLower(row.Name)
			if active[name] {
				return stored, errNameTaken
			}
			active[name] = true
		}
		in.Remember("area", row.ID, archive.Facts{Archived: row.ArchivedAt.Valid})
		row.ID, row.UserID = in.ID(row.ID), userID
		return areasdb.RestoreAreasParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := areasdb.New(tx)
		current, err := q.ListAll(ctx, userID)
		if err != nil {
			return err
		}
		if len(current) > 0 {
			if !untouchedDefaults(current) {
				return archive.ErrNotEmpty
			}
			if err := q.DeleteAreas(ctx, userID); err != nil {
				// A goal, a task or a vision item uses one of them.
				if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23503" {
					return archive.ErrNotEmpty
				}
				return err
			}
		}
		_, err = q.RestoreAreas(ctx, rows)
		return err
	}
}

func untouchedDefaults(rows []areasdb.Area) bool {
	if len(rows) != len(defaults) {
		return false
	}
	for i, row := range rows {
		want := defaults[i]
		if row.Name != want.id && row.Name != want.en || row.Color != want.color || row.Icon != want.icon ||
			row.Position != int32(i)+1 || row.ArchivedAt.Valid || !row.UpdatedAt.Time.Equal(row.CreatedAt.Time) {
			return false
		}
	}
	return true
}
