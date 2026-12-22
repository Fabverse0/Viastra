package reviews

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/reviews/reviewsdb"
)

// LookUp describes reviews that are at either end of a link. It is a links.Lookup.
func (s *Service) LookUp(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) ([]links.Item, error) {
	rows, err := s.queries.LookUpReviews(ctx, reviewsdb.LookUpReviewsParams{UserID: userID, Ids: ids})
	items := make([]links.Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, links.Item{ID: row.ID, Date: row.PeriodStart, Kind: pgtype.Text{String: row.Kind, Valid: true}})
	}
	return items, err
}
