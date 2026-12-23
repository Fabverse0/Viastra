package notifications

import (
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/notifications/notificationsdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
)

// What can be sent. The names are stored and must not change.
const (
	kindCheckIn        = "check_in"
	kindMorningSummary = "morning_summary"
	kindWeeklySummary  = "weekly_summary"
)

const (
	// sendWindow is how long after its time a notification is still of use. It has to
	// be several times longer than the pause between two calls of the scheduler.
	sendWindow = 3 * time.Hour
	// minShelfLife leaves a message some time to arrive.
	minShelfLife = time.Minute
)

// A timetable holds a user's times as they count from midnight on the user's clock.
type timetable struct {
	checkIn time.Duration
	morning *time.Duration // Nil when off.
	quiet   *quietHours    // Nil when off.
}

type quietHours struct{ start, end time.Duration }

func timetableOf(row notificationsdb.NotificationSetting) timetable {
	since := func(clock pgtype.Time) time.Duration { return time.Duration(clock.Microseconds) * time.Microsecond }
	times := timetable{checkIn: since(row.CheckInTime)}
	if row.MorningSummaryTime.Valid {
		morning := since(row.MorningSummaryTime)
		times.morning = &morning
	}
	if row.QuietStart.Valid {
		times.quiet = &quietHours{start: since(row.QuietStart), end: since(row.QuietEnd)}
	}
	return times
}

// A notice is something to send for one of the user's days. It must have arrived
// before until, so that a phone that was off does not show it hours later.
type notice struct {
	kind  string
	day   time.Time
	until time.Time
}

// due lists what may be sent at an instant. It does not know what was sent before.
func (t timetable) due(now time.Time, loc *time.Location) []notice {
	today := day.Of(now, loc)
	var notices []notice
	add := func(at time.Duration, kinds ...string) {
		until, ok := t.window(today, at, now, loc)
		if !ok {
			return
		}
		for _, kind := range kinds {
			notices = append(notices, notice{kind: kind, day: today, until: until})
		}
	}
	add(t.checkIn, kindCheckIn)
	if t.morning != nil {
		kinds := []string{kindMorningSummary}
		if today.Weekday() == time.Monday {
			// The last week ended when this day began.
			kinds = append(kinds, kindWeeklySummary)
		}
		add(*t.morning, kinds...)
	}
	return notices
}

// window reports whether now is a good moment for what belongs at a clock time of
// the user's day, and until when it stays one.
func (t timetable) window(today time.Time, clock time.Duration, now time.Time, loc *time.Location) (until time.Time, ok bool) {
	at := day.ClockTime(today, clock, loc)
	until = at.Add(sendWindow)
	if _, dayEnd := day.Range(today, loc); until.After(dayEnd) {
		until = dayEnd
	}
	if now.Before(at) || t.isQuiet(now, loc) {
		return time.Time{}, false
	}
	// Walking the minutes also works on a night when the clock is changed.
	for minute := now.Truncate(time.Minute).Add(time.Minute); minute.Before(until); minute = minute.Add(time.Minute) {
		if t.isQuiet(minute, loc) {
			until = minute
		}
	}
	return until, until.Sub(now) >= minShelfLife
}

// isQuiet reads the user's clock. The start belongs to the quiet hours, the end does not.
func (t timetable) isQuiet(at time.Time, loc *time.Location) bool {
	if t.quiet == nil {
		return false
	}
	hour, minute, _ := at.In(loc).Clock()
	clock := time.Duration(hour)*time.Hour + time.Duration(minute)*time.Minute
	if t.quiet.start < t.quiet.end {
		return clock >= t.quiet.start && clock < t.quiet.end
	}
	return clock >= t.quiet.start || clock < t.quiet.end
}
