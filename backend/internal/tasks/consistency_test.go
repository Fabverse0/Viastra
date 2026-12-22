package tasks

import (
	"fmt"
	"slices"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/tasks/tasksdb"
)

func testDate(t *testing.T, raw string) time.Time {
	t.Helper()
	date, err := time.Parse(time.DateOnly, raw)
	if err != nil {
		t.Fatal(err)
	}
	return date
}

func testLocation(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

// testTask builds a stored task. An empty rule means its rule was removed.
func testTask(t *testing.T, id byte, rule, start, archivedAt string) tasksdb.ListConsistencyTasksRow {
	t.Helper()
	row := tasksdb.ListConsistencyTasksRow{ID: pgtype.UUID{Bytes: [16]byte{id}, Valid: true}, Title: fmt.Sprintf("Task %d", id)}
	if rule != "" {
		row.RecurrenceRule = pgtype.Text{String: rule, Valid: true}
		row.RecurrenceStart = pgDate(testDate(t, start))
	}
	if archivedAt != "" {
		at, err := time.Parse(time.RFC3339, archivedAt)
		if err != nil {
			t.Fatal(err)
		}
		row.ArchivedAt = pgTime(at)
	}
	return row
}

func testOccurrences(t *testing.T, id byte, statuses map[string]string) []tasksdb.ListOccurrencesBetweenRow {
	t.Helper()
	var rows []tasksdb.ListOccurrencesBetweenRow
	for date, status := range statuses {
		rows = append(rows, tasksdb.ListOccurrencesBetweenRow{
			TaskID: pgtype.UUID{Bytes: [16]byte{id}, Valid: true}, OccurrenceDate: pgDate(testDate(t, date)), Status: status,
		})
	}
	return rows
}

// Every case scores January 1 to 7, 2027, a Friday to a Thursday, in Jakarta.
func TestConsistencyRules(t *testing.T) {
	const daily = "FREQ=DAILY"
	for _, tc := range []struct {
		name, rule, start, archivedAt string
		today                         string // January 7 when empty.
		stored                        map[string]string
		done, scheduled               int
	}{
		{
			name: "a skipped occurrence leaves both numbers", rule: daily, start: "2026-12-01", today: "2027-01-08",
			stored: map[string]string{
				"2027-01-01": "done", "2027-01-02": "done", "2027-01-03": "done",
				"2027-01-04": "done", "2027-01-05": "done", "2027-01-06": "skipped",
			},
			done: 5, scheduled: 6,
		},
		{name: "untouched occurrences are missed, except today's", rule: daily, start: "2026-12-01", scheduled: 6},
		{
			name: "today counts once it is done", rule: daily, start: "2026-12-01",
			stored: map[string]string{"2027-01-07": "done"}, done: 1, scheduled: 7,
		},
		{
			name: "today's reopened occurrence does not count", rule: daily, start: "2026-12-01",
			stored: map[string]string{"2027-01-07": "open"}, scheduled: 6,
		},
		{
			name: "today's skipped occurrence does not count", rule: daily, start: "2026-12-01",
			stored: map[string]string{"2027-01-07": "skipped"}, scheduled: 6,
		},
		{
			name: "an earlier reopened occurrence is missed", rule: "FREQ=WEEKLY;BYDAY=MO", start: "2026-12-01",
			stored: map[string]string{"2027-01-04": "open"}, scheduled: 1,
		},
		{
			name: "future days never count", rule: daily, start: "2026-12-01", today: "2027-01-03",
			stored: map[string]string{"2027-01-02": "done", "2027-01-05": "open", "2027-01-06": "skipped"},
			done:   1, scheduled: 2,
		},
		{name: "a rule only counts on its own days", rule: "FREQ=WEEKLY;BYDAY=MO,WE", start: "2026-12-01", scheduled: 2},
		{name: "nothing is scheduled before the start", rule: daily, start: "2027-01-05", scheduled: 2},
		{
			name: "only a done occurrence before the start counts", rule: daily, start: "2027-01-05",
			stored: map[string]string{"2027-01-01": "done", "2027-01-02": "open", "2027-01-03": "skipped"},
			done:   1, scheduled: 3,
		},
		{
			name: "only a done occurrence survives a rule change", rule: "FREQ=WEEKLY;BYDAY=WE", start: "2026-12-01",
			stored: map[string]string{"2027-01-01": "done", "2027-01-02": "open", "2027-01-03": "skipped"},
			done:   1, scheduled: 2,
		},
		{
			name:   "only a done occurrence survives a removed rule",
			stored: map[string]string{"2027-01-01": "done", "2027-01-02": "open", "2027-01-03": "skipped"},
			done:   1, scheduled: 1,
		},
		{
			name: "COUNT is counted from the start", rule: "FREQ=DAILY;COUNT=4", start: "2026-12-30",
			stored: map[string]string{"2027-01-01": "done"}, done: 1, scheduled: 2,
		},
		{name: "a finished rule schedules nothing", rule: "FREQ=DAILY;UNTIL=20261231", start: "2026-12-01"},
		{
			name: "an archived task counts until the day before", rule: daily, start: "2026-12-01",
			archivedAt: "2027-01-05T05:00:00Z", stored: map[string]string{"2027-01-02": "done"},
			done: 1, scheduled: 4,
		},
		{
			name: "a done occurrence counts on the archive day", rule: daily, start: "2026-12-01",
			archivedAt: "2027-01-05T05:00:00Z", stored: map[string]string{"2027-01-05": "done"},
			done: 1, scheduled: 5,
		},
		{
			name: "a reopened occurrence does not count from the archive day", rule: daily, start: "2026-12-01",
			archivedAt: "2027-01-05T05:00:00Z", stored: map[string]string{"2027-01-05": "open", "2027-01-06": "open"},
			scheduled: 4,
		},
		{
			name: "before 03:00 the archive day is the previous one", rule: daily, start: "2026-12-01",
			archivedAt: "2027-01-04T19:59:59Z", scheduled: 3,
		},
		{
			name: "from 03:00 the archive day is the new one", rule: daily, start: "2026-12-01",
			archivedAt: "2027-01-04T20:00:00Z", scheduled: 4,
		},
		{name: "a task archived before the window has no score", rule: daily, start: "2026-12-01", archivedAt: "2026-12-20T05:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			today := "2027-01-07"
			if tc.today != "" {
				today = tc.today
			}
			got, err := scoreConsistency(
				[]tasksdb.ListConsistencyTasksRow{testTask(t, 1, tc.rule, tc.start, tc.archivedAt)}, testOccurrences(t, 1, tc.stored),
				testDate(t, "2027-01-01"), testDate(t, "2027-01-07"), testDate(t, today), testLocation(t, "Asia/Jakarta"),
			)
			if err != nil {
				t.Fatal(err)
			}
			if got.Done != tc.done || got.Scheduled != tc.scheduled {
				t.Fatalf("score = %d of %d, want %d of %d", got.Done, got.Scheduled, tc.done, tc.scheduled)
			}
			if tc.scheduled == 0 {
				if got.Percent != nil || len(got.Tasks) != 0 {
					t.Fatalf("a score without occurrences = %+v", got)
				}
				return
			}
			if want := tc.done * 100 / tc.scheduled; got.Percent == nil || *got.Percent != want {
				t.Fatalf("percent = %v, want %d", got.Percent, want)
			}
		})
	}
}

func TestConsistencyBreakdown(t *testing.T) {
	first := testTask(t, 2, "FREQ=DAILY", "2026-12-01", "")
	unscheduled := testTask(t, 3, "FREQ=YEARLY", "2026-06-01", "")
	second := testTask(t, 1, "FREQ=WEEKLY;BYDAY=SA", "2026-12-01", "")
	stored := slices.Concat(
		testOccurrences(t, 2, map[string]string{"2027-01-01": "done", "2027-01-02": "done"}),
		testOccurrences(t, 1, map[string]string{"2027-01-02": "open"}),
	)
	got, err := scoreConsistency(
		[]tasksdb.ListConsistencyTasksRow{first, unscheduled, second}, stored,
		testDate(t, "2027-01-01"), testDate(t, "2027-01-05"), testDate(t, "2027-01-04"), testLocation(t, "Asia/Jakarta"),
	)
	if err != nil {
		t.Fatal(err)
	}
	// The range is capped at today, whose untouched occurrence is not listed as missed.
	if got.From != "2027-01-01" || got.To != "2027-01-04" || got.Done != 2 || got.Scheduled != 4 || got.Percent == nil || *got.Percent != 50 {
		t.Fatalf("score = %+v", got)
	}
	wantDays := []consistencyDay{{"2027-01-01", 1, 1}, {"2027-01-02", 1, 2}, {"2027-01-03", 0, 1}, {"2027-01-04", 0, 0}}
	if !slices.Equal(got.Days, wantDays) {
		t.Fatalf("days = %+v, want %+v", got.Days, wantDays)
	}
	wantTasks := []consistencyTask{{first.ID, first.Title, 2, 3}, {second.ID, second.Title, 0, 1}}
	if !slices.Equal(got.Tasks, wantTasks) {
		t.Fatalf("tasks = %+v, want %+v", got.Tasks, wantTasks)
	}
}

func TestConsistencyPercentIsFloored(t *testing.T) {
	got, err := scoreConsistency(
		[]tasksdb.ListConsistencyTasksRow{testTask(t, 1, "FREQ=DAILY", "2026-12-01", "")},
		testOccurrences(t, 1, map[string]string{"2027-01-01": "done", "2027-01-02": "done"}),
		testDate(t, "2027-01-01"), testDate(t, "2027-01-03"), testDate(t, "2027-01-04"), testLocation(t, "Asia/Jakarta"),
	)
	if err != nil || got.Percent == nil || *got.Percent != 66 {
		t.Fatalf("percent of 2 of 3 = %+v, err %v", got.ConsistencySummary, err)
	}
}

// New York skips 02:00 on March 14 and repeats 01:00 on November 7, so the hours
// between local midnight and the 03:00 boundary are not three on those days.
func TestConsistencyArchiveDayAcrossDST(t *testing.T) {
	loc := testLocation(t, "America/New_York")
	for _, tc := range []struct {
		archivedAt, from, to string
		scheduled            int
	}{
		{"2027-03-14T06:59:59Z", "2027-03-12", "2027-03-15", 1},
		{"2027-03-14T07:00:00Z", "2027-03-12", "2027-03-15", 2},
		{"2027-11-07T07:59:59Z", "2027-11-05", "2027-11-08", 1},
		{"2027-11-07T08:00:00Z", "2027-11-05", "2027-11-08", 2},
	} {
		got, err := scoreConsistency(
			[]tasksdb.ListConsistencyTasksRow{testTask(t, 1, "FREQ=DAILY", "2027-01-01", tc.archivedAt)}, nil,
			testDate(t, tc.from), testDate(t, tc.to), testDate(t, "2027-12-01"), loc,
		)
		if err != nil || got.Scheduled != tc.scheduled || len(got.Days) != 4 {
			t.Errorf("archived at %s: %+v, err %v, want %d scheduled over 4 days", tc.archivedAt, got, err, tc.scheduled)
		}
	}
}

func TestConsistencyRefusesMalformedStoredRule(t *testing.T) {
	_, err := scoreConsistency(
		[]tasksdb.ListConsistencyTasksRow{testTask(t, 1, "malformed", "2026-12-01", "")}, nil,
		testDate(t, "2027-01-01"), testDate(t, "2027-01-07"), testDate(t, "2027-01-07"), time.UTC,
	)
	if err == nil {
		t.Fatal("a malformed stored rule was ignored")
	}
}
