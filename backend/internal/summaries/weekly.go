package summaries

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/i18n"
	"github.com/Fabverse0/viastra/backend/internal/reviews"
)

// The short form names at most this many numbers.
const maxShortCounts = 3

// Weekly summarizes the week that had ended at an instant, with the numbers of
// that week's review.
func (s *Service) Weekly(ctx context.Context, user auth.User, at time.Time) (Weekly, error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return Weekly{}, fmt.Errorf("load time zone: %w", err)
	}
	// Seven days before the current day is always inside the finished week.
	review, err := s.reviews.ReadWeek(ctx, user, day.Of(at, loc).AddDate(0, 0, -7), at)
	if err != nil {
		return Weekly{}, fmt.Errorf("read weekly review: %w", err)
	}
	data := WeeklyData{
		PeriodStart: review.PeriodStart, PeriodEnd: review.PeriodEnd,
		ReviewCompleted: review.CompletedAt != nil, Summary: review.Summary,
	}
	done := weeklyCounts(user.Locale, data.Summary)
	return Weekly{Empty: len(done) == 0, Message: weeklyMessage(user.Locale, data, done), Data: data}, nil
}

// weeklyMessage takes what weeklyCounts returned.
func weeklyMessage(locale string, data WeeklyData, done []string) Message {
	summary := data.Summary
	activity := summary.Activity
	var sections []string
	add := func(header i18n.Text, titles []string, total int64) {
		if total > 0 {
			sections = append(sections, section(locale, header.In(locale, total), titles, total, dot))
		}
	}

	if len(done) == 0 {
		sections = append(sections, messages.NoActivity.In(locale))
	} else {
		var numbers []string
		if activity.TasksCompleted > 0 {
			numbers = append(numbers, messages.TasksDone.In(locale, activity.TasksCompleted))
		}
		if score := summary.Consistency; score.Percent != nil {
			numbers = append(numbers, messages.Consistency.In(locale, score.Done, score.Scheduled, *score.Percent))
		}
		if mood := summary.Mood; mood.Average != nil {
			numbers = append(numbers, messages.MoodLogged.In(locale, mood.DaysRecorded, i18n.Decimal(locale, *mood.Average)))
		}
		if activity.NotesCreated > 0 {
			numbers = append(numbers, messages.NewNotes.In(locale, activity.NotesCreated))
		}
		if len(numbers) > 0 {
			sections = append(sections, strings.Join(numbers, "\n"))
		}
	}

	var goalsDone, milestonesDone, achieved, wishes, progress []string
	for _, goal := range activity.CompletedGoals {
		goalsDone = append(goalsDone, item(locale, goal.Title))
	}
	for _, milestone := range activity.CompletedMilestones {
		milestonesDone = append(milestonesDone, item(locale, milestone.Title))
	}
	for _, achievement := range summary.Achievements.Items {
		if achievement.Manual {
			achieved = append(achieved, item(locale, achievement.Title))
		}
	}
	for _, wish := range summary.FulfilledWishes.Items {
		wishes = append(wishes, item(locale, wish.Title))
	}
	// Past progress is not stored, so this is where the goals stand now.
	for _, area := range summary.Areas {
		for _, goal := range area.Goals {
			if goal.Status == "active" && goal.Progress != nil {
				progress = append(progress, fmt.Sprintf("%s: %d%%", item(locale, goal.Title), *goal.Progress))
			}
		}
	}
	add(messages.GoalsDone, goalsDone, activity.GoalsCompleted)
	add(messages.MilestonesDone, milestonesDone, activity.MilestonesCompleted)
	add(messages.Achievements, achieved, summary.Achievements.ManualCount)
	add(messages.Wishes, wishes, summary.FulfilledWishes.Count)
	if len(progress) > 0 {
		sections = append(sections, section(locale, messages.GoalProgress.In(locale), progress, int64(len(progress)), dot))
	}

	review := messages.ReviewPending
	if data.ReviewCompleted {
		review = messages.ReviewDone
	}
	sections = append(sections, review.In(locale))

	title := messages.WeeklyTitle.In(locale, shortDate(locale, data.PeriodStart), shortDate(locale, data.PeriodEnd))
	return compose(title, sections, weeklyShort(locale, data, done))
}

// weeklyCounts lists what was recorded, the most telling first. It is empty for a
// week with nothing to report. What was only scheduled and the goals that are open
// do not count. The achievement of a completed goal or milestone is left out,
// because that goal or milestone is already in the list.
func weeklyCounts(locale string, summary reviews.Summary) []string {
	activity := summary.Activity
	var counts []string
	count := func(n int64, one, other i18n.Text) {
		if n > 0 {
			counts = append(counts, i18n.Count(locale, int(n), one, other))
		}
	}
	count(activity.TasksCompleted, messages.TasksDoneOne, messages.TasksDoneOther)
	count(activity.MilestonesCompleted, messages.MilestonesDoneOne, messages.MilestonesDoneOther)
	count(activity.GoalsCompleted, messages.GoalsDoneOne, messages.GoalsDoneOther)
	count(summary.Achievements.ManualCount, messages.AchievementOne, messages.AchievementOther)
	count(summary.FulfilledWishes.Count, messages.WishOne, messages.WishOther)
	count(summary.Mood.DaysRecorded, messages.MoodDayOne, messages.MoodDayOther)
	count(activity.NotesCreated, messages.NoteOne, messages.NoteOther)
	// Usually part of the completed tasks. A day that was checked off in a later
	// week is not.
	if score := summary.Consistency; len(counts) == 0 && score.Done > 0 {
		counts = append(counts, messages.RecurringDone.In(locale, score.Done, score.Scheduled))
	}
	return counts
}

func weeklyShort(locale string, data WeeklyData, done []string) string {
	sentences := []string{messages.NoActivity.In(locale)}
	if len(done) > 0 {
		sentences[0] = messages.LastWeek.In(locale, strings.Join(done[:min(len(done), maxShortCounts)], ", "))
	}
	if !data.ReviewCompleted {
		sentences = append(sentences, messages.ReviewWaiting.In(locale))
	}
	return strings.Join(sentences, " ")
}
