package achievements

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/achievements/achievementsdb"
)

const summaryLimit = 20

// A PeriodSummary counts every achievement, but lists only the latest ones.
type PeriodSummary struct {
	Count int64         `json:"count"`
	Items []SummaryItem `json:"items"`
	// Without those of completed goals and milestones, for a reader that already
	// names these.
	ManualCount int64 `json:"-"`
}

type SummaryItem struct {
	ID    pgtype.UUID `json:"id"`
	Title string      `json:"title"`
	Date  string      `json:"date"`
	// False when it comes from a completed goal or milestone.
	Manual bool `json:"-"`
}

// SummarizePeriod covers the unarchived achievements of a period, both dates included.
func (s *Service) SummarizePeriod(ctx context.Context, userID pgtype.UUID, from, to time.Time) (PeriodSummary, error) {
	rows, err := s.queries.SummarizePeriod(ctx, achievementsdb.SummarizePeriodParams{
		UserID: userID, FromDate: pgDate(from), ToDate: pgDate(to), MaxRows: summaryLimit,
	})
	summary := PeriodSummary{Items: make([]SummaryItem, 0, len(rows))}
	for _, row := range rows {
		summary.Count, summary.ManualCount = row.Total, row.ManualTotal
		summary.Items = append(summary.Items, SummaryItem{
			ID: row.ID, Title: row.Title, Date: row.AchievedOn.Time.Format(time.DateOnly), Manual: row.Manual,
		})
	}
	return summary, err
}

// CountByMonth counts the unarchived achievements of each month of a year,
// January first.
func (s *Service) CountByMonth(ctx context.Context, userID pgtype.UUID, year int) ([12]int64, error) {
	var months [12]int64
	rows, err := s.queries.CountByMonth(ctx, achievementsdb.CountByMonthParams{
		UserID:   userID,
		FromDate: pgDate(time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)),
		ToDate:   pgDate(time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)),
	})
	for _, row := range rows {
		months[row.Month-1] = row.Total
	}
	return months, err
}
