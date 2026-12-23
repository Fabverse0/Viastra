package achievements

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/achievements/achievementsdb"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// Import writes the achievements of an export to an account without any. Withdrawn
// ones come along, because completing their goal again brings them back. Areas and
// goals must have been imported before.
func Import(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, in *archive.Reader) error {
	q := achievementsdb.New(tx)
	used, err := q.HasData(ctx, userID)
	if err != nil {
		return err
	}
	if used {
		return archive.ErrNotEmpty
	}
	type origin struct{ goal, milestone pgtype.UUID }
	origins := map[origin]bool{}
	rows := archive.Read(in, archive.Table[exportedAchievement]{
		Name: "achievements", Kind: links.TypeAchievement, Optional: true,
		Nullable: []string{"goalId", "milestoneId", "areaId", "linkedinPostedOn", "withdrawnAt", "archivedAt"},
	}, func(row *exportedAchievement) (stored achievementsdb.RestoreAchievementsParams, err error) {
		fields, err := achievementFields{
			Title: request.Sent(row.Title), Description: request.Sent(row.Description), Date: request.Sent(*archive.Date(row.AchievedOn)),
			Evidence: request.Sent(json.RawMessage(row.Evidence)), LinkedInPostedOn: request.SentOrNull(archive.Date(row.LinkedinPostedOn)),
		}.parse()
		if err != nil {
			return stored, err
		}
		if err := refuseFuture(fields, achievementsdb.Achievement{}, in.LatestDay()); err != nil {
			return stored, err
		}
		if _, err := in.Refer("areaId", "area", &row.AreaID); err != nil {
			return stored, err
		}
		source, err := in.Refer("goalId", links.TypeGoal, &row.GoalID)
		if err != nil {
			return stored, err
		}
		milestone, err := in.Refer("milestoneId", links.TypeMilestone, &row.MilestoneID)
		if err != nil {
			return stored, err
		}
		if milestone != nil && milestone.GoalID != row.GoalID {
			return stored, archive.Invalid("milestoneId")
		}
		if row.MilestoneID.Valid {
			source = milestone
		}
		switch row.Source {
		case "manual":
			if row.GoalID.Valid || row.MilestoneID.Valid || row.WithdrawnAt.Valid {
				return stored, errInvalidSource
			}
		case "auto":
			from := origin{row.GoalID, row.MilestoneID}
			if !row.GoalID.Valid || origins[from] {
				return stored, errInvalidSource
			}
			origins[from] = true
			// It is withdrawn exactly while its goal or milestone is not completed.
			if source != nil && source.Achieved == row.WithdrawnAt.Valid {
				return stored, archive.Invalid("withdrawnAt")
			}
		default:
			return stored, errInvalidSource
		}
		row.ID, row.UserID = in.ID(row.ID), userID
		row.Title, row.Evidence, row.Description = fields.Title.String, fields.Evidence, in.Text(row.Description)
		return achievementsdb.RestoreAchievementsParams(*row), nil
	})
	if !in.OK() {
		return nil
	}
	_, err = q.RestoreAchievements(ctx, rows)
	return err
}
