package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/calendar/calendardb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
)

// An eventTime is when an event starts or ends. Unlike the other times of an export it
// does not come from the clock of a server, so it can lie far ahead.
type eventTime pgtype.Timestamptz

func (at eventTime) MarshalJSON() ([]byte, error) {
	if !at.Valid {
		return []byte("null"), nil
	}
	return json.Marshal(at.Time.UTC())
}

// UnmarshalJSON accepts whole minutes in the years that events can be in, wherever on
// earth the user was.
func (at *eventTime) UnmarshalJSON(data []byte) error {
	var parsed *time.Time
	if err := json.Unmarshal(data, &parsed); err != nil {
		return err
	}
	if parsed == nil {
		*at = eventTime{}
		return nil
	}
	first, last := time.Date(1999, 12, 31, 0, 0, 0, 0, time.UTC), time.Date(2100, 1, 2, 0, 0, 0, 0, time.UTC)
	if parsed.Before(first) || parsed.After(last) || !parsed.Equal(parsed.Truncate(time.Minute)) {
		return errors.New("invalid time")
	}
	*at = eventTime(pgTime(*parsed))
	return nil
}

type exportedEvent struct {
	ID             pgtype.UUID        `json:"id"`
	AreaID         pgtype.UUID        `json:"areaId"`
	Title          string             `json:"title"`
	Notes          string             `json:"notes"`
	StartsAt       eventTime          `json:"startsAt"`
	EndsAt         eventTime          `json:"endsAt"`
	StartDate      pgtype.Date        `json:"startDate"`
	EndDate        pgtype.Date        `json:"endDate"`
	StartTime      pgtype.Time        `json:"startTime"`
	EndTime        pgtype.Time        `json:"endTime"`
	RecurrenceRule pgtype.Text        `json:"recurrenceRule"`
	CreatedAt      pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt      pgtype.Timestamptz `json:"updatedAt"`
	ArchivedAt     pgtype.Timestamptz `json:"archivedAt"`
}

type exportedChange struct {
	EventID        pgtype.UUID        `json:"eventId"`
	UserID         pgtype.UUID        `json:"-"`
	OccurrenceDate pgtype.Date        `json:"occurrenceDate"`
	Cancelled      bool               `json:"cancelled"`
	StartDate      pgtype.Date        `json:"startDate"`
	EndDate        pgtype.Date        `json:"endDate"`
	StartTime      pgtype.Time        `json:"startTime"`
	EndTime        pgtype.Time        `json:"endTime"`
	CreatedAt      pgtype.Timestamptz `json:"createdAt"`
	UpdatedAt      pgtype.Timestamptz `json:"updatedAt"`
}

// Export writes the user's events, with one Markdown file per list. Areas must have
// been exported before.
func Export(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error {
	q := calendardb.New(tx)
	rows, err := q.ExportChanges(ctx, userID)
	if err != nil {
		return err
	}
	err = archive.Rows(out, "calendarEventOccurrences", rows, func(row calendardb.CalendarEventOccurrence) exportedChange { return exportedChange(row) })
	if err != nil {
		return err
	}
	changes := byEvent(rows)
	if err := out.Table("calendarEvents"); err != nil {
		return err
	}
	for _, list := range []struct{ name, heading string }{
		{"once", "Events"}, {"repeating", "Repeating events"}, {"archived", "Archived events"},
	} {
		path := "events/" + list.name
		var w io.Writer
		for row, err := range archive.Pages(func(last calendardb.CalendarEvent) ([]calendardb.CalendarEvent, error) {
			return q.ExportEvents(ctx, calendardb.ExportEventsParams{UserID: userID, List: list.name, AfterID: last.ID, MaxRows: archive.PageSize})
		}) {
			if err != nil {
				return err
			}
			item := eventLine(out, row, changes[row.ID])
			if w == nil {
				if w, err = out.Create(path, pgtype.Timestamptz{}); err != nil {
					return err
				}
				item = "# " + list.heading + "\n\n" + item
			}
			out.Remember(row.ID, path, row.Title)
			if err := out.Row(exportedEvent{
				ID: row.ID, AreaID: row.AreaID, Title: row.Title, Notes: row.Notes,
				StartsAt: eventTime(row.StartsAt), EndsAt: eventTime(row.EndsAt), StartDate: row.StartDate, EndDate: row.EndDate,
				StartTime: row.StartTime, EndTime: row.EndTime, RecurrenceRule: row.RecurrenceRule,
				CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt, ArchivedAt: row.ArchivedAt,
			}); err != nil {
				return err
			}
			if _, err := io.WriteString(w, item); err != nil {
				return err
			}
		}
	}
	return nil
}

func eventLine(out *archive.Archive, row calendardb.CalendarEvent, changes []calendardb.CalendarEventOccurrence) string {
	var when string
	if row.StartsAt.Valid {
		when = out.ShortTime(row.StartsAt) + " to " + out.ShortTime(row.EndsAt)
	} else {
		when = scheduleOf(row, time.UTC).text()
	}
	line := "- " + when + " · " + archive.Inline(row.Title)
	if row.RecurrenceRule.Valid {
		line += " · repeats " + row.RecurrenceRule.String
	}
	if row.AreaID.Valid {
		line += " · area " + out.Link(row.AreaID)
	}
	if row.ArchivedAt.Valid {
		line += " · archived " + out.ShortTime(row.ArchivedAt)
	}
	line += "\n"
	for _, change := range changes {
		line += "  - " + *archive.Date(change.OccurrenceDate)
		if change.Cancelled {
			line += " cancelled"
		}
		if at, moved := movedTo(change); moved {
			line += " moved to " + at.text()
		}
		line += "\n"
	}
	if strings.TrimSpace(row.Notes) != "" {
		line += "\n" + archive.Indented(row.Notes)
	}
	return line
}

// text writes a schedule in the user's own days.
func (s schedule) text() string {
	at := func(date time.Time, clock time.Duration) string {
		if s.allDay {
			return date.Format(time.DateOnly)
		}
		return date.Format(time.DateOnly) + " " + day.FormatClock(clock)
	}
	from, to := at(s.span.StartDate, s.span.Start), at(s.span.EndDate, s.span.End)
	if from == to {
		return from
	}
	return from + " to " + to
}
