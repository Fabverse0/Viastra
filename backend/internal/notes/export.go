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

// Locate remembers the file of every note, so that texts can link to notes that are
// written later.
func Locate(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	rows, err := notesdb.New(tx).LocateNotes(ctx, userID)
	for _, row := range rows {
		out.Remember(row.ID, out.Path(archive.Folder("notes", row.ArchivedAt), row.Title, row.ID), row.Title)
	}
	return err
}

// Export writes the user's notes, with one Markdown file per note. Locate, and what
// notes link to, must have come before.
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
		content = append(content, out.ResolveLinks(row.Body)...)
		if err := out.WriteFile(out.FilePath(row.ID), row.UpdatedAt, content); err != nil {
			return err
		}
	}
	return nil
}
