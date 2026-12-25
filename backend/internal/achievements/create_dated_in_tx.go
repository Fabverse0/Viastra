package achievements

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/achievements/achievementsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// A DatedAchievement is an achievement that another module creates. The caller has
// checked that the date is not in the future.
type DatedAchievement struct {
	Title       string
	Description string
	AreaID      pgtype.UUID // Null for none.
	Date        pgtype.Date
}

// CreateDatedInTx creates an achievement in the caller's transaction, which must come
// from the area lock. Text that the API would refuse returns an error matching
// ErrInvalidInput.
func (s *Service) CreateDatedInTx(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, achievement DatedAchievement) (pgtype.UUID, error) {
	fields, err := achievementFields{
		Title: request.Sent(achievement.Title), Description: request.Sent(achievement.Description),
	}.parse()
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	if achievement.AreaID.Valid {
		if err := s.areas.RequireActive(ctx, tx, userID, achievement.AreaID); err != nil {
			return pgtype.UUID{}, err
		}
	}
	fields.AreaID, fields.AchievedOn = achievement.AreaID, achievement.Date
	row, err := insert(ctx, tx, userID, fields)
	return row.ID, err
}

// ArchiveInTx archives an achievement in the caller's transaction, which must come from
// the area lock. An archived one stays as it is.
func ArchiveInTx(ctx context.Context, tx pgx.Tx, userID, id pgtype.UUID) error {
	n, err := achievementsdb.New(tx).ArchiveAchievement(ctx, achievementsdb.ArchiveAchievementParams{UserID: userID, ID: id})
	if err == nil && n == 0 {
		return errNotFound
	}
	return err
}
