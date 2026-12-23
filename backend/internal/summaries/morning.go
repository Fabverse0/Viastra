package summaries

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/i18n"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

// How far ahead a goal's end date counts as close.
const goalHorizonDays = 14

// Morning summarizes the user's day at an instant. Only the user's ID, time zone
// and locale are used, so a job can call it without a session.
func (s *Service) Morning(ctx context.Context, user auth.User, at time.Time) (Morning, error) {
	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		return Morning{}, fmt.Errorf("load time zone: %w", err)
	}
	date := day.Of(at, loc)
	plan, err := s.tasks.PlanDay(ctx, user, at)
	if err != nil {
		return Morning{}, fmt.Errorf("plan day: %w", err)
	}
	due, err := s.dueGoals(ctx, user, date)
	if err != nil {
		return Morning{}, fmt.Errorf("list due goals: %w", err)
	}
	pending, err := s.inbox.CountPending(ctx, user.ID)
	if err != nil {
		return Morning{}, fmt.Errorf("count inbox: %w", err)
	}
	affirmation, err := s.affirmations.PeekAffirmation(ctx, user, at)
	if err != nil {
		return Morning{}, fmt.Errorf("read affirmation: %w", err)
	}
	data := MorningData{
		Date: date.Format(time.DateOnly), Focus: plan.Focus, Tasks: plan.Tasks, Overdue: plan.Overdue,
		Goals: due, InboxPending: pending, Affirmation: affirmation,
	}
	empty := len(data.Focus)+len(data.Tasks)+len(data.Overdue)+len(data.Goals) == 0 &&
		data.InboxPending == 0 && data.Affirmation == nil
	return Morning{Empty: empty, Message: morningMessage(user.Locale, date, data), Data: data}, nil
}

func (s *Service) dueGoals(ctx context.Context, user auth.User, today time.Time) ([]DueGoal, error) {
	horizon := today.AddDate(0, 0, goalHorizonDays)
	overlapping, err := s.goals.ListOverlapping(ctx, user.ID, today, horizon)
	if err != nil {
		return nil, err
	}
	due := []DueGoal{}
	last := horizon.Format(time.DateOnly)
	for _, goal := range overlapping.Goals {
		if goal.Status == "active" && goal.EndDate <= last {
			due = append(due, DueGoal{ID: goal.ID, Title: goal.Title, EndDate: goal.EndDate, Progress: goal.Progress})
		}
	}
	slices.SortStableFunc(due, func(a, b DueGoal) int { return cmp.Compare(a.EndDate, b.EndDate) })
	return due, nil
}

func morningMessage(locale string, date time.Time, data MorningData) Message {
	var sections []string
	add := func(header string, items []string, bullet func(int) string) {
		if len(items) > 0 {
			sections = append(sections, section(locale, header, items, int64(len(items)), bullet))
		}
	}

	switch {
	case len(data.Focus) > 0:
		add(messages.FocusHeader.In(locale), focusLines(locale, data.Focus), number)
	case len(data.Tasks)+len(data.Overdue) > 0:
		sections = append(sections, messages.NoFocus.In(locale))
	default:
		sections = append(sections, messages.NoTasks.In(locale))
	}

	header := messages.TasksHeader
	if len(data.Focus) > 0 {
		header = messages.OtherTasksHeader
	}
	list := make([]string, 0, len(data.Tasks))
	for _, task := range data.Tasks {
		list = append(list, item(locale, task.Title))
	}
	add(header.In(locale, len(list)), list, dot)

	overdue := make([]string, 0, len(data.Overdue))
	for _, task := range data.Overdue {
		line := item(locale, task.Title)
		if task.DueDate != nil {
			line += " " + messages.SinceMark.In(locale, shortDate(locale, *task.DueDate))
		}
		overdue = append(overdue, line)
	}
	add(messages.OverdueHeader.In(locale, len(overdue)), overdue, dot)

	goalLines := make([]string, 0, len(data.Goals))
	for _, goal := range data.Goals {
		line := item(locale, goal.Title) + ": " + shortDate(locale, goal.EndDate)
		if goal.Progress != nil {
			line += fmt.Sprintf(", %d%%", *goal.Progress)
		}
		goalLines = append(goalLines, line)
	}
	add(messages.GoalsHeader.In(locale), goalLines, dot)

	if data.InboxPending > 0 {
		sections = append(sections, messages.InboxPending.In(locale, data.InboxPending))
	}
	if affirmation := affirmationLine(data); affirmation != "" {
		sections = append(sections, messages.AffirmationHeader.In(locale)+"\n"+affirmation)
	}

	title := messages.MorningTitle.In(locale, i18n.Date(locale, date))
	return compose(title, sections, morningShort(locale, data))
}

func focusLines(locale string, focus []tasks.PlanTask) []string {
	lines := make([]string, 0, len(focus))
	for _, task := range focus {
		line := item(locale, task.Title)
		switch task.Status {
		case "done":
			line += " " + messages.DoneMark.In(locale)
		case "skipped":
			line += " " + messages.SkippedMark.In(locale)
		}
		lines = append(lines, line)
	}
	return lines
}

// affirmationLine is empty when there is nothing to show.
func affirmationLine(data MorningData) string {
	if data.Affirmation == nil {
		return ""
	}
	return truncate(clean(data.Affirmation.Content), maxAffirmationUnits)
}

func morningShort(locale string, data MorningData) string {
	var counts []string
	count := func(n int, one, other i18n.Text) {
		if n > 0 {
			counts = append(counts, i18n.Count(locale, n, one, other))
		}
	}
	count(len(data.Focus), messages.FocusOne, messages.FocusOther)
	if len(data.Focus) > 0 {
		count(len(data.Tasks), messages.OtherTaskOne, messages.OtherTaskOther)
	} else {
		count(len(data.Tasks), messages.TaskOne, messages.TaskOther)
	}
	count(len(data.Overdue), messages.OverdueCount, messages.OverdueCount)

	if len(counts) > 0 {
		short := messages.Today.In(locale, strings.Join(counts, ", "))
		for _, task := range data.Focus {
			if task.Status == "open" {
				return short + " " + messages.FirstFocus.In(locale, item(locale, task.Title))
			}
		}
		return short
	}
	affirmation := affirmationLine(data)
	switch {
	case len(data.Goals) > 0:
		goal := data.Goals[0]
		return messages.NoTasks.In(locale) + " " + messages.NextGoal.In(locale, item(locale, goal.Title), shortDate(locale, goal.EndDate))
	case data.InboxPending > 0:
		return messages.NoTasks.In(locale) + " " + messages.InboxPending.In(locale, data.InboxPending)
	case affirmation != "":
		return affirmation
	}
	return messages.NoTasks.In(locale)
}

// shortDate formats a stored date, which is always well formed.
func shortDate(locale, value string) string {
	date, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return value
	}
	return i18n.ShortDate(locale, date)
}
