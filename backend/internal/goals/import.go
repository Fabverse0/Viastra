package goals

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// Import writes the goals, milestones and progress entries of an export to an
// account without any. Areas must have been imported before.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	today := in.LatestDay()
	goals := archive.Read(in, archive.Table[exportedGoal]{
		Name: "goals", Kind: links.TypeGoal, Nullable: []string{"completedAt", "archivedAt", "targetValue"},
	}, func(row *exportedGoal) (stored goalsdb.RestoreGoalsParams, err error) {
		fields := goalFields{
			Title: request.Sent(row.Title), Description: request.Sent(row.Description),
			StartDate: request.Sent(*archive.Date(row.StartDate)), EndDate: request.Sent(*archive.Date(row.EndDate)),
			ProgressType: request.Sent(row.ProgressType), ManualProgress: request.Sent(row.ManualProgress), Unit: request.Sent(row.Unit),
		}
		if row.TargetValue.Valid {
			literal, err := row.TargetValue.MarshalJSON()
			if err != nil {
				return stored, err
			}
			fields.TargetValue = request.Sent(json.RawMessage(literal))
		}
		parsed, err := fields.parse()
		if err != nil {
			return stored, err
		}
		if row.ProgressType == "target" && !row.TargetValue.Valid {
			return stored, errInvalidTarget
		}
		if !validStatus(row.Status) {
			return stored, errInvalidStatus
		}
		if (row.Status == "completed") != row.CompletedAt.Valid {
			return stored, archive.Invalid("completedAt")
		}
		area, err := in.Refer("areaId", "area", &row.AreaID)
		if err != nil {
			return stored, err
		}
		if area != nil && area.Archived && openStatus(row.Status) && !row.ArchivedAt.Valid {
			return stored, archive.FieldError{Field: "areaId", Code: "area_archived"}
		}
		row.Title, row.Unit, row.Description = parsed.Title.Value, parsed.Unit.Value, in.Text(row.Description)
		in.Remember(links.TypeGoal, row.ID, archive.Facts{AchievedAt: row.CompletedAt, Title: row.Title, AreaID: row.AreaID})
		row.ID, row.UserID = in.ID(row.ID), userID
		return goalsdb.RestoreGoalsParams(*row), nil
	})
	milestones := archive.Read(in, archive.Table[exportedMilestone]{
		Name: "milestones", Kind: links.TypeMilestone, Nullable: []string{"dueDate", "completedAt", "archivedAt"},
	}, func(row *exportedMilestone) (stored goalsdb.RestoreMilestonesParams, err error) {
		if row.Title, err = validateTitle(row.Title); err != nil {
			return stored, err
		}
		if !archive.ValidPosition(row.Position) {
			return stored, archive.Invalid("position")
		}
		goal, err := in.Refer("goalId", links.TypeGoal, &row.GoalID)
		if err != nil {
			return stored, err
		}
		facts := archive.Facts{AchievedAt: achievedAt(goalsdb.Milestone(*row)), Title: row.Title, GoalID: row.GoalID}
		if goal != nil {
			facts.AreaID = goal.AreaID
		}
		in.Remember(links.TypeMilestone, row.ID, facts)
		row.ID, row.UserID = in.ID(row.ID), userID
		return goalsdb.RestoreMilestonesParams(*row), nil
	})
	entries := archive.Read(in, archive.Table[exportedEntry]{
		Name: "goalProgressEntries", Kind: "entry", Nullable: []string{"archivedAt"},
	}, func(row *exportedEntry) (stored goalsdb.RestoreEntriesParams, err error) {
		literal, err := row.Value.MarshalJSON()
		if err != nil {
			return stored, err
		}
		_, err = entryFields{
			Value: request.Sent(json.RawMessage(literal)), Note: request.Sent(row.Note), Date: request.Sent(*archive.Date(row.EntryDate)),
		}.parse(today)
		if err != nil {
			return stored, err
		}
		if _, err := in.Refer("goalId", links.TypeGoal, &row.GoalID); err != nil {
			return stored, err
		}
		row.ID, row.UserID, row.Note = in.ID(row.ID), userID, in.Text(row.Note)
		return goalsdb.RestoreEntriesParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := goalsdb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		if _, err := q.RestoreGoals(ctx, goals); err != nil {
			return err
		}
		if _, err := q.RestoreMilestones(ctx, milestones); err != nil {
			return err
		}
		_, err = q.RestoreEntries(ctx, entries)
		return err
	}
}
