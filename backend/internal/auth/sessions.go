package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// SessionID returns the ID of the session that sent a request. With it a module can
// tie something to the session and ask ActiveUsers later whether it goes on. It
// returns ErrNoSession when the session ended meanwhile.
func (h *Handler) SessionID(r *http.Request) (pgtype.UUID, error) {
	return h.service.sessionID(r.Context(), h.cookies.get(r, sessionCookie))
}

func (s *Service) sessionID(ctx context.Context, token string) (pgtype.UUID, error) {
	row, err := s.queries.GetActiveSession(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return pgtype.UUID{}, ErrNoSession
	}
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("get session: %w", err)
	}
	if !s.allowed(row.User.Email) {
		return pgtype.UUID{}, ErrNoSession
	}
	return row.SessionID, nil
}

// ActiveUsers returns who is signed in with each of these sessions. One that ended
// is missing, by the same rules that RequireUser follows. Asking does not extend it.
func (s *Service) ActiveUsers(ctx context.Context, sessionIDs []pgtype.UUID) (map[pgtype.UUID]User, error) {
	rows, err := s.queries.ListActiveSessions(ctx, sessionIDs)
	if err != nil {
		return nil, fmt.Errorf("list active sessions: %w", err)
	}
	users := make(map[pgtype.UUID]User, len(rows))
	for _, row := range rows {
		if s.allowed(row.User.Email) {
			users[row.SessionID] = toUser(row.User)
		}
	}
	return users, nil
}
