package timeline

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/timeline/timelinedb"
)

type exportedEvent struct {
	ID         pgtype.UUID        `json:"id"`
	UserID     pgtype.UUID        `json:"-"`
	OccurredAt pgtype.Timestamptz `json:"occurredAt"`
	EventOrder pgtype.Int8        `json:"eventOrder"`
	EventType  string             `json:"eventType"`
	Source     string             `json:"source"`
	EntityType string             `json:"entityType"`
	EntityID   pgtype.UUID        `json:"entityId"`
	EntityDate pgtype.Date        `json:"entityDate"`
	Payload    []byte             `json:"payload"`
	CreatedAt  pgtype.Timestamptz `json:"createdAt"`
}

// Export writes every stored event of the user. It has no Markdown, because the
// events repeat what the files of the other modules already say.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := timelinedb.New(tx)
	if err := out.Table("timelineEvents"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last timelinedb.TimelineEvent) ([]timelinedb.TimelineEvent, error) {
		return q.ExportEvents(ctx, timelinedb.ExportEventsParams{
			UserID: userID, AfterOccurredAt: last.OccurredAt, AfterEventOrder: last.EventOrder, MaxRows: archive.PageSize,
		})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedEvent(row)); err != nil {
			return err
		}
	}
	return nil
}
