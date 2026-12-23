package dailylog

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/dailylog/dailylogdb"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// Import writes the daily logs of an export to an account without any, and indexes
// the links in them.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	var sources []links.Source
	days := map[time.Time]bool{}
	rows := archive.Read(in, archive.Table[exportedLog]{
		Name: "dailyLogs", Kind: links.TypeDailyLog, Nullable: []string{"mood"},
	}, func(row *exportedLog) (stored dailylogdb.RestoreLogsParams, err error) {
		fields := patchInput{MoodTags: request.Sent(row.MoodTags), Note: request.Sent(row.Note), Gratitude: request.Sent(row.Gratitude)}
		if row.Mood.Valid {
			fields.Mood = request.SentOrNull(&row.Mood.Int16)
		}
		params, err := fields.params()
		if err != nil {
			return stored, err
		}
		if row.LogDate.Time.After(in.LatestDay()) {
			return stored, errDateInFuture
		}
		if days[row.LogDate.Time] {
			return stored, archive.FieldError{Field: "logDate", Code: "duplicate_date"}
		}
		days[row.LogDate.Time] = true
		row.ID, row.UserID, row.MoodTags = in.ID(row.ID), userID, params.MoodTags
		row.Note, row.Gratitude = in.Text(row.Note), in.Text(row.Gratitude)
		sources = append(sources, links.Source{Type: links.TypeDailyLog, ID: row.ID, Texts: []string{row.Note, row.Gratitude}})
		return dailylogdb.RestoreLogsParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := dailylogdb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		if _, err := q.RestoreLogs(ctx, rows); err != nil {
			return err
		}
		return links.Restore(ctx, tx, userID, sources)
	}
}
