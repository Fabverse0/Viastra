package manifesting

import (
	"context"
	"io"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/manifesting/manifestingdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedAffirmation struct {
	ID          pgtype.UUID        `json:"id"`
	UserID      pgtype.UUID        `json:"-"`
	Content     string             `json:"content"`
	LastShownAt pgtype.Timestamptz `json:"lastShownAt"`
	CreatedAt   pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt  pgtype.Timestamptz `json:"archivedAt"`
}

type exportedVisionItem struct {
	ID          pgtype.UUID        `json:"id"`
	UserID      pgtype.UUID        `json:"-"`
	AreaID      pgtype.UUID        `json:"areaId"`
	Title       string             `json:"title"`
	Description string             `json:"description"`
	ImageUrl    pgtype.Text        `json:"imageUrl"`
	Position    int32              `json:"position"`
	CreatedAt   pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt  pgtype.Timestamptz `json:"archivedAt"`
}

type exportedWishlistItem struct {
	ID             pgtype.UUID        `json:"id"`
	UserID         pgtype.UUID        `json:"-"`
	Title          string             `json:"title"`
	Description    string             `json:"description"`
	Url            pgtype.Text        `json:"url"`
	EstimatedPrice pgtype.Numeric     `json:"estimatedPrice"`
	RewardGoalID   pgtype.UUID        `json:"rewardGoalId"`
	PromotedGoalID pgtype.UUID        `json:"promotedGoalId"`
	FulfilledAt    pgtype.Timestamptz `json:"fulfilledAt"`
	CreatedAt      pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt      pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt     pgtype.Timestamptz `json:"archivedAt"`
}

// Export writes the user's affirmations as one list, and each vision item and
// wish as its own Markdown file. Areas and goals must have been exported before.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := manifestingdb.New(tx)
	if err := exportAffirmations(ctx, q, userID, out); err != nil {
		return err
	}
	if err := exportVisionItems(ctx, q, userID, out); err != nil {
		return err
	}
	return exportWishlist(ctx, q, userID, out)
}

func exportAffirmations(ctx context.Context, q *manifestingdb.Queries, userID pgtype.UUID, out *archive.Archive) error {
	if err := out.Table("affirmations"); err != nil {
		return err
	}
	var w io.Writer
	for row, err := range archive.Pages(func(last manifestingdb.Affirmation) ([]manifestingdb.Affirmation, error) {
		return q.ExportAffirmations(ctx, manifestingdb.ExportAffirmationsParams{UserID: userID, AfterID: last.ID, MaxRows: archive.PageSize})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedAffirmation(row)); err != nil {
			return err
		}
		item := "- " + out.ShortTime(row.CreatedAt)
		if row.ArchivedAt.Valid {
			item += " · archived " + out.ShortTime(row.ArchivedAt)
		}
		item += "\n\n" + archive.Indented(row.Content)
		if w == nil {
			if w, err = out.Create("affirmations", pgtype.Timestamptz{}); err != nil {
				return err
			}
			item = "# Affirmations\n\n" + item
		}
		if _, err := io.WriteString(w, item); err != nil {
			return err
		}
	}
	return nil
}

func exportVisionItems(ctx context.Context, q *manifestingdb.Queries, userID pgtype.UUID, out *archive.Archive) error {
	if err := out.Table("visionItems"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last manifestingdb.VisionItem) ([]manifestingdb.VisionItem, error) {
		return q.ExportVisionItems(ctx, manifestingdb.ExportVisionItemsParams{UserID: userID, AfterID: last.ID, MaxRows: archive.PageSize})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedVisionItem(row)); err != nil {
			return err
		}
		content, err := visionMarkdown(out, row)
		if err != nil {
			return err
		}
		path := out.Path(archive.Folder("vision", row.ArchivedAt), row.Title, row.ID)
		out.Remember(row.ID, path, row.Title)
		if err := out.WriteFile(path, row.UpdatedAt, content); err != nil {
			return err
		}
	}
	return nil
}

func visionMarkdown(out *archive.Archive, row manifestingdb.VisionItem) ([]byte, error) {
	var front archive.Frontmatter
	front.Set("type", "vision")
	front.Set("id", row.ID)
	front.Set("title", row.Title)
	if row.AreaID.Valid {
		front.Set("area", out.Title(row.AreaID))
	}
	front.Set("position", row.Position)
	front.SetOptional("createdAt", out.Time(row.CreatedAt))
	front.SetOptional("updatedAt", out.Time(row.UpdatedAt))
	front.SetOptional("archivedAt", out.Time(row.ArchivedAt))
	head, err := front.Bytes()
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.Write(head)
	b.WriteString("\n# " + archive.Inline(row.Title) + "\n")
	if row.ImageUrl.Valid {
		b.WriteString("\n!" + archive.WebLink(row.Title, row.ImageUrl.String) + "\n")
	}
	writeDescription(&b, row.Description)
	return []byte(b.String()), nil
}

func exportWishlist(ctx context.Context, q *manifestingdb.Queries, userID pgtype.UUID, out *archive.Archive) error {
	if err := out.Table("wishlistItems"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last manifestingdb.WishlistItem) ([]manifestingdb.WishlistItem, error) {
		return q.ExportWishlistItems(ctx, manifestingdb.ExportWishlistItemsParams{UserID: userID, AfterID: last.ID, MaxRows: archive.PageSize})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedWishlistItem(row)); err != nil {
			return err
		}
		content, err := wishMarkdown(out, row)
		if err != nil {
			return err
		}
		path := out.Path(archive.Folder("wishlist", row.ArchivedAt), row.Title, row.ID)
		out.Remember(row.ID, path, row.Title)
		if err := out.WriteFile(path, row.UpdatedAt, content); err != nil {
			return err
		}
	}
	return nil
}

func wishMarkdown(out *archive.Archive, row manifestingdb.WishlistItem) ([]byte, error) {
	var front archive.Frontmatter
	front.Set("type", "wish")
	front.Set("id", row.ID)
	front.Set("title", row.Title)
	if row.EstimatedPrice.Valid {
		front.Set("estimatedPrice", row.EstimatedPrice)
	}
	front.SetOptional("fulfilledAt", out.Time(row.FulfilledAt))
	front.SetOptional("createdAt", out.Time(row.CreatedAt))
	front.SetOptional("updatedAt", out.Time(row.UpdatedAt))
	front.SetOptional("archivedAt", out.Time(row.ArchivedAt))
	head, err := front.Bytes()
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	b.Write(head)
	b.WriteString("\n# " + archive.Inline(row.Title) + "\n")
	if row.RewardGoalID.Valid {
		b.WriteString("\nReward for: " + out.Link(row.RewardGoalID) + "\n")
	}
	if row.PromotedGoalID.Valid {
		b.WriteString("\nBecame goal: " + out.Link(row.PromotedGoalID) + "\n")
	}
	if row.Url.Valid {
		b.WriteString("\nLink: " + archive.WebLink(row.Url.String, row.Url.String) + "\n")
	}
	writeDescription(&b, row.Description)
	return []byte(b.String()), nil
}

func writeDescription(b *strings.Builder, description string) {
	if strings.TrimSpace(description) != "" {
		b.WriteString("\n" + archive.Quoted(description))
	}
}
