package reviews

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

type areaReader interface {
	ListActive(context.Context, pgtype.UUID) ([]areas.Area, error)
	Names(context.Context, pgtype.UUID) (map[pgtype.UUID]string, error)
}

type goalReader interface {
	ListOpen(context.Context, pgtype.UUID, []pgtype.UUID) ([]goals.Goal, error)
	ListOverlapping(context.Context, pgtype.UUID, time.Time, time.Time) (goals.PeriodGoals, error)
	ListStarting(context.Context, pgtype.UUID, time.Time, time.Time) (goals.PeriodGoals, error)
}

type activityReader interface {
	SummarizeActivity(context.Context, pgtype.UUID, time.Time, time.Time) (timeline.ActivitySummary, error)
	CountCompletedTasks(context.Context, pgtype.UUID, []time.Time) ([]int64, error)
}

type moodReader interface {
	SummarizeMood(context.Context, pgtype.UUID, time.Time, time.Time) (dailylog.MoodSummary, error)
	SummarizeMoodByMonth(context.Context, pgtype.UUID, int) ([12]dailylog.MoodSummary, error)
}

type consistencyReader interface {
	SummarizeConsistency(ctx context.Context, userID pgtype.UUID, from, to, today time.Time, loc *time.Location) (tasks.ConsistencySummary, error)
	SummarizeConsistencyByMonth(ctx context.Context, userID pgtype.UUID, year int, today time.Time, loc *time.Location) (tasks.ConsistencySummary, [12]tasks.ConsistencySummary, error)
}

type achievementReader interface {
	SummarizePeriod(context.Context, pgtype.UUID, time.Time, time.Time) (achievements.PeriodSummary, error)
	CountByMonth(context.Context, pgtype.UUID, int) ([12]int64, error)
}

type wishReader interface {
	SummarizeFulfilled(ctx context.Context, userID pgtype.UUID, from, until time.Time, loc *time.Location) (manifesting.FulfilledSummary, error)
	CountFulfilled(context.Context, pgtype.UUID, []time.Time) ([]int64, error)
}

type Summary struct {
	Areas        []AreaSummary              `json:"areas"`
	Activity     timeline.ActivitySummary   `json:"activity"`
	Mood         dailylog.MoodSummary       `json:"mood"`
	Consistency  tasks.ConsistencySummary   `json:"consistency"` // Capped at today while the period runs.
	Achievements achievements.PeriodSummary `json:"achievements"`
	// Wishes that were fulfilled in the period and still are.
	FulfilledWishes manifesting.FulfilledSummary `json:"fulfilledWishes"`
	Year            *YearSummary                 `json:"year,omitempty"` // Yearly reviews only.
}

type AreaSummary struct {
	ID    pgtype.UUID   `json:"id"`
	Name  string        `json:"name"`
	Goals []GoalSummary `json:"goals"`
}

type GoalSummary struct {
	ID           pgtype.UUID `json:"id"`
	Title        string      `json:"title"`
	Status       string      `json:"status"`
	ProgressType string      `json:"progressType"`
	Progress     *int        `json:"progress"` // Current progress, even for an earlier period.
}

func (s *Service) summarize(ctx context.Context, userID pgtype.UUID, kind string, p period, today time.Time, loc *time.Location) (Summary, error) {
	areas, err := s.summarizeAreas(ctx, userID)
	if err != nil {
		return Summary{}, err
	}
	from, until := p.instants(loc)
	activity, err := s.timeline.SummarizeActivity(ctx, userID, from, until)
	if err != nil {
		return Summary{}, err
	}
	mood, err := s.dailylog.SummarizeMood(ctx, userID, p.start, p.end)
	if err != nil {
		return Summary{}, err
	}
	var year *YearSummary
	var consistency tasks.ConsistencySummary
	if kind == yearly {
		year, consistency, err = s.summarizeYear(ctx, userID, p, today, loc)
	} else {
		consistency, err = s.tasks.SummarizeConsistency(ctx, userID, p.start, p.end, today, loc)
	}
	if err != nil {
		return Summary{}, err
	}
	achieved, err := s.achievements.SummarizePeriod(ctx, userID, p.start, p.end)
	if err != nil {
		return Summary{}, err
	}
	wishes, err := s.wishes.SummarizeFulfilled(ctx, userID, from, until, loc)
	if err != nil {
		return Summary{}, err
	}
	return Summary{
		Areas: areas, Activity: activity, Mood: mood, Consistency: consistency, Achievements: achieved,
		FulfilledWishes: wishes, Year: year,
	}, nil
}

func (s *Service) summarizeAreas(ctx context.Context, userID pgtype.UUID) ([]AreaSummary, error) {
	active, err := s.areas.ListActive(ctx, userID)
	if err != nil {
		return nil, err
	}
	summary := make([]AreaSummary, 0, len(active))
	if len(active) == 0 {
		return summary, nil
	}
	ids := make([]pgtype.UUID, 0, len(active))
	for _, area := range active {
		ids = append(ids, area.ID)
	}
	open, err := s.goals.ListOpen(ctx, userID, ids)
	if err != nil {
		return nil, err
	}
	byArea := make(map[pgtype.UUID][]GoalSummary)
	for _, goal := range open {
		byArea[goal.AreaID] = append(byArea[goal.AreaID], goalSummary(goal))
	}
	for _, area := range active {
		if entries := byArea[area.ID]; len(entries) > 0 {
			summary = append(summary, AreaSummary{ID: area.ID, Name: area.Name, Goals: entries})
		}
	}
	return summary, nil
}

func goalSummary(goal goals.Goal) GoalSummary {
	return GoalSummary{
		ID: goal.ID, Title: goal.Title, Status: goal.Status, ProgressType: goal.ProgressType, Progress: goal.Progress,
	}
}
