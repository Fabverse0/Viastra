package reviews

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/reviews/reviewsdb"
)

// Import writes the reviews of an export to an account without any, and indexes the
// links in them.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	type periodOf struct {
		kind  string
		start time.Time
	}
	var sources []links.Source
	periods := map[periodOf]bool{}
	rows := archive.Read(in, archive.Table[exportedReview]{
		Name: "reviews", Kind: links.TypeReview, Nullable: []string{"completedAt"},
	}, func(row *exportedReview) (stored reviewsdb.RestoreReviewsParams, err error) {
		if !validKind(row.Kind) {
			return stored, errInvalidKind
		}
		fields, err := patchInput{Content: request.Sent(row.Content), NextFocus: request.Sent(row.NextFocus)}.params()
		if err != nil {
			return stored, err
		}
		start := row.PeriodStart.Time
		if !periodFor(row.Kind, start).start.Equal(start) {
			return stored, archive.Invalid("periodStart")
		}
		if start.After(in.LatestDay()) {
			return stored, errDateInFuture
		}
		if periods[periodOf{row.Kind, start}] {
			return stored, archive.FieldError{Field: "periodStart", Code: "duplicate_date"}
		}
		periods[periodOf{row.Kind, start}] = true
		row.ID, row.UserID, row.NextFocus, row.Content = in.ID(row.ID), userID, in.Text(fields.NextFocus), in.Text(row.Content)
		sources = append(sources, links.Source{Type: links.TypeReview, ID: row.ID, Texts: []string{row.Content}})
		return reviewsdb.RestoreReviewsParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := reviewsdb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		if _, err := q.RestoreReviews(ctx, rows); err != nil {
			return err
		}
		return links.Restore(ctx, tx, userID, sources)
	}
}
