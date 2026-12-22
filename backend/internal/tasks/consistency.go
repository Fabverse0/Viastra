package tasks

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

// ConsistencySummary counts the occurrences of recurring tasks in a period.
// Percent is nil when nothing was scheduled.
type ConsistencySummary struct {
	Done      int  `json:"done"`
	Scheduled int  `json:"scheduled"`
	Percent   *int `json:"percent"`
}

type consistencyResponse struct {
	From string `json:"from"`
	To   string `json:"to"`
	ConsistencySummary
	Days  []consistencyDay  `json:"days"`
	Tasks []consistencyTask `json:"tasks"`
}

type consistencyDay struct {
	Date      string `json:"date"`
	Done      int    `json:"done"`
	Scheduled int    `json:"scheduled"`
}

type consistencyTask struct {
	ID        pgtype.UUID `json:"id"`
	Title     string      `json:"title"`
	Done      int         `json:"done"`
	Scheduled int         `json:"scheduled"`
}

// consistency scores a window of the given length that ends on the user's current day.
func (s *Service) consistency(ctx context.Context, user auth.User, days int) (consistencyResponse, error) {
	loc, err := userLocation(user)
	if err != nil {
		return consistencyResponse{}, err
	}
	today := day.Of(s.now(), loc)
	return s.readConsistency(ctx, user.ID, today.AddDate(0, 0, 1-days), today, today, loc)
}

// SummarizeConsistency scores a review period, both dates included. The caller
// passes its own today, so one response never mixes two current days.
func (s *Service) SummarizeConsistency(ctx context.Context, userID pgtype.UUID, from, to, today time.Time, loc *time.Location) (ConsistencySummary, error) {
	response, err := s.readConsistency(ctx, userID, from, to, today, loc)
	return response.ConsistencySummary, err
}

// SummarizeConsistencyByMonth is SummarizeConsistency for a year, with the score
// of each month, January first. One read serves both, so they always add up.
func (s *Service) SummarizeConsistencyByMonth(ctx context.Context, userID pgtype.UUID, year int, today time.Time, loc *time.Location) (ConsistencySummary, [12]ConsistencySummary, error) {
	var months [12]ConsistencySummary
	from := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	response, err := s.readConsistency(ctx, userID, from, from.AddDate(1, 0, -1), today, loc)
	if err != nil {
		return ConsistencySummary{}, months, err
	}
	// The days run from 1 January without gaps.
	for i, date := range response.Days {
		month := &months[from.AddDate(0, 0, i).Month()-1]
		month.Done += date.Done
		month.Scheduled += date.Scheduled
	}
	for i := range months {
		months[i].Percent = percentOf(months[i].Done, months[i].Scheduled)
	}
	return response.ConsistencySummary, months, nil
}

// percentOf rounds down. It is nil when nothing was scheduled.
func percentOf(done, scheduled int) *int {
	if scheduled == 0 {
		return nil
	}
	percent := done * 100 / scheduled
	return &percent
}

func (s *Service) readConsistency(ctx context.Context, userID pgtype.UUID, from, to, today time.Time, loc *time.Location) (consistencyResponse, error) {
	windowStart, _ := day.Range(from, loc)
	var response consistencyResponse
	// Both reads need the same snapshot, or a rule and its occurrences could disagree.
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		q := tasksdb.New(tx)
		tasks, err := q.ListConsistencyTasks(ctx, tasksdb.ListConsistencyTasksParams{
			UserID: userID, WindowStart: pgTime(windowStart), FromDate: pgDate(from), ToDate: pgDate(to),
		})
		if err != nil {
			return err
		}
		stored, err := q.ListOccurrencesBetween(ctx, tasksdb.ListOccurrencesBetweenParams{
			UserID: userID, FromDate: pgDate(from), ToDate: pgDate(to),
		})
		if err != nil {
			return err
		}
		response, err = scoreConsistency(tasks, stored, from, to, today, loc)
		return err
	})
	return response, err
}

type occurrenceKey struct {
	task pgtype.UUID
	date string
}

// scoreConsistency counts done and scheduled occurrences between two dates, both
// included, and stops at today. It has no database access.
//
// A done occurrence always counts, even when the current rule no longer produces
// its date, and a skipped one never does. The other dates of the current rule
// are missed, but only before today and before the day the task was archived. A
// reopened date outside the rule is not a miss, because no day view shows it.
func scoreConsistency(
	tasks []tasksdb.ListConsistencyTasksRow, stored []tasksdb.ListOccurrencesBetweenRow,
	from, to, today time.Time, loc *time.Location,
) (consistencyResponse, error) {
	if to.After(today) {
		to = today
	}
	response := consistencyResponse{
		From: from.Format(time.DateOnly), To: to.Format(time.DateOnly),
		Days: []consistencyDay{}, Tasks: []consistencyTask{},
	}
	for date := from; !date.After(to); date = date.AddDate(0, 0, 1) {
		response.Days = append(response.Days, consistencyDay{Date: date.Format(time.DateOnly)})
	}
	statuses := make(map[occurrenceKey]string, len(stored))
	for _, row := range stored {
		if row.Status == "open" {
			continue // Same as an occurrence nobody touched.
		}
		statuses[occurrenceKey{row.TaskID, row.OccurrenceDate.Time.Format(time.DateOnly)}] = row.Status
	}
	for _, task := range tasks {
		dates, err := ruleDates(task.RecurrenceRule, task.RecurrenceStart, from, to)
		if err != nil {
			return consistencyResponse{}, err
		}
		for _, date := range dates {
			key := occurrenceKey{task.ID, date.String()}
			if statuses[key] == "" {
				statuses[key] = "missed"
			}
		}
		missedBefore := today
		if task.ArchivedAt.Valid {
			if archivedOn := day.Of(task.ArchivedAt.Time, loc); archivedOn.Before(today) {
				missedBefore = archivedOn
			}
		}
		cutoff := missedBefore.Format(time.DateOnly)
		score := consistencyTask{ID: task.ID, Title: task.Title}
		for i := range response.Days {
			date := &response.Days[i]
			switch status := statuses[occurrenceKey{task.ID, date.Date}]; {
			case status == "done":
				date.Done++
				score.Done++
			case status != "missed" || date.Date >= cutoff:
				continue
			}
			date.Scheduled++
			score.Scheduled++
		}
		if score.Scheduled == 0 {
			continue
		}
		response.Done += score.Done
		response.Scheduled += score.Scheduled
		response.Tasks = append(response.Tasks, score)
	}
	response.Percent = percentOf(response.Done, response.Scheduled)
	return response, nil
}
