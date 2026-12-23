package tasks

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

// Import writes the tasks, their touched occurrences and the daily focus of an export
// to an account without any. Areas and goals must have been imported before.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	tasks := archive.Read(in, archive.Table[exportedTask]{
		Name: "tasks", Kind: links.TypeTask,
		Nullable: []string{"areaId", "milestoneId", "dueDate", "recurrenceRule", "recurrenceStart", "completedAt", "archivedAt"},
	}, func(row *exportedTask) (stored tasksdb.RestoreTasksParams, err error) {
		fields := taskFields{
			Title: request.Sent(row.Title), Notes: request.Sent(row.Notes), DueDate: request.SentOrNull(archive.Date(row.DueDate)),
			RecurrenceRule:  request.SentOrNull(archive.TextOrNil(row.RecurrenceRule)),
			RecurrenceStart: request.SentOrNull(archive.Date(row.RecurrenceStart)),
		}
		task, err := fields.apply(taskRow(*row), time.Time{})
		if err != nil {
			return stored, err
		}
		if task, err = fields.applyRecurrence(task, time.Time{}); err != nil {
			return stored, err
		}
		if _, err := in.Refer("areaId", "area", &task.AreaID); err != nil {
			return stored, err
		}
		if _, err := in.Refer("milestoneId", links.TypeMilestone, &task.MilestoneID); err != nil {
			return stored, err
		}
		task.ID, task.UserID, task.Notes = in.ID(task.ID), userID, in.Text(task.Notes)
		return tasksdb.RestoreTasksParams(task), nil
	})

	type taskDay struct {
		task pgtype.UUID
		date time.Time
	}
	touched := map[taskDay]bool{}
	occurrences := archive.Read(in, archive.Table[exportedOccurrence]{
		Name: "taskOccurrences", Nullable: []string{"completedAt"},
	}, func(row *exportedOccurrence) (stored tasksdb.RestoreOccurrencesParams, err error) {
		if _, err := in.Refer("taskId", links.TypeTask, &row.TaskID); err != nil {
			return stored, err
		}
		if _, ok := parseDate(*archive.Date(row.OccurrenceDate)); !ok {
			return stored, errInvalidDate
		}
		done := row.Status == "done"
		if !done && row.Status != "skipped" && row.Status != "open" {
			return stored, errInvalidStatus
		}
		if done && row.OccurrenceDate.Time.After(in.LatestDay()) {
			return stored, errDateInFuture
		}
		if done != row.CompletedAt.Valid {
			return stored, archive.Invalid("completedAt")
		}
		at := taskDay{row.TaskID, row.OccurrenceDate.Time}
		if touched[at] {
			return stored, errInvalidOccurrence
		}
		touched[at] = true
		row.UserID = userID
		return tasksdb.RestoreOccurrencesParams(*row), nil
	})

	type slot struct {
		date     time.Time
		position int16
	}
	taken, focused := map[slot]bool{}, map[taskDay]bool{}
	focus := archive.Read(in, archive.Table[exportedFocus]{
		Name: "dailyFocus",
	}, func(row *exportedFocus) (stored tasksdb.RestoreFocusParams, err error) {
		if _, err := in.Refer("taskId", links.TypeTask, &row.TaskID); err != nil {
			return stored, err
		}
		// The focus can be planned one day ahead.
		_, ok := parseDate(*archive.Date(row.FocusDate))
		if !ok || row.FocusDate.Time.After(in.LatestDay().AddDate(0, 0, 1)) {
			return stored, errInvalidFocusDate
		}
		at, task := slot{row.FocusDate.Time, row.Position}, taskDay{row.TaskID, row.FocusDate.Time}
		if row.Position < 1 || row.Position > maxFocus || taken[at] || focused[task] {
			return stored, errInvalidFocus
		}
		taken[at], focused[task] = true, true
		row.UserID = userID
		return tasksdb.RestoreFocusParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := tasksdb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		if _, err := q.RestoreTasks(ctx, tasks); err != nil {
			return err
		}
		if _, err := q.RestoreOccurrences(ctx, occurrences); err != nil {
			return err
		}
		_, err = q.RestoreFocus(ctx, focus)
		return err
	}
}
