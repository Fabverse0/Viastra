package tasks

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

// A Place tells what a task belongs to: an area, a milestone, or neither.
type Place struct {
	ID          pgtype.UUID
	AreaID      pgtype.UUID
	MilestoneID pgtype.UUID
	Title       string
}

// Places returns the place of every task, archived ones included.
func Places(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) ([]Place, error) {
	rows, err := tasksdb.New(tx).ListTaskPlaces(ctx, userID)
	places := make([]Place, 0, len(rows))
	for _, row := range rows {
		places = append(places, Place(row))
	}
	return places, err
}
