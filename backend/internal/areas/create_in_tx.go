package areas

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/areas/areasdb"
)

// The colour and icon of an area that another module creates from a name alone.
const (
	neutralColor = "gray"
	neutralIcon  = "circle"
)

// The functions below take the transaction of a WithLock call.

// CleanName trims a name. It reports false for one that no area may have.
func CleanName(name string) (string, bool) {
	trimmed, err := validateDetails(name, neutralColor, neutralIcon)
	return trimmed, err == nil
}

// EnsureDefaults gives a user who never had an area the default ones, as List does.
func (s *Service) EnsureDefaults(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, locale string) error {
	return ensureDefaults(ctx, s.queries.WithTx(tx), userID, locale)
}

// FindByName looks for an area by name, ignoring case and surrounding spaces. It
// returns an archived area only when no active one has the name.
func (s *Service) FindByName(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, name string) (Area, bool, error) {
	name, ok := CleanName(name)
	if !ok {
		return Area{}, false, errInvalidName
	}
	row, err := s.queries.WithTx(tx).FindByName(ctx, areasdb.FindByNameParams{UserID: userID, Name: name})
	if errors.Is(err, pgx.ErrNoRows) {
		return Area{}, false, nil
	}
	if err != nil {
		return Area{}, false, err
	}
	return fromRow(row), true, nil
}

// CreateInTx adds an area with a neutral colour and icon at the end of the order.
func (s *Service) CreateInTx(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, name string) (Area, error) {
	name, ok := CleanName(name)
	if !ok {
		return Area{}, errInvalidName
	}
	q := s.queries.WithTx(tx)
	position, err := q.NextPosition(ctx, userID)
	if err != nil {
		return Area{}, err
	}
	row, err := q.CreateArea(ctx, areasdb.CreateAreaParams{
		UserID: userID, Name: name, Color: neutralColor, Icon: neutralIcon, Position: position,
	})
	if err != nil {
		return Area{}, nameError(err)
	}
	return fromRow(row), nil
}
