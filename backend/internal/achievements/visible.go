package achievements

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/achievements/achievementsdb"
)

// A Place tells what an achievement belongs to. GoalID is null for one added by hand.
// The title of the others is that of their goal or milestone.
type Place struct {
	ID     pgtype.UUID
	AreaID pgtype.UUID
	GoalID pgtype.UUID
	Title  string
}

// Places returns the place of every achievement that counts, archived ones included.
func Places(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) ([]Place, error) {
	rows, err := achievementsdb.New(tx).ListAchievementPlaces(ctx, userID)
	places := make([]Place, 0, len(rows))
	for _, row := range rows {
		places = append(places, Place(row))
	}
	return places, err
}

// SummarizeAmong is SummarizePeriod for the achievements in ids, in the caller's transaction.
func SummarizeAmong(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, ids []pgtype.UUID, from, to time.Time) (PeriodSummary, error) {
	rows, err := achievementsdb.New(tx).ListAchievementsAmong(ctx, achievementsdb.ListAchievementsAmongParams{
		UserID: userID, Ids: ids, FromDate: pgDate(from), ToDate: pgDate(to), MaxRows: summaryLimit,
	})
	summary := PeriodSummary{Items: make([]SummaryItem, 0, len(rows))}
	for _, row := range rows {
		summary.Count = row.Total
		summary.Items = append(summary.Items, SummaryItem{ID: row.ID, Title: row.Title, Date: row.AchievedOn.Time.Format(time.DateOnly)})
	}
	return summary, err
}
