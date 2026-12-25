package tasks

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

func (s *Service) day(ctx context.Context, user auth.User, date time.Time) (dayResponse, error) {
	loc, err := userLocation(user)
	if err != nil {
		return dayResponse{}, err
	}
	return s.readDay(ctx, user.ID, date, date.Equal(day.Of(s.now(), loc)), loc)
}

// readDay reads one day from a single snapshot. Only today has overdue tasks.
func (s *Service) readDay(ctx context.Context, userID pgtype.UUID, date time.Time, today bool, loc *time.Location) (dayResponse, error) {
	from, to := day.Range(date, loc)
	response := dayResponse{
		Date: date.Format(time.DateOnly), DueTasks: []taskResponse{}, PlannedTasks: []taskResponse{}, Occurrences: []occurrenceResponse{},
		CompletedTasks: []taskResponse{}, OverdueTasks: []taskResponse{},
	}
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		q := tasksdb.New(tx)
		rows, err := q.ListDayTasks(ctx, tasksdb.ListDayTasksParams{
			UserID: userID, TaskDate: pgDate(date), IncludeOverdue: today, DayStart: pgTime(from), DayEnd: pgTime(to),
		})
		if err != nil {
			return err
		}
		occurrences, err := q.ListOccurrences(ctx, tasksdb.ListOccurrencesParams{UserID: userID, FromDate: pgDate(date), ToDate: pgDate(date)})
		if err != nil {
			return err
		}
		touched := byTask(occurrences)
		focus, err := q.ListFocusTasks(ctx, tasksdb.ListFocusTasksParams{UserID: userID, FocusDate: pgDate(date)})
		if err != nil {
			return err
		}
		response.Focus = taskList(taskRows(focus))
		starts := make(map[pgtype.UUID]pgtype.Time, len(rows))
		for _, row := range rows {
			starts[row.ID] = row.PlannedStart
			if err := response.addTask(taskRow(row), touched[row.ID], date, from, to, today); err != nil {
				return err
			}
		}
		slices.SortStableFunc(response.PlannedTasks, func(a, b taskResponse) int {
			return cmp.Compare(day.Position(clockOf(starts[a.ID])), day.Position(clockOf(starts[b.ID])))
		})
		return nil
	})
	return response, err
}

func (response *dayResponse) addTask(row taskRow, touched []tasksdb.TaskOccurrence, date, from, to time.Time, today bool) error {
	task := taskFromRow(row)
	occurrences, err := scheduleOf(row, touched).between(date, date)
	if err != nil {
		return err
	}
	for _, one := range occurrences {
		response.Occurrences = append(response.Occurrences, occurrenceFrom(task, one))
	}
	if row.CompletedAt.Valid && !row.CompletedAt.Time.Before(from) && row.CompletedAt.Time.Before(to) {
		response.CompletedTasks = append(response.CompletedTasks, task)
	}
	switch {
	case row.ArchivedAt.Valid:
	case row.DueDate.Valid && row.DueDate.Time.Equal(date):
		response.DueTasks = append(response.DueTasks, task)
	case row.DueDate.Valid && today && !row.CompletedAt.Valid && row.DueDate.Time.Before(date):
		response.OverdueTasks = append(response.OverdueTasks, task)
	case row.PlannedDate.Valid && row.PlannedDate.Time.Equal(date):
		response.PlannedTasks = append(response.PlannedTasks, task)
	}
	return nil
}

// focusDays counts the focuses of each day that has one. Nothing is stored, so
// reopening a task changes its days.
func (s *Service) focusDays(ctx context.Context, userID pgtype.UUID, from, to time.Time) (focusRangeResponse, error) {
	response := focusRangeResponse{From: from.Format(time.DateOnly), To: to.Format(time.DateOnly), Days: []focusDay{}}
	rows, err := tasksdb.New(s.pool).CountFocusDays(ctx, tasksdb.CountFocusDaysParams{
		UserID: userID, FromDate: pgDate(from), ToDate: pgDate(to),
	})
	for _, row := range rows {
		response.Days = append(response.Days, focusDay{
			Date: row.FocusDate.Time.Format(time.DateOnly), Total: row.Total, Done: row.Done,
		})
	}
	return response, err
}

func (s *Service) replaceFocus(ctx context.Context, user auth.User, date time.Time, ids []pgtype.UUID) (focusResponse, error) {
	loc, err := userLocation(user)
	if err != nil {
		return focusResponse{}, err
	}
	response := focusResponse{Date: date.Format(time.DateOnly), Focus: make([]taskResponse, 0, len(ids))}
	err = s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		today := day.Of(s.now(), loc)
		if date.Before(today) || date.After(today.AddDate(0, 0, 1)) {
			return errInvalidFocusDate
		}
		q := tasksdb.New(tx)
		dayParam := pgDate(date)
		focus, err := q.ListFocusTasks(ctx, tasksdb.ListFocusTasksParams{UserID: user.ID, FocusDate: dayParam})
		if err != nil {
			return err
		}
		previous := make(map[pgtype.UUID]bool, len(focus))
		for _, row := range focus {
			previous[row.ID] = true
		}
		for _, id := range ids {
			task, err := findTask(ctx, q, user.ID, id)
			if err != nil {
				return err
			}
			if err := validateFocusTask(ctx, q, task, date, previous[id]); err != nil {
				return err
			}
			response.Focus = append(response.Focus, taskFromRow(task))
		}
		if err := q.ClearFocus(ctx, tasksdb.ClearFocusParams{UserID: user.ID, FocusDate: dayParam}); err != nil {
			return err
		}
		return q.InsertFocus(ctx, tasksdb.InsertFocusParams{UserID: user.ID, FocusDate: dayParam, TaskIds: ids})
	})
	return response, err
}

func validateFocusTask(ctx context.Context, q *tasksdb.Queries, task taskRow, date time.Time, alreadyFocused bool) error {
	if task.ArchivedAt.Valid {
		return errInvalidFocusTask
	}
	// A task that was completed or rescheduled after it was chosen may stay.
	if alreadyFocused {
		return nil
	}
	if !task.RecurrenceRule.Valid {
		if task.CompletedAt.Valid {
			return errInvalidFocusTask
		}
		return nil
	}
	occurrences, err := occurrencesOn(ctx, q, task, date)
	if err == nil && len(occurrences) == 0 {
		err = errInvalidFocusTask
	}
	return err
}
