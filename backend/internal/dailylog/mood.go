package dailylog

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/dailylog/dailylogdb"
)

type MoodSummary struct {
	Average      *float64 `json:"average"`
	DaysRecorded int64    `json:"daysRecorded"`
}

// SummarizeMood reads recorded moods by log date, including both endpoints.
func (s *Service) SummarizeMood(ctx context.Context, userID pgtype.UUID, from, to time.Time) (MoodSummary, error) {
	row, err := s.queries.SummarizeMood(ctx, dailylogdb.SummarizeMoodParams{
		UserID: userID, FromDate: pgDate(from), ToDate: pgDate(to),
	})
	if err != nil {
		return MoodSummary{}, err
	}
	summary := MoodSummary{DaysRecorded: row.DaysRecorded}
	if row.DaysRecorded > 0 {
		summary.Average = &row.Average
	}
	return summary, nil
}

// SummarizeMoodByMonth is SummarizeMood for each month of a year, January first.
func (s *Service) SummarizeMoodByMonth(ctx context.Context, userID pgtype.UUID, year int) ([12]MoodSummary, error) {
	var months [12]MoodSummary
	rows, err := s.queries.SummarizeMoodByMonth(ctx, dailylogdb.SummarizeMoodByMonthParams{
		UserID:   userID,
		FromDate: pgDate(time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)),
		ToDate:   pgDate(time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)),
	})
	for _, row := range rows {
		months[row.Month-1] = MoodSummary{Average: &row.Average, DaysRecorded: row.DaysRecorded}
	}
	return months, err
}
