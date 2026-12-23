package notes

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/notes/notesdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

// Import writes the notes of an export to an account without any, and indexes the
// links in them.
func Import(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, in *archive.Reader) error {
	q := notesdb.New(tx)
	used, err := q.HasData(ctx, userID)
	if err != nil {
		return err
	}
	if used {
		return archive.ErrNotEmpty
	}
	var sources []links.Source
	rows := archive.Read(in, archive.Table[exportedNote]{
		Name: "notes", Kind: links.TypeNote, Nullable: []string{"archivedAt"},
	}, func(row *exportedNote) (stored notesdb.RestoreNotesParams, err error) {
		if row.Title, err = validateTitle(row.Title); err != nil {
			return stored, err
		}
		if err := validateBody(row.Body); err != nil {
			return stored, err
		}
		if row.Frontmatter, err = validateFrontmatter(row.Frontmatter); err != nil {
			return stored, err
		}
		row.ID, row.Body = in.ID(row.ID), in.Text(row.Body)
		sources = append(sources, links.Source{Type: links.TypeNote, ID: row.ID, Texts: []string{row.Body}})
		return notesdb.RestoreNotesParams{
			ID: row.ID, UserID: userID, Title: row.Title, Body: row.Body, Frontmatter: row.Frontmatter,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, ArchivedAt: row.ArchivedAt,
		}, nil
	})
	if !in.OK() {
		return nil
	}
	if _, err := q.RestoreNotes(ctx, rows); err != nil {
		return err
	}
	return links.Restore(ctx, tx, userID, sources)
}
