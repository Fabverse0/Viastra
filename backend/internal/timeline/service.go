package timeline

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/timeline/timelinedb"
)

type payload struct {
	Title string `json:"title,omitempty"`
	Mood  *int16 `json:"mood,omitempty"`
}

type Item struct {
	ID         pgtype.UUID `json:"id"`
	Type       string      `json:"type"`
	Source     string      `json:"source"`
	OccurredAt time.Time   `json:"occurredAt"`
	Day        string      `json:"day"`
	EntityType string      `json:"entityType"`
	EntityID   pgtype.UUID `json:"entityId"`
	EntityDate *string     `json:"entityDate"`
	payload
}

type Page struct {
	Items      []Item  `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

type Service struct {
	queries *timelinedb.Queries
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{queries: timelinedb.New(pool)}
}

func (s *Service) list(ctx context.Context, userID pgtype.UUID, timeZone string, query listQuery) (Page, error) {
	loc, err := time.LoadLocation(timeZone)
	if err != nil {
		return Page{}, fmt.Errorf("load time zone: %w", err)
	}
	params := timelinedb.ListEventsParams{
		UserID:   userID,
		FromAt:   pgtype.Timestamptz{InfinityModifier: pgtype.NegativeInfinity, Valid: true},
		UntilAt:  pgtype.Timestamptz{InfinityModifier: pgtype.Infinity, Valid: true},
		BeforeAt: query.after.occurredAt,
		BeforeID: query.after.id,
		MaxRows:  int32(query.limit) + 1, //nolint:gosec // At most maxLimit.
	}
	if query.from != nil {
		start, _ := day.Range(*query.from, loc)
		params.FromAt = pgtype.Timestamptz{Time: start, Valid: true}
	}
	if query.to != nil {
		_, end := day.Range(*query.to, loc)
		params.UntilAt = pgtype.Timestamptz{Time: end, Valid: true}
	}
	rows, err := s.queries.ListEvents(ctx, params)
	if err != nil {
		return Page{}, err
	}
	var page Page
	if len(rows) > query.limit {
		rows = rows[:query.limit]
		last := rows[len(rows)-1]
		next := encodeCursor(last.OccurredAt.Time, last.ID)
		page.NextCursor = &next
	}
	page.Items = make([]Item, 0, len(rows))
	for _, row := range rows {
		at := row.OccurredAt.Time.UTC()
		item := Item{
			ID: row.ID, Type: row.EventType, Source: row.Source, OccurredAt: at,
			Day: day.Of(at, loc).Format(time.DateOnly), EntityType: row.EntityType, EntityID: row.EntityID,
		}
		if row.EntityDate.Valid {
			date := row.EntityDate.Time.Format(time.DateOnly)
			item.EntityDate = &date
		}
		if err := json.Unmarshal(row.Payload, &item.payload); err != nil {
			return Page{}, fmt.Errorf("decode timeline payload: %w", err)
		}
		page.Items = append(page.Items, item)
	}
	return page, nil
}
