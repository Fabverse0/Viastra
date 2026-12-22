package manifesting

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
	"github.com/Fabverse0/viastra/backend/internal/search"
)

// SearchAffirmations finds unarchived affirmations. It is a search.Source, like
// the other two.
func (s *Service) SearchAffirmations(ctx context.Context, userID pgtype.UUID, query string, limit int32) ([]search.Result, error) {
	rows, err := s.queries.SearchAffirmations(ctx, manifestingdb.SearchAffirmationsParams{
		UserID: userID, Query: query, HeadlineOptions: fulltext.HeadlineOptions, MaxRows: limit,
	})
	results := make([]search.Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, search.Result{
			ID: row.ID, Snippet: row.Snippet, Rank: row.Rank, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return results, err
}

// SearchVisionItems finds unarchived vision items by title and description.
func (s *Service) SearchVisionItems(ctx context.Context, userID pgtype.UUID, query string, limit int32) ([]search.Result, error) {
	rows, err := s.queries.SearchVisionItems(ctx, manifestingdb.SearchVisionItemsParams{
		UserID: userID, Query: query, HeadlineOptions: fulltext.HeadlineOptions, MaxRows: limit,
	})
	results := make([]search.Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, search.Result{
			ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true}, Snippet: row.Snippet,
			TitleMatch: row.TitleMatch, Rank: row.Rank, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return results, err
}

// SearchWishlist finds unarchived wishes by title and description. A fulfilled
// one counts as completed.
func (s *Service) SearchWishlist(ctx context.Context, userID pgtype.UUID, query string, limit int32) ([]search.Result, error) {
	rows, err := s.queries.SearchWishlistItems(ctx, manifestingdb.SearchWishlistItemsParams{
		UserID: userID, Query: query, HeadlineOptions: fulltext.HeadlineOptions, MaxRows: limit,
	})
	results := make([]search.Result, 0, len(rows))
	for _, row := range rows {
		results = append(results, search.Result{
			ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true}, Snippet: row.Snippet, Completed: row.Fulfilled,
			TitleMatch: row.TitleMatch, Rank: row.Rank, UpdatedAt: row.UpdatedAt.Time,
		})
	}
	return results, err
}
