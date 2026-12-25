package goals

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/links"
)

// LookUp describes goals that a link leads to. It is a links.Lookup.
func (s *Service) LookUp(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) ([]links.Item, error) {
	goals, err := References(ctx, s.pool, userID, ids)
	items := make([]links.Item, 0, len(goals))
	for _, goal := range goals {
		items = append(items, links.Item{
			ID: goal.ID, Title: pgtype.Text{String: goal.Title, Valid: true}, Archived: goal.ArchivedAt != nil,
		})
	}
	return items, err
}

// MilestoneGoals returns the goal of each of these milestones. One that does not
// exist or belongs to someone else is missing from the result.
func (s *Service) MilestoneGoals(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) (map[pgtype.UUID]pgtype.UUID, error) {
	rows, err := goalsdb.New(s.pool).LookUpMilestones(ctx, goalsdb.LookUpMilestonesParams{UserID: userID, Ids: ids})
	goals := make(map[pgtype.UUID]pgtype.UUID, len(rows))
	for _, row := range rows {
		goals[row.ID] = row.GoalID
	}
	return goals, err
}

// LookUpMilestones describes milestones that a link leads to. It is a links.Lookup.
func (s *Service) LookUpMilestones(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) ([]links.Item, error) {
	rows, err := goalsdb.New(s.pool).LookUpMilestones(ctx, goalsdb.LookUpMilestonesParams{UserID: userID, Ids: ids})
	items := make([]links.Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, links.Item{ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true}, Archived: row.Archived, GoalID: row.GoalID})
	}
	return items, err
}
