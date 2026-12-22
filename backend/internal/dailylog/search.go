package dailylog

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/dailylog/dailylogdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
	"github.com/Fabverse0/viastra/backend/internal/search"
)

// Search finds logs by note and gratitude. It is a search.Source.
func (s *Service) Search(ctx context.Context, userID pgtype.UUID, query string, limit int32) ([]search.Result, error) {
	rows, err := s.queries.SearchLogs(ctx, dailylogdb.SearchLogsParams{
		UserID: userID, Query: query, HeadlineOptions: fulltext.HeadlineOptions, LinkPattern: wikilink.Pattern, MaxRows: limit,
	})
	results := make([]search.Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, search.Result{
			ID: row.ID, Snippet: row.Snippet, Date: row.LogDate, Rank: row.Rank, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return results, err
}
