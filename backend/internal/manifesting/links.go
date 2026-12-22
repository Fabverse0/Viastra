package manifesting

import (
	"context"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
)

// LookUpVisionItems describes vision items that a link leads to. It is a links.Lookup.
func (s *Service) LookUpVisionItems(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) ([]links.Item, error) {
	rows, err := s.queries.LookUpVisionItems(ctx, manifestingdb.LookUpVisionItemsParams{UserID: userID, Ids: ids})
	items := make([]links.Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, links.Item{ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true}, Archived: row.Archived})
	}
	return items, err
}

// LookUpWishlist describes wishes that a link leads to. It is a links.Lookup.
func (s *Service) LookUpWishlist(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) ([]links.Item, error) {
	rows, err := s.queries.LookUpWishlistItems(ctx, manifestingdb.LookUpWishlistItemsParams{UserID: userID, Ids: ids})
	items := make([]links.Item, 0, len(rows))
	for _, row := range rows {
		items = append(items, links.Item{ID: row.ID, Title: pgtype.Text{String: row.Title, Valid: true}, Archived: row.Archived})
	}
	return items, err
}
