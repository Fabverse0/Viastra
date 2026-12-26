package tasks

import (
	"context"
	jsonv2 "encoding/json/v2"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/recurrence"
	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

// A plan is when the user means to do something: one of their days, and hours on their
// clock. Without a date there is no plan. Only an occurrence can have a day without
// hours. An end that is not later than the start is the next time the clock shows it.
type plan struct {
	date       pgtype.Date
	start, end pgtype.Time
}

type planInput struct {
	Date      string  `json:"date"`
	StartTime *string `json:"startTime"`
	EndTime   *string `json:"endTime"`
}

// UnmarshalJSON refuses unknown members, which request.Nullable would ignore.
func (in *planInput) UnmarshalJSON(data []byte) error {
	type plain planInput
	return jsonv2.Unmarshal(data, (*plain)(in), jsonv2.RejectUnknownMembers(true))
}

type occurrencePatch struct {
	Plan request.Nullable[planInput] `json:"plan"`
}

// parsePlan returns no plan for null.
func parsePlan(in *planInput) (plan, error) {
	if in == nil {
		return plan{}, nil
	}
	date, ok := parseDate(in.Date)
	if !ok || (in.StartTime == nil) != (in.EndTime == nil) {
		return plan{}, errInvalidPlan
	}
	parsed := plan{date: pgDate(date)}
	if in.StartTime == nil {
		return parsed, nil
	}
	start, startOK := day.ParseClock(*in.StartTime)
	end, endOK := day.ParseClock(*in.EndTime)
	if !startOK || !endOK || start == end {
		return plan{}, errInvalidPlan
	}
	parsed.start, parsed.end = pgClock(start), pgClock(end)
	return parsed, nil
}

func parseTaskPlan(in *planInput) (plan, error) {
	parsed, err := parsePlan(in)
	if err == nil && parsed.date.Valid && !parsed.start.Valid {
		return plan{}, errInvalidPlan
	}
	return parsed, err
}

func pgClock(sinceMidnight time.Duration) pgtype.Time {
	return pgtype.Time{Microseconds: sinceMidnight.Microseconds(), Valid: true}
}

func clockOf(at pgtype.Time) time.Duration { return time.Duration(at.Microseconds) * time.Microsecond }

// span returns the hours of a plan that has them.
func (p plan) span() day.Span {
	span := day.Span{StartDate: p.date.Time, Start: clockOf(p.start), EndDate: p.date.Time, End: clockOf(p.end)}
	if span.Length() <= 0 {
		span.EndDate = span.EndDate.AddDate(0, 0, 1)
	}
	return span
}

func taskPlan(row taskRow) plan { return plan{row.PlannedDate, row.PlannedStart, row.PlannedEnd} }

func occurrencePlan(row tasksdb.TaskOccurrence) plan {
	return plan{row.PlannedDate, row.PlannedStart, row.PlannedEnd}
}

func withPlan(row taskRow, p plan) taskRow {
	row.PlannedDate, row.PlannedStart, row.PlannedEnd = p.date, p.start, p.end
	return row
}

// planOccurrence moves one occurrence, gives it hours, or puts it back. The others and
// the rule stay as they are.
func (s *Service) planOccurrence(ctx context.Context, user auth.User, id pgtype.UUID, date time.Time, in occurrencePatch) (occurrenceResponse, error) {
	target, err := parsePlan(in.Plan.Value)
	if err != nil {
		return occurrenceResponse{}, err
	}
	// Its own day without hours is where it is without a plan.
	if target.date.Valid && target.date.Time.Equal(date) && !target.start.Valid {
		target = plan{}
	}
	var response occurrenceResponse
	err = s.areas.WithLock(ctx, user.ID, func(tx pgx.Tx) error {
		q := tasksdb.New(tx)
		task, err := findTask(ctx, q, user.ID, id)
		if err != nil {
			return err
		}
		current, err := findOccurrence(ctx, q, task, date)
		if err != nil {
			return err
		}
		// A row can be left of a date that the rule lost. No view shows it any more.
		if current.status() != "done" && !current.row.PlannedDate.Valid {
			if matches, err := occursOn(task, date); err != nil {
				return err
			} else if !matches {
				return errInvalidOccurrence
			}
		}
		if in.Plan.Set && occurrencePlan(current.row) != target {
			if current, err = s.storePlan(ctx, q, user, task, current, target); err != nil {
				return err
			}
		}
		response = occurrenceFrom(taskFromRow(task), current)
		return nil
	})
	return response, err
}

func (s *Service) storePlan(ctx context.Context, q *tasksdb.Queries, user auth.User, task taskRow, current occurrence, target plan) (occurrence, error) {
	moved := occurrence{date: current.date, row: tasksdb.TaskOccurrence{PlannedDate: target.date}}
	if !moved.day().Equal(current.day()) {
		// On a date that the rule lost it is out of sight, a done one as soon as it is reopened.
		if moved.day().Equal(current.date) {
			if matches, err := occursOn(task, current.date); err != nil {
				return occurrence{}, err
			} else if !matches {
				return occurrence{}, errInvalidOccurrence
			}
		}
		if current.status() == "done" {
			if err := checkNotAhead(user, s.now(), moved.day()); err != nil {
				return occurrence{}, err
			}
		}
		there, err := occurrencesOn(ctx, q, task, moved.day())
		if err != nil {
			return occurrence{}, err
		}
		if len(there) > 0 {
			return occurrence{}, errOccurrenceExists
		}
	}
	row, err := q.PlanOccurrence(ctx, tasksdb.PlanOccurrenceParams{
		UserID: user.ID, TaskID: task.ID, OccurrenceDate: pgDate(current.date),
		PlannedDate: target.date, PlannedStart: target.start, PlannedEnd: target.end,
	})
	// An occurrence that no view shows can still hold the day.
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.ConstraintName == "task_occurrences_moved_idx" {
		err = errOccurrenceExists
	}
	return occurrence{current.date, row}, err
}

// settleReopened clears the plan of an occurrence that is no longer done when the rule of
// today would not have kept it, or when its day has another occurrence by now.
func settleReopened(ctx context.Context, q *tasksdb.Queries, task taskRow, reopened occurrence, today time.Time) (occurrence, error) {
	if !reopened.row.PlannedDate.Valid {
		return reopened, nil
	}
	left, err := q.ListMoves(ctx, tasksdb.ListMovesParams{UserID: task.UserID, TaskID: task.ID})
	if err != nil {
		return reopened, err
	}
	stale, err := stalePlans(task, []tasksdb.TaskOccurrence{reopened.row}, left, today)
	if err != nil {
		return reopened, err
	}
	if len(stale) == 0 && !reopened.day().Equal(reopened.date) {
		there, err := occurrencesOn(ctx, q, task, reopened.day())
		if err != nil {
			return reopened, err
		}
		if len(there) > 1 {
			stale = append(stale, reopened.row.OccurrenceDate)
		}
	}
	if len(stale) == 0 {
		return reopened, nil
	}
	reopened.row.PlannedDate, reopened.row.PlannedStart, reopened.row.PlannedEnd = pgtype.Date{}, pgtype.Time{}, pgtype.Time{}
	return reopened, q.ClearPlans(ctx, tasksdb.ClearPlansParams{UserID: task.UserID, TaskID: task.ID, Dates: stale})
}

// carryPlan gives the plan of a task that just became recurring to its occurrence of
// that day. A day that the rule does not have gets none.
func carryPlan(ctx context.Context, q *tasksdb.Queries, task taskRow, planned plan) error {
	task.ArchivedAt = pgtype.Timestamptz{} // The plan of an archived task waits for its return.
	there, err := occurrencesOn(ctx, q, task, planned.date.Time)
	if err != nil || len(there) != 1 || !there[0].date.Equal(planned.date.Time) {
		return err
	}
	_, err = q.PlanOccurrence(ctx, tasksdb.PlanOccurrenceParams{
		UserID: task.UserID, TaskID: task.ID, OccurrenceDate: planned.date,
		PlannedDate: planned.date, PlannedStart: planned.start, PlannedEnd: planned.end,
	})
	return err
}

// settlePlans clears the plans that no longer fit after the rule of a task changed.
func settlePlans(ctx context.Context, q *tasksdb.Queries, task taskRow, today time.Time) error {
	plans, err := q.ListUndonePlans(ctx, tasksdb.ListUndonePlansParams{UserID: task.UserID, TaskID: task.ID})
	if err != nil || len(plans) == 0 {
		return err
	}
	left, err := q.ListMoves(ctx, tasksdb.ListMovesParams{UserID: task.UserID, TaskID: task.ID})
	if err != nil {
		return err
	}
	stale, err := stalePlans(task, plans, left, today)
	if err != nil || len(stale) == 0 {
		return err
	}
	return q.ClearPlans(ctx, tasksdb.ClearPlansParams{UserID: task.UserID, TaskID: task.ID, Dates: stale})
}

// stalePlans decides which of the plans go. plans are those of occurrences that are not
// done, and left holds the days that any occurrence moved away from.
//
// A plan stays when the new rule still has the occurrence, or when the occurrence is
// from before today and was carried to today or later. Its day must also be free under
// the new rule. An occurrence that goes back can take the day of another one, so this
// repeats until nothing changes.
func stalePlans(task taskRow, plans []tasksdb.TaskOccurrence, left []pgtype.Date, today time.Time) ([]pgtype.Date, error) {
	away := make(map[int64]bool, len(left))
	for _, date := range left {
		away[date.Time.Unix()] = true
	}
	produced := func(time.Time) (bool, error) { return false, nil }
	if task.RecurrenceRule.Valid {
		series, err := recurrence.NewSeries(task.RecurrenceRule.String, task.RecurrenceStart.Time)
		if err != nil {
			return nil, err
		}
		produced = series.Has
	}
	fits := func(row tasksdb.TaskOccurrence) (bool, error) {
		date, planned := row.OccurrenceDate.Time, row.PlannedDate.Time
		stays, err := produced(date)
		if err != nil {
			return false, err
		}
		carried := task.RecurrenceRule.Valid && date.Before(today) && !planned.Before(today)
		if !stays && !carried {
			return false, nil
		}
		if planned.Equal(date) {
			return true, nil
		}
		taken, err := produced(planned)
		return !taken || away[planned.Unix()], err
	}
	var stale []pgtype.Date
	for changed := true; changed; {
		changed = false
		kept := plans[:0:0]
		for _, row := range plans {
			ok, err := fits(row)
			if err != nil {
				return nil, err
			}
			if ok {
				kept = append(kept, row)
				continue
			}
			stale, changed = append(stale, row.OccurrenceDate), true
			delete(away, row.OccurrenceDate.Time.Unix())
		}
		plans = kept
	}
	return stale, nil
}
