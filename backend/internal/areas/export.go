package areas

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/areas/areasdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedArea struct {
	ID         pgtype.UUID        `json:"id"`
	UserID     pgtype.UUID        `json:"-"`
	Name       string             `json:"name"`
	Color      string             `json:"color"`
	Icon       string             `json:"icon"`
	Position   int32              `json:"position"`
	CreatedAt  pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt  pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt pgtype.Timestamptz `json:"archivedAt"`
}

// Export writes the user's areas. In Markdown they only appear as names.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	rows, err := areasdb.New(tx).ExportAreas(ctx, userID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		out.Remember(row.ID, "", row.Name)
	}
	return archive.Rows(out, "areas", rows, func(row areasdb.Area) exportedArea { return exportedArea(row) })
}
