package reviews

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/reviews/reviewsdb"
)

// IDs returns every review.
func IDs(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) ([]pgtype.UUID, error) {
	return reviewsdb.New(tx).ListReviewIDs(ctx, userID)
}

// A Text is what the user wrote in one review.
type Text struct {
	ID          pgtype.UUID
	Kind        string
	PeriodStart time.Time
	Content     string
	NextFocus   string
	Truncated   bool
}

// TextsAmong returns the reviews in ids that have a text and whose period starts from
// from to to, ordered by that day and by kind. Each text is cut off after maxChars characters.
func TextsAmong(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, ids []pgtype.UUID, from, to time.Time, maxChars, limit int32) ([]Text, error) {
	rows, err := reviewsdb.New(tx).ListReviewTextsAmong(ctx, reviewsdb.ListReviewTextsAmongParams{
		UserID: userID, Ids: ids, FromDate: pgDate(from), ToDate: pgDate(to), MaxChars: maxChars, MaxRows: limit,
	})
	texts := make([]Text, 0, len(rows))
	for _, row := range rows {
		texts = append(texts, Text{
			ID: row.ID, Kind: row.Kind, PeriodStart: row.PeriodStart.Time, Content: row.Content, NextFocus: row.NextFocus, Truncated: row.Truncated,
		})
	}
	return texts, err
}
