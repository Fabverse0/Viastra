package manifesting

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
)

// RecordShown gives an affirmation its turn, as the app does when it shows one. It
// is for a sender that has shown what PeekAffirmation returned.
func (s *Service) RecordShown(ctx context.Context, userID, affirmationID pgtype.UUID, at time.Time) error {
	err := s.queries.MarkAffirmationShown(ctx, manifestingdb.MarkAffirmationShownParams{
		UserID: userID, ID: affirmationID, Now: pgTime(at),
	})
	if err != nil {
		return fmt.Errorf("record shown affirmation: %w", err)
	}
	return nil
}
