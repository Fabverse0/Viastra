package manifesting

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
)

type VisionItem struct {
	ID          pgtype.UUID `json:"id"`
	AreaID      pgtype.UUID `json:"areaId"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	ImageURL    pgtype.Text `json:"imageUrl"`
	Position    int32       `json:"position"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
	ArchivedAt  *time.Time  `json:"archivedAt"`
}

func visionItemFromRow(row manifestingdb.VisionItem) VisionItem {
	return VisionItem{
		ID: row.ID, AreaID: row.AreaID, Title: row.Title, Description: row.Description, ImageURL: row.ImageUrl,
		Position: row.Position, CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
		ArchivedAt: optionalTime(row.ArchivedAt),
	}
}

func (s *Service) listVisionItems(ctx context.Context, params manifestingdb.ListVisionItemsParams) ([]VisionItem, error) {
	rows, err := s.queries.ListVisionItems(ctx, params)
	items := make([]VisionItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, visionItemFromRow(row))
	}
	return items, err
}

func (s *Service) getVisionItem(ctx context.Context, userID, id pgtype.UUID) (VisionItem, error) {
	row, err := s.queries.GetVisionItem(ctx, manifestingdb.GetVisionItemParams{UserID: userID, ID: id})
	return visionItemFromRow(row), notFound(err)
}

func (s *Service) createVisionItem(ctx context.Context, userID pgtype.UUID, input visionFields) (VisionItem, error) {
	fields, err := input.parse()
	if err != nil {
		return VisionItem{}, err
	}
	if !fields.Title.Valid {
		return VisionItem{}, errInvalidTitle
	}
	var row manifestingdb.VisionItem
	err = s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		if fields.AreaID.Valid {
			if err := s.areas.RequireActive(ctx, tx, userID, fields.AreaID); err != nil {
				return err
			}
		}
		q := manifestingdb.New(tx)
		position, err := q.NextVisionPosition(ctx, userID)
		if err != nil {
			return err
		}
		row, err = q.CreateVisionItem(ctx, manifestingdb.CreateVisionItemParams{
			UserID: userID, AreaID: fields.AreaID, Title: fields.Title.String,
			Description: fields.Description.String, ImageUrl: fields.ImageUrl, Position: position,
		})
		return err
	})
	return visionItemFromRow(row), err
}

func (s *Service) patchVisionItem(ctx context.Context, userID, id pgtype.UUID, input visionPatch) (VisionItem, error) {
	if input.empty() {
		return s.getVisionItem(ctx, userID, id)
	}
	params, err := input.parse()
	if err != nil {
		return VisionItem{}, err
	}
	params.UserID, params.ID, params.Archived = userID, id, optionalBool(input.Archived)
	var row manifestingdb.VisionItem
	err = s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		q := manifestingdb.New(tx)
		current, err := q.GetVisionItem(ctx, manifestingdb.GetVisionItemParams{UserID: userID, ID: id})
		if err != nil {
			return notFound(err)
		}
		if params.AreaID.Valid && params.AreaID != current.AreaID {
			if err := s.areas.RequireActive(ctx, tx, userID, params.AreaID); err != nil {
				return err
			}
		}
		if current.ArchivedAt.Valid && input.Archived.Set && !input.Archived.Value {
			position, err := q.NextVisionPosition(ctx, userID)
			if err != nil {
				return err
			}
			params.Position = pgtype.Int4{Int32: position, Valid: true}
		}
		row, err = q.UpdateVisionItem(ctx, params)
		return err
	})
	return visionItemFromRow(row), err
}

// reorderVisionItems takes every item that is not archived, in the new order.
func (s *Service) reorderVisionItems(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) error {
	return s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		q := manifestingdb.New(tx)
		active, err := q.ListActiveVisionItemIDs(ctx, userID)
		if err != nil {
			return err
		}
		if len(active) != len(ids) {
			return errOrderOutdated
		}
		remaining := make(map[pgtype.UUID]bool, len(active))
		for _, id := range active {
			remaining[id] = true
		}
		for _, id := range ids {
			if !remaining[id] {
				return errOrderOutdated
			}
			delete(remaining, id)
		}
		return q.ReorderVisionItems(ctx, manifestingdb.ReorderVisionItemsParams{UserID: userID, Ids: ids})
	})
}
