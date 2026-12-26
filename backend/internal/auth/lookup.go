package auth

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"
)

// Users returns the users who may use the app, signed in at the moment or not. It is
// for jobs that work for them in the background.
func (s *Service) Users(ctx context.Context, ids []pgtype.UUID) (map[pgtype.UUID]User, error) {
	rows, err := s.queries.ListUsersByID(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	users := make(map[pgtype.UUID]User, len(rows))
	for _, row := range rows {
		if s.allowed(row.Email) {
			users[row.ID] = toUser(row)
		}
	}
	return users, nil
}
