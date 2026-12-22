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

// Append writes an event in the same transaction as the action it describes.
func Append(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, event Event) error {
	var entityType string
	switch event.Type {
	case TaskCompleted, TaskReopened:
		entityType = "task"
	case MilestoneCompleted, MilestoneReopened:
		entityType = "milestone"
	case GoalCompleted, GoalReopened:
		entityType = "goal"
	case NoteCreated:
		entityType = "note"
	case AchievementCreated:
		entityType = "achievement"
	case WishlistFulfilled, WishlistUnfulfilled:
		entityType = "wishlist_item"
	case MoodRecorded, MoodCleared:
		entityType = "daily_log"
	default:
		return errors.New("invalid timeline event type")
	}
	return timelinedb.New(tx).AppendEvent(ctx, timelinedb.AppendEventParams{
		UserID: userID, EventType: string(event.Type), EntityType: entityType,
		EntityID: event.EntityID, EntityDate: event.EntityDate, Title: event.Title, Mood: event.Mood,
	})
}
