// Package integrations keeps the access that users gave to other services. The
// services themselves live in subpackages. It owns the integrations table.
package integrations

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/integrations/integrationsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

const (
	statusConnected    = "connected"
	statusDisconnected = "disconnected"
)

var (
	// ErrNotConnected means that there is no connection, or no longer the same one.
	ErrNotConnected = errors.New("integration is not connected")

	errNoAccessToken = errors.New("access token is empty")
)

// Tokens is what a service gave to act for the user.
type Tokens struct {
	Access secret.Text
	// Refresh is empty for a service without one.
	Refresh secret.Text
	// ExpiresAt is when Access ends. It is zero when that never happens.
	ExpiresAt time.Time
}

// Connection is one working integration of one user.
type Connection struct {
	UserID   pgtype.UUID
	Provider string
	Scopes   []string
	Tokens   Tokens

	connectedAt pgtype.Timestamptz
}

// integration is what the user sees. It never holds a token.
type integration struct {
	Provider       string     `json:"provider"`
	Status         string     `json:"status"`
	Scopes         []string   `json:"scopes"`
	ConnectedAt    time.Time  `json:"connectedAt"`
	DisconnectedAt *time.Time `json:"disconnectedAt"`
}

type Service struct {
	queries *integrationsdb.Queries
	keys    *secret.Keyring
}

// NewService accepts nil keys. Storing and reading tokens then fails with
// secret.ErrNoKey, while listing and disconnecting still work.
func NewService(db integrationsdb.DBTX, keys *secret.Keyring) *Service {
	return &Service{queries: integrationsdb.New(db), keys: keys}
}

// Connect stores the tokens of a new connection and replaces an earlier one with
// the same provider. A provider is a short name such as "google_calendar".
func (s *Service) Connect(ctx context.Context, userID pgtype.UUID, provider string, scopes []string, tokens Tokens) error {
	access, refresh, err := s.seal(userID, provider, tokens)
	if err != nil {
		return fmt.Errorf("connect %s: %w", provider, err)
	}
	if scopes == nil {
		scopes = []string{}
	}
	err = s.queries.Connect(ctx, integrationsdb.ConnectParams{
		UserID:               userID,
		Provider:             provider,
		Scopes:               scopes,
		AccessToken:          access,
		RefreshToken:         refresh,
		AccessTokenExpiresAt: expiry(tokens),
	})
	if err != nil {
		return fmt.Errorf("connect %s: %w", provider, err)
	}
	return nil
}

// Connection returns the user's connection with readable tokens.
func (s *Service) Connection(ctx context.Context, userID pgtype.UUID, provider string) (Connection, error) {
	row, err := s.queries.GetConnection(ctx, integrationsdb.GetConnectionParams{UserID: userID, Provider: provider})
	if errors.Is(err, pgx.ErrNoRows) {
		return Connection{}, ErrNotConnected
	}
	if err != nil {
		return Connection{}, fmt.Errorf("get %s connection: %w", provider, err)
	}
	tokens, err := s.open(row)
	if err != nil {
		return Connection{}, fmt.Errorf("get %s connection: %w", provider, err)
	}
	return Connection{UserID: userID, Provider: provider, Scopes: row.Scopes, Tokens: tokens, connectedAt: row.ConnectedAt}, nil
}

// UpdateTokens stores refreshed tokens and returns the connection with them. An
// empty Refresh keeps the current one, because services often leave it out. It
// returns ErrNotConnected when the user disconnected or reconnected meanwhile.
func (s *Service) UpdateTokens(ctx context.Context, conn Connection, tokens Tokens) (Connection, error) {
	if tokens.Refresh.IsEmpty() {
		tokens.Refresh = conn.Tokens.Refresh
	}
	access, refresh, err := s.seal(conn.UserID, conn.Provider, tokens)
	if err != nil {
		return Connection{}, fmt.Errorf("update %s tokens: %w", conn.Provider, err)
	}
	changed, err := s.queries.UpdateTokens(ctx, integrationsdb.UpdateTokensParams{
		UserID:               conn.UserID,
		Provider:             conn.Provider,
		ConnectedAt:          conn.connectedAt,
		AccessToken:          access,
		RefreshToken:         refresh,
		AccessTokenExpiresAt: expiry(tokens),
	})
	if err != nil {
		return Connection{}, fmt.Errorf("update %s tokens: %w", conn.Provider, err)
	}
	if changed == 0 {
		return Connection{}, ErrNotConnected
	}
	conn.Tokens = tokens
	return conn, nil
}

// Disconnect deletes the tokens and keeps only when it happened. The service
// itself is not told, so its package revokes the access there first.
func (s *Service) Disconnect(ctx context.Context, userID pgtype.UUID, provider string) error {
	found, err := s.queries.Disconnect(ctx, integrationsdb.DisconnectParams{UserID: userID, Provider: provider})
	if err != nil {
		return fmt.Errorf("disconnect %s: %w", provider, err)
	}
	if found == 0 {
		return ErrNotConnected
	}
	return nil
}

func (s *Service) list(ctx context.Context, userID pgtype.UUID) ([]integration, error) {
	rows, err := s.queries.ListIntegrations(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list integrations: %w", err)
	}
	items := make([]integration, 0, len(rows))
	for _, row := range rows {
		item := integration{Provider: row.Provider, Status: statusConnected, Scopes: row.Scopes, ConnectedAt: row.ConnectedAt.Time.UTC()}
		if row.DisconnectedAt.Valid {
			at := row.DisconnectedAt.Time.UTC()
			item.Status, item.DisconnectedAt = statusDisconnected, &at
		}
		items = append(items, item)
	}
	return items, nil
}

const reencryptBatch = 100

// ReencryptTokens moves every token to the first key. Once it succeeds, the
// older keys can leave the configuration. It is meant to run as a job.
func (s *Service) ReencryptTokens(ctx context.Context) error {
	if s.keys == nil {
		return nil
	}
	var failures []error
	after := pgtype.UUID{Valid: true}
	for {
		rows, err := s.queries.ListOutdatedTokens(ctx, integrationsdb.ListOutdatedTokensParams{
			AfterID: after, CurrentHeader: s.keys.Header(), MaxRows: reencryptBatch,
		})
		if err != nil {
			return fmt.Errorf("list outdated tokens: %w", err)
		}
		for _, row := range rows {
			after = row.ID
			// One unreadable token must not keep the others on the old key.
			if err := s.reencrypt(ctx, row); err != nil {
				failures = append(failures, fmt.Errorf("integration %s: %w", row.ID, err))
			}
		}
		if len(rows) < reencryptBatch {
			return errors.Join(failures...)
		}
	}
}

func (s *Service) reencrypt(ctx context.Context, row integrationsdb.Integration) error {
	tokens, err := s.open(row)
	if err != nil {
		return err
	}
	access, refresh, err := s.seal(row.UserID, row.Provider, tokens)
	if err != nil {
		return err
	}
	return s.queries.ReplaceTokens(ctx, integrationsdb.ReplaceTokensParams{
		ID: row.ID, UserID: row.UserID,
		AccessToken: access, RefreshToken: refresh,
		OldAccessToken: row.AccessToken, OldRefreshToken: row.RefreshToken,
	})
}

// The column names are part of what the tokens are encrypted for, so changing
// them makes every stored token unreadable.
const (
	accessColumn  = "access_token"
	refreshColumn = "refresh_token"
)

func (s *Service) seal(userID pgtype.UUID, provider string, tokens Tokens) (access, refresh []byte, err error) {
	if tokens.Access.IsEmpty() {
		return nil, nil, errNoAccessToken
	}
	access, err = s.keys.Seal(tokens.Access, userID.String(), provider, accessColumn)
	if err != nil || tokens.Refresh.IsEmpty() {
		return access, nil, err
	}
	refresh, err = s.keys.Seal(tokens.Refresh, userID.String(), provider, refreshColumn)
	return access, refresh, err
}

func (s *Service) open(row integrationsdb.Integration) (Tokens, error) {
	tokens := Tokens{ExpiresAt: row.AccessTokenExpiresAt.Time}
	var err error
	if tokens.Access, err = s.keys.Open(row.AccessToken, row.UserID.String(), row.Provider, accessColumn); err != nil {
		return Tokens{}, fmt.Errorf("access token: %w", err)
	}
	if row.RefreshToken == nil {
		return tokens, nil
	}
	if tokens.Refresh, err = s.keys.Open(row.RefreshToken, row.UserID.String(), row.Provider, refreshColumn); err != nil {
		return Tokens{}, fmt.Errorf("refresh token: %w", err)
	}
	return tokens, nil
}

func expiry(tokens Tokens) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: tokens.ExpiresAt, Valid: !tokens.ExpiresAt.IsZero()}
}
