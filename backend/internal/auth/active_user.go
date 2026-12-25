package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ActiveUser returns a user who may still sign in, for access that does not come from
// a session. It returns ErrNotAllowed for an account that is archived or off the list.
func (s *Service) ActiveUser(ctx context.Context, id pgtype.UUID) (User, error) {
	row, err := s.queries.GetActiveUser(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotAllowed
	}
	if err != nil {
		return User{}, fmt.Errorf("get active user: %w", err)
	}
	if !s.allowed(row.Email) {
		return User{}, ErrNotAllowed
	}
	return toUser(row), nil
}
