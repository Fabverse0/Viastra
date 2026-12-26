// Package timeline records and reads events from the user's activity.
package timeline

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/timeline/timelinedb"
)

type EventType string

const (
	TaskCompleted       EventType = "task.completed"
	TaskReopened        EventType = "task.reopened"
	MilestoneCompleted  EventType = "milestone.completed"
	MilestoneReopened   EventType = "milestone.reopened"
	GoalCompleted       EventType = "goal.completed"
	GoalReopened        EventType = "goal.reopened"
	NoteCreated         EventType = "note.created"
	AchievementCreated  EventType = "achievement.created"
	WishlistFulfilled   EventType = "wishlist.fulfilled"
	WishlistUnfulfilled EventType = "wishlist.unfulfilled"
	MoodRecorded        EventType = "mood.recorded"
	MoodCleared         EventType = "mood.cleared"
)

type Event struct {
	Type       EventType
	EntityID   pgtype.UUID
	EntityDate pgtype.Date
	Title      string
	Mood       pgtype.Int2
}

// entityTypeOf returns what an event is about. It is empty for an unknown event.
func entityTypeOf(event EventType) string {
	switch event {
	case TaskCompleted, TaskReopened:
		return "task"
	case MilestoneCompleted, MilestoneReopened:
		return "milestone"
	case GoalCompleted, GoalReopened:
		return "goal"
	case NoteCreated:
		return "note"
	case AchievementCreated:
		return "achievement"
	case WishlistFulfilled, WishlistUnfulfilled:
		return "wishlist_item"
	case MoodRecorded, MoodCleared:
		return "daily_log"
	case CommitsRecorded, CommitsCleared:
		return EntityRepo
	case CodingRecorded, CodingCleared:
		return EntityCodingDay
	default:
		return ""
	}
}

// Append writes an event in the same transaction as the action it describes.
func Append(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, event Event) error {
	entityType := entityTypeOf(event.Type)
	if entityType == "" || sourceOf(event.Type) != sourceApp {
		return errors.New("invalid timeline event type")
	}
	return timelinedb.New(tx).AppendEvent(ctx, timelinedb.AppendEventParams{
		UserID: userID, EventType: string(event.Type), EntityType: entityType,
		EntityID: event.EntityID, EntityDate: event.EntityDate, Title: event.Title, Mood: event.Mood,
	})
}
