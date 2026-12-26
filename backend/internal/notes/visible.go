package notes

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/notes/notesdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
)

type ReferenceText struct {
	Title string
	Body  string
}

// TextFields returns the parts that can hold references in MCP results, including archived items.
func TextFields(ctx context.Context, tx pgx.Tx, userID pgtype.UUID) (map[pgtype.UUID]ReferenceText, error) {
	rows, err := notesdb.New(tx).ListNoteTextFields(ctx, userID)
	texts := make(map[pgtype.UUID]ReferenceText, len(rows))
	for _, row := range rows {
		texts[row.ID] = ReferenceText{Title: row.Title, Body: row.Body}
	}
	return texts, err
}

// A Match is a note that was found, with the text around the match.
type Match struct {
	ID        pgtype.UUID
	Title     string
	Snippet   string
	UpdatedAt time.Time
}

// SearchAmong is Search for the notes in ids, in the caller's transaction. query comes
// from package fulltext, and skip is how many of the best matches to leave out.
func SearchAmong(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, ids []pgtype.UUID, query string, skip, limit int32) ([]Match, error) {
	rows, err := notesdb.New(tx).SearchNotesAmong(ctx, notesdb.SearchNotesAmongParams{
		UserID: userID, Ids: ids, Query: query, HeadlineOptions: fulltext.HeadlineOptions, SkipRows: skip, MaxRows: limit,
	})
	matches := make([]Match, 0, len(rows))
	for _, row := range rows {
		matches = append(matches, Match{
			ID: row.ID, Title: row.Title, Snippet: fulltext.Snippet(row.Snippet), UpdatedAt: row.UpdatedAt.Time.UTC(),
		})
	}
	return matches, err
}

// A Part is a piece of a note's body.
type Part struct {
	ID        pgtype.UUID
	Title     string
	Text      string
	Length    int // Of the whole body, in characters.
	UpdatedAt time.Time
}

// ReadPart returns up to limit characters of an unarchived note after the first skip.
// ok is false when the user has no such note.
func ReadPart(ctx context.Context, tx pgx.Tx, userID, id pgtype.UUID, skip, limit int32) (part Part, ok bool, err error) {
	row, err := notesdb.New(tx).ReadNotePart(ctx, notesdb.ReadNotePartParams{UserID: userID, ID: id, SkipChars: skip, MaxChars: limit})
	if errors.Is(err, pgx.ErrNoRows) {
		return Part{}, false, nil
	}
	return Part{
		ID: row.ID, Title: row.Title, Text: row.Part, Length: int(row.BodyLength), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}, err == nil, err
}

// ArchiveInTx archives a note in the caller's transaction. An archived one stays as it is.
func ArchiveInTx(ctx context.Context, tx pgx.Tx, userID, id pgtype.UUID) error {
	n, err := notesdb.New(tx).ArchiveNote(ctx, notesdb.ArchiveNoteParams{UserID: userID, ID: id})
	if err == nil && n == 0 {
		return errNotFound
	}
	return err
}
