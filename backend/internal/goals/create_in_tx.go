package goals

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// NewGoal is a goal with its milestones, created in one step by another module.
type NewGoal struct {
	AreaID       pgtype.UUID
	Title        string
	Description  string
	StartDate    string
	EndDate      string
	ProgressType string
	TargetValue  pgtype.Numeric
	Unit         string
	Milestones   []NewMilestone
}

// NewMilestone is one milestone of a NewGoal. DueDate is nil when it has none.
type NewMilestone struct {
	Title     string
	DueDate   *string
	Celebrate bool
}

// CleanTitle trims a goal or milestone title. It reports false for one that
// neither may have.
func CleanTitle(title string) (string, bool) {
	trimmed, err := validateTitle(title)
	return trimmed, err == nil
}

// ValidDescription reports whether a goal can store text as its description.
func ValidDescription(text string) bool {
	_, err := goalFields{Description: sent(text)}.parse()
	return err == nil
}

// ValidDate reports whether raw is a date written as YYYY-MM-DD.
func ValidDate(raw string) bool {
	_, err := parseDate(raw)
	return err == nil
}

// TitleExists reports whether the area already has a goal with this title,
// ignoring case, that starts between from and to. tx must come from the area lock.
func TitleExists(ctx context.Context, tx pgx.Tx, userID, areaID pgtype.UUID, title string, from, to time.Time) (bool, error) {
	return goalsdb.New(tx).GoalTitleExists(ctx, goalsdb.GoalTitleExistsParams{
		UserID: userID, AreaID: areaID, Title: title,
		PeriodStart: pgtype.Date{Time: from, Valid: true}, PeriodEnd: pgtype.Date{Time: to, Valid: true},
	})
}

// CreateInTx creates a goal and its milestones, in order, under the rules of the
// goals API. tx must come from the area lock, and the caller has checked there
// that the area is active. Input that the API would refuse returns a ValidationError.
func CreateInTx(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, goal NewGoal) (pgtype.UUID, error) {
	fields, err := goalFields{
		Title: sent(goal.Title), Description: sent(goal.Description),
		StartDate: sent(goal.StartDate), EndDate: sent(goal.EndDate), ProgressType: sent(goal.ProgressType),
		Unit: sent(goal.Unit),
	}.parse()
	if err != nil {
		return pgtype.UUID{}, err
	}
	if fields.ProgressType.Value == "target" && !goal.TargetValue.Valid {
		return pgtype.UUID{}, errInvalidTarget
	}
	q := goalsdb.New(tx)
	row, err := q.CreateGoal(ctx, goalsdb.CreateGoalParams{
		UserID: userID, AreaID: goal.AreaID, Title: fields.Title.Value, Description: fields.Description.Value,
		StartDate: fields.startDate, EndDate: fields.endDate, ProgressType: fields.ProgressType.Value,
		TargetValue: goal.TargetValue, Unit: fields.Unit.Value,
	})
	if err != nil {
		return pgtype.UUID{}, err
	}
	position := int32(1)
	for _, milestone := range goal.Milestones {
		title, err := validateTitle(milestone.Title)
		if err != nil {
			return pgtype.UUID{}, err
		}
		dueDate, err := optionalDate(milestone.DueDate)
		if err != nil {
			return pgtype.UUID{}, err
		}
		_, err = q.CreateMilestone(ctx, goalsdb.CreateMilestoneParams{
			UserID: userID, GoalID: row.ID, Title: title, DueDate: dueDate,
			Celebrate: milestone.Celebrate, Position: position,
		})
		if err != nil {
			return pgtype.UUID{}, err
		}
		position++
	}
	return row.ID, nil
}

func sent(value string) request.Field[string] {
	return request.Field[string]{Value: value, Set: true}
}
