package areas

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/areas/areasdb"
)

// NamesInTx is Service.Names in the caller's transaction.
func NamesInTx(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) (map[pgtype.UUID]string, error) {
	rows, err := areasdb.New(tx).ListNames(ctx, userID)
	names := make(map[pgtype.UUID]string, len(rows))
	for _, row := range rows {
		names[row.ID] = row.Name
	}
	return names, err
}
