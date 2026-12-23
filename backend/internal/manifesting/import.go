package manifesting

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// Import writes the affirmations, vision items and wishes of an export to an account
// without any. Areas and goals must have been imported before.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	affirmations := archive.Read(in, archive.Table[exportedAffirmation]{
		Name: "affirmations", Kind: "affirmation", Optional: true, Nullable: []string{"lastShownAt", "archivedAt"},
	}, func(row *exportedAffirmation) (stored manifestingdb.RestoreAffirmationsParams, err error) {
		if row.Content, err = cleanContent(row.Content); err != nil {
			return stored, err
		}
		row.ID, row.UserID, row.Content = in.ID(row.ID), userID, in.Text(row.Content)
		return manifestingdb.RestoreAffirmationsParams(*row), nil
	})
	vision := archive.Read(in, archive.Table[exportedVisionItem]{
		Name: "visionItems", Kind: links.TypeVisionItem, Optional: true, Nullable: []string{"areaId", "imageUrl", "archivedAt"},
	}, func(row *exportedVisionItem) (stored manifestingdb.RestoreVisionItemsParams, err error) {
		fields, err := visionFields{
			Title: request.Sent(row.Title), Description: request.Sent(row.Description), ImageURL: request.SentOrNull(archive.TextOrNil(row.ImageUrl)),
		}.parse()
		if err != nil {
			return stored, err
		}
		if !archive.ValidPosition(row.Position) {
			return stored, archive.Invalid("position")
		}
		if _, err := in.Refer("areaId", "area", &row.AreaID); err != nil {
			return stored, err
		}
		row.ID, row.UserID = in.ID(row.ID), userID
		row.Title, row.ImageUrl, row.Description = fields.Title.String, fields.ImageUrl, in.Text(row.Description)
		return manifestingdb.RestoreVisionItemsParams(*row), nil
	})
	wishes := archive.Read(in, archive.Table[exportedWishlistItem]{
		Name: "wishlistItems", Kind: links.TypeWishlistItem, Optional: true,
		Nullable: []string{"url", "estimatedPrice", "rewardGoalId", "promotedGoalId", "fulfilledAt", "archivedAt"},
	}, func(row *exportedWishlistItem) (stored manifestingdb.RestoreWishlistItemsParams, err error) {
		fields := wishlistFields{
			Title: request.Sent(row.Title), Description: request.Sent(row.Description), URL: request.SentOrNull(archive.TextOrNil(row.Url)),
		}
		if row.EstimatedPrice.Valid {
			literal, err := row.EstimatedPrice.MarshalJSON()
			if err != nil {
				return stored, err
			}
			fields.EstimatedPrice = request.SentOrNull(new(json.RawMessage(literal)))
		}
		parsed, err := fields.parse()
		if err != nil {
			return stored, err
		}
		if _, err := in.Refer("rewardGoalId", links.TypeGoal, &row.RewardGoalID); err != nil {
			return stored, err
		}
		if _, err := in.Refer("promotedGoalId", links.TypeGoal, &row.PromotedGoalID); err != nil {
			return stored, err
		}
		row.ID, row.UserID = in.ID(row.ID), userID
		row.Title, row.Url, row.Description = parsed.Title.String, parsed.Url, in.Text(row.Description)
		return manifestingdb.RestoreWishlistItemsParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := manifestingdb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		if _, err := q.RestoreAffirmations(ctx, affirmations); err != nil {
			return err
		}
		if _, err := q.RestoreVisionItems(ctx, vision); err != nil {
			return err
		}
		_, err = q.RestoreWishlistItems(ctx, wishes)
		return err
	}
}
