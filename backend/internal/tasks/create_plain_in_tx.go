package tasks

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

// A PlainTask is a one-off task that another module creates.
type PlainTask struct {
	Title   string
	Notes   string
	AreaID  pgtype.UUID // Null for none.
	DueDate pgtype.Date // Null for none.
}

// CreatePlainInTx creates a task in the caller's transaction, which must come from the
// area lock when there is an area. An invalid title or notes returns a ValidationError.
func (s *Service) CreatePlainInTx(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, task PlainTask) (pgtype.UUID, error) {
	title, err := taskText(task.Title, task.Notes)
	if err != nil {
		return pgtype.UUID{}, err
	}
	if task.AreaID.Valid {
		if err := s.areas.RequireActive(ctx, tx, userID, task.AreaID); err != nil {
			return pgtype.UUID{}, err
		}
	}
	row, err := tasksdb.New(tx).CreateTask(ctx, tasksdb.CreateTaskParams{
		UserID: userID, Title: title, Notes: task.Notes, AreaID: task.AreaID, DueDate: task.DueDate,
	})
	return row.ID, err
}

// ArchiveInTx archives a task in the caller's transaction, which must come from the
// area lock. An archived task stays as it is.
func ArchiveInTx(ctx context.Context, tx pgx.Tx, userID, id pgtype.UUID) error {
	n, err := tasksdb.New(tx).ArchiveTask(ctx, tasksdb.ArchiveTaskParams{UserID: userID, ID: id})
	if err == nil && n == 0 {
		return errNotFound
	}
	return err
}
