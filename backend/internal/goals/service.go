// Package goals manages goals, their milestones, and computed progress.
package goals

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

type areaService interface {
	WithLock(context.Context, pgtype.UUID, func(pgx.Tx) error) error
	RequireActive(context.Context, pgx.Tx, pgtype.UUID, pgtype.UUID) error
}

type Service struct {
	pool            *pgxpool.Pool
	areas           areaService
	now             func() time.Time
	countTasks      func(context.Context, pgx.Tx, pgtype.UUID, []pgtype.UUID) (map[pgtype.UUID]TaskCounts, error)
	syncAchievement func(context.Context, pgx.Tx, auth.User, AchievementOrigin) error
}

func NewService(
	pool *pgxpool.Pool, areas areaService,
	countTasks func(context.Context, pgx.Tx, pgtype.UUID, []pgtype.UUID) (map[pgtype.UUID]TaskCounts, error),
	syncAchievement func(context.Context, pgx.Tx, auth.User, AchievementOrigin) error,
) *Service {
	return &Service{pool: pool, areas: areas, countTasks: countTasks, syncAchievement: syncAchievement, now: time.Now}
}

// HasOpenGoals checks whether the area can be archived inside the shared transaction.
func HasOpenGoals(ctx context.Context, tx pgx.Tx, userID, areaID pgtype.UUID) (bool, error) {
	return goalsdb.New(tx).HasOpenGoals(ctx, goalsdb.HasOpenGoalsParams{UserID: userID, AreaID: areaID})
}

func (s *Service) list(ctx context.Context, params goalsdb.ListGoalsParams) ([]Goal, error) {
	var goals []Goal
	err := s.readSnapshot(ctx, func(tx pgx.Tx) error {
		rows, err := goalsdb.New(tx).ListGoals(ctx, params)
		if err != nil {
			return err
		}
		goals, err = s.withProgress(ctx, tx, params.UserID, rows)
		return err
	})
	return goals, err
}

// ListOpen returns active and paused unarchived goals with their current progress.
func (s *Service) ListOpen(ctx context.Context, userID pgtype.UUID, areaIDs []pgtype.UUID) ([]Goal, error) {
	var goals []Goal
	err := s.readSnapshot(ctx, func(tx pgx.Tx) error {
		rows, err := goalsdb.New(tx).ListOpenGoals(ctx, goalsdb.ListOpenGoalsParams{UserID: userID, AreaIds: areaIDs})
		if err != nil {
			return err
		}
		goals, err = s.withProgress(ctx, tx, userID, rows)
		return err
	})
	return goals, err
}

func (s *Service) withProgress(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, rows []goalsdb.Goal) ([]Goal, error) {
	ids := make([]pgtype.UUID, 0, len(rows))
	var targetIDs []pgtype.UUID
	for _, row := range rows {
		ids = append(ids, row.ID)
		if row.ProgressType == "target" {
			targetIDs = append(targetIDs, row.ID)
		}
	}
	activities, err := s.loadActivity(ctx, tx, userID, ids)
	if err != nil {
		return nil, err
	}
	targets, err := loadTargets(ctx, goalsdb.New(tx), userID, targetIDs)
	if err != nil {
		return nil, err
	}
	goals := make([]Goal, 0, len(rows))
	for _, row := range rows {
		goals = append(goals, goalFromRow(row, activities[row.ID], targets[row.ID]))
	}
	return goals, nil
}

func (s *Service) detail(ctx context.Context, userID, id pgtype.UUID) (goalDetail, error) {
	var detail goalDetail
	err := s.readSnapshot(ctx, func(tx pgx.Tx) error {
		q := goalsdb.New(tx)
		row, err := getGoal(ctx, q, userID, id)
		if err != nil {
			return err
		}
		milestones, err := q.ListMilestones(ctx, goalsdb.ListMilestonesParams{UserID: userID, GoalID: id})
		if err != nil {
			return err
		}
		ids := make([]pgtype.UUID, 0, len(milestones))
		for _, milestone := range milestones {
			ids = append(ids, milestone.ID)
		}
		counts, err := s.taskCounts(ctx, tx, userID, ids)
		if err != nil {
			return err
		}
		active := make([]goalsdb.ListActiveMilestoneCompletionRow, 0, len(milestones))
		detail.Milestones = make([]Milestone, 0, len(milestones))
		for _, milestone := range milestones {
			detail.Milestones = append(detail.Milestones, milestoneFromRow(milestone, counts[milestone.ID]))
			if !milestone.ArchivedAt.Valid {
				active = append(active, goalsdb.ListActiveMilestoneCompletionRow{
					ID: milestone.ID, GoalID: id, CompletedAt: milestone.CompletedAt,
				})
			}
		}
		activities, err := s.activities(ctx, tx, userID, []pgtype.UUID{id}, active, counts)
		if err != nil {
			return err
		}
		detail.Goal, err = goalWithTargets(ctx, q, row, activities[id])
		return err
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
	case fields.ProgressType.Value == "target" && !fields.targetValue.Valid:
		return Goal{}, errInvalidTarget
	}
	var goal Goal
	err = s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		if err := s.areas.RequireActive(ctx, tx, userID, fields.areaID); err != nil {
			return err
		}
		q := goalsdb.New(tx)
		row, err := q.CreateGoal(ctx, goalsdb.CreateGoalParams{
			UserID: userID, AreaID: fields.areaID, Title: fields.Title.Value, Description: fields.Description.Value,
			StartDate: fields.startDate, EndDate: fields.endDate, ProgressType: fields.ProgressType.Value,
			ManualProgress: fields.ManualProgress.Value, TargetValue: fields.targetValue, Unit: fields.Unit.Value,
		})
		if err != nil {
			return err
		}
		goal, err = goalWithTargets(ctx, q, row, activity{})
		return err
	})
	return goal, err
}

func (s *Service) patch(ctx context.Context, user auth.User, id pgtype.UUID, input goalPatch) (Goal, error) {
	fields, err := input.parse()
	if err != nil {
		return Goal{}, err
	}
	if input.Status.Set && !validStatus(input.Status.Value) {
		return Goal{}, errInvalidStatus
	}
	var goal Goal
	err = s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		q := goalsdb.New(tx)
		current, err := getGoal(ctx, q, user.ID, id)
		if err != nil {
			return err
		}
		change := goalUpdate(current, fields, input)
		if change.ProgressType == "target" && !change.TargetValue.Valid {
			return errInvalidTarget
		}
		if err := validateRange(change.StartDate, change.EndDate); err != nil {
			return err
		}
		reopening := !openStatus(current.Status) && openStatus(change.Status)
		restoring := current.ArchivedAt.Valid && !change.Archived
		if change.AreaID != current.AreaID || reopening || restoring {
			if err := s.areas.RequireActive(ctx, tx, user.ID, change.AreaID); err != nil {
				return err
			}
		}
		row, err := q.UpdateGoal(ctx, change)
		if err != nil {
			return err
		}
		activities, err := s.loadActivity(ctx, tx, user.ID, []pgtype.UUID{id})
		if err != nil {
			return err
		}
		goal, err = goalWithTargets(ctx, q, row, activities[id])
		if err != nil {
			return err
		}
		if err := s.syncGoalAchievements(ctx, tx, user, current, row); err != nil {
			return err
		}
		wasCompleted, completed := current.Status == "completed", row.Status == "completed"
		if wasCompleted != completed {
			kind := timeline.GoalReopened
			if completed {
				kind = timeline.GoalCompleted
			}
			return timeline.Append(ctx, tx, user.ID, timeline.Event{Type: kind, EntityID: row.ID, Title: row.Title})
		}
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
		TargetValue:    current.TargetValue,
		Unit:           fields.Unit.Or(current.Unit),
		Archived:       input.Archived.Or(current.ArchivedAt.Valid),
	}
	if fields.targetValue.Valid {
		update.TargetValue = fields.targetValue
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

func (s *Service) readSnapshot(ctx context.Context, read func(pgx.Tx) error) error {
	// Goal progress must use milestones, tasks and entries from the same snapshot.
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, s.pool, opts, read)
}

func goalWithTargets(ctx context.Context, q *goalsdb.Queries, row goalsdb.Goal, seen activity) (Goal, error) {
	var target goalsdb.TargetProgressRow
	if row.ProgressType == "target" {
		targets, err := loadTargets(ctx, q, row.UserID, []pgtype.UUID{row.ID})
		if err != nil {
			return Goal{}, err
		}
		target = targets[row.ID]
	}
	return goalFromRow(row, seen, target), nil
}

func loadTargets(ctx context.Context, q *goalsdb.Queries, userID pgtype.UUID, ids []pgtype.UUID) (map[pgtype.UUID]goalsdb.TargetProgressRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := q.TargetProgress(ctx, goalsdb.TargetProgressParams{UserID: userID, GoalIds: ids})
	if err != nil {
		return nil, err
	}
	targets := make(map[pgtype.UUID]goalsdb.TargetProgressRow, len(rows))
	for _, row := range rows {
		targets[row.GoalID] = row
	}
	return targets, nil
}

func getGoal(ctx context.Context, q *goalsdb.Queries, userID, id pgtype.UUID) (goalsdb.Goal, error) {
	row, err := q.GetGoal(ctx, goalsdb.GetGoalParams{UserID: userID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		err = errNotFound
	}
	return row, err
}

// loadActivity reads in a fixed number of queries, however many goals there are.
func (s *Service) loadActivity(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, ids []pgtype.UUID) (map[pgtype.UUID]activity, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := goalsdb.New(tx).ListActiveMilestoneCompletion(ctx, goalsdb.ListActiveMilestoneCompletionParams{UserID: userID, GoalIds: ids})
	if err != nil {
		return nil, err
	}
	milestones := make([]pgtype.UUID, 0, len(rows))
	for _, row := range rows {
		milestones = append(milestones, row.ID)
	}
	counts, err := s.taskCounts(ctx, tx, userID, milestones)
	if err != nil {
		return nil, err
	}
	return s.activities(ctx, tx, userID, ids, rows, counts)
}

func (s *Service) taskCounts(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, milestones []pgtype.UUID) (map[pgtype.UUID]TaskCounts, error) {
	if len(milestones) == 0 || s.countTasks == nil {
		return nil, nil
	}
	return s.countTasks(ctx, tx, userID, milestones)
}

// activities joins the active milestones of these goals with their tasks and the
// goals' entries.
func (s *Service) activities(
	ctx context.Context, tx pgx.Tx, userID pgtype.UUID, ids []pgtype.UUID, rows []goalsdb.ListActiveMilestoneCompletionRow,
	counts map[pgtype.UUID]TaskCounts,
) (map[pgtype.UUID]activity, error) {
	entries, err := goalsdb.New(tx).LastEntryTimes(ctx, goalsdb.LastEntryTimesParams{UserID: userID, GoalIds: ids})
	if err != nil {
		return nil, err
	}
	seen := make(map[pgtype.UUID]activity, len(ids))
	for _, row := range rows {
		goal := seen[row.GoalID]
		goal.shares = append(goal.shares, milestoneShare(row.CompletedAt.Valid, counts[row.ID]))
		goal.progressed(row.CompletedAt)
		goal.progressed(counts[row.ID].LastDoneAt)
		seen[row.GoalID] = goal
	}
	for _, entry := range entries {
		goal := seen[entry.GoalID]
		goal.progressed(entry.LastAddedAt)
		seen[entry.GoalID] = goal
	}
	return seen, nil
}
