package goals

import (
	"context"
	"errors"
	"fmt"
	"io"
	"iter"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals/goalsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
)

type exportedGoal struct {
	ID             pgtype.UUID        `json:"id"`
	UserID         pgtype.UUID        `json:"-"`
	AreaID         pgtype.UUID        `json:"areaId"`
	Title          string             `json:"title"`
	Description    string             `json:"description"`
	StartDate      pgtype.Date        `json:"startDate"`
	EndDate        pgtype.Date        `json:"endDate"`
	Status         string             `json:"status"`
	ProgressType   string             `json:"progressType"`
	ManualProgress int16              `json:"manualProgress"`
	CompletedAt    pgtype.Timestamptz `json:"completedAt"`
	CreatedAt      pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt      pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt     pgtype.Timestamptz `json:"archivedAt"`
	TargetValue    pgtype.Numeric     `json:"targetValue"`
	Unit           string             `json:"unit"`
}

type exportedMilestone struct {
	ID          pgtype.UUID        `json:"id"`
	UserID      pgtype.UUID        `json:"-"`
	GoalID      pgtype.UUID        `json:"goalId"`
	Title       string             `json:"title"`
	DueDate     pgtype.Date        `json:"dueDate"`
	Position    int32              `json:"position"`
	Celebrate   bool               `json:"celebrate"`
	CompletedAt pgtype.Timestamptz `json:"completedAt"`
	CreatedAt   pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt   pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt  pgtype.Timestamptz `json:"archivedAt"`
}

type exportedEntry struct {
	ID         pgtype.UUID        `json:"id"`
	UserID     pgtype.UUID        `json:"-"`
	GoalID     pgtype.UUID        `json:"goalId"`
	Value      pgtype.Numeric     `json:"value"`
	Note       string             `json:"note"`
	EntryDate  pgtype.Date        `json:"entryDate"`
	CreatedAt  pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt  pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt pgtype.Timestamptz `json:"archivedAt"`
}

// Export writes the user's goals, milestones and progress entries, with one
// Markdown file per goal. Areas must have been exported before.
func (s *Service) Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := goalsdb.New(tx)
	rows, err := q.ExportGoals(ctx, userID)
	if err != nil {
		return err
	}
	// Computed progress is for reading. The JSON holds only what is stored.
	goals, err := s.withProgress(ctx, tx, userID, rows)
	if err != nil {
		return err
	}
	stored, err := q.ExportMilestones(ctx, userID)
	if err != nil {
		return err
	}
	milestones := make(map[pgtype.UUID][]goalsdb.Milestone, len(rows))
	for _, milestone := range stored {
		milestones[milestone.GoalID] = append(milestones[milestone.GoalID], milestone)
	}

	if err := archive.Rows(out, "goals", rows, func(row goalsdb.Goal) exportedGoal { return exportedGoal(row) }); err != nil {
		return err
	}
	err = archive.Rows(out, "milestones", stored, func(row goalsdb.Milestone) exportedMilestone { return exportedMilestone(row) })
	if err != nil {
		return err
	}
	if err := out.Table("goalProgressEntries"); err != nil {
		return err
	}
	// Goals and entries come in the same order, so each goal takes the next ones.
	next, stop := iter.Pull2(archive.Pages(func(last goalsdb.GoalProgressEntry) ([]goalsdb.GoalProgressEntry, error) {
		return q.ExportEntries(ctx, goalsdb.ExportEntriesParams{
			UserID: userID, AfterGoalID: last.GoalID, AfterDate: last.EntryDate, AfterID: last.ID, MaxRows: archive.PageSize,
		})
	}))
	defer stop()
	entry, err, more := next()
	for i, row := range rows {
		path := out.Path(archive.Folder("goals", row.ArchivedAt), row.Title, row.ID)
		out.Remember(row.ID, path, row.Title)
		for _, milestone := range milestones[row.ID] {
			out.Remember(milestone.ID, path, milestone.Title)
		}
		w, createErr := out.Create(path, row.UpdatedAt)
		if createErr != nil {
			return createErr
		}
		if err := writeGoal(w, out, row, goals[i], milestones[row.ID]); err != nil {
			return err
		}
		heading := "\n## Progress entries\n\n"
		for ; more && err == nil && entry.GoalID == row.ID; entry, err, more = next() {
			if err := out.Row(exportedEntry(entry)); err != nil {
				return err
			}
			if _, err := io.WriteString(w, heading+entryItem(out, entry, row.Unit)); err != nil {
				return err
			}
			heading = ""
		}
		if err != nil {
			return err
		}
	}
	if err == nil && more {
		return errors.New("progress entry without a goal")
	}
	return err
}

func writeGoal(w io.Writer, out *archive.Archive, row goalsdb.Goal, goal Goal, milestones []goalsdb.Milestone) error {
	var front archive.Frontmatter
	front.Set("type", "goal")
	front.Set("id", row.ID)
	front.Set("title", row.Title)
	front.Set("area", out.Title(row.AreaID))
	front.Set("status", row.Status)
	front.Set("startDate", row.StartDate)
	front.Set("endDate", row.EndDate)
	front.Set("progressType", row.ProgressType)
	if goal.Progress != nil {
		front.Set("progress", *goal.Progress)
	}
	if row.ProgressType == "target" {
		front.Set("currentValue", goal.CurrentValue)
		front.Set("targetValue", row.TargetValue)
		front.SetOptional("unit", &row.Unit)
	}
	front.SetOptional("completedAt", out.Time(row.CompletedAt))
	front.SetOptional("createdAt", out.Time(row.CreatedAt))
	front.SetOptional("updatedAt", out.Time(row.UpdatedAt))
	front.SetOptional("archivedAt", out.Time(row.ArchivedAt))
	head, err := front.Bytes()
	if err != nil {
		return err
	}

	var b strings.Builder
	b.Write(head)
	fmt.Fprintf(&b, "\n# %s\n", archive.Inline(row.Title))
	if row.Description != "" {
		b.WriteString("\n" + archive.Quoted(row.Description))
	}
	for i, milestone := range milestones {
		if i == 0 {
			b.WriteString("\n## Milestones\n\n")
		}
		mark := " "
		if milestone.CompletedAt.Valid {
			mark = "x"
		}
		fmt.Fprintf(&b, "- [%s] %s", mark, archive.Inline(milestone.Title))
		if due := archive.Date(milestone.DueDate); due != nil {
			b.WriteString(" · due " + *due)
		}
		if milestone.Celebrate {
			b.WriteString(" · celebrate")
		}
		if milestone.CompletedAt.Valid {
			b.WriteString(" · completed " + out.ShortTime(milestone.CompletedAt))
		}
		if milestone.ArchivedAt.Valid {
			b.WriteString(" · archived " + out.ShortTime(milestone.ArchivedAt))
		}
		b.WriteString("\n")
	}
	_, err = io.WriteString(w, b.String())
	return err
}

func entryItem(out *archive.Archive, entry goalsdb.GoalProgressEntry, unit string) string {
	value, err := entry.Value.MarshalJSON()
	if err != nil {
		value = []byte("?") // It never fails for a value that PostgreSQL returned.
	}
	item := fmt.Sprintf("- %s: %s", *archive.Date(entry.EntryDate), value)
	if unit != "" {
		item += " " + archive.Inline(unit)
	}
	if entry.ArchivedAt.Valid {
		item += " · archived " + out.ShortTime(entry.ArchivedAt)
	}
	item += "\n"
	if strings.TrimSpace(entry.Note) != "" {
		item += "\n" + archive.Indented(entry.Note)
	}
	return item
}
