package inbox

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/inbox/inboxdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

// Import writes the inbox of an export to an account without any items. Everything an
// item can become must have been imported before.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	rows := archive.Read(in, archive.Table[exportedItem]{
		Name: "inboxItems", Kind: "inbox_item", Nullable: []string{"resultType", "resultId", "processedAt", "archivedAt"},
	}, func(row *exportedItem) (stored inboxdb.RestoreItemsParams, err error) {
		if row.Content, err = cleanContent(row.Content); err != nil {
			return stored, err
		}
		switch row.Source {
		case "app", "telegram", "mcp":
		default:
			return stored, archive.Invalid("source")
		}
		if row.ResultType.Valid != row.ResultID.Valid || row.ResultType.Valid != row.ProcessedAt.Valid {
			return stored, archive.Invalid("resultType")
		}
		switch row.ResultType.String {
		case "", TypeTask, TypeNote, TypeAchievement, TypeWishlistItem:
			if row.ResultType.Valid && row.ResultType.String == "" {
				return stored, errInvalidType
			}
		default:
			return stored, errInvalidType
		}
		if _, err := in.Refer("resultId", row.ResultType.String, &row.ResultID); err != nil {
			return stored, err
		}
		row.ID, row.UserID, row.Content = in.ID(row.ID), userID, in.Text(row.Content)
		return inboxdb.RestoreItemsParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := inboxdb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		_, err = q.RestoreItems(ctx, rows)
		return err
	}
}
