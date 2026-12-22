package achievements

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/achievements/achievementsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedAchievement struct {
	ID               pgtype.UUID        `json:"id"`
	UserID           pgtype.UUID        `json:"-"`
	Source           string             `json:"source"`
	GoalID           pgtype.UUID        `json:"goalId"`
	MilestoneID      pgtype.UUID        `json:"milestoneId"`
	AreaID           pgtype.UUID        `json:"areaId"`
	Title            string             `json:"title"`
	Description      string             `json:"description"`
	AchievedOn       pgtype.Date        `json:"achievedOn"`
	Evidence         []byte             `json:"evidence"`
	InCv             bool               `json:"inCv"`
	InPortfolio      bool               `json:"inPortfolio"`
	LinkedinPostedOn pgtype.Date        `json:"linkedinPostedOn"`
	TitleEdited      bool               `json:"titleEdited"`
	AreaEdited       bool               `json:"areaEdited"`
	DateEdited       bool               `json:"dateEdited"`
	WithdrawnAt      pgtype.Timestamptz `json:"withdrawnAt"`
	CreatedAt        pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt        pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt       pgtype.Timestamptz `json:"archivedAt"`
}

// Export writes the user's achievements, with one Markdown file per achievement.
// Withdrawn ones are only in the JSON, because the app does not show them
// either. Areas and goals must have been exported before.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := achievementsdb.New(tx)
	if err := out.Table("achievements"); err != nil {
		return err
	}
	for row, err := range archive.Pages(func(last achievementsdb.Achievement) ([]achievementsdb.Achievement, error) {
		return q.ExportAchievements(ctx, achievementsdb.ExportAchievementsParams{
			UserID: userID, AfterID: last.ID, MaxRows: archive.PageSize,
		})
	}) {
		if err != nil {
			return err
		}
		if err := out.Row(exportedAchievement(row)); err != nil {
			return err
		}
		if row.WithdrawnAt.Valid {
			continue
		}
		content, err := markdown(out, row)
		if err != nil {
			return err
		}
		path := out.Path(archive.Folder("achievements", row.ArchivedAt), row.Title, row.ID)
		out.Remember(row.ID, path, row.Title)
		if err := out.WriteFile(path, row.UpdatedAt, content); err != nil {
			return err
		}
	}
	return nil
}

// linkTarget escapes what would end or change a link target between < and >. The
// ampersand could start an HTML entity.
var linkTarget = strings.NewReplacer("&", "&amp;", "<", "%3C", ">", "%3E", `\`, "%5C")

func markdown(out *archive.Archive, row achievementsdb.Achievement) ([]byte, error) {
	var links []evidenceLink
	if err := json.Unmarshal(row.Evidence, &links); err != nil {
		return nil, fmt.Errorf("decode evidence: %w", err)
	}

	var front archive.Frontmatter
	front.Set("type", "achievement")
	front.Set("id", row.ID)
	front.Set("title", row.Title)
	front.Set("date", row.AchievedOn)
	if row.AreaID.Valid {
		front.Set("area", out.Title(row.AreaID))
	}
	front.Set("source", row.Source)
	front.Set("cv", row.InCv)
	front.Set("portfolio", row.InPortfolio)
	front.SetOptional("linkedinPostedOn", archive.Date(row.LinkedinPostedOn))
	front.SetOptional("createdAt", out.Time(row.CreatedAt))
	front.SetOptional("updatedAt", out.Time(row.UpdatedAt))
	front.SetOptional("archivedAt", out.Time(row.ArchivedAt))
	head, err := front.Bytes()
	if err != nil {
		return nil, err
	}

	var b strings.Builder
	b.Write(head)
	fmt.Fprintf(&b, "\n# %s\n", archive.Inline(row.Title))
	switch {
	case row.MilestoneID.Valid:
		b.WriteString("\nMilestone: " + out.Link(row.MilestoneID) + "\n")
	case row.GoalID.Valid:
		b.WriteString("\nGoal: " + out.Link(row.GoalID) + "\n")
	}
	if strings.TrimSpace(row.Description) != "" {
		b.WriteString("\n" + archive.Quoted(row.Description))
	}
	for i, link := range links {
		if i == 0 {
			b.WriteString("\n## Evidence\n\n")
		}
		fmt.Fprintf(&b, "- [%s](<%s>)\n", archive.Inline(link.Label), linkTarget.Replace(link.URL))
	}
	return []byte(b.String()), nil
}
