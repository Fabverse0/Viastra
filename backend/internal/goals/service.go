// Package goals manages goals, their milestones, and computed progress.
package goals

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
)

type areaService interface {
	WithLock(context.Context, pgtype.UUID, func(pgx.Tx) error) error
	RequireActive(context.Context, pgx.Tx, pgtype.UUID, pgtype.UUID) error
}

type Service struct {
	pool  *pgxpool.Pool
	areas areaService
}

func NewService(pool *pgxpool.Pool, areas areaService) *Service {
	return &Service{pool: pool, areas: areas}
}

// HasOpenGoals checks whether the area can be archived inside the shared transaction.
func HasOpenGoals(ctx context.Context, tx pgx.Tx, userID, areaID pgtype.UUID) (bool, error) {
	return goalsdb.New(tx).HasOpenGoals(ctx, goalsdb.HasOpenGoalsParams{UserID: userID, AreaID: areaID})
}

func (s *Service) list(ctx context.Context, params goalsdb.ListGoalsParams) ([]Goal, error) {
	var goals []Goal
	err := s.readSnapshot(ctx, func(q *goalsdb.Queries) error {
		rows, err := q.ListGoals(ctx, params)
		if err != nil {
			return err
		}
		autoIDs := make([]pgtype.UUID, 0, len(rows))
		for _, row := range rows {
			if row.ProgressType == "auto" {
				autoIDs = append(autoIDs, row.ID)
			}
		}
		shares, err := loadShares(ctx, q, params.UserID, autoIDs)
		if err != nil {
			return err
		}
		goals = make([]Goal, 0, len(rows))
		for _, row := range rows {
			goals = append(goals, goalFromRow(row, shares[row.ID]))
		}
		return nil
	})
	return goals, err
}

func (s *Service) detail(ctx context.Context, userID, id pgtype.UUID) (goalDetail, error) {
	var detail goalDetail
	err := s.readSnapshot(ctx, func(q *goalsdb.Queries) error {
		row, err := getGoal(ctx, q, userID, id)
		if err != nil {
			return err
		}
		milestones, err := q.ListMilestones(ctx, goalsdb.ListMilestonesParams{UserID: userID, GoalID: id})
		if err != nil {
			return err
		}
		shares := make([]int, 0, len(milestones))
		detail.Milestones = make([]Milestone, 0, len(milestones))
		for _, milestone := range milestones {
			detail.Milestones = append(detail.Milestones, milestoneFromRow(milestone))
			if !milestone.ArchivedAt.Valid {
				shares = append(shares, milestoneShare(milestone.CompletedAt.Valid))
			}
		}
		detail.Goal = goalFromRow(row, shares)
		return nil
	})
	return detail, err
}

func (s *Service) create(ctx context.Context, userID pgtype.UUID, input goalFields) (Goal, error) {
	fields, err := input.parse()
	if err != nil {
		return Goal{}, err
	}
	switch {
	case !fields.areaID.Valid:
		return Goal{}, errInvalidArea
	case !input.Title.Set:
		return Goal{}, errInvalidTitle
	case !fields.startDate.Valid || !fields.endDate.Valid:
		return Goal{}, errInvalidDate
	case !input.ProgressType.Set:
		return Goal{}, errInvalidType
	}
	var row goalsdb.Goal
	err = s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		if err := s.areas.RequireActive(ctx, tx, userID, fields.areaID); err != nil {
			return err
		}
		row, err = goalsdb.New(tx).CreateGoal(ctx, goalsdb.CreateGoalParams{
			UserID: userID, AreaID: fields.areaID, Title: fields.Title.Value, Description: fields.Description.Value,
			StartDate: fields.startDate, EndDate: fields.endDate, ProgressType: fields.ProgressType.Value,
			ManualProgress: fields.ManualProgress.Value,
		})
		return err
	})
	return goalFromRow(row, nil), err
}

func (s *Service) patch(ctx context.Context, userID, id pgtype.UUID, input goalPatch) (Goal, error) {
	fields, err := input.parse()
	if err != nil {
		return Goal{}, err
	}
	if input.Status.Set && !validStatus(input.Status.Value) {
		return Goal{}, errInvalidStatus
	}
	var goal Goal
	err = s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		q := goalsdb.New(tx)
		current, err := getGoal(ctx, q, userID, id)
		if err != nil {
			return err
		}
		change := goalUpdate(current, fields, input)
		if err := validateRange(change.StartDate, change.EndDate); err != nil {
			return err
		}
		reopening := !openStatus(current.Status) && openStatus(change.Status)
		restoring := current.ArchivedAt.Valid && !change.Archived
		if change.AreaID != current.AreaID || reopening || restoring {
			if err := s.areas.RequireActive(ctx, tx, userID, change.AreaID); err != nil {
				return err
			}
		}
		row, err := q.UpdateGoal(ctx, change)
		if err != nil {
			return err
		}
		var shares []int
		if row.ProgressType == "auto" {
			byGoal, err := loadShares(ctx, q, userID, []pgtype.UUID{id})
			if err != nil {
				return err
			}
			shares = byGoal[id]
		}
		goal = goalFromRow(row, shares)
		return nil
	})
	return goal, err
}

func goalUpdate(current goalsdb.Goal, fields parsedGoalFields, input goalPatch) goalsdb.UpdateGoalParams {
	update := goalsdb.UpdateGoalParams{
		UserID: current.UserID, ID: current.ID, AreaID: current.AreaID,
		Title: fields.Title.Or(current.Title), Description: fields.Description.Or(current.Description),
		StartDate: current.StartDate, EndDate: current.EndDate, Status: input.Status.Or(current.Status),
		ProgressType:   fields.ProgressType.Or(current.ProgressType),
		ManualProgress: fields.ManualProgress.Or(current.ManualProgress),
		Archived:       input.Archived.Or(current.ArchivedAt.Valid),
	}
	if fields.areaID.Valid {
		update.AreaID = fields.areaID
	}
	if fields.startDate.Valid {
		update.StartDate = fields.startDate
	}
	if fields.endDate.Valid {
		update.EndDate = fields.endDate
	}
	return update
}

func (s *Service) readSnapshot(ctx context.Context, read func(*goalsdb.Queries) error) error {
	// Goal and milestone reads must describe the same committed state.
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		return read(goalsdb.New(tx))
	})
}

func getGoal(ctx context.Context, q *goalsdb.Queries, userID, id pgtype.UUID) (goalsdb.Goal, error) {
	row, err := q.GetGoal(ctx, goalsdb.GetGoalParams{UserID: userID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNotFound
	}
	return row, err
}

func loadShares(ctx context.Context, q *goalsdb.Queries, userID pgtype.UUID, ids []pgtype.UUID) (map[pgtype.UUID][]int, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.ListActiveMilestoneCompletion(ctx, goalsdb.ListActiveMilestoneCompletionParams{UserID: userID, GoalIds: ids})
	if err != nil {
		return nil, err
	}
	shares := make(map[pgtype.UUID][]int)
	for _, row := range rows {
		shares[row.GoalID] = append(shares[row.GoalID], milestoneShare(row.CompletedAt.Valid))
	}
	return shares, nil
}
