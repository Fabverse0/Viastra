package goals

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
)

// An AchievementOrigin is the current state of a goal or milestone, from which
// the achievements module keeps the automatic achievement up to date.
type AchievementOrigin struct {
	GoalID      pgtype.UUID
	MilestoneID pgtype.UUID // Null when the goal itself is the origin.
	AreaID      pgtype.UUID
	Title       string
	// Null while it is not an achievement: not completed, or a milestone that is
	// not celebrated.
	AchievedAt pgtype.Timestamptz
}

func goalOrigin(goal goalsdb.Goal) AchievementOrigin {
	return AchievementOrigin{GoalID: goal.ID, AreaID: goal.AreaID, Title: goal.Title, AchievedAt: goal.CompletedAt}
}

func milestoneOrigin(goal goalsdb.Goal, milestone goalsdb.Milestone) AchievementOrigin {
	return AchievementOrigin{
		GoalID: goal.ID, MilestoneID: milestone.ID, AreaID: goal.AreaID, Title: milestone.Title,
		AchievedAt: achievedAt(milestone),
	}
}

func achievedAt(milestone goalsdb.Milestone) pgtype.Timestamptz {
	if !milestone.Celebrate {
		return pgtype.Timestamptz{}
	}
	return milestone.CompletedAt
}

// syncGoalAchievements also covers the milestones when the goal moved to another
// area, because their achievements take the area from the goal.
func (s *Service) syncGoalAchievements(ctx context.Context, tx pgx.Tx, user auth.User, before, after goalsdb.Goal) error {
	if before.CompletedAt.Valid || after.CompletedAt.Valid {
		if err := s.syncAchievement(ctx, tx, user, goalOrigin(after)); err != nil {
			return err
		}
	}
	if before.AreaID == after.AreaID {
		return nil
	}
	milestones, err := goalsdb.New(tx).ListMilestones(ctx, goalsdb.ListMilestonesParams{UserID: user.ID, GoalID: after.ID})
	if err != nil {
		return err
	}
	for _, milestone := range milestones {
		if achievedAt(milestone).Valid {
			if err := s.syncAchievement(ctx, tx, user, milestoneOrigin(after, milestone)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Service) syncMilestoneAchievement(ctx context.Context, tx pgx.Tx, user auth.User, before, after goalsdb.Milestone) error {
	if !achievedAt(before).Valid && !achievedAt(after).Valid {
		return nil
	}
	goal, err := getGoal(ctx, goalsdb.New(tx), user.ID, after.GoalID)
	if err != nil {
		return err
	}
	return s.syncAchievement(ctx, tx, user, milestoneOrigin(goal, after))
}
