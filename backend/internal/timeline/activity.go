package timeline

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/timeline/timelinedb"
)

const activityTitleLimit = 20

type CompletedItem struct {
	ID    pgtype.UUID `json:"id"`
	Title string      `json:"title"`
}

type ActivitySummary struct {
	TasksCompleted      int64           `json:"tasksCompleted"`
	MilestonesCompleted int64           `json:"milestonesCompleted"`
	GoalsCompleted      int64           `json:"goalsCompleted"`
	NotesCreated        int64           `json:"notesCreated"`
	CompletedGoals      []CompletedItem `json:"completedGoals"`
	CompletedMilestones []CompletedItem `json:"completedMilestones"`
}

// SummarizeActivity counts events in [from, until) that still represent the
// latest state. Only the title lists are capped, in reverse timeline order.
func (s *Service) SummarizeActivity(ctx context.Context, userID pgtype.UUID, from, until time.Time) (ActivitySummary, error) {
	row, err := s.queries.SummarizeActivity(ctx, timelinedb.SummarizeActivityParams{
		UserID: userID, TitleLimit: activityTitleLimit,
		FromAt:  pgtype.Timestamptz{Time: from, Valid: true},
		UntilAt: pgtype.Timestamptz{Time: until, Valid: true},
	})
	if err != nil {
		return ActivitySummary{}, err
	}
	summary := ActivitySummary{
		TasksCompleted: row.TasksCompleted, MilestonesCompleted: row.MilestonesCompleted,
		GoalsCompleted: row.GoalsCompleted, NotesCreated: row.NotesCreated,
	}
	if err := json.Unmarshal(row.CompletedGoals, &summary.CompletedGoals); err != nil {
		return ActivitySummary{}, fmt.Errorf("decode completed goals: %w", err)
	}
	if err := json.Unmarshal(row.CompletedMilestones, &summary.CompletedMilestones); err != nil {
		return ActivitySummary{}, fmt.Errorf("decode completed milestones: %w", err)
	}
	return summary, nil
}

// CountCompletedTasks counts like SummarizeActivity, separately for each range
// from one boundary up to the next. It needs at least two ascending boundaries.
func (s *Service) CountCompletedTasks(ctx context.Context, userID pgtype.UUID, boundaries []time.Time) ([]int64, error) {
	bounds := make([]pgtype.Timestamptz, len(boundaries))
	for i, at := range boundaries {
		bounds[i] = pgtype.Timestamptz{Time: at, Valid: true}
	}
	rows, err := s.queries.CountCompletedTasks(ctx, timelinedb.CountCompletedTasksParams{
		UserID: userID, Boundaries: bounds, FromAt: bounds[0], UntilAt: bounds[len(bounds)-1],
	})
	if err != nil {
		return nil, err
	}
	counts := make([]int64, len(bounds)-1)
	for _, row := range rows {
		counts[row.Bucket-1] = row.Total
	}
	return counts, nil
}
