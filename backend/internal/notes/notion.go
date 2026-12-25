package notes

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/notes/notesdb"
)

// An ImportedNote was written in another app.
type ImportedNote struct {
	ID                   pgtype.UUID
	Title, Body          string
	Frontmatter          []byte
	CreatedAt, UpdatedAt time.Time
}

// Check applies the rules of the notes API. The error matches ErrInvalidInput.
func (n *ImportedNote) Check() error {
	title, err := validateTitle(n.Title)
	if err != nil {
		return ErrInvalidInput
	}
	front, err := validateFrontmatter(n.Frontmatter)
	if err != nil || validateBody(n.Body) != nil {
		return ErrInvalidInput
	}
	n.Title, n.Frontmatter = title, front
	return nil
}

// NotionNotes returns the notes that came from Notion, archived ones included, by the
// notion_id in their frontmatter.
func (s *Service) NotionNotes(ctx context.Context, userID pgtype.UUID) (map[string]pgtype.UUID, error) {
	return notionNotes(ctx, s.queries, userID)
}

func notionNotes(ctx context.Context, q *notesdb.Queries, userID pgtype.UUID) (map[string]pgtype.UUID, error) {
	rows, err := q.ListNotionNotes(ctx, userID)
	found := make(map[string]pgtype.UUID, len(rows))
	for _, row := range rows {
		found[row.NotionID] = row.ID
	}
	return found, err
}

// A NotionImport adds many notes in one transaction.
type NotionImport struct {
	// Existing holds what NotionNotes returns. It does not change until the import ends.
	Existing map[string]pgtype.UUID

	userID pgtype.UUID
	tx     pgx.Tx
	q      *notesdb.Queries
}

// ImportNotion runs an import. Everything it adds is stored, or nothing when run
// returns an error. Another import of the same user waits for it.
func (s *Service) ImportNotion(ctx context.Context, userID pgtype.UUID, run func(*NotionImport) error) error {
	return importNotion(ctx, s.pool, userID, run)
}

func importNotion(ctx context.Context, pool *pgxpool.Pool, userID pgtype.UUID, run func(*NotionImport) error) error {
	// Each statement after the locks sees what their previous holder has stored.
	return pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		if err := auth.HoldOffImport(ctx, tx, userID); err != nil {
			return err
		}
		q := notesdb.New(tx)
		if err := q.LockNotionImport(ctx, userID); err != nil {
			return err
		}
		existing, err := notionNotes(ctx, q, userID)
		if err != nil {
			return err
		}
		return run(&NotionImport{Existing: existing, userID: userID, tx: tx, q: q})
	})
}

// NewIDs returns IDs for notes that link to each other before any of them is stored.
func (n *NotionImport) NewIDs(ctx context.Context, amount int) ([]pgtype.UUID, error) {
	return n.q.NewNoteIDs(ctx, int32(amount)) //nolint:gosec // An import has far fewer notes.
}

// Add stores notes that have passed Check. They are not in the timeline, because they
// were not written today.
func (n *NotionImport) Add(ctx context.Context, notes []ImportedNote) error {
	var index links.Batch
	rows := make([]notesdb.RestoreNotesParams, 0, len(notes))
	for _, note := range notes {
		rows = append(rows, notesdb.RestoreNotesParams{
			ID: note.ID, UserID: n.userID, Title: note.Title, Body: note.Body, Frontmatter: note.Frontmatter,
			CreatedAt: pgtype.Timestamptz{Time: note.CreatedAt, Valid: true},
			UpdatedAt: pgtype.Timestamptz{Time: note.UpdatedAt, Valid: true},
		})
		index.AddNew(n.userID, links.TypeNote, note.ID, note.Body)
	}
	if _, err := n.q.RestoreNotes(ctx, rows); err != nil {
		return err
	}
	return index.Store(ctx, n.tx)
}
