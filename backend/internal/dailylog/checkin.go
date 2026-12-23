package dailylog

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// CheckedIn reports whether the user wrote anything into the log of a day. A log
// that was emptied again does not count.
func (s *Service) CheckedIn(ctx context.Context, userID pgtype.UUID, date time.Time) (bool, error) {
	log, err := s.find(ctx, userID, date)
	return log.Mood != nil || len(log.MoodTags) > 0 || log.Note != "" || log.Gratitude != "", err
}
