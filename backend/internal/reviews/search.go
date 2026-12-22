package reviews

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
	"github.com/Fabverse0/viastra/backend/internal/reviews/reviewsdb"
	"github.com/Fabverse0/viastra/backend/internal/search"
)

// Search finds reviews by content and next focus. It is a search.Source.
func (s *Service) Search(ctx context.Context, userID pgtype.UUID, query string, limit int32) ([]search.Result, error) {
	rows, err := s.queries.SearchReviews(ctx, reviewsdb.SearchReviewsParams{
		UserID: userID, Query: query, HeadlineOptions: fulltext.HeadlineOptions, LinkPattern: wikilink.Pattern, MaxRows: limit,
	})
	results := make([]search.Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, search.Result{
			ID: row.ID, Snippet: row.Snippet, Date: row.PeriodStart, Kind: pgtype.Text{String: row.Kind, Valid: true},
			Completed: row.Completed, Rank: row.Rank, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return results, err
}
