package goals

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
)

// A Deadline is the last day of a goal or the due date of a milestone.
type Deadline struct {
	ID        pgtype.UUID
	GoalID    pgtype.UUID // The goal itself, or the goal of the milestone.
	Milestone bool
	Title     string
	AreaID    pgtype.UUID
	Date      time.Time
	Done      bool
}

// Deadlines returns those of the goals and milestones in use between two dates, both
// included, the earliest first.
func Deadlines(ctx context.Context, db goalsdb.DBTX, userID pgtype.UUID, from, to time.Time) ([]Deadline, error) {
	rows, err := goalsdb.New(db).ListDeadlines(ctx, goalsdb.ListDeadlinesParams{UserID: userID, FromDate: pgDate(from), ToDate: pgDate(to)})
	deadlines := make([]Deadline, 0, len(rows))
	for _, row := range rows {
		deadlines = append(deadlines, Deadline{
			ID: row.ID, GoalID: row.GoalID, Milestone: row.IsMilestone, Title: row.Title,
			AreaID: row.AreaID, Date: row.DueDate.Time, Done: row.Done,
		})
	}
	return deadlines, err
}

// MilestoneAreas returns the area of each of these milestones, which is that of its goal.
func MilestoneAreas(ctx context.Context, db goalsdb.DBTX, userID pgtype.UUID, ids []pgtype.UUID) (map[pgtype.UUID]pgtype.UUID, error) {
	rows, err := goalsdb.New(db).ListMilestoneAreas(ctx, goalsdb.ListMilestoneAreasParams{UserID: userID, Ids: ids})
	areas := make(map[pgtype.UUID]pgtype.UUID, len(rows))
	for _, row := range rows {
		areas[row.ID] = row.AreaID
	}
	return areas, err
}
