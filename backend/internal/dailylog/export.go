package dailylog

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/dailylog/dailylogdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedLog struct {
	ID        pgtype.UUID        `json:"id"`
	UserID    pgtype.UUID        `json:"-"`
	LogDate   pgtype.Date        `json:"logDate"`
	Mood      pgtype.Int2        `json:"mood"`
	MoodTags  []string           `json:"moodTags"`
	Note      string             `json:"note"`
	Gratitude string             `json:"gratitude"`
	CreatedAt pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt pgtype.Timestamptz `json:"updatedAt"`
}

// Locate remembers the file of every log, so that texts can link to logs that are
// written later.
func Locate(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	rows, err := dailylogdb.New(tx).LocateLogs(ctx, userID)
	for _, row := range rows {
		date := *archive.Date(row.LogDate)
		out.Remember(row.ID, "daily-logs/"+date, date)
	}
	return err
}

// Export writes the user's daily logs, with one Markdown file per date. The
// file names are those of Obsidian's daily notes. Locate, and what logs link to,
// must have come before.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := dailylogdb.New(tx)
	if err := out.Table("dailyLogs"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last dailylogdb.ExportLogsRow) ([]dailylogdb.ExportLogsRow, error) {
		return q.ExportLogs(ctx, dailylogdb.ExportLogsParams{UserID: userID, AfterDate: last.LogDate, MaxRows: archive.PageSize})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedLog(row)); err != nil {
			return err
		}
		date := *archive.Date(row.LogDate)
		sel := out.Selection()
		mood := !sel.NoMood && (row.Mood.Valid || len(row.MoodTags) > 0)
		text := !sel.NoLogText && (strings.TrimSpace(row.Note) != "" || strings.TrimSpace(row.Gratitude) != "")
		// With one of the two left out, a day that has nothing of the other has no file.
		partial := sel.NoMood || sel.NoLogText
		if partial && !mood && !text {
			continue
		}
		var front archive.Frontmatter
		front.Set("type", "daily-log")
		front.Set("id", row.ID)
		front.Set("date", date)
		if mood && row.Mood.Valid {
			front.Set("mood", row.Mood.Int16)
		}
		if mood && len(row.MoodTags) > 0 {
			front.Set("moodTags", row.MoodTags)
		}
		// The times would tell when the part that is left out was written.
		if !partial {
			front.SetOptional("createdAt", out.Time(row.CreatedAt))
			front.SetOptional("updatedAt", out.Time(row.UpdatedAt))
		}
		content, err := front.Bytes()
		if err != nil {
			return err
		}
		content = append(content, "\n# "+date+"\n"...)
		if text && strings.TrimSpace(row.Gratitude) != "" {
			content = append(content, "\n## Gratitude\n\n"+archive.Quoted(out.ResolveLinks(row.Gratitude))...)
		}
		// Last, because the note is the only text that is not quoted.
		if text && strings.TrimSpace(row.Note) != "" {
			content = append(content, "\n## Note\n\n"+archive.Text(out.ResolveLinks(row.Note))...)
		}
		if err := out.WriteFile(out.FilePath(row.ID), row.UpdatedAt, content); err != nil {
			return err
		}
	}
	return nil
}
