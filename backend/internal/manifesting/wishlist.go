package manifesting

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

type WishlistItem struct {
	ID             pgtype.UUID    `json:"id"`
	Title          string         `json:"title"`
	Description    string         `json:"description"`
	URL            pgtype.Text    `json:"url"`
	EstimatedPrice pgtype.Numeric `json:"estimatedPrice"`
	// The goal that this item is the reward for.
	RewardGoal *goals.Reference `json:"rewardGoal"`
	// Computed from the reward goal, so it also turns true again.
	Locked bool `json:"locked"`
	// The goal that this item became.
	PromotedGoal *goals.Reference `json:"promotedGoal"`
	FulfilledAt  *time.Time       `json:"fulfilledAt"`
	CreatedAt    time.Time        `json:"createdAt"`
	UpdatedAt    time.Time        `json:"updatedAt"`
	ArchivedAt   *time.Time       `json:"archivedAt"`
}

// withGoals reads all linked goals at once.
func withGoals(ctx context.Context, db goalsdb.DBTX, userID pgtype.UUID, rows ...manifestingdb.WishlistItem) ([]WishlistItem, error) {
	var ids []pgtype.UUID
	for _, row := range rows {
		for _, id := range []pgtype.UUID{row.RewardGoalID, row.PromotedGoalID} {
			if id.Valid {
				ids = append(ids, id)
			}
		}
	}
	linked, err := goals.References(ctx, db, userID, ids)
	if err != nil {
		return nil, err
	}
	reference := func(id pgtype.UUID) *goals.Reference {
		if goal, ok := linked[id]; ok {
			return &goal
		}
		return nil
	}
	items := make([]WishlistItem, 0, len(rows))
	for _, row := range rows {
		reward := reference(row.RewardGoalID)
		items = append(items, WishlistItem{
			ID: row.ID, Title: row.Title, Description: row.Description, URL: row.Url, EstimatedPrice: row.EstimatedPrice,
			RewardGoal: reward, Locked: locked(reward), PromotedGoal: reference(row.PromotedGoalID),
			FulfilledAt: optionalTime(row.FulfilledAt), CreatedAt: row.CreatedAt.Time.UTC(),
			UpdatedAt: row.UpdatedAt.Time.UTC(), ArchivedAt: optionalTime(row.ArchivedAt),
		})
	}
	return items, nil
}

// locked follows the goal alone. A cancelled goal keeps its reward locked until the
// user unlinks it, and archiving a goal changes nothing.
func locked(reward *goals.Reference) bool {
	return reward != nil && !reward.Completed()
}

func (s *Service) listWishlist(ctx context.Context, params manifestingdb.ListWishlistItemsParams) ([]WishlistItem, error) {
	rows, err := s.queries.ListWishlistItems(ctx, params)
	if err != nil {
		return nil, err
	}
	return withGoals(ctx, s.pool, params.UserID, rows...)
}

func (s *Service) getWishlistItem(ctx context.Context, userID, id pgtype.UUID) (WishlistItem, error) {
	row, err := getWish(ctx, s.queries, userID, id)
	if err != nil {
		return WishlistItem{}, err
	}
	return withGoal(ctx, s.pool, row)
}

// CreateWishlistItemInTx creates an open wish in the caller's transaction. A title
// or description that the API would refuse returns an error matching ErrInvalidInput.
func CreateWishlistItemInTx(ctx context.Context, tx pgx.Tx, user auth.User, title, description string) (pgtype.UUID, error) {
	fields, err := wishlistFields{Title: sent(title), Description: sent(description)}.parse()
	if err != nil {
		return pgtype.UUID{}, fmt.Errorf("%w: %w", ErrInvalidInput, err)
	}
	row, err := manifestingdb.New(tx).CreateWishlistItem(ctx, manifestingdb.CreateWishlistItemParams{
		UserID: user.ID, Title: fields.Title.String, Description: fields.Description.String,
	})
	return row.ID, err
}

func (s *Service) createWishlistItem(ctx context.Context, userID pgtype.UUID, input wishlistFields) (WishlistItem, error) {
	fields, err := input.parse()
	if err != nil {
		return WishlistItem{}, err
	}
	if !fields.Title.Valid {
		return WishlistItem{}, errInvalidTitle
	}
	var item WishlistItem
	err = s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		if fields.RewardGoalID.Valid {
			if err := requireLinkable(ctx, tx, userID, fields.RewardGoalID); err != nil {
				return err
			}
		}
		row, err := manifestingdb.New(tx).CreateWishlistItem(ctx, manifestingdb.CreateWishlistItemParams{
			UserID: userID, Title: fields.Title.String, Description: fields.Description.String, Url: fields.Url,
			EstimatedPrice: fields.EstimatedPrice, RewardGoalID: fields.RewardGoalID,
		})
		if err != nil {
			return err
		}
		item, err = withGoal(ctx, tx, row)
		return err
	})
	return item, err
}

func (s *Service) patchWishlistItem(ctx context.Context, userID, id pgtype.UUID, input wishlistPatch) (WishlistItem, error) {
	if input.empty() {
		return s.getWishlistItem(ctx, userID, id)
	}
	params, err := input.parse()
	if err != nil {
		return WishlistItem{}, err
	}
	params.UserID, params.ID = userID, id
	params.Fulfilled, params.Archived = optionalBool(input.Fulfilled), optionalBool(input.Archived)
	var item WishlistItem
	err = s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		q := manifestingdb.New(tx)
		current, err := getWish(ctx, q, userID, id)
		if err != nil {
			return err
		}
		linking := params.RewardGoalID.Valid && params.RewardGoalID != current.RewardGoalID
		if linking {
			if err := requireLinkable(ctx, tx, userID, params.RewardGoalID); err != nil {
				return err
			}
		}
		row, err := q.UpdateWishlistItem(ctx, params)
		if err != nil {
			return err
		}
		item, err = withGoal(ctx, tx, row)
		if err != nil {
			return err
		}
		was, is := current.FulfilledAt.Valid, row.FulfilledAt.Valid
		// Checked on the result, so that one request may unlink the goal and mark
		// the wish. An error undoes the update.
		if is && item.Locked && (!was || linking) {
			return errRewardLocked
		}
		if was == is {
			return nil
		}
		kind := timeline.WishlistUnfulfilled
		if is {
			kind = timeline.WishlistFulfilled
		}
		return timeline.Append(ctx, tx, userID, timeline.Event{Type: kind, EntityID: row.ID, Title: row.Title})
	})
	return item, err
}

// promote turns a wish into a goal, once. The lock makes a second request wait and
// then find the goal of the first.
func (s *Service) promote(ctx context.Context, userID, id pgtype.UUID, input promoteInput) (WishlistItem, error) {
	var item WishlistItem
	err := s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		q := manifestingdb.New(tx)
		wish, err := getWish(ctx, q, userID, id)
		if err != nil {
			return err
		}
		switch {
		case wish.PromotedGoalID.Valid:
			return errAlreadyPromoted
		case wish.ArchivedAt.Valid:
			return errArchived
		case wish.FulfilledAt.Valid:
			return errFulfilled
		}
		goal, err := input.goal(wish)
		if err != nil {
			return err
		}
		if err := s.areas.RequireActive(ctx, tx, userID, goal.AreaID); err != nil {
			return err
		}
		goalID, err := goals.CreateInTx(ctx, tx, userID, goal)
		if err != nil {
			return err
		}
		row, err := q.SetPromotedGoal(ctx, manifestingdb.SetPromotedGoalParams{UserID: userID, ID: id, GoalID: goalID})
		if err != nil {
			return err
		}
		item, err = withGoal(ctx, tx, row)
		return err
	})
	return item, err
}

// requireLinkable checks a new link to a reward goal. A link that is already
// stored stays when its goal is archived or cancelled.
func requireLinkable(ctx context.Context, tx pgx.Tx, userID, goalID pgtype.UUID) error {
	found, err := goals.References(ctx, tx, userID, []pgtype.UUID{goalID})
	if err != nil {
		return err
	}
	goal, ok := found[goalID]
	switch {
	case !ok:
		return errNotFound
	case goal.ArchivedAt != nil:
		return errGoalArchived
	case goal.Cancelled():
		return errGoalCancelled
	}
	return nil
}

func getWish(ctx context.Context, q *manifestingdb.Queries, userID, id pgtype.UUID) (manifestingdb.WishlistItem, error) {
	row, err := q.GetWishlistItem(ctx, manifestingdb.GetWishlistItemParams{UserID: userID, ID: id})
	return row, notFound(err)
}

func withGoal(ctx context.Context, db goalsdb.DBTX, row manifestingdb.WishlistItem) (WishlistItem, error) {
	items, err := withGoals(ctx, db, row.UserID, row)
	if err != nil {
		return WishlistItem{}, err
	}
	return items[0], nil
}
