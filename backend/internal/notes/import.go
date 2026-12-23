package notes

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"errors"
	"io"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/notes/notesdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

// Import writes the notes of an export to an account without any, and indexes the
// links in them.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	var index links.Batch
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
		if row.Frontmatter, err = mapLinks(in, row.Frontmatter); err != nil {
			return stored, errInvalidFrontmatter
		}
		row.ID, row.Body = in.ID(row.ID), in.Text(row.Body)
		if err := index.Add(in, userID, links.TypeNote, row.ID, row.Body); err != nil {
			return stored, err
		}
		return notesdb.RestoreNotesParams{
			ID: row.ID, UserID: userID, Title: row.Title, Body: row.Body, Frontmatter: row.Frontmatter,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, ArchivedAt: row.ArchivedAt,
		}, nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := notesdb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		if _, err := q.RestoreNotes(ctx, rows); err != nil {
			return err
		}
		return index.Store(ctx, tx)
	}
}

// mapLinks gives the links in the values of a frontmatter the new IDs. Everything else
// stays as it is written, numbers included. So do the names, because two of them can
// differ only in how an ID is written, and would become the same.
func mapLinks(in *archive.Reader, frontmatter []byte) ([]byte, error) {
	var mapped bytes.Buffer
	dec, enc := jsontext.NewDecoder(bytes.NewReader(frontmatter)), jsontext.NewEncoder(&mapped)
	for {
		token, err := dec.ReadToken()
		if errors.Is(err, io.EOF) {
			return mapped.Bytes(), nil
		}
		if err != nil {
			return nil, err
		}
		// Names and values take turns in an object, and this token is counted already.
		parent, count := dec.StackIndex(dec.StackDepth())
		isName := parent == '{' && count%2 == 1
		if token.Kind() == '"' && !isName {
			token = jsontext.String(in.Text(token.String()))
		}
		if err := enc.WriteToken(token); err != nil {
			return nil, err
		}
	}
}
