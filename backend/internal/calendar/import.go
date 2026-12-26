package calendar

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/calendar/calendardb"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/recurrence"
)

// Import writes the events of an export to an account without any. Areas must have
// been imported before.
func Import(userID pgtype.UUID, in *archive.Reader) archive.Write {
	// The repeating events that are fine, by their ID in the file.
	repeating := map[pgtype.UUID]repeatingEvent{}
	events := archive.Read(in, archive.Table[exportedEvent]{
		Name: "calendarEvents", Kind: links.TypeEvent, Optional: true,
		Nullable: []string{"areaId", "startsAt", "endsAt", "startDate", "endDate", "startTime", "endTime", "recurrenceRule", "archivedAt"},
	}, func(row *exportedEvent) (stored calendardb.RestoreEventsParams, err error) {
		if row.Title, err = cleanText(row.Title, row.Notes); err != nil {
			return stored, err
		}
		if err := row.checkSchedule(); err != nil {
			return stored, err
		}
		if row.RecurrenceRule.Valid {
			days := row.days()
			series, err := days.series()
			if err != nil {
				return stored, err
			}
			repeating[row.ID] = repeatingEvent{days, series}
		}
		if _, err := in.Refer("areaId", "area", &row.AreaID); err != nil {
			return stored, err
		}
		return calendardb.RestoreEventsParams{
			ID: in.ID(row.ID), UserID: userID, AreaID: row.AreaID, Title: row.Title, Notes: in.Text(row.Notes),
			StartsAt: pgtype.Timestamptz(row.StartsAt), EndsAt: pgtype.Timestamptz(row.EndsAt),
			StartDate: row.StartDate, EndDate: row.EndDate, StartTime: row.StartTime, EndTime: row.EndTime,
			RecurrenceRule: row.RecurrenceRule,
			CreatedAt:      row.CreatedAt, UpdatedAt: row.UpdatedAt, ArchivedAt: row.ArchivedAt,
		}, nil
	})

	type eventDay struct {
		event pgtype.UUID
		date  time.Time
	}
	seen := map[eventDay]bool{}
	changes := archive.Read(in, archive.Table[exportedChange]{
		Name: "calendarEventOccurrences", Optional: true,
		Nullable: []string{"startDate", "endDate", "startTime", "endTime"},
	}, func(row *exportedChange) (stored calendardb.RestoreChangesParams, err error) {
		event := repeating[row.EventID]
		at := eventDay{row.EventID, row.OccurrenceDate.Time}
		if _, err := in.Refer("eventId", links.TypeEvent, &row.EventID); err != nil {
			return stored, err
		}
		if err := row.check(event); err != nil {
			return stored, err
		}
		if seen[at] {
			return stored, errInvalidOccur
		}
		seen[at] = true
		row.UserID = userID
		return calendardb.RestoreChangesParams(*row), nil
	})
	return func(ctx context.Context, tx pgx.Tx) error {
		q := calendardb.New(tx)
		used, err := q.HasData(ctx, userID)
		if err != nil {
			return err
		}
		if used {
			return archive.ErrNotEmpty
		}
		if _, err := q.RestoreEvents(ctx, events); err != nil {
			return err
		}
		_, err = q.RestoreChanges(ctx, changes)
		return err
	}
}

// A repeatingEvent has its rule ready for all its changes. It is empty for an event that
// happens once.
type repeatingEvent struct {
	schedule schedule
	series   *recurrence.Series
}

// days is the schedule of an event that is not stored as instants.
func (row exportedEvent) days() schedule {
	s := storedDays(row.StartDate, row.EndDate, row.StartTime, row.EndTime)
	s.rule = row.RecurrenceRule.String
	return s
}

func (row exportedEvent) checkSchedule() error {
	if row.StartsAt.Valid && row.EndsAt.Valid {
		if row.StartDate.Valid || row.EndDate.Valid || row.StartTime.Valid || row.EndTime.Valid || row.RecurrenceRule.Valid {
			return errInvalidSchedule
		}
		// A change of the clock can make it a little longer than what the user chose.
		length := row.EndsAt.Time.Sub(row.StartsAt.Time)
		if length <= 0 || length > (maxEventDays+1)*24*time.Hour {
			return errInvalidSchedule
		}
		return nil
	}
	if row.StartsAt.Valid || row.EndsAt.Valid || row.StartTime.Valid && !row.RecurrenceRule.Valid {
		return errInvalidSchedule
	}
	if row.RecurrenceRule.Valid {
		rule, err := parseRule(&row.RecurrenceRule.String)
		if err != nil || rule != row.RecurrenceRule.String {
			return errInvalidRule
		}
	}
	return checkDays(row.StartDate, row.EndDate, row.StartTime, row.EndTime, row.days())
}

// checkDays checks the columns of a schedule and the schedule that was read from them.
func checkDays(startDate, endDate pgtype.Date, start, end pgtype.Time, s schedule) error {
	if !startDate.Valid || !endDate.Valid || start.Valid != end.Valid {
		return errInvalidSchedule
	}
	for _, date := range []pgtype.Date{startDate, endDate} {
		if _, ok := parseDate(date.Time.Format(time.DateOnly)); !ok {
			return errInvalidDate
		}
	}
	return s.check()
}

func (row exportedChange) check(event repeatingEvent) error {
	if _, ok := parseDate(row.OccurrenceDate.Time.Format(time.DateOnly)); !ok || event.series == nil {
		return errInvalidOccur
	}
	occurs, err := event.series.Has(row.OccurrenceDate.Time)
	if err != nil || !occurs {
		return errInvalidOccur
	}
	if !row.StartDate.Valid && !row.EndDate.Valid && !row.StartTime.Valid && !row.EndTime.Valid {
		if !row.Cancelled {
			return errInvalidOccur
		}
		return nil
	}
	at := storedDays(row.StartDate, row.EndDate, row.StartTime, row.EndTime)
	if at.allDay != event.schedule.allDay {
		return errInvalidSchedule
	}
	return checkDays(row.StartDate, row.EndDate, row.StartTime, row.EndTime, at)
}
