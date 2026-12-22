// Package manifesting keeps a person's affirmations, vision board and wishlist.
package manifesting

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
)

// The lock is the one goals use, so the status of a linked goal cannot change
// while a request relies on it.
type areaService interface {
	WithLock(context.Context, pgtype.UUID, func(pgx.Tx) error) error
	RequireActive(context.Context, pgx.Tx, pgtype.UUID, pgtype.UUID) error
}

type Service struct {
	pool    *pgxpool.Pool
	queries *manifestingdb.Queries
	areas   areaService
	now     func() time.Time
}

func NewService(pool *pgxpool.Pool, areas areaService, now func() time.Time) *Service {
	return &Service{pool: pool, queries: manifestingdb.New(pool), areas: areas, now: now}
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	return err
}

func pgTime(at time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: at, Valid: true}
}

func optionalTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	at := value.Time.UTC()
	return &at
}
