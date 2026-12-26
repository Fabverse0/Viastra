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
	// statusNeedsReconnect means that the stored tokens cannot be decrypted, or that the
	// service refuses them.
	statusNeedsReconnect = "needs_reconnect"
)

var (
	ErrNotConnected = errors.New("integration is not connected")
	// ErrTokensChanged means that someone else refreshed, replaced or removed the
	// tokens first. Call Connection again and continue with what it returns.
	ErrTokensChanged = errors.New("integration tokens were changed meanwhile")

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
	// Account is the name of the user at the service. It can be empty.
	Account string
	// Marker is what SetMarker stored for this connection.
	Marker string

	version int32
}

// Integration is what the user sees. It never holds a token.
type Integration struct {
	Provider string `json:"provider"`
	Status   string `json:"status"`
	// Reason says why Status is needs_reconnect. It is nil otherwise.
	Reason         *string    `json:"reason"`
	Account        *string    `json:"account"`
	Scopes         []string   `json:"scopes"`
	ConnectedAt    time.Time  `json:"connectedAt"`
	DisconnectedAt *time.Time `json:"disconnectedAt"`
	LastSyncedAt   *time.Time `json:"lastSyncedAt"`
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
	return s.ConnectAccount(ctx, userID, provider, "", scopes, tokens)
}

// ConnectAccount is Connect with the name of the user at the service.
func (s *Service) ConnectAccount(ctx context.Context, userID pgtype.UUID, provider, account string, scopes []string, tokens Tokens) error {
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
		AccountName:          pgtype.Text{String: account, Valid: account != ""},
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
	return Connection{
		UserID: userID, Provider: provider, Scopes: row.Scopes, Tokens: tokens,
		Account: row.AccountName.String, Marker: row.SyncMarker.String, version: row.TokenVersion,
	}, nil
}

// UpdateTokens stores refreshed tokens and returns the connection with them. An
// empty Refresh keeps the stored one, because services often leave it out. When
// two callers refresh at once, the slower one gets ErrTokensChanged.
func (s *Service) UpdateTokens(ctx context.Context, conn Connection, tokens Tokens) (Connection, error) {
	access, refresh, err := s.seal(conn.UserID, conn.Provider, tokens)
	if err != nil {
		return Connection{}, fmt.Errorf("update %s tokens: %w", conn.Provider, err)
	}
	changed, err := s.queries.UpdateTokens(ctx, integrationsdb.UpdateTokensParams{
		UserID:               conn.UserID,
		Provider:             conn.Provider,
		TokenVersion:         conn.version,
		AccessToken:          access,
		RefreshToken:         refresh,
		AccessTokenExpiresAt: expiry(tokens),
	})
	if err != nil {
		return Connection{}, fmt.Errorf("update %s tokens: %w", conn.Provider, err)
	}
	if changed == 0 {
		return Connection{}, ErrTokensChanged
	}
	// The version matched, so the stored refresh token is still the one in conn.
	if tokens.Refresh.IsEmpty() {
		tokens.Refresh = conn.Tokens.Refresh
	}
	conn.Tokens = tokens
	conn.version++
	return conn, nil
}

// Disconnect deletes the tokens and keeps only when it happened. It does not
// revoke them at the service, where they stay valid until they expire or the
// user removes the access there.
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

// CanStore reports whether tokens can be stored at all. Without a key they cannot.
func (s *Service) CanStore() bool { return s.keys != nil }

// Status returns what the user sees of one connection.
func (s *Service) Status(ctx context.Context, userID pgtype.UUID, provider string) (Integration, error) {
	items, err := s.list(ctx, userID)
	if err != nil {
		return Integration{}, err
	}
	for _, item := range items {
		if item.Provider == provider {
			return item, nil
		}
	}
	return Integration{}, ErrNotConnected
}

func (s *Service) list(ctx context.Context, userID pgtype.UUID) ([]Integration, error) {
	rows, err := s.queries.ListIntegrations(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list integrations: %w", err)
	}
	items := make([]Integration, 0, len(rows))
	for _, row := range rows {
		item := Integration{
			Provider: row.Provider, Status: statusConnected, Scopes: row.Scopes, ConnectedAt: row.ConnectedAt.Time.UTC(),
			LastSyncedAt: optionalTime(row.SyncedAt),
		}
		if row.AccountName.Valid {
			item.Account = &row.AccountName.String
		}
		if row.RefusedReason.Valid {
			item.Status, item.Reason = statusNeedsReconnect, &row.RefusedReason.String
		}
		// Without a readable token nobody can tell whether the service still refuses it.
		if row.UnreadableSince.Valid {
			reason := reasonTokenUnreadable
			item.Status, item.Reason = statusNeedsReconnect, &reason
		}
		if row.DisconnectedAt.Valid {
			item.Status, item.DisconnectedAt = statusDisconnected, optionalTime(row.DisconnectedAt)
		}
		items = append(items, item)
	}
	return items, nil
}

const reencryptBatch = 100

// ReencryptTokens moves every token to the first key. Once it succeeds, the
// older keys are of no more use. A token that no key opens is an error only the
// first time. After that its user sees that they have to connect again, and
// every run tries it once more. It is meant to run as a job.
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

// noteUnreadable tells the user that the tokens cannot be decrypted. It returns the
// reason only the first time.
func (s *Service) noteUnreadable(ctx context.Context, userID pgtype.UUID, provider string) error {
	row, err := s.queries.GetConnection(ctx, integrationsdb.GetConnectionParams{UserID: userID, Provider: provider})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("get %s connection: %w", provider, err)
	}
	return s.reencrypt(ctx, row)
}

func (s *Service) reencrypt(ctx context.Context, row integrationsdb.Integration) error {
	tokens, unreadable := s.open(row)
	if unreadable != nil {
		marked, err := s.queries.MarkUnreadable(ctx, integrationsdb.MarkUnreadableParams{
			ID: row.ID, UserID: row.UserID, TokenVersion: row.TokenVersion,
		})
		if err != nil {
			return fmt.Errorf("mark as unreadable: %w", err)
		}
		if marked == 0 {
			return nil
		}
		return unreadable
	}
	access, refresh, err := s.seal(row.UserID, row.Provider, tokens)
	if err != nil {
		return err
	}
	return s.queries.ReplaceTokens(ctx, integrationsdb.ReplaceTokensParams{
		ID: row.ID, UserID: row.UserID,
		AccessToken: access, RefreshToken: refresh,
		TokenVersion: row.TokenVersion,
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

func optionalTime(at pgtype.Timestamptz) *time.Time {
	if !at.Valid {
		return nil
	}
	utc := at.Time.UTC()
	return &utc
}
