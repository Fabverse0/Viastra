package links

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links/linksdb"
)

// MaxTargets is how many targets are kept of one item. An item with that many may link
// to more.
const MaxTargets = maxTargets

// An End is an item at one end of a link.
type End struct {
	Type string
	ID   pgtype.UUID
}

// All returns the targets of every item that links to something. A target may not exist.
func All(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) (map[End][]End, error) {
	rows, err := linksdb.New(tx).ListAllLinks(ctx, userID)
	targets := make(map[End][]End)
	for _, row := range rows {
		source := End{row.SourceType, row.SourceID}
		targets[source] = append(targets[source], End{row.TargetType, row.TargetID})
	}
	return targets, err
}
