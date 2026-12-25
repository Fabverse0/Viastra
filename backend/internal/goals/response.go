package goals

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
)

type Goal struct {
	ID             pgtype.UUID    `json:"id"`
	AreaID         pgtype.UUID    `json:"areaId"`
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	StartDate      string         `json:"startDate"`
	EndDate        string         `json:"endDate"`
	Status         string         `json:"status"`
	ProgressType   string         `json:"progressType"`
	ManualProgress int16          `json:"manualProgress"`
	TargetValue    pgtype.Numeric `json:"targetValue"`
	Unit           string         `json:"unit"`
	CurrentValue   pgtype.Numeric `json:"currentValue"`
	Progress       *int           `json:"progress"`
	LastProgressAt *time.Time     `json:"lastProgressAt"`
	CompletedAt    *time.Time     `json:"completedAt"`
	ArchivedAt     *time.Time     `json:"archivedAt"`
}

type goalDetail struct {
	Goal
	Milestones []Milestone `json:"milestones"`
}

type Milestone struct {
	ID          pgtype.UUID `json:"id"`
	GoalID      pgtype.UUID `json:"goalId"`
	Title       string      `json:"title"`
	DueDate     *string     `json:"dueDate"`
	Position    int32       `json:"position"`
	Celebrate   bool        `json:"celebrate"`
	Progress    int         `json:"progress"`
	CompletedAt *time.Time  `json:"completedAt"`
	ArchivedAt  *time.Time  `json:"archivedAt"`
}

func goalFromRow(row goalsdb.Goal, seen activity, target goalsdb.TargetProgressRow) Goal {
	goal := Goal{
		ID: row.ID, AreaID: row.AreaID, Title: row.Title, Description: row.Description,
		StartDate: row.StartDate.Time.Format(time.DateOnly), EndDate: row.EndDate.Time.Format(time.DateOnly),
		Status: row.Status, ProgressType: row.ProgressType, ManualProgress: row.ManualProgress,
		Progress:       calculateProgress(row.ProgressType, row.ManualProgress, seen.shares),
		LastProgressAt: timestamp(seen.lastProgressAt),
		CompletedAt:    timestamp(row.CompletedAt), ArchivedAt: timestamp(row.ArchivedAt),
	}
	if row.ProgressType == "target" {
		progress := int(target.Progress)
		goal.Progress = &progress
		goal.TargetValue = row.TargetValue
		goal.Unit = row.Unit
		goal.CurrentValue = target.CurrentValue
	}
	return goal
}

func milestoneFromRow(row goalsdb.Milestone, tasks TaskCounts) Milestone {
	milestone := Milestone{
		ID: row.ID, GoalID: row.GoalID, Title: row.Title, Position: row.Position, Celebrate: row.Celebrate,
		Progress:    milestoneShare(row.CompletedAt.Valid, tasks),
		CompletedAt: timestamp(row.CompletedAt), ArchivedAt: timestamp(row.ArchivedAt),
	}
	if row.DueDate.Valid {
		date := row.DueDate.Time.Format(time.DateOnly)
		milestone.DueDate = &date
	}
	return milestone
}

func timestamp(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	at := value.Time.UTC()
	return &at
}
