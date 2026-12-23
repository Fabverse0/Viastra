// Package inbox captures quick thoughts and sorts them into tasks, notes,
// achievements and wishes. It owns the inbox_items table.
package inbox

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/inbox/inboxdb"
)

// Item is one inbox entry. The result fields are set once it has been sorted.
type Item struct {
	ID          pgtype.UUID `json:"id"`
	Content     string      `json:"content"`
	Source      string      `json:"source"`
	ResultType  *string     `json:"resultType"`
	ResultID    pgtype.UUID `json:"resultId"`
	ProcessedAt *time.Time  `json:"processedAt"`
	CreatedAt   time.Time   `json:"createdAt"`
	UpdatedAt   time.Time   `json:"updatedAt"`
	ArchivedAt  *time.Time  `json:"archivedAt"`
}

type Page struct {
	Items      []Item  `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

func fromRow(row inboxdb.InboxItem) Item {
	item := Item{
		ID: row.ID, Content: row.Content, Source: row.Source, ResultID: row.ResultID,
		ProcessedAt: optionalTime(row.ProcessedAt), ArchivedAt: optionalTime(row.ArchivedAt),
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
	if row.ResultType.Valid {
		item.ResultType = &row.ResultType.String
	}
	return item
}

func optionalTime(value pgtype.Timestamptz) *time.Time {
	if !value.Valid {
		return nil
	}
	at := value.Time.UTC()
	return &at
}

// CreateFunc creates a record in another module, inside tx, and returns its ID.
type CreateFunc func(ctx context.Context, tx pgx.Tx, user auth.User, title, content string) (pgtype.UUID, error)

type Service struct {
	pool              *pgxpool.Pool
	queries           *inboxdb.Queries
	creators          map[string]CreateFunc
	isValidationError func(error) bool
}

// NewService takes the function that turns an item into each result type, and one
// that tells whether their error means the title or content was refused.
func NewService(pool *pgxpool.Pool, creators map[string]CreateFunc, isValidationError func(error) bool) *Service {
	return &Service{pool: pool, queries: inboxdb.New(pool), creators: creators, isValidationError: isValidationError}
}

func (s *Service) list(ctx context.Context, userID pgtype.UUID, query listQuery) (Page, error) {
	// One extra row shows whether another page follows.
	rows, err := s.queries.ListItems(ctx, inboxdb.ListItemsParams{
		UserID: userID, Archived: query.archived, Processed: query.processed,
		MaxRows:         int32(query.limit) + 1, //nolint:gosec // At most maxLimit.
		BeforeCreatedAt: query.after.createdAt, BeforeID: query.after.id,
	})
	if err != nil {
		return Page{}, err
	}

	var page Page
	if len(rows) > query.limit {
		rows = rows[:query.limit]
		last := rows[len(rows)-1]
		next := encodeCursor(last.CreatedAt.Time, last.ID)
		page.NextCursor = &next
	}
	page.Items = make([]Item, 0, len(rows))
	for _, row := range rows {
		page.Items = append(page.Items, fromRow(row))
	}
	return page, nil
}

func (s *Service) create(ctx context.Context, userID pgtype.UUID, input createInput) (Item, error) {
	content, err := cleanContent(input.Content.Value)
	if err != nil {
		return Item{}, err
	}
	row, err := s.queries.CreateItem(ctx, inboxdb.CreateItemParams{UserID: userID, Content: content})
	if err != nil {
		return Item{}, err
	}
	return fromRow(row), nil
}

func (s *Service) patch(ctx context.Context, userID, id pgtype.UUID, input patchInput) (Item, error) {
	var content string
	if input.Content.Set {
		var err error
		if content, err = cleanContent(input.Content.Value); err != nil {
			return Item{}, err
		}
	}
	return s.withItem(ctx, userID, id, func(tx pgx.Tx, current inboxdb.InboxItem) (inboxdb.InboxItem, error) {
		if input.Content.Set && current.ProcessedAt.Valid {
			return current, errAlreadyProcessed
		}
		if !input.Content.Set {
			content = current.Content
		}
		archived := input.Archived.Or(current.ArchivedAt.Valid)
		if content == current.Content && archived == current.ArchivedAt.Valid {
			return current, nil
		}
		return s.queries.WithTx(tx).UpdateItem(ctx, inboxdb.UpdateItemParams{
			UserID: userID, ID: id, Content: content, Archived: archived,
		})
	})
}

func (s *Service) process(ctx context.Context, user auth.User, id pgtype.UUID, input processInput) (Item, error) {
	create, ok := s.creators[input.Type.Value]
	if !ok {
		return Item{}, errInvalidType
	}
	input, err := input.validate()
	if err != nil {
		return Item{}, err
	}
	return s.withItem(ctx, user.ID, id, func(tx pgx.Tx, current inboxdb.InboxItem) (inboxdb.InboxItem, error) {
		if current.ProcessedAt.Valid {
			return current, errAlreadyProcessed
		}
		if current.ArchivedAt.Valid {
			return current, errArchived
		}
		resultID, err := create(ctx, tx, user, input.Title.Value, input.Content.Or(current.Content))
		if err != nil {
			if s.isValidationError(err) {
				err = errInvalidTarget
			}
			return current, err
		}
		return s.queries.WithTx(tx).MarkProcessed(ctx, inboxdb.MarkProcessedParams{
			UserID: user.ID, ID: id, ResultType: input.Type.Value, ResultID: resultID,
		})
	})
}

// withItem runs change in a transaction that holds the item's row lock, and
// commits only if change succeeds.
func (s *Service) withItem(
	ctx context.Context, userID, id pgtype.UUID,
	change func(pgx.Tx, inboxdb.InboxItem) (inboxdb.InboxItem, error),
) (Item, error) {
	var row inboxdb.InboxItem
	// Under read committed, a request that waited for the lock reads what the
	// holder committed instead of failing to serialize.
	err := pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		current, err := s.queries.WithTx(tx).LockItem(ctx, inboxdb.LockItemParams{UserID: userID, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		row, err = change(tx, current)
		return err
	})
	if err != nil {
		return Item{}, err
	}
	return fromRow(row), nil
}

// CountPending counts the items that still need sorting.
func (s *Service) CountPending(ctx context.Context, userID pgtype.UUID) (int64, error) {
	return s.queries.CountPendingItems(ctx, userID)
}
