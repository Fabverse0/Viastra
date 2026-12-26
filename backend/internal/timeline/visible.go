package timeline

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/timeline/timelinedb"
)

// An AmongQuery asks for events of some types about some items.
type AmongQuery struct {
	Types       []EventType
	EntityIDs   []pgtype.UUID
	From, Until time.Time // Until is not included.
	Cursor      string    // Of the previous page, or empty.
	Limit       int
}

// A SeenEvent is an event that still represents the latest state.
type SeenEvent struct {
	Type       EventType
	OccurredAt time.Time
	EntityType string
	EntityID   pgtype.UUID
	EntityDate pgtype.Date
	Title      string // Empty for moods.
	Mood       *int16
}

// ErrInvalidCursor is returned for a cursor that no page gave out.
var ErrInvalidCursor error = errInvalidCursor

// ListAmong returns events, the newest first, and the cursor of the next page or an
// empty one.
func ListAmong(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, query AmongQuery) ([]SeenEvent, string, error) {
	after := position{occurredAt: pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true}, id: pgtype.UUID{Valid: true}}
	if query.Cursor != "" {
		var err error
		if after, err = decodeCursor(query.Cursor); err != nil {
			return nil, "", err
		}
	}
	rows, err := timelinedb.New(tx).ListEventsAmong(ctx, timelinedb.ListEventsAmongParams{
		UserID: userID, EventTypes: typeNames(query.Types), EntityIds: query.EntityIDs,
		FromAt: pgtype.Timestamptz{Time: query.From, Valid: true}, UntilAt: pgtype.Timestamptz{Time: query.Until, Valid: true},
		BeforeAt: after.occurredAt, BeforeID: after.id,
		MaxRows: int32(query.Limit) + 1, //nolint:gosec // The caller bounds it.
	})
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(rows) > query.Limit {
		rows = rows[:query.Limit]
		last := rows[len(rows)-1]
		next = encodeCursor(last.OccurredAt.Time, last.ID)
	}
	events := make([]SeenEvent, 0, len(rows))
	for _, row := range rows {
		var about payload
		if err := json.Unmarshal(row.Payload, &about); err != nil {
			return nil, "", fmt.Errorf("decode timeline payload: %w", err)
		}
		events = append(events, SeenEvent{
			Type: EventType(row.EventType), OccurredAt: row.OccurredAt.Time.UTC(), EntityType: row.EntityType,
			EntityID: row.EntityID, EntityDate: row.EntityDate, Title: about.Title, Mood: about.Mood,
		})
	}
	return events, next, nil
}

// CountAmong counts what ListAmong would return on all its pages, by type.
func CountAmong(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, query AmongQuery) (map[EventType]int64, error) {
	rows, err := timelinedb.New(tx).CountEventsAmong(ctx, timelinedb.CountEventsAmongParams{
		UserID: userID, EventTypes: typeNames(query.Types), EntityIds: query.EntityIDs,
		FromAt: pgtype.Timestamptz{Time: query.From, Valid: true}, UntilAt: pgtype.Timestamptz{Time: query.Until, Valid: true},
	})
	counts := make(map[EventType]int64, len(rows))
	for _, row := range rows {
		counts[EventType(row.EventType)] = row.Total
	}
	return counts, err
}

func typeNames(types []EventType) []string {
	names := make([]string, 0, len(types))
	for _, kind := range types {
		names = append(names, string(kind))
	}
	return names
}
