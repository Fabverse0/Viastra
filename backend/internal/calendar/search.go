package calendar

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/calendar/calendardb"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
	"github.com/Fabverse0/viastra/backend/internal/search"
)

// Search finds unarchived events by title and notes. It is a search.Source.
func (s *Service) Search(ctx context.Context, userID pgtype.UUID, query string, limit int32) ([]search.Result, error) {
	rows, err := calendardb.New(s.pool).SearchEvents(ctx, calendardb.SearchEventsParams{
		UserID: userID, Query: query, HeadlineOptions: fulltext.HeadlineOptions, MaxRows: limit,
	})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	loc, err := s.zone(ctx, userID)
	if err != nil {
		return nil, err
	}
	results := make([]search.Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, search.Result{
			ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true}, Snippet: row.Snippet,
			Date:       firstDay(row.StartsAt, row.StartDate, loc),
			TitleMatch: row.TitleMatch, Rank: row.Rank, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return results, nil
}

// LookUp describes events that a link leads to. It is a links.Lookup.
func (s *Service) LookUp(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) ([]links.Item, error) {
	rows, err := calendardb.New(s.pool).LookUpEvents(ctx, calendardb.LookUpEventsParams{UserID: userID, Ids: ids})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	loc, err := s.zone(ctx, userID)
	if err != nil {
		return nil, err
	}
	items := make([]links.Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, links.Item{
			ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true},
			Date: firstDay(row.StartsAt, row.StartDate, loc), Archived: row.ArchivedAt.Valid,
		})
	}
	return items, nil
}

func firstDay(startsAt pgtype.Timestamptz, startDate pgtype.Date, loc *time.Location) pgtype.Date {
	if startDate.Valid {
		return startDate
	}
	return pgDate(day.Of(startsAt.Time, loc))
}
