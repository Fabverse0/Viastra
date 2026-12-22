package notes

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/notes/notesdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedNote struct {
	ID          pgtype.UUID        `json:"id"`
	Title       string             `json:"title"`
	Body        string             `json:"body"`
	Frontmatter []byte             `json:"frontmatter"`
	CreatedAt   pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt  pgtype.Timestamptz `json:"archivedAt"`
}

// Export writes the user's notes, with one Markdown file per note.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := notesdb.New(tx)
	if err := out.Table("notes"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last notesdb.ExportNotesRow) ([]notesdb.ExportNotesRow, error) {
		return q.ExportNotes(ctx, notesdb.ExportNotesParams{UserID: userID, AfterID: last.ID, MaxRows: archive.PageSize})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedNote(row)); err != nil {
			return err
		}
		path := out.Path(archive.Folder("notes", row.ArchivedAt), row.Title, row.ID)
		out.Remember(row.ID, path, row.Title)

		// The user's own properties come first and win. The prefix keeps the added
		// ones apart from common names such as title and id.
		var front archive.Frontmatter
		front.SetAll(row.Frontmatter)
		front.Set("viastra_id", row.ID)
		front.Set("viastra_title", row.Title)
		front.SetOptional("viastra_created", out.Time(row.CreatedAt))
		front.SetOptional("viastra_updated", out.Time(row.UpdatedAt))
		front.SetOptional("viastra_archived", out.Time(row.ArchivedAt))
		content, err := front.Bytes()
		if err != nil {
			return err
		}
		if err := out.WriteFile(path, row.UpdatedAt, append(content, row.Body...)); err != nil {
			return err
		}
	}
	return nil
}
