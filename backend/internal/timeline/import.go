package timeline

import (
	"cmp"
	"context"
	jsonv2 "encoding/json/v2"
	"math"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/timeline/timelinedb"
)

// Longer than every title that a module accepts.
const maxTitleRunes = 200

// Import writes the events of an export to an account without any. It adds none of
// its own. Everything an event can be about must have been imported before.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	orders := map[int64]bool{}
	events := archive.Read(in, archive.Table[exportedEvent]{
		Name: "timelineEvents", Kind: "event", Nullable: []string{"entityDate"},
	}, func(row *exportedEvent) (event exportedEvent, err error) {
		entityType := entityTypeOf(EventType(row.EventType))
		if entityType == "" {
			return event, archive.Invalid("eventType")
		}
		if row.EntityType != entityType {
			return event, archive.Invalid("entityType")
		}
		if row.Source != sourceOf(EventType(row.EventType)) {
			return event, archive.Invalid("source")
		}
		if row.EventOrder.Int64 < 1 || orders[row.EventOrder.Int64] {
			return event, archive.Invalid("eventOrder")
		}
		orders[row.EventOrder.Int64] = true
		switch entityType {
		case "daily_log", EntityRepo, EntityCodingDay:
			if !row.EntityDate.Valid {
				return event, archive.Invalid("entityDate")
			}
		case "goal", "milestone", "note", "wishlist_item":
			if row.EntityDate.Valid {
				return event, archive.Invalid("entityDate")
			}
		}
		if !validPayload(EventType(row.EventType), row.Payload) {
			return event, archive.Invalid("payload")
		}
		if _, err := in.Refer("entityId", entityType, &row.EntityID); err != nil {
			return event, err
		}
		row.ID = in.ID(row.ID)
		return *row, nil
	})
	// The latest event of an item tells its state. The database numbers the events
	// again, in the order in which they are written.
	slices.SortFunc(events, func(a, b exportedEvent) int { return cmp.Compare(a.EventOrder.Int64, b.EventOrder.Int64) })
	rows := make([]timelinedb.RestoreEventsParams, 0, len(events))
	for _, event := range events {
		rows = append(rows, timelinedb.RestoreEventsParams{
			ID: event.ID, UserID: userID, OccurredAt: event.OccurredAt, EventType: event.EventType, Source: event.Source,
			EntityType: event.EntityType, EntityID: event.EntityID, EntityDate: event.EntityDate, Payload: event.Payload, CreatedAt: event.CreatedAt,
		})
	}
	return func(ctx context.Context, tx pgx.Tx) error {
		q := timelinedb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		_, err = q.RestoreEvents(ctx, rows)
		return err
	}
}

// validPayload accepts what AppendEvent writes for the event.
func validPayload(event EventType, raw []byte) bool {
	strict := jsonv2.RejectUnknownMembers(true)
	if sourceOf(event) != sourceApp {
		return validDailyPayload(event, raw)
	}
	if event != MoodRecorded && event != MoodCleared {
		var payload struct {
			Title request.Field[string] `json:"title"`
		}
		err := jsonv2.Unmarshal(raw, &payload, strict)
		_, ok := request.SingleLine(payload.Title.Value, maxTitleRunes)
		return err == nil && ok
	}
	var payload struct {
		Mood request.Nullable[int16] `json:"mood"`
	}
	if err := jsonv2.Unmarshal(raw, &payload, strict); err != nil || !payload.Mood.Set {
		return false
	}
	mood := payload.Mood.Value
	if event == MoodCleared {
		return mood == nil
	}
	return mood != nil && *mood >= 1 && *mood <= 5
}

// validDailyPayload accepts what AppendDays writes for the event.
func validDailyPayload(event EventType, raw []byte) bool {
	strict := jsonv2.RejectUnknownMembers(true)
	switch event {
	case CommitsRecorded:
		var payload struct {
			Title   request.Field[string] `json:"title"`
			Commits request.Field[int]    `json:"commits"`
		}
		err := jsonv2.Unmarshal(raw, &payload, strict)
		_, ok := request.SingleLine(payload.Title.Value, maxTitleRunes)
		return err == nil && ok && payload.Commits.Value > 0 && payload.Commits.Value <= math.MaxInt32
	case CodingRecorded:
		var payload struct {
			Seconds  request.Field[int]      `json:"seconds"`
			Projects request.Field[[]string] `json:"projects"`
		}
		err := jsonv2.Unmarshal(raw, &payload, strict)
		return err == nil && payload.Seconds.Value > 0 && payload.Seconds.Value <= math.MaxInt32 &&
			payload.Projects.Set && len(payload.Projects.Value) <= MaxProjects &&
			!slices.ContainsFunc(payload.Projects.Value, func(name string) bool {
				_, ok := request.SingleLine(name, maxTitleRunes)
				return !ok
			})
	default:
		var payload struct{}
		return raw != nil && raw[0] == '{' && jsonv2.Unmarshal(raw, &payload, strict) == nil
	}
}
