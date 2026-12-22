package tasks

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

// LookUp describes tasks that a link leads to. It is a links.Lookup.
func (s *Service) LookUp(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) ([]links.Item, error) {
	rows, err := tasksdb.New(s.pool).LookUpTasks(ctx, tasksdb.LookUpTasksParams{UserID: userID, Ids: ids})
	items := make([]links.Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, links.Item{ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true}, Archived: row.Archived})
	}
	return items, err
}
