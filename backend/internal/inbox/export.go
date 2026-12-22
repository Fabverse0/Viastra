package inbox

import (
	"context"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/inbox/inboxdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedItem struct {
	ID          pgtype.UUID        `json:"id"`
	UserID      pgtype.UUID        `json:"-"`
	Content     string             `json:"content"`
	Source      string             `json:"source"`
	ResultType  pgtype.Text        `json:"resultType"`
	ResultID    pgtype.UUID        `json:"resultId"`
	ProcessedAt pgtype.Timestamptz `json:"processedAt"`
	CreatedAt   pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt  pgtype.Timestamptz `json:"archivedAt"`
}

// Export writes the user's inbox, in Markdown as one list from old to new. What
// its items became must have been exported before.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := inboxdb.New(tx)
	if err := out.Table("inboxItems"); err != nil {
		return err
	}
	var w io.Writer
	for row, err := range archive.Pages(func(last inboxdb.InboxItem) ([]inboxdb.InboxItem, error) {
		return q.ExportItems(ctx, inboxdb.ExportItemsParams{
			UserID: userID, AfterCreatedAt: last.CreatedAt, AfterID: last.ID, MaxRows: archive.PageSize,
		})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedItem(row)); err != nil {
			return err
		}
		item := inboxItem(out, row)
		if w == nil {
			if w, err = out.Create("inbox", pgtype.Timestamptz{}); err != nil {
				return err
			}
			item = "# Inbox\n\n" + item
		}
		if _, err := io.WriteString(w, item); err != nil {
			return err
		}
	}
	return nil
}

func inboxItem(out *archive.Archive, row inboxdb.InboxItem) string {
	item := "- [ ] "
	if row.ProcessedAt.Valid {
		item = "- [x] "
	}
	item += out.ShortTime(row.CreatedAt)
	if row.ResultType.Valid {
		item += " · became " + strings.ReplaceAll(row.ResultType.String, "_", " ") + " " + out.Link(row.ResultID)
	}
	if row.ArchivedAt.Valid {
		item += " · archived " + out.ShortTime(row.ArchivedAt)
	}
	return item + "\n\n" + archive.Indented(row.Content)
}
