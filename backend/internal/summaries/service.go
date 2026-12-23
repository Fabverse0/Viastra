// Package summaries puts together the morning and weekly summaries, as data and
// as plain text. It sends nothing, owns no table and writes nothing.
package summaries

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/reviews"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

// A Message is a summary as plain text, without Markdown or HTML. A sender must
// not let its channel read markup in it, because it quotes what the user wrote.
type Message struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	Short string `json:"short"` // One or two sentences, for a notification.
}

// Morning is one day's summary. Empty means there is nothing to report, so a
// sender may skip it.
type Morning struct {
	Empty bool `json:"empty"`
	Message
	Data MorningData `json:"data"`
}

type MorningData struct {
	Date    string           `json:"date"`
	Focus   []tasks.PlanTask `json:"focus"`
	Tasks   []tasks.PlanTask `json:"tasks"`
	Overdue []tasks.PlanTask `json:"overdue"`
	// Active goals that end within two weeks, the closest first.
	Goals        []DueGoal                `json:"goals"`
	InboxPending int64                    `json:"inboxPending"`
	Affirmation  *manifesting.Affirmation `json:"affirmation"`
}

type DueGoal struct {
	ID       pgtype.UUID `json:"id"`
	Title    string      `json:"title"`
	EndDate  string      `json:"endDate"`
	Progress *int        `json:"progress"`
}

// Weekly is the summary of the last finished week. Empty means nothing was
// recorded in that week.
type Weekly struct {
	Empty bool `json:"empty"`
	Message
	Data WeeklyData `json:"data"`
}

type WeeklyData struct {
	PeriodStart     string `json:"periodStart"`
	PeriodEnd       string `json:"periodEnd"`
	ReviewCompleted bool   `json:"reviewCompleted"`
	// The same summary the week's review shows.
	Summary reviews.Summary `json:"summary"`
}

type taskReader interface {
	PlanDay(context.Context, auth.User, time.Time) (tasks.DayPlan, error)
}

type goalReader interface {
	ListOverlapping(context.Context, pgtype.UUID, time.Time, time.Time) (goals.PeriodGoals, error)
}

type inboxReader interface {
	CountPending(context.Context, pgtype.UUID) (int64, error)
}

type affirmationReader interface {
	PeekAffirmation(context.Context, auth.User, time.Time) (*manifesting.Affirmation, error)
}

type reviewReader interface {
	ReadWeek(ctx context.Context, user auth.User, date, at time.Time) (reviews.Detail, error)
}

type Service struct {
	tasks        taskReader
	goals        goalReader
	inbox        inboxReader
	affirmations affirmationReader
	reviews      reviewReader
}

func NewService(tasks taskReader, goals goalReader, inbox inboxReader, affirmations affirmationReader, reviews reviewReader) *Service {
	return &Service{tasks: tasks, goals: goals, inbox: inbox, affirmations: affirmations, reviews: reviews}
}
