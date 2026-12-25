// Package notes manages each person's Markdown notes.
package notes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/notes/notesdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

type Note struct {
	ID          pgtype.UUID     `json:"id"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	Frontmatter json.RawMessage `json:"frontmatter"`
	CreatedAt   time.Time       `json:"createdAt"`
	UpdatedAt   time.Time       `json:"updatedAt"`
	ArchivedAt  *time.Time      `json:"archivedAt"`
}

// A Summary is a note in a list, without its full body.
type Summary struct {
	ID         pgtype.UUID `json:"id"`
	Title      string      `json:"title"`
	Excerpt    string      `json:"excerpt"`
	UpdatedAt  time.Time   `json:"updatedAt"`
	ArchivedAt *time.Time  `json:"archivedAt"`
}

type Page struct {
	Notes      []Summary `json:"notes"`
	NextCursor *string   `json:"nextCursor"`
}

type Service struct {
	pool    *pgxpool.Pool
	queries *notesdb.Queries
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool, queries: notesdb.New(pool)}
}

func (s *Service) list(ctx context.Context, userID pgtype.UUID, query listQuery) (Page, error) {
	// One extra row shows whether another page follows.
	params := notesdb.ListNotesParams{
		UserID: userID, Archived: query.archived, MaxRows: int32(query.limit) + 1, //nolint:gosec // At most maxLimit.
		BeforeUpdatedAt: query.after.updatedAt, BeforeID: query.after.id,
	}
	var rows []notesdb.ListNotesRow
	var err error
	if query.search == "" {
		rows, err = s.queries.ListNotes(ctx, params)
	} else {
		var parsed string
		parsed, err = fulltext.Parse(ctx, s.pool, query.search)
		if errors.Is(err, fulltext.ErrInvalidQuery) {
			err = errInvalidQuery
		}
		if err != nil {
			return Page{}, err
		}
		var found []notesdb.SearchNotesRow
		found, err = s.queries.SearchNotes(ctx, notesdb.SearchNotesParams{
			UserID: params.UserID, Archived: params.Archived, MaxRows: params.MaxRows,
			BeforeUpdatedAt: params.BeforeUpdatedAt, BeforeID: params.BeforeID, Query: parsed,
		})
		for _, row := range found {
			rows = append(rows, notesdb.ListNotesRow(row))
		}
	}
	if err != nil {
		return Page{}, err
	}

	var page Page
	if len(rows) > query.limit {
		rows = rows[:query.limit]
		last := rows[len(rows)-1]
		next := encodeCursor(last.UpdatedAt.Time, last.ID)
		page.NextCursor = &next
	}
	page.Notes = make([]Summary, 0, len(rows))
	for _, row := range rows {
		page.Notes = append(page.Notes, Summary{
			ID: row.ID, Title: row.Title, Excerpt: row.Excerpt,
			UpdatedAt: row.UpdatedAt.Time.UTC(), ArchivedAt: optionalTime(row.ArchivedAt),
		})
	}
	return page, nil
}

func (s *Service) get(ctx context.Context, userID, id pgtype.UUID) (Note, error) {
	row, err := s.queries.GetNote(ctx, notesdb.GetNoteParams{UserID: userID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Note{}, errNotFound
	}
	if err != nil {
		return Note{}, err
	}
	return fromRow(row), nil
}

// CreateInTx creates a note inside the caller's transaction. A title or content
// that the notes API would refuse returns an error matching ErrInvalidInput.
func (s *Service) CreateInTx(ctx context.Context, tx pgx.Tx, user auth.User, title, content string) (pgtype.UUID, error) {
	note, err := insert(ctx, tx, user.ID, noteFields{
		Title: request.Field[string]{Value: title, Set: true},
		Body:  request.Field[string]{Value: content, Set: true},
	})
	if refused, ok := errors.AsType[noteError](err); ok {
		err = fmt.Errorf("%w: %w", ErrInvalidInput, refused)
	}
	return note.ID, err
}

func (s *Service) create(ctx context.Context, userID pgtype.UUID, input noteFields) (Note, error) {
	var note Note
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		note, err = insert(ctx, tx, userID, input)
		return err
	})
	return note, err
}

func insert(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, input noteFields) (Note, error) {
	title, err := validateTitle(input.Title.Value)
	if err != nil {
		return Note{}, err
	}
	if err := validateBody(input.Body.Value); err != nil {
		return Note{}, err
	}
	frontmatter := []byte("{}")
	if input.Frontmatter.Set {
		if frontmatter, err = validateFrontmatter(input.Frontmatter.Value); err != nil {
			return Note{}, err
		}
	}
	row, err := notesdb.New(tx).CreateNote(ctx, notesdb.CreateNoteParams{
		UserID: userID, Title: title, Body: input.Body.Value, Frontmatter: frontmatter,
	})
	if err != nil {
		return Note{}, err
	}
	if err := timeline.Append(ctx, tx, userID, timeline.Event{
		Type: timeline.NoteCreated, EntityID: row.ID, Title: row.Title,
	}); err != nil {
		return Note{}, err
	}
	return fromRow(notesdb.GetNoteRow(row)), links.Save(ctx, tx, userID, links.TypeNote, row.ID, row.Body)
}

func (s *Service) patch(ctx context.Context, userID, id pgtype.UUID, input patchInput) (Note, error) {
	if !input.Title.Set && !input.Body.Set && !input.Frontmatter.Set && !input.Archived.Set {
		return s.get(ctx, userID, id)
	}
	// Fields that were not sent stay null, and the query keeps their stored value.
	params := notesdb.UpdateNoteParams{UserID: userID, ID: id}
	if input.Title.Set {
		title, err := validateTitle(input.Title.Value)
		if err != nil {
			return Note{}, err
		}
		params.Title = pgtype.Text{String: title, Valid: true}
	}
	if input.Body.Set {
		if err := validateBody(input.Body.Value); err != nil {
			return Note{}, err
		}
		params.Body = pgtype.Text{String: input.Body.Value, Valid: true}
	}
	if input.Frontmatter.Set {
		frontmatter, err := validateFrontmatter(input.Frontmatter.Value)
		if err != nil {
			return Note{}, err
		}
		params.Frontmatter = frontmatter
	}
	if input.Archived.Set {
		params.Archived = pgtype.Bool{Bool: input.Archived.Value, Valid: true}
	}

	var row notesdb.UpdateNoteRow
	// Under read committed, a save that waited for another one sees its links.
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		q := s.queries.WithTx(tx)
		if input.ExpectedUpdatedAt.Set {
			version, err := q.GetNoteVersionForUpdate(ctx, notesdb.GetNoteVersionForUpdateParams{UserID: userID, ID: id})
			if err != nil {
				return err
			}
			if !version.Time.Equal(input.ExpectedUpdatedAt.Value) {
				return errStaleEdit
			}
		}
		var err error
		row, err = q.UpdateNote(ctx, params)
		if err != nil || !input.Body.Set {
			return err
		}
		return links.Save(ctx, tx, userID, links.TypeNote, id, row.Body)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Note{}, errNotFound
	}
	if err != nil {
		return Note{}, err
	}
	return fromRow(notesdb.GetNoteRow(row)), nil
}

func fromRow(row notesdb.GetNoteRow) Note {
	return Note{
		ID: row.ID, Title: row.Title, Body: row.Body, Frontmatter: row.Frontmatter,
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
		ArchivedAt: optionalTime(row.ArchivedAt),
	}
}

func optionalTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	at := value.Time.UTC()
	return &at
}
