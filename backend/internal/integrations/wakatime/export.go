package wakatime

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/integrations/wakatime/wakatimedb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedDay struct {
	ID           pgtype.UUID        `json:"id"`
	UserID       pgtype.UUID        `json:"-"`
	Day          pgtype.Date        `json:"day"`
	LastActiveAt pgtype.Timestamptz `json:"lastActiveAt"`
	CreatedAt    pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt    pgtype.Timestamptz `json:"updatedAt"`
}

type exportedTime struct {
	CodingDayID pgtype.UUID `json:"codingDayId"`
	UserID      pgtype.UUID `json:"-"`
	Project     string      `json:"project"`
	Seconds     int32       `json:"seconds"`
}

// Export writes the user's coding time per day and project, without the token.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := wakatimedb.New(tx)
	if err := out.Table("codingDays"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last wakatimedb.CodingDay) ([]wakatimedb.CodingDay, error) {
		return q.ExportCodingDays(ctx, wakatimedb.ExportCodingDaysParams{UserID: userID, AfterID: last.ID, MaxRows: archive.PageSize})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedDay(row)); err != nil {
			return err
		}
	}
	if err := out.Table("codingTimes"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last wakatimedb.CodingTime) ([]wakatimedb.CodingTime, error) {
		return q.ExportCodingTimes(ctx, wakatimedb.ExportCodingTimesParams{
			UserID: userID, AfterDayID: last.CodingDayID, AfterProject: last.Project, MaxRows: archive.PageSize,
		})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedTime(row)); err != nil {
			return err
		}
	}
	return nil
}
