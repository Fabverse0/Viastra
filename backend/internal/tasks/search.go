package tasks

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
	"github.com/Fabverse0/viastra/backend/internal/search"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

// Search finds unarchived tasks by title and notes. It is a search.Source.
func (s *Service) Search(ctx context.Context, userID pgtype.UUID, query string, limit int32) ([]search.Result, error) {
	rows, err := tasksdb.New(s.pool).SearchTasks(ctx, tasksdb.SearchTasksParams{
		UserID: userID, Query: query, HeadlineOptions: fulltext.HeadlineOptions, MaxRows: limit,
	})
	results := make([]search.Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, search.Result{
			ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true}, Snippet: row.Snippet,
			Date: row.DueDate, Completed: row.Completed,
			TitleMatch: row.TitleMatch, Rank: row.Rank, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return results, err
}
