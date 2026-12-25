package goals

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
)

// A Reference is what another module shows of a goal that its rows link to.
type Reference struct {
	ID         pgtype.UUID `json:"id"`
	Title      string      `json:"title"`
	Status     string      `json:"status"`
	ArchivedAt *time.Time  `json:"archivedAt"`
}

// Completed reports whether the goal is completed now.
func (r Reference) Completed() bool { return r.Status == "completed" }

// Cancelled reports whether the user gave the goal up.
func (r Reference) Cancelled() bool { return r.Status == "cancelled" }

// References returns the goals with these IDs, archived ones included. A goal that
// does not exist or belongs to someone else is missing from the result. db is the
// pool, or the transaction of the area lock when the status must not change.
func References(ctx context.Context, db goalsdb.DBTX, userID pgtype.UUID, ids []pgtype.UUID) (map[pgtype.UUID]Reference, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := goalsdb.New(db).ListGoalReferences(ctx, goalsdb.ListGoalReferencesParams{UserID: userID, Ids: ids})
	if err != nil {
		return nil, err
	}
	references := make(map[pgtype.UUID]Reference, len(rows))
	for _, row := range rows {
		references[row.ID] = Reference{
			ID: row.ID, Title: row.Title, Status: row.Status, ArchivedAt: timestamp(row.ArchivedAt),
		}
	}
	return references, nil
}

// AreaMilestoneIDs returns the milestones of every goal in an area, archived ones
// included.
func AreaMilestoneIDs(ctx context.Context, db goalsdb.DBTX, userID, areaID pgtype.UUID) ([]pgtype.UUID, error) {
	return goalsdb.New(db).ListAreaMilestoneIDs(ctx, goalsdb.ListAreaMilestoneIDsParams{UserID: userID, AreaID: areaID})
}
