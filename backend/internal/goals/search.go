package goals

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
	"github.com/Fabverse0/viastra/backend/internal/search"
)

// Search finds unarchived goals by title and description. It is a search.Source.
func (s *Service) Search(ctx context.Context, userID pgtype.UUID, query string, limit int32) ([]search.Result, error) {
	rows, err := goalsdb.New(s.pool).SearchGoals(ctx, goalsdb.SearchGoalsParams{
		UserID: userID, Query: query, HeadlineOptions: fulltext.HeadlineOptions, MaxRows: limit,
	})
	results := make([]search.Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, search.Result{
			ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true}, Snippet: row.Snippet, Completed: row.Completed,
			TitleMatch: row.TitleMatch, Rank: row.Rank, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return results, err
}

// SearchMilestones finds unarchived milestones of unarchived goals by title. It
// is a search.Source.
func (s *Service) SearchMilestones(ctx context.Context, userID pgtype.UUID, query string, limit int32) ([]search.Result, error) {
	rows, err := goalsdb.New(s.pool).SearchMilestones(ctx, goalsdb.SearchMilestonesParams{
		UserID: userID, Query: query, MaxRows: limit,
	})
	results := make([]search.Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, search.Result{
			ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true},
			Date: row.DueDate, GoalID: row.GoalID, Completed: row.Completed,
			TitleMatch: true, Rank: row.Rank, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return results, err
}
