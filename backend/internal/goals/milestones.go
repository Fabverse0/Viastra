package goals

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

const (
	ErrMilestoneNotFound           = errNotFound
	ErrMilestoneArchived goalError = "milestone_archived"
)

// RequireActiveMilestone checks a task link inside the shared area lock.
func RequireActiveMilestone(ctx context.Context, tx pgx.Tx, userID, id pgtype.UUID) error {
	archived, err := goalsdb.New(tx).MilestoneLinkArchived(ctx, goalsdb.MilestoneLinkArchivedParams{UserID: userID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrMilestoneNotFound
	}
	if err == nil && archived.Bool {
		return ErrMilestoneArchived
	}
	return err
}

func (s *Service) createMilestone(ctx context.Context, userID, goalID pgtype.UUID, input milestoneFields) (Milestone, error) {
	title, err := validateTitle(input.Title.Value)
	if err != nil {
		return Milestone{}, err
	}
	dueDate, err := optionalDate(input.DueDate.Value)
	if err != nil {
		return Milestone{}, err
	}
	var row goalsdb.Milestone
	err = s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		q := goalsdb.New(tx)
		if _, err := getGoal(ctx, q, userID, goalID); err != nil {
			return err
		}
		position, err := q.NextMilestonePosition(ctx, goalsdb.NextMilestonePositionParams{UserID: userID, GoalID: goalID})
		if err != nil {
			return err
		}
		row, err = q.CreateMilestone(ctx, goalsdb.CreateMilestoneParams{
			UserID: userID, GoalID: goalID, Title: title, DueDate: dueDate, Celebrate: input.Celebrate.Value, Position: position,
		})
		return err
	})
	// A new milestone has no tasks yet.
	return milestoneFromRow(row, TaskCounts{}), err
}

func (s *Service) patchMilestone(ctx context.Context, user auth.User, id pgtype.UUID, input milestonePatch) (Milestone, error) {
	if input.Title.Set {
		title, err := validateTitle(input.Title.Value)
		if err != nil {
			return Milestone{}, err
		}
		input.Title.Value = title
	}
	dueDate, err := optionalDate(input.DueDate.Value)
	if err != nil {
		return Milestone{}, err
	}
	var row goalsdb.Milestone
	var counts map[pgtype.UUID]TaskCounts
	err = s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		q := goalsdb.New(tx)
		current, err := q.GetMilestone(ctx, goalsdb.GetMilestoneParams{UserID: user.ID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		update := goalsdb.UpdateMilestoneParams{
			UserID: user.ID, ID: id, Title: input.Title.Or(current.Title), DueDate: current.DueDate,
			Celebrate: input.Celebrate.Or(current.Celebrate), Position: current.Position,
			Completed: input.Completed.Or(current.CompletedAt.Valid), Archived: input.Archived.Or(current.ArchivedAt.Valid),
		}
		if input.DueDate.Set {
			update.DueDate = dueDate
		}
		if current.ArchivedAt.Valid && !update.Archived {
			update.Position, err = q.NextMilestonePosition(ctx, goalsdb.NextMilestonePositionParams{UserID: user.ID, GoalID: current.GoalID})
			if err != nil {
				return err
			}
		}
		row, err = q.UpdateMilestone(ctx, update)
		if err != nil {
			return err
		}
		counts, err = s.taskCounts(ctx, tx, user.ID, []pgtype.UUID{id})
		if err != nil {
			return err
		}
		if err := s.syncMilestoneAchievement(ctx, tx, user, current, row); err != nil {
			return err
		}
		if current.CompletedAt.Valid == row.CompletedAt.Valid {
			return nil
		}
		kind := timeline.MilestoneReopened
		if row.CompletedAt.Valid {
			kind = timeline.MilestoneCompleted
		}
		return timeline.Append(ctx, tx, user.ID, timeline.Event{Type: kind, EntityID: row.ID, Title: row.Title})
	})
	return milestoneFromRow(row, counts[id]), err
}

func (s *Service) reorderMilestones(ctx context.Context, userID, goalID pgtype.UUID, ids []pgtype.UUID) error {
	return s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		q := goalsdb.New(tx)
		if _, err := getGoal(ctx, q, userID, goalID); err != nil {
			return err
		}
		rows, err := q.ListMilestones(ctx, goalsdb.ListMilestonesParams{UserID: userID, GoalID: goalID})
		if err != nil {
			return err
		}
		active := make(map[pgtype.UUID]struct{}, len(rows))
		for _, row := range rows {
			if !row.ArchivedAt.Valid {
				active[row.ID] = struct{}{}
			}
		}
		if len(active) != len(ids) {
			return errOrderOutdated
		}
		for _, id := range ids {
			if _, ok := active[id]; !ok {
				return errOrderOutdated
			}
			delete(active, id)
		}
		return q.ReorderMilestones(ctx, goalsdb.ReorderMilestonesParams{UserID: userID, GoalID: goalID, Ids: ids})
	})
}
