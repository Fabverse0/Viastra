package reviews

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/reviews/reviewsdb"
)

type exportedReview struct {
	ID          pgtype.UUID        `json:"id"`
	UserID      pgtype.UUID        `json:"-"`
	Kind        string             `json:"kind"`
	PeriodStart pgtype.Date        `json:"periodStart"`
	Content     string             `json:"content"`
	NextFocus   string             `json:"nextFocus"`
	CompletedAt pgtype.Timestamptz `json:"completedAt"`
	CreatedAt   pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
}

// Export writes the user's reviews, with one Markdown file per period. The
// computed summaries are left out, because their source is exported as well.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := reviewsdb.New(tx)
	if err := out.Table("reviews"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last reviewsdb.ExportReviewsRow) ([]reviewsdb.ExportReviewsRow, error) {
		return q.ExportReviews(ctx, reviewsdb.ExportReviewsParams{
			UserID: userID, AfterKind: last.Kind, AfterStart: last.PeriodStart, MaxRows: archive.PageSize,
		})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedReview(row)); err != nil {
			return err
		}
		p := periodFor(row.Kind, row.PeriodStart.Time)
		// The names that Obsidian's periodic notes use: 2027-W01, 2027-01 and 2027.
		name, heading := p.start.Format("2006-01"), "Monthly review"
		switch row.Kind {
		case weekly:
			year, week := p.start.ISOWeek()
			name, heading = fmt.Sprintf("%04d-W%02d", year, week), "Weekly review"
		case yearly:
			name, heading = p.start.Format("2006"), "Yearly review"
		}
		var front archive.Frontmatter
		front.Set("type", "review")
		front.Set("id", row.ID)
		front.Set("kind", row.Kind)
		front.Set("periodStart", p.start.Format(time.DateOnly))
		front.Set("periodEnd", p.end.Format(time.DateOnly))
		front.SetOptional("nextFocus", &row.NextFocus)
		front.SetOptional("completedAt", out.Time(row.CompletedAt))
		front.SetOptional("createdAt", out.Time(row.CreatedAt))
		front.SetOptional("updatedAt", out.Time(row.UpdatedAt))
		content, err := front.Bytes()
		if err != nil {
			return err
		}
		content = fmt.Appendf(content, "\n# %s %s\n", heading, name)
		if row.NextFocus != "" {
			content = append(content, "\nNext focus: "+archive.Inline(row.NextFocus)+"\n"...)
		}
		if strings.TrimSpace(row.Content) != "" {
			content = append(content, "\n"+archive.Text(row.Content)...)
		}
		if err := out.WriteFile("reviews/"+name, row.UpdatedAt, content); err != nil {
			return err
		}
	}
	return nil
}
