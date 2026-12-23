package tasks

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
)

// A PlanTask is a task as it stands on one day.
type PlanTask struct {
	ID      pgtype.UUID `json:"id"`
	Title   string      `json:"title"`
	Status  string      `json:"status"`  // open, done or skipped.
	DueDate *string     `json:"dueDate"` // Null for a recurring task or one without a date.
}

// A DayPlan lists each task once: a focused task is only in Focus.
type DayPlan struct {
	Focus   []PlanTask
	Tasks   []PlanTask // Due or recurring that day, and still open.
	Overdue []PlanTask
}

// PlanDay is the user's day at an instant, by the rules of the day view. It
// writes nothing.
func (s *Service) PlanDay(ctx context.Context, user auth.User, at time.Time) (DayPlan, error) {
	loc, err := userLocation(user)
	if err != nil {
		return DayPlan{}, err
	}
	view, err := s.readDay(ctx, user.ID, day.Of(at, loc), true, loc)
	if err != nil {
		return DayPlan{}, err
	}
	return planFrom(view), nil
}

func planFrom(view dayResponse) DayPlan {
	plan := DayPlan{Focus: []PlanTask{}, Tasks: []PlanTask{}, Overdue: []PlanTask{}}
	// The status of each recurring task that occurs that day.
	occurrences := make(map[pgtype.UUID]string, len(view.Occurrences))
	for _, occurrence := range view.Occurrences {
		occurrences[occurrence.Task.ID] = occurrence.Status
	}
	focused := make(map[pgtype.UUID]bool, len(view.Focus))
	for _, task := range view.Focus {
		status := "open"
		switch {
		case task.CompletedAt != nil:
			status = "done"
		case occurrences[task.ID] != "":
			status = occurrences[task.ID]
		}
		focused[task.ID] = true
		plan.Focus = append(plan.Focus, planTask(task, status))
	}
	for _, task := range view.DueTasks {
		if task.CompletedAt == nil && !focused[task.ID] {
			plan.Tasks = append(plan.Tasks, planTask(task, "open"))
		}
	}
	for _, occurrence := range view.Occurrences {
		if occurrence.Status == "open" && !focused[occurrence.Task.ID] {
			plan.Tasks = append(plan.Tasks, planTask(occurrence.Task, "open"))
		}
	}
	for _, task := range view.OverdueTasks {
		if !focused[task.ID] {
			plan.Overdue = append(plan.Overdue, planTask(task, "open"))
		}
	}
	return plan
}

func planTask(task taskResponse, status string) PlanTask {
	return PlanTask{ID: task.ID, Title: task.Title, Status: status, DueDate: task.DueDate}
}
