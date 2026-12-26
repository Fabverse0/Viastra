package reviews

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/reviews/reviewsdb"
)

// TextFields returns the parts that can hold references in MCP results, including archived items.
func TextFields(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) (map[pgtype.UUID][]string, error) {
	rows, err := reviewsdb.New(tx).ListReviewTextFields(ctx, userID)
	texts := make(map[pgtype.UUID][]string, len(rows))
	for _, row := range rows {
		texts[row.ID] = []string{row.Content, row.NextFocus}
	}
	return texts, err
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
