// Package mcp lets AI programs of the user read what a token opens, and propose tasks,
// notes and achievements that the user accepts in the app. It owns the ai_* tables.
// Everything it reads of other modules comes through package gate. See ADR 0022.
package mcp

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/mcp/gate"
	"github.com/Fabverse0/viastra/backend/internal/mcp/mcpdb"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/platform/token"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

const (
	// tokenPrefix makes a token easy to recognize, also for tools that look for secrets.
	tokenPrefix      = "viastra_ai_"
	maxTokenDays     = 90
	maxActiveTokens  = 10
	maxListedTokens  = 100
	activityKeptDays = 90
	deleteBatch      = 1000
)

// Service manages tokens, proposals and the activity log.
type Service struct {
	pool         *pgxpool.Pool
	queries      *mcpdb.Queries
	gate         *gate.Gate
	users        *auth.Service
	areas        *areas.Service
	tasks        *tasks.Service
	notes        *notes.Service
	achievements *achievements.Service
	now          func() time.Time
	// changed tells the open pages of a user about a new proposal.
	changed func(userID pgtype.UUID)
	tokens  token.Issuer
}

// UseTokens makes tokens with an issuer that signs them. Call it before serving.
func (s *Service) UseTokens(tokens token.Issuer) { s.tokens = tokens }

// Creators are the modules that store an accepted proposal.
type Creators struct {
	Tasks        *tasks.Service
	Notes        *notes.Service
	Achievements *achievements.Service
}

// NewService takes the clock that decides the current day, normally time.Now.
func NewService(
	pool *pgxpool.Pool, reader *gate.Gate, users *auth.Service, areaService *areas.Service, creators Creators,
	now func() time.Time, changed func(userID pgtype.UUID),
) *Service {
	return &Service{
		pool: pool, queries: mcpdb.New(pool), gate: reader, users: users, areas: areaService,
		tasks: creators.Tasks, notes: creators.Notes, achievements: creators.Achievements, now: now, changed: changed,
	}
}

// Token is what the user sees of a token. The token itself is only shown once.
type Token struct {
	ID          pgtype.UUID   `json:"id"`
	Name        string        `json:"name"`
	Status      string        `json:"status"` // active, expired or revoked.
	Kinds       []string      `json:"kinds"`
	AreaIDs     []pgtype.UUID `json:"areaIds"`
	WithoutArea bool          `json:"withoutArea"`
	MayPropose  bool          `json:"mayPropose"`
	CreatedAt   time.Time     `json:"createdAt"`
	ExpiresAt   time.Time     `json:"expiresAt"`
	LastUsedAt  *time.Time    `json:"lastUsedAt"`
	RevokedAt   *time.Time    `json:"revokedAt"`
}

func tokenFromRow(row mcpdb.AiToken, active bool, areaIDs []pgtype.UUID) Token {
	token := Token{
		ID: row.ID, Name: row.Name, Status: "active", Kinds: row.Kinds, AreaIDs: areaIDs, WithoutArea: row.WithoutArea,
		MayPropose: row.MayPropose, CreatedAt: row.CreatedAt.Time.UTC(), ExpiresAt: row.ExpiresAt.Time.UTC(),
		LastUsedAt: optionalTime(row.LastUsedAt), RevokedAt: optionalTime(row.RevokedAt),
	}
	switch {
	case row.RevokedAt.Valid:
		token.Status = "revoked"
	case !active:
		token.Status = "expired"
	}
	return token
}

func optionalTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	at := value.Time.UTC()
	return &at
}

func (s *Service) listTokens(ctx context.Context, userID pgtype.UUID) ([]Token, error) {
	rows, err := s.queries.ListTokens(ctx, mcpdb.ListTokensParams{UserID: userID, MaxRows: maxListedTokens})
	tokens := make([]Token, 0, len(rows))
	for _, row := range rows {
		tokens = append(tokens, tokenFromRow(row.AiToken, row.Active, row.AreaIds))
	}
	return tokens, err
}

// createToken also returns the token itself, which cannot be read again.
func (s *Service) createToken(ctx context.Context, userID pgtype.UUID, wanted access, days int32) (Token, string, error) {
	if err := s.checkAreas(ctx, userID, wanted.areaIDs); err != nil {
		return Token{}, "", err
	}
	secret := tokenPrefix + s.tokens.New()
	var token Token
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.LockTokens(ctx, userID); err != nil {
			return err
		}
		active, err := q.CountActiveTokens(ctx, userID)
		if err != nil {
			return err
		}
		if active >= maxActiveTokens {
			return errTooManyTokens
		}
		row, err := q.CreateToken(ctx, mcpdb.CreateTokenParams{
			UserID: userID, Name: wanted.name, TokenHash: hashToken(secret), Kinds: wanted.kinds,
			WithoutArea: wanted.withoutArea, MayPropose: wanted.mayPropose, Days: days,
		})
		if err != nil {
			return err
		}
		token = tokenFromRow(row, true, wanted.areaIDs)
		return q.AddTokenAreas(ctx, mcpdb.AddTokenAreasParams{TokenID: row.ID, UserID: userID, AreaIds: wanted.areaIDs})
	})
	return token, secret, err
}

func (s *Service) patchToken(ctx context.Context, userID, id pgtype.UUID, input accessInput) (Token, error) {
	var token Token
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		_, err := q.LockToken(ctx, mcpdb.LockTokenParams{UserID: userID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		current, err := q.GetTokenGrant(ctx, mcpdb.GetTokenGrantParams{UserID: userID, ID: id})
		if err != nil {
			return err
		}
		if !current.Active {
			return errTokenInactive
		}
		stored := current.AiToken
		wanted, err := input.parse(access{
			name: stored.Name, kinds: stored.Kinds, areaIDs: current.AreaIds, withoutArea: stored.WithoutArea, mayPropose: stored.MayPropose,
		})
		if err != nil {
			return err
		}
		if input.AreaIDs.Set {
			if err := s.checkAreas(ctx, userID, wanted.areaIDs); err != nil {
				return err
			}
		}
		row, err := q.UpdateToken(ctx, mcpdb.UpdateTokenParams{
			UserID: userID, ID: id, Name: wanted.name, Kinds: wanted.kinds, WithoutArea: wanted.withoutArea, MayPropose: wanted.mayPropose,
		})
		if err != nil {
			return err
		}
		token = tokenFromRow(row, true, wanted.areaIDs)
		if !input.AreaIDs.Set {
			return nil
		}
		if err := q.ClearTokenAreas(ctx, mcpdb.ClearTokenAreasParams{UserID: userID, TokenID: id}); err != nil {
			return err
		}
		return q.AddTokenAreas(ctx, mcpdb.AddTokenAreasParams{TokenID: id, UserID: userID, AreaIds: wanted.areaIDs})
	})
	return token, err
}

func (s *Service) revokeToken(ctx context.Context, userID, id pgtype.UUID) error {
	n, err := s.queries.RevokeToken(ctx, mcpdb.RevokeTokenParams{UserID: userID, ID: id})
	if err == nil && n == 0 {
		return errNotFound
	}
	return err
}

// checkAreas refuses an area that the user does not have. Archived ones are fine.
func (s *Service) checkAreas(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	names, err := s.areas.Names(ctx, userID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(ids, func(id pgtype.UUID) bool { _, ok := names[id]; return !ok }) {
		return errInvalidAreas
	}
	return nil
}

// A caller is who sent a request to the MCP server.
type caller struct {
	user       auth.User
	tokenID    pgtype.UUID
	mayPropose bool
	grant      gate.Grant
}

// authenticate returns errNoAccess for a token that does not work, whatever the reason.
func (s *Service) authenticate(ctx context.Context, token string) (caller, error) {
	hash := hashToken(token)
	row, err := s.queries.FindToken(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return caller{}, errNoAccess
	}
	if err != nil {
		return caller{}, fmt.Errorf("find token: %w", err)
	}
	stored := row.AiToken
	// The index found the row, and an index does not compare in constant time.
	if subtle.ConstantTimeCompare(stored.TokenHash, hash) != 1 {
		return caller{}, errNoAccess
	}
	user, err := s.users.ActiveUser(ctx, stored.UserID)
	if errors.Is(err, auth.ErrNotAllowed) {
		return caller{}, errNoAccess
	}
	if err != nil {
		return caller{}, err
	}
	if err := s.queries.TouchToken(ctx, mcpdb.TouchTokenParams{UserID: user.ID, ID: stored.ID}); err != nil {
		return caller{}, fmt.Errorf("note the use of a token: %w", err)
	}
	return caller{
		user: user, tokenID: stored.ID, mayPropose: stored.MayPropose,
		grant: gate.Grant{UserID: user.ID, TimeZone: user.TimeZone, Kinds: stored.Kinds, AreaIDs: row.AreaIds, WithoutArea: stored.WithoutArea},
	}, nil
}

// wellFormed reports whether text can be a token at all, which needs no database.
func (s *Service) wellFormed(text string) bool {
	random, ok := strings.CutPrefix(text, tokenPrefix)
	return ok && s.tokens.Issued(random)
}

// hashToken can be a plain hash because tokens are long and random, unlike passwords.
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

// grantCovers permits an expansion while a call is running, and rejects a narrowing.
func grantCovers(current mcpdb.GetTokenGrantRow, from caller) bool {
	return current.Active &&
		(!from.mayPropose || current.AiToken.MayPropose) &&
		(!from.grant.WithoutArea || current.AiToken.WithoutArea) &&
		!slices.ContainsFunc(from.grant.Kinds, func(kind string) bool {
			return !slices.Contains(current.AiToken.Kinds, kind)
		}) &&
		!slices.ContainsFunc(from.grant.AreaIDs, func(id pgtype.UUID) bool {
			return !slices.Contains(current.AreaIds, id)
		})
}

func (s *Service) checkGrant(ctx context.Context, from caller) error {
	row, err := s.queries.GetTokenGrant(ctx, mcpdb.GetTokenGrantParams{UserID: from.user.ID, ID: from.tokenID})
	if errors.Is(err, pgx.ErrNoRows) {
		return errNoAccess
	}
	if err != nil {
		return err
	}
	if !grantCovers(row, from) {
		return errNoAccess
	}
	if _, err := s.users.ActiveUser(ctx, from.user.ID); errors.Is(err, auth.ErrNotAllowed) {
		return errNoAccess
	} else {
		return err
	}
}
