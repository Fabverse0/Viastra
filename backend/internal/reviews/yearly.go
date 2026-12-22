package reviews

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

// A YearSummary is what only a yearly review shows.
type YearSummary struct {
	Goals     YearGoals      `json:"goals"`     // Goals whose period touches the year.
	NextGoals YearGoals      `json:"nextGoals"` // Goals that start in the year after.
	Months    []MonthSummary `json:"months"`    // Only the months that have started.
}

// YearGoals counts every unarchived goal, but Items may hold fewer than Count.
type YearGoals struct {
	Count         int64              `json:"count"`
	Statuses      goals.StatusCounts `json:"statuses"`
	ArchivedCount int64              `json:"archivedCount"` // Not in Count or Items.
	Items         []YearGoal         `json:"items"`
}

type YearGoal struct {
	GoalSummary
	AreaID      pgtype.UUID `json:"areaId"`
	AreaName    string      `json:"areaName"`
	StartDate   string      `json:"startDate"`
	EndDate     string      `json:"endDate"`
	CompletedAt *time.Time  `json:"completedAt"`
}

type MonthSummary struct {
	PeriodStart      string                   `json:"periodStart"`
	Mood             dailylog.MoodSummary     `json:"mood"`
	TasksCompleted   int64                    `json:"tasksCompleted"`
	AchievementCount int64                    `json:"achievementCount"`
	Consistency      tasks.ConsistencySummary `json:"consistency"`
}

// summarizeYear also returns the consistency of the whole year, which comes from
// the same read as the months.
func (s *Service) summarizeYear(ctx context.Context, userID pgtype.UUID, p period, today time.Time, loc *time.Location) (*YearSummary, tasks.ConsistencySummary, error) {
	var none tasks.ConsistencySummary
	overlapping, err := s.goals.ListOverlapping(ctx, userID, p.start, p.end)
	if err != nil {
		return nil, none, err
	}
	next, err := s.goals.ListStarting(ctx, userID, p.start.AddDate(1, 0, 0), p.end.AddDate(1, 0, 0))
	if err != nil {
		return nil, none, err
	}
	names, err := s.areaNames(ctx, userID)
	if err != nil {
		return nil, none, err
	}
	consistency, months, err := s.summarizeMonths(ctx, userID, p, today, loc)
	if err != nil {
		return nil, none, err
	}
	return &YearSummary{
		Goals: yearGoals(overlapping, names), NextGoals: yearGoals(next, names), Months: months,
	}, consistency, nil
}

// areaNames covers archived areas too, because old goals may still be in one.
func (s *Service) areaNames(ctx context.Context, userID pgtype.UUID) (map[pgtype.UUID]string, error) {
	active, err := s.areas.ListActive(ctx, userID)
	if err != nil {
		return nil, err
	}
	// The archived list never creates the default areas, so reading stays a read.
	archived, err := s.areas.List(ctx, userID, "", true)
	if err != nil {
		return nil, err
	}
	names := make(map[pgtype.UUID]string, len(active)+len(archived))
	for _, list := range [][]areas.Area{active, archived} {
		for _, area := range list {
			names[area.ID] = area.Name
		}
	}
	return names, nil
}

func yearGoals(found goals.PeriodGoals, areaNames map[pgtype.UUID]string) YearGoals {
	statuses := found.Statuses
	result := YearGoals{
		Count:    statuses.Active + statuses.Paused + statuses.Completed + statuses.Cancelled,
		Statuses: statuses, ArchivedCount: found.Archived,
		Items: make([]YearGoal, 0, len(found.Goals)),
	}
	for _, goal := range found.Goals {
		result.Items = append(result.Items, YearGoal{
			GoalSummary: goalSummary(goal), AreaID: goal.AreaID, AreaName: areaNames[goal.AreaID],
			StartDate: goal.StartDate, EndDate: goal.EndDate, CompletedAt: goal.CompletedAt,
		})
	}
	return result
}

func (s *Service) summarizeMonths(ctx context.Context, userID pgtype.UUID, p period, today time.Time, loc *time.Location) (tasks.ConsistencySummary, []MonthSummary, error) {
	var none tasks.ConsistencySummary
	year := p.start.Year()
	consistency, consistencies, err := s.tasks.SummarizeConsistencyByMonth(ctx, userID, year, today, loc)
	if err != nil {
		return none, nil, err
	}
	moods, err := s.dailylog.SummarizeMoodByMonth(ctx, userID, year)
	if err != nil {
		return none, nil, err
	}
	achieved, err := s.achievements.CountByMonth(ctx, userID, year)
	if err != nil {
		return none, nil, err
	}
	// The period has started, so there is at least one month and two boundaries.
	var starts, boundaries []time.Time
	for start := p.start; !start.After(p.end) && !start.After(today); start = start.AddDate(0, 1, 0) {
		from, _ := day.Range(start, loc)
		starts, boundaries = append(starts, start), append(boundaries, from)
	}
	until, _ := day.Range(starts[len(starts)-1].AddDate(0, 1, 0), loc)
	completed, err := s.timeline.CountCompletedTasks(ctx, userID, append(boundaries, until))
	if err != nil {
		return none, nil, err
	}
	months := make([]MonthSummary, len(starts))
	for i, start := range starts {
		months[i] = MonthSummary{
			PeriodStart: start.Format(time.DateOnly), Mood: moods[i], TasksCompleted: completed[i],
			AchievementCount: achieved[i], Consistency: consistencies[i],
		}
	}
	return consistency, months, nil
}
