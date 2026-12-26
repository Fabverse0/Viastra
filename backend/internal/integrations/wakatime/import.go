package wakatime

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/integrations/wakatime/wakatimedb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

// Import writes the coding time of an export to an account without any. The user
// connects WakaTime again after it.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	known := map[int64]bool{}
	days := archive.Read(in, archive.Table[exportedDay]{
		Name: "codingDays", Kind: timeline.EntityCodingDay, Optional: true,
	}, func(row *exportedDay) (stored wakatimedb.RestoreCodingDaysParams, err error) {
		if at := row.Day.Time.Unix(); known[at] || row.Day.Time.After(in.LatestDay()) {
			return stored, archive.Invalid("day")
		}
		known[row.Day.Time.Unix()] = true
		row.ID, row.UserID = in.ID(row.ID), userID
		return wakatimedb.RestoreCodingDaysParams(*row), nil
	})
	type key struct {
		day     pgtype.UUID
		project string
	}
	counted := map[key]bool{}
	times := archive.Read(in, archive.Table[exportedTime]{
		Name: "codingTimes", Optional: true,
	}, func(row *exportedTime) (stored wakatimedb.RestoreCodingTimesParams, err error) {
		if _, err := in.Refer("codingDayId", timeline.EntityCodingDay, &row.CodingDayID); err != nil {
			return stored, err
		}
		if at := (key{row.CodingDayID, row.Project}); counted[at] || projectName(&row.Project) != row.Project {
			return stored, archive.Invalid("project")
		}
		counted[key{row.CodingDayID, row.Project}] = true
		if row.Seconds < 1 || row.Seconds > maxSeconds {
			return stored, archive.Invalid("seconds")
		}
		row.UserID = userID
		return wakatimedb.RestoreCodingTimesParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := wakatimedb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		if _, err := q.RestoreCodingDays(ctx, days); err != nil {
			return err
		}
		_, err = q.RestoreCodingTimes(ctx, times)
		return err
	}
}
