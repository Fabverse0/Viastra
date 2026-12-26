// Package auth signs people in with Google and manages their sessions.
// It owns the users and sessions tables.
package auth

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth/authdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/token"
)

const (
	sessionLifetime = 30 * 24 * time.Hour
	// Extending at most once a day avoids a database write on every request.
	sessionExtendAfter = 24 * time.Hour
)

var (
	// ErrNotAllowed means the account is archived or not on the allow list.
	ErrNotAllowed = errors.New("account is not allowed to sign in")
	// ErrNoSession means the session is missing, expired or revoked.
	ErrNoSession = errors.New("no active session")
)

// User is the signed-in person, as seen by other modules.
type User struct {
	ID       pgtype.UUID `json:"id"`
	Email    string      `json:"email"`
	Name     string      `json:"name"`
	TimeZone string      `json:"timeZone"`
	Locale   string      `json:"locale"`
}

type Service struct {
	queries       *authdb.Queries
	allowedEmails []string
	tokens        token.Issuer
}

// NewService expects allowedEmails in lower case.
func NewService(db authdb.DBTX, allowedEmails []string) *Service {
	return &Service{queries: authdb.New(db), allowedEmails: allowedEmails}
}

// UseTokens makes sessions with an issuer that signs them. Call it before serving.
func (s *Service) UseTokens(tokens token.Issuer) { s.tokens = tokens }

// SignIn creates or updates the user and returns a new session token.
func (s *Service) SignIn(ctx context.Context, identity Identity) (string, error) {
	if !s.allowed(identity.Email) {
		return "", ErrNotAllowed
	}
	user, err := s.queries.UpsertUser(ctx, authdb.UpsertUserParams{
		GoogleID: identity.GoogleID,
		Email:    identity.Email,
		Name:     identity.Name,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotAllowed
	}
	if err != nil {
		return "", fmt.Errorf("save user: %w", err)
	}

	session := s.tokens.New()
	err = s.queries.CreateSession(ctx, authdb.CreateSessionParams{
		UserID:    user.ID,
		TokenHash: hashToken(session),
		ExpiresAt: newExpiry(),
	})
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	return session, nil
}

// Authenticate returns the owner of a session token. extended reports whether
// the session was prolonged, in which case the cookie needs a new lifetime too.
func (s *Service) Authenticate(ctx context.Context, token string) (user User, extended bool, err error) {
	row, err := s.activeSession(ctx, token)
	if err != nil {
		return User{}, false, err
	}

	if time.Until(row.ExpiresAt.Time) < sessionLifetime-sessionExtendAfter {
		err := s.queries.ExtendSession(ctx, authdb.ExtendSessionParams{
			ID:        row.SessionID,
			UserID:    row.User.ID,
			ExpiresAt: newExpiry(),
		})
		if err != nil {
			return User{}, false, fmt.Errorf("extend session: %w", err)
		}
		extended = true
	}

	return toUser(row.User), extended, nil
}

func (s *Service) activeSession(ctx context.Context, token string) (authdb.GetActiveSessionRow, error) {
	if !s.tokens.Issued(token) {
		return authdb.GetActiveSessionRow{}, ErrNoSession
	}
	row, err := s.queries.GetActiveSession(ctx, hashToken(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return row, ErrNoSession
	}
	if err != nil {
		return row, fmt.Errorf("get session: %w", err)
	}
	// Removing an email from the list also ends that person's existing sessions.
	if !s.allowed(row.User.Email) {
		return row, ErrNoSession
	}
	return row, nil
}

func (s *Service) sessionActive(ctx context.Context, token string) (bool, error) {
	_, err := s.activeSession(ctx, token)
	if errors.Is(err, ErrNoSession) {
		return false, nil
	}
	return err == nil, err
}

func toUser(row authdb.User) User {
	return User{
		ID:       row.ID,
		Email:    row.Email,
		Name:     row.Name,
		TimeZone: row.TimeZone,
		Locale:   row.Locale,
	}
}

func (s *Service) SignOut(ctx context.Context, token string) error {
	if !s.tokens.Issued(token) {
		return nil
	}
	if err := s.queries.RevokeSession(ctx, hashToken(token)); err != nil {
		return fmt.Errorf("revoke session: %w", err)
	}
	return nil
}

func (s *Service) SignOutEverywhere(ctx context.Context, userID pgtype.UUID) error {
	if err := s.queries.RevokeUserSessions(ctx, userID); err != nil {
		return fmt.Errorf("revoke user sessions: %w", err)
	}
	return nil
}

const expiredSessionBatch = 1000

// DeleteExpiredSessions removes sessions that can no longer be used, revoked
// ones included once their lifetime is over. It is meant to run as a job.
func (s *Service) DeleteExpiredSessions(ctx context.Context) error {
	for {
		deleted, err := s.queries.DeleteExpiredSessions(ctx, expiredSessionBatch)
		if err != nil {
			return fmt.Errorf("delete expired sessions: %w", err)
		}
		if deleted < expiredSessionBatch {
			return nil
		}
	}
}

func (s *Service) allowed(email string) bool {
	// ToLower turns some non-ASCII letters into ASCII ones, so a different address could match.
	if strings.ContainsFunc(email, func(r rune) bool { return r > unicode.MaxASCII }) {
		return false
	}
	return slices.Contains(s.allowedEmails, strings.ToLower(email))
}

// hashToken can be a plain hash because tokens are long and random, unlike passwords.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func newExpiry() pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: time.Now().Add(sessionLifetime), Valid: true}
}
