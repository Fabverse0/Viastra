package auth

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// Location returns the time zone of a user, for modules that only have the ID.
func (s *Service) Location(ctx context.Context, userID pgtype.UUID) (*time.Location, error) {
	name, err := s.queries.GetTimeZone(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get time zone: %w", err)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("load time zone: %w", err)
	}
	return loc, nil
}
