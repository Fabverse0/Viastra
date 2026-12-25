package tasks

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

type exportedTask struct {
	ID              pgtype.UUID        `json:"id"`
	UserID          pgtype.UUID        `json:"-"`
	AreaID          pgtype.UUID        `json:"areaId"`
	MilestoneID     pgtype.UUID        `json:"milestoneId"`
	Title           string             `json:"title"`
	Notes           string             `json:"notes"`
	DueDate         pgtype.Date        `json:"dueDate"`
	RecurrenceRule  pgtype.Text        `json:"recurrenceRule"`
	RecurrenceStart pgtype.Date        `json:"recurrenceStart"`
	CompletedAt     pgtype.Timestamptz `json:"completedAt"`
	CreatedAt       pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt       pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt      pgtype.Timestamptz `json:"archivedAt"`
	PlannedDate     pgtype.Date        `json:"plannedDate"`
	PlannedStart    pgtype.Time        `json:"plannedStart"`
	PlannedEnd      pgtype.Time        `json:"plannedEnd"`
}

type exportedOccurrence struct {
	TaskID         pgtype.UUID        `json:"taskId"`
	UserID         pgtype.UUID        `json:"-"`
	OccurrenceDate pgtype.Date        `json:"occurrenceDate"`
	Status         string             `json:"status"`
	CompletedAt    pgtype.Timestamptz `json:"completedAt"`
	CreatedAt      pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt      pgtype.Timestamptz `json:"updatedAt"`
	PlannedDate    pgtype.Date        `json:"plannedDate"`
	PlannedStart   pgtype.Time        `json:"plannedStart"`
	PlannedEnd     pgtype.Time        `json:"plannedEnd"`
}

type exportedFocus struct {
	UserID    pgtype.UUID        `json:"-"`
	FocusDate pgtype.Date        `json:"focusDate"`
	Position  int16              `json:"position"`
	TaskID    pgtype.UUID        `json:"taskId"`
	CreatedAt pgtype.Timestamptz `json:"createdAt"`
}

// plannedDates is not a status, but is listed below them.
const plannedDates = "planned"

func (p plan) text() string {
	text := p.date.Time.Format(time.DateOnly)
	if p.start.Valid {
		text += " " + day.FormatClock(clockOf(p.start)) + " to " + day.FormatClock(clockOf(p.end))
	}
	return text
}

// Export writes the user's tasks, stored occurrences and focus lists, with one
// Markdown file per list of tasks. Goals must have been exported before.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := tasksdb.New(tx)
	focus, err := q.ExportFocus(ctx, userID)
	if err != nil {
		return err
	}
	err = archive.Rows(out, "dailyFocus", focus, func(row tasksdb.DailyFocu) exportedFocus { return exportedFocus(row) })
	if err != nil {
		return err
	}
	occurrences, err := q.ExportOccurrences(ctx, userID)
	if err != nil {
		return err
	}
	err = archive.Rows(out, "taskOccurrences", occurrences, func(row tasksdb.TaskOccurrence) exportedOccurrence { return exportedOccurrence(row) })
	if err != nil {
		return err
	}
	// The dates of each task by status, for its line in Markdown.
	dates := map[pgtype.UUID]map[string][]string{}
	for _, row := range occurrences {
		if dates[row.TaskID] == nil {
			dates[row.TaskID] = map[string][]string{}
		}
		date := row.OccurrenceDate.Time.Format(time.DateOnly)
		dates[row.TaskID][row.Status] = append(dates[row.TaskID][row.Status], date)
		if planned := occurrencePlan(row); planned.date.Valid {
			dates[row.TaskID][plannedDates] = append(dates[row.TaskID][plannedDates], date+" for "+planned.text())
		}
	}

	if err := out.Table("tasks"); err != nil {
		return err
	}
	for _, list := range []struct{ name, heading string }{
		{"open", "Open tasks"}, {"recurring", "Recurring tasks"}, {"completed", "Completed tasks"}, {"archived", "Archived tasks"},
	} {
		path := "tasks/" + list.name
		var w io.Writer
		for row, err := range archive.Pages(func(last tasksdb.ExportTasksRow) ([]tasksdb.ExportTasksRow, error) {
			return q.ExportTasks(ctx, tasksdb.ExportTasksParams{
				UserID: userID, List: list.name, AfterID: last.ID, MaxRows: archive.PageSize,
			})
		}) {
			if err != nil {
				return err
			}
			item := taskItem(out, row, dates[row.ID])
			if w == nil {
				if w, err = out.Create(path, pgtype.Timestamptz{}); err != nil {
					return err
				}
				item = "# " + list.heading + "\n\n" + item
			}
			out.Remember(row.ID, path, row.Title)
			if err := out.Row(exportedTask(row)); err != nil {
				return err
			}
			if _, err := io.WriteString(w, item); err != nil {
				return err
			}
		}
	}
	return nil
}

func taskItem(out *archive.Archive, row tasksdb.ExportTasksRow, dates map[string][]string) string {
	var b strings.Builder
	mark := " "
	if row.CompletedAt.Valid {
		mark = "x"
	}
	fmt.Fprintf(&b, "- [%s] %s", mark, archive.Inline(row.Title))
	if row.AreaID.Valid {
		b.WriteString(" · area " + out.Link(row.AreaID))
	}
	if row.MilestoneID.Valid {
		b.WriteString(" · milestone " + out.Link(row.MilestoneID))
	}
	if due := archive.Date(row.DueDate); due != nil {
		b.WriteString(" · due " + *due)
	}
	if planned := (plan{row.PlannedDate, row.PlannedStart, row.PlannedEnd}); planned.date.Valid {
		b.WriteString(" · planned " + planned.text())
	}
	if row.RecurrenceRule.Valid {
		fmt.Fprintf(&b, " · repeats %s from %s", row.RecurrenceRule.String, *archive.Date(row.RecurrenceStart))
	}
	if row.CompletedAt.Valid {
		b.WriteString(" · completed " + out.ShortTime(row.CompletedAt))
	}
	if row.ArchivedAt.Valid {
		b.WriteString(" · archived " + out.ShortTime(row.ArchivedAt))
	}
	b.WriteString("\n")
	for _, status := range []struct{ name, label string }{{"done", "Done"}, {"skipped", "Skipped"}, {"open", "Reopened"}, {plannedDates, "Planned"}} {
		if len(dates[status.name]) > 0 {
			fmt.Fprintf(&b, "  - %s: %s\n", status.label, strings.Join(dates[status.name], ", "))
		}
	}
	if strings.TrimSpace(row.Notes) != "" {
		b.WriteString("\n" + archive.Indented(row.Notes))
	}
	return b.String()
}
