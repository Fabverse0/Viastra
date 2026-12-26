package goals

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
)

// Places returns the area of every goal and of every milestone, archived ones included.
func Places(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) (goals, milestones map[pgtype.UUID]pgtype.UUID, err error) {
	q := goalsdb.New(tx)
	goalRows, err := q.ListGoalAreas(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	milestoneRows, err := q.ListMCPMilestoneAreas(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	goals = make(map[pgtype.UUID]pgtype.UUID, len(goalRows))
	for _, row := range goalRows {
		goals[row.ID] = row.AreaID
	}
	milestones = make(map[pgtype.UUID]pgtype.UUID, len(milestoneRows))
	for _, row := range milestoneRows {
		milestones[row.ID] = row.AreaID
	}
	return goals, milestones, nil
}

// An AmongQuery asks for unarchived goals out of a list.
type AmongQuery struct {
	IDs    []pgtype.UUID
	Status string      // Any when empty.
	Before pgtype.UUID // The last goal of the previous page, or null.
	Limit  int32
}

// ListAmong returns goals with their progress, the newest first. tx must be a
// snapshot, because progress is computed from several reads.
func (s *Service) ListAmong(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, query AmongQuery) ([]Goal, error) {
	rows, err := goalsdb.New(tx).ListGoalsAmong(ctx, goalsdb.ListGoalsAmongParams{
		UserID: userID, Ids: query.IDs, Status: pgtype.Text{String: query.Status, Valid: query.Status != ""},
		BeforeID: query.Before, MaxRows: query.Limit,
	})
	if err != nil {
		return nil, err
	}
	return s.withProgress(ctx, tx, userID, rows)
}

// Milestones returns the milestones of a goal in order, archived ones included. tx
// must be a snapshot.
func (s *Service) Milestones(ctx context.Context, tx pgx.Tx, userID, goalID pgtype.UUID) ([]Milestone, error) {
	rows, err := goalsdb.New(tx).ListMilestones(ctx, goalsdb.ListMilestonesParams{UserID: userID, GoalID: goalID})
	if err != nil {
		return nil, err
	}
	ids := make([]pgtype.UUID, 0, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
	}
	counts, err := s.taskCounts(ctx, tx, userID, ids)
	milestones := make([]Milestone, 0, len(rows))
	for _, row := range rows {
		milestones = append(milestones, milestoneFromRow(row, counts[row.ID]))
	}
	return milestones, err
}
