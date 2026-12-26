package calendar

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/calendar/calendardb"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

// Timing is when an event is, for the user and in UTC. An event that lasts whole days
// has only its dates, both included.
type Timing struct {
	AllDay    bool       `json:"allDay"`
	StartDate string     `json:"startDate"`
	StartTime *string    `json:"startTime"`
	EndDate   string     `json:"endDate"`
	EndTime   *string    `json:"endTime"`
	StartsAt  *time.Time `json:"startsAt"`
	EndsAt    *time.Time `json:"endsAt"`
}

func (s schedule) timing(from, to time.Time) Timing {
	timing := Timing{
		AllDay: s.allDay, StartDate: s.span.StartDate.Format(time.DateOnly), EndDate: s.span.EndDate.Format(time.DateOnly),
	}
	if !s.allDay {
		timing.StartTime, timing.EndTime = new(day.FormatClock(s.span.Start)), new(day.FormatClock(s.span.End))
		timing.StartsAt, timing.EndsAt = new(from.UTC()), new(to.UTC())
	}
	return timing
}

// stored is the timing of an event as a whole, for a repeating one its first occurrence.
func (s schedule) stored(row calendardb.CalendarEvent, loc *time.Location) Timing {
	if row.StartsAt.Valid {
		return s.timing(row.StartsAt.Time, row.EndsAt.Time)
	}
	from, to := s.span.In(loc)
	return s.timing(from, to)
}

type Event struct {
	ID     pgtype.UUID `json:"id"`
	Title  string      `json:"title"`
	Notes  string      `json:"notes"`
	AreaID pgtype.UUID `json:"areaId"`
	Timing
	RecurrenceRule *string `json:"recurrenceRule"`
	// The occurrences that differ from the event, the earliest first.
	Changes    []Change   `json:"changes"`
	CreatedAt  time.Time  `json:"createdAt"`
	UpdatedAt  time.Time  `json:"updatedAt"`
	ArchivedAt *time.Time `json:"archivedAt"`
}

// A Change is one occurrence that was cancelled or moved. Its date is the one that the
// rule gives it.
type Change struct {
	OccurrenceDate string  `json:"occurrenceDate"`
	Cancelled      bool    `json:"cancelled"`
	Move           *Timing `json:"move"`
}

func eventFromRow(row calendardb.CalendarEvent, changes []calendardb.CalendarEventOccurrence, loc *time.Location) Event {
	event := Event{
		ID: row.ID, Title: row.Title, Notes: row.Notes, AreaID: row.AreaID, Changes: []Change{},
		Timing:    scheduleOf(row, loc).stored(row, loc),
		CreatedAt: row.CreatedAt.Time.UTC(), UpdatedAt: row.UpdatedAt.Time.UTC(),
	}
	if row.RecurrenceRule.Valid {
		event.RecurrenceRule = &row.RecurrenceRule.String
	}
	for _, change := range changes {
		shown := Change{OccurrenceDate: change.OccurrenceDate.Time.Format(time.DateOnly), Cancelled: change.Cancelled}
		if at, moved := movedTo(change); moved {
			from, to := at.span.In(loc)
			shown.Move = new(at.timing(from, to))
		}
		event.Changes = append(event.Changes, shown)
	}
	if row.ArchivedAt.Valid {
		event.ArchivedAt = new(row.ArchivedAt.Time.UTC())
	}
	return event
}

type eventPage struct {
	Events     []Event `json:"events"`
	NextCursor *string `json:"nextCursor"`
}

// An eventItem is an event as the calendar draws it. Its notes are left out.
type eventItem struct {
	ID     pgtype.UUID `json:"id"`
	Title  string      `json:"title"`
	AreaID pgtype.UUID `json:"areaId"`
	Timing
	// The date that the rule gave an occurrence, by which it is changed. Null for an
	// event that happens once.
	OccurrenceDate *string `json:"occurrenceDate"`
	Moved          bool    `json:"moved"`
}

// Kinds of deadlines.
const (
	deadlineGoal      = "goal"
	deadlineMilestone = "milestone"
	deadlineTask      = "task"
)

type deadline struct {
	Type   string      `json:"type"`
	ID     pgtype.UUID `json:"id"`
	GoalID pgtype.UUID `json:"goalId"` // Null for a task.
	Title  string      `json:"title"`
	AreaID pgtype.UUID `json:"areaId"`
	Date   string      `json:"date"`
	Done   bool        `json:"done"`
}

type calendarResponse struct {
	From      string               `json:"from"`
	To        string               `json:"to"`
	Events    []eventItem          `json:"events"`
	Tasks     []tasks.CalendarTask `json:"tasks"`
	Deadlines []deadline           `json:"deadlines"`
}
