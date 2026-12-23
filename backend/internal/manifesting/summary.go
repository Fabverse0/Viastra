package manifesting

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
)

const summaryLimit = 20

// A FulfilledSummary counts every wish fulfilled in a period, but lists only the
// latest ones.
type FulfilledSummary struct {
	Count int64           `json:"count"`
	Items []FulfilledWish `json:"items"`
}

type FulfilledWish struct {
	ID    pgtype.UUID `json:"id"`
	Title string      `json:"title"`
	Date  string      `json:"date"` // The day in the user's time zone as it is now.
}

// SummarizeFulfilled covers the unarchived wishes that were fulfilled in
// [from, until) and still are.
func (s *Service) SummarizeFulfilled(ctx context.Context, userID pgtype.UUID, from, until time.Time, loc *time.Location) (FulfilledSummary, error) {
	rows, err := s.queries.SummarizeFulfilled(ctx, manifestingdb.SummarizeFulfilledParams{
		UserID: userID, FromAt: pgTime(from), UntilAt: pgTime(until), MaxRows: summaryLimit,
	})
	summary := FulfilledSummary{Items: make([]FulfilledWish, 0, len(rows))}
	for _, row := range rows {
		summary.Count = row.Total
		summary.Items = append(summary.Items, FulfilledWish{
			ID: row.ID, Title: row.Title, Date: day.Of(row.FulfilledAt.Time, loc).Format(time.DateOnly),
		})
	}
	return summary, err
}

// CountFulfilled counts the same wishes between each pair of neighbouring
// boundaries, of which there are at least two.
func (s *Service) CountFulfilled(ctx context.Context, userID pgtype.UUID, boundaries []time.Time) ([]int64, error) {
	bounds := make([]pgtype.Timestamptz, len(boundaries))
	for i, at := range boundaries {
		bounds[i] = pgTime(at)
	}
	rows, err := s.queries.CountFulfilled(ctx, manifestingdb.CountFulfilledParams{
		UserID: userID, Boundaries: bounds, FromAt: bounds[0], UntilAt: bounds[len(bounds)-1],
	})
	if err != nil {
		return nil, err
	}
	counts := make([]int64, len(bounds)-1)
	for _, row := range rows {
		counts[row.Bucket-1] = row.Total
	}
	return counts, nil
}
