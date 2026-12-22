// Package areas manages the named areas of each person's life.
package areas

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/areas/areasdb"
)

type Area struct {
	ID         pgtype.UUID `json:"id"`
	Name       string      `json:"name"`
	Color      string      `json:"color"`
	Icon       string      `json:"icon"`
	ArchivedAt *time.Time  `json:"archivedAt"`
}

func fromRow(row areasdb.Area) Area {
	area := Area{ID: row.ID, Name: row.Name, Color: row.Color, Icon: row.Icon}
	if row.ArchivedAt.Valid {
		at := row.ArchivedAt.Time.UTC()
		area.ArchivedAt = &at
	}
	return area
}

type Service struct {
	pool         *pgxpool.Pool
	queries      *areasdb.Queries
	hasOpenGoals func(context.Context, pgx.Tx, pgtype.UUID, pgtype.UUID) (bool, error)
}

func NewService(pool *pgxpool.Pool, hasOpenGoals func(context.Context, pgx.Tx, pgtype.UUID, pgtype.UUID) (bool, error)) *Service {
	return &Service{pool: pool, queries: areasdb.New(pool), hasOpenGoals: hasOpenGoals}
}

func (s *Service) List(ctx context.Context, userID pgtype.UUID, locale string, archived bool) ([]Area, error) {
	var rows []areasdb.Area
	var err error
	if archived {
		rows, err = s.queries.ListArchived(ctx, userID)
	} else {
		rows, err = s.queries.ListActive(ctx, userID)
	}
	// Only an empty list may need the defaults, so the usual read takes no lock.
	if err == nil && !archived && len(rows) == 0 {
		err = s.withLock(ctx, userID, func(q *areasdb.Queries) error {
			if err := ensureDefaults(ctx, q, userID, locale); err != nil {
				return err
			}
			rows, err = q.ListActive(ctx, userID)
			return err
		})
	}
	if err != nil {
		return nil, err
	}
	return fromRows(rows), nil
}

// ListActive reads the user's active areas in display order without creating defaults.
func (s *Service) ListActive(ctx context.Context, userID pgtype.UUID) ([]Area, error) {
	rows, err := s.queries.ListActive(ctx, userID)
	if err != nil {
		return nil, err
	}
	return fromRows(rows), nil
}

// Names covers active and archived areas, read at once so that archiving one
// meanwhile cannot hide it.
func (s *Service) Names(ctx context.Context, userID pgtype.UUID) (map[pgtype.UUID]string, error) {
	rows, err := s.queries.ListNames(ctx, userID)
	if err != nil {
		return nil, err
	}
	names := make(map[pgtype.UUID]string, len(rows))
	for _, row := range rows {
		names[row.ID] = row.Name
	}
	return names, nil
}

func fromRows(rows []areasdb.Area) []Area {
	areas := make([]Area, 0, len(rows))
	for _, row := range rows {
		areas = append(areas, fromRow(row))
	}
	return areas
}

// ensureDefaults gives a user who never had an area the default ones.
func ensureDefaults(ctx context.Context, q *areasdb.Queries, userID pgtype.UUID, locale string) error {
	exists, err := q.HasAreas(ctx, userID)
	if err != nil || exists {
		return err
	}
	return createDefaults(ctx, q, userID, locale)
}

func createDefaults(ctx context.Context, q *areasdb.Queries, userID pgtype.UUID, locale string) error {
	defaults := [...]struct{ id, en, color, icon string }{
		{"Kuliah", "Study", "blue", "graduation-cap"},
		{"Karier", "Career", "purple", "briefcase"},
		{"Kesehatan", "Health", "green", "heart-pulse"},
		{"Keuangan", "Finance", "teal", "wallet"},
		{"Organisasi", "Organization", "orange", "users"},
		{"Hobi", "Hobbies", "pink", "palette"},
		{"Relasi", "Relationships", "yellow", "handshake"},
	}
	position := int32(1)
	for _, area := range defaults {
		name := area.id
		if locale == "en" {
			name = area.en
		}
		_, err := q.CreateArea(ctx, areasdb.CreateAreaParams{
			UserID: userID, Name: name, Color: area.color, Icon: area.icon, Position: position,
		})
		if err != nil {
			return err
		}
		position++
	}
	return nil
}

func (s *Service) create(ctx context.Context, userID pgtype.UUID, input areaFields) (Area, error) {
	name, err := validateDetails(input.Name.Value, input.Color.Value, input.Icon.Value)
	if err != nil {
		return Area{}, err
	}
	var row areasdb.Area
	err = s.withLock(ctx, userID, func(q *areasdb.Queries) error {
		position, err := q.NextPosition(ctx, userID)
		if err != nil {
			return err
		}
		row, err = q.CreateArea(ctx, areasdb.CreateAreaParams{
			UserID: userID, Name: name, Color: input.Color.Value, Icon: input.Icon.Value, Position: position,
		})
		return err
	})
	return fromRow(row), nameError(err)
}

func (s *Service) patch(ctx context.Context, userID, id pgtype.UUID, input patchInput) (Area, error) {
	var row areasdb.Area
	err := s.WithLock(ctx, userID, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		current, err := q.GetArea(ctx, areasdb.GetAreaParams{UserID: userID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		checkOpenGoals := func() (bool, error) { return s.hasOpenGoals(ctx, tx, userID, id) }
		row, err = updateArea(ctx, q, current, input, checkOpenGoals)
		return err
	})
	return fromRow(row), nameError(err)
}

func updateArea(ctx context.Context, q *areasdb.Queries, current areasdb.Area, input patchInput, checkOpenGoals func() (bool, error)) (areasdb.Area, error) {
	update := areasdb.UpdateAreaParams{
		UserID: current.UserID, ID: current.ID, Name: current.Name,
		Color: current.Color, Icon: current.Icon, Position: current.Position, Archived: current.ArchivedAt.Valid,
	}
	if input.Name.Set {
		update.Name = input.Name.Value
	}
	if input.Color.Set {
		update.Color = input.Color.Value
	}
	if input.Icon.Set {
		update.Icon = input.Icon.Value
	}
	if input.Archived.Set {
		update.Archived = input.Archived.Value
	}

	var err error
	update.Name, err = validateDetails(update.Name, update.Color, update.Icon)
	if err != nil {
		return areasdb.Area{}, err
	}
	if update.Name == current.Name && update.Color == current.Color &&
		update.Icon == current.Icon && update.Archived == current.ArchivedAt.Valid {
		return current, nil
	}
	if !current.ArchivedAt.Valid && update.Archived {
		open, err := checkOpenGoals()
		if err != nil {
			return areasdb.Area{}, err
		}
		if open {
			return areasdb.Area{}, errHasOpenGoals
		}
	}
	if current.ArchivedAt.Valid && !update.Archived {
		update.Position, err = q.NextPosition(ctx, current.UserID)
		if err != nil {
			return areasdb.Area{}, err
		}
	}
	return q.UpdateArea(ctx, update)
}

func (s *Service) Reorder(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) error {
	return s.withLock(ctx, userID, func(q *areasdb.Queries) error {
		active, err := q.ListActive(ctx, userID)
		if err != nil {
			return err
		}
		if len(ids) != len(active) {
			return errOrderOutdated
		}
		remaining := make(map[pgtype.UUID]bool, len(active))
		for _, area := range active {
			remaining[area.ID] = true
		}
		for _, id := range ids {
			if !remaining[id] {
				return errOrderOutdated
			}
			delete(remaining, id)
		}
		return q.Reorder(ctx, areasdb.ReorderParams{UserID: userID, Ids: ids})
	})
}

func (s *Service) withLock(ctx context.Context, userID pgtype.UUID, run func(*areasdb.Queries) error) error {
	return s.WithLock(ctx, userID, func(tx pgx.Tx) error {
		return run(s.queries.WithTx(tx))
	})
}

// WithLock runs a transaction under the user lock shared by areas and goals.
func (s *Service) WithLock(ctx context.Context, userID pgtype.UUID, run func(pgx.Tx) error) error {
	// Each statement after the lock sees the previous holder's committed changes.
	return pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if err := q.LockAreas(ctx, userID); err != nil {
			return err
		}
		return run(tx)
	})
}

// RequireActive checks area ownership and archival state inside WithLock.
func (s *Service) RequireActive(ctx context.Context, tx pgx.Tx, userID, id pgtype.UUID) error {
	row, err := s.queries.WithTx(tx).GetArea(ctx, areasdb.GetAreaParams{UserID: userID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err == nil && row.ArchivedAt.Valid {
		return ErrArchived
	}
	return err
}

func nameError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "areas_active_name_idx" {
		return errNameTaken
	}
	return err
}
