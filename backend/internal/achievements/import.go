package achievements

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/achievements/achievementsdb"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// Import writes the achievements of an export to an account without any. Withdrawn
// ones come along, because completing their goal again brings them back. Areas and
// goals must have been imported before.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	if !in.Has("achievements") {
		return createMissing(userID, in)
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
			if source != nil && source.AchievedAt.Valid == row.WithdrawnAt.Valid {
				return stored, archive.Invalid("withdrawnAt")
			}
		default:
			return stored, errInvalidSource
		}
		row.ID, row.UserID = in.ID(row.ID), userID
		row.Title, row.Evidence, row.Description = fields.Title.String, fields.Evidence, in.Text(row.Description)
		return achievementsdb.RestoreAchievementsParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error { return restore(ctx, tx, userID, rows) }
}

// createMissing gives the goals and milestones of a file that is older than this module
// the achievements that Sync would have made. Migration 00013 did the same for data
// that was in the database at the time.
func createMissing(userID pgtype.UUID, in *archive.Reader) archive.Write {
	type origin struct {
		*archive.Facts
		goal, milestone pgtype.UUID
	}
	var origins []origin
	for id, goal := range in.Remembered(links.TypeGoal) {
		origins = append(origins, origin{goal, id, pgtype.UUID{}})
	}
	for id, milestone := range in.Remembered(links.TypeMilestone) {
		origins = append(origins, origin{milestone, milestone.GoalID, id})
	}
	origins = slices.DeleteFunc(origins, func(o origin) bool { return !o.AchievedAt.Valid })
	slices.SortFunc(origins, func(a, b origin) int { return a.AchievedAt.Time.Compare(b.AchievedAt.Time) })
	rows := make([]achievementsdb.RestoreAchievementsParams, 0, len(origins))
	for _, o := range origins {
		rows = append(rows, achievementsdb.RestoreAchievementsParams{
			UserID: userID, Source: "auto", GoalID: o.goal, MilestoneID: o.milestone, AreaID: o.AreaID,
			Title: o.Title, AchievedOn: pgDate(day.Of(o.AchievedAt.Time, in.Zone)), Evidence: []byte("[]"),
			CreatedAt: in.Now(), UpdatedAt: in.Now(),
		})
	}
	in.Create("achievements", len(rows))
	return func(ctx context.Context, tx pgx.Tx) error {
		ids, err := achievementsdb.New(tx).NewIDs(ctx, int32(len(rows))) //nolint:gosec // A file has far fewer rows.
		if err != nil {
			return err
		}
		for i, id := range ids {
			rows[i].ID = id
		}
		return restore(ctx, tx, userID, rows)
	}
}

func restore(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, rows []achievementsdb.RestoreAchievementsParams) error {
	q := achievementsdb.New(tx)
	used, err := q.HasData(ctx, userID)
	if err != nil {
		return err
	}
	if used {
		return archive.ErrNotEmpty
	}
	_, err = q.RestoreAchievements(ctx, rows)
	return err
}
