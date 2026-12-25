package tasks

import (
	"encoding/base64"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

type taskResponse struct {
	ID              pgtype.UUID `json:"id"`
	AreaID          pgtype.UUID `json:"areaId"`
	MilestoneID     pgtype.UUID `json:"milestoneId"`
	Title           string      `json:"title"`
	Notes           string      `json:"notes"`
	DueDate         *string     `json:"dueDate"`
	RecurrenceRule  *string     `json:"recurrenceRule"`
	RecurrenceStart *string     `json:"recurrenceStart"`
	CompletedAt     *time.Time  `json:"completedAt"`
	CreatedAt       time.Time   `json:"createdAt"`
	UpdatedAt       time.Time   `json:"updatedAt"`
	ArchivedAt      *time.Time  `json:"archivedAt"`
}

// taskRow is a stored task without its search vector. Queries that return the
// same columns have their own types, which convert to this one.
type taskRow = tasksdb.GetTaskRow

func taskRows[T tasksdb.ListTasksRow | tasksdb.ListFocusTasksRow](rows []T) []taskRow {
	tasks := make([]taskRow, 0, len(rows))
	for _, row := range rows {
		tasks = append(tasks, taskRow(row))
	}
	return tasks
}

func taskFromRow(row taskRow) taskResponse {
	task := taskResponse{
		ID: row.ID, Title: row.Title, Notes: row.Notes, AreaID: row.AreaID, MilestoneID: row.MilestoneID,
		DueDate: optionalDate(row.DueDate), RecurrenceStart: optionalDate(row.RecurrenceStart),
		CompletedAt: optionalTime(row.CompletedAt), ArchivedAt: optionalTime(row.ArchivedAt),
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
	if row.RecurrenceRule.Valid {
		task.RecurrenceRule = &row.RecurrenceRule.String
	}
	return task
}

func taskList(rows []taskRow) []taskResponse {
	tasks := make([]taskResponse, 0, len(rows))
	for _, row := range rows {
		tasks = append(tasks, taskFromRow(row))
	}
	return tasks
}

func optionalDate(date pgtype.Date) *string {
	if !date.Valid {
		return nil
	}
	value := date.Time.Format(time.DateOnly)
	return &value
}

func optionalTime(at pgtype.Timestamptz) *time.Time {
	if !at.Valid {
		return nil
	}
	value := at.Time.UTC()
	return &value
}

type taskPage struct {
	Tasks      []taskResponse `json:"tasks"`
	NextCursor *string        `json:"nextCursor"`
}

func cursorFor(row taskRow) string {
	value := row.UpdatedAt.Time.UTC().Format(time.RFC3339Nano) + " " + row.ID.String()
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}

type occurrenceResponse struct {
	Task        taskResponse `json:"task"`
	Date        string       `json:"date"`
	Status      string       `json:"status"`
	CompletedAt *time.Time   `json:"completedAt"`
}

func occurrenceFromRow(task taskResponse, date string, row tasksdb.TaskOccurrence) occurrenceResponse {
	status := row.Status
	if status == "" {
		status = "open"
	}
	return occurrenceResponse{Task: task, Date: date, Status: status, CompletedAt: optionalTime(row.CompletedAt)}
}

type focusResponse struct {
	Date  string         `json:"date"`
	Focus []taskResponse `json:"focus"`
}

type focusRangeResponse struct {
	From string     `json:"from"`
	To   string     `json:"to"`
	Days []focusDay `json:"days"`
}

type focusDay struct {
	Date  string `json:"date"`
	Total int64  `json:"total"`
	Done  int64  `json:"done"`
}

type dayResponse struct {
	Date           string               `json:"date"`
	DueTasks       []taskResponse       `json:"dueTasks"`
	Occurrences    []occurrenceResponse `json:"occurrences"`
	CompletedTasks []taskResponse       `json:"completedTasks"`
	Focus          []taskResponse       `json:"focus"`
	OverdueTasks   []taskResponse       `json:"overdueTasks"`
}
