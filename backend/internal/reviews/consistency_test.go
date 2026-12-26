package reviews

import (
	"net/http"
	"testing"
	"time"
)

func TestReviewSummaryConsistency(t *testing.T) {
	a := newTestApp(t) // Tuesday, December 22 in Jakarta.
	_, other := a.signIn(t, "other")
	a.exec(t, `INSERT INTO tasks (user_id, title, recurrence_rule, recurrence_start, archived_at) VALUES
		($1, 'Read', 'FREQ=DAILY', '2026-12-14', NULL),
		($1, 'Stretch', 'FREQ=WEEKLY;BYDAY=MO', '2026-12-01', '2026-12-16T05:00:00Z'),
		($2, 'Other', 'FREQ=DAILY', '2026-12-01', NULL)`, a.user, other)
	a.exec(t, `INSERT INTO task_occurrences (user_id, task_id, occurrence_date, status, completed_at)
		SELECT task.user_id, task.id, fixture.date, fixture.status, CASE fixture.status WHEN 'done' THEN now() END
		FROM tasks AS task JOIN (VALUES
			('Read', '2026-12-14'::date, 'done'), ('Read', '2026-12-15', 'done'), ('Read', '2026-12-16', 'done'),
			('Read', '2026-12-17', 'done'), ('Read', '2026-12-18', 'done'), ('Read', '2026-12-19', 'skipped'),
			('Read', '2026-12-21', 'done'), ('Read', '2026-12-24', 'open'), ('Stretch', '2026-12-07', 'done'),
			('Other', '2026-12-20', 'done')
		) AS fixture(title, date, status) ON task.title = fixture.title`)

	const lastWeek = reviewsPath + "/weekly/2026-12-14"
	const month = reviewsPath + "/monthly/2026-12-01"
	check := func(path string, done, scheduled, percent int) {
		t.Helper()
		got := a.detail(t, http.MethodGet, path, "").Summary.Consistency
		if got.Done != done || got.Scheduled != scheduled || got.Percent == nil || *got.Percent != percent {
			t.Fatalf("%s consistency = %+v, want %d of %d", path, got, done, scheduled)
		}
	}
	check(lastWeek, 5, 7, 71) // Read 5 of 6 and Stretch 0 of 1.
	check(currentWeek, 1, 1, 100)
	check(month, 7, 9, 77)

	a.exec(t, `INSERT INTO task_occurrences (user_id, task_id, occurrence_date, status, completed_at)
		SELECT user_id, id, '2026-12-22', 'done', now() FROM tasks WHERE title = 'Read'`)
	check(currentWeek, 2, 2, 100)
	check(month, 8, 10, 80)

	a.now = mustTime(t, time.RFC3339, "2026-12-23T19:59:59Z")
	check(currentWeek, 2, 2, 100)
	a.now = a.now.Add(time.Second) // December 24 at 03:00, so December 23 was missed.
	check(currentWeek, 2, 3, 66)
	check(month, 8, 11, 72)
	check(lastWeek, 5, 7, 71)

	patched := a.detail(t, http.MethodPatch, currentWeek, `{"nextFocus":"Walk"}`).Summary.Consistency
	if patched.Done != 2 || patched.Scheduled != 3 {
		t.Fatalf("consistency after a patch = %+v", patched)
	}
	if got := a.detail(t, http.MethodGet, reviewsPath+"/monthly/2026-11-01", "").Summary.Consistency; got.Scheduled != 0 || got.Percent != nil {
		t.Fatalf("consistency without occurrences = %+v", got)
	}
}

// An occurrence that was moved to the next week counts there, and only there.
func TestReviewConsistencyFollowsMovedOccurrences(t *testing.T) {
	a := newTestApp(t) // Tuesday, December 22 in Jakarta.
	a.exec(t, `INSERT INTO tasks (user_id, title, recurrence_rule, recurrence_start) VALUES ($1, 'Run', 'FREQ=WEEKLY;BYDAY=FR', '2026-12-14')`, a.user)
	const lastWeek = reviewsPath + "/weekly/2026-12-14"
	check := func(path string, done, scheduled int) {
		t.Helper()
		if got := a.detail(t, http.MethodGet, path, "").Summary.Consistency; got.Done != done || got.Scheduled != scheduled {
			t.Fatalf("%s consistency = %+v, want %d of %d", path, got, done, scheduled)
		}
	}
	check(lastWeek, 0, 1)
	a.exec(t, `INSERT INTO task_occurrences (user_id, task_id, occurrence_date, status, planned_date)
		SELECT user_id, id, '2026-12-18', 'open', '2026-12-21' FROM tasks`)
	check(lastWeek, 0, 0)
	check(currentWeek, 0, 1)
	a.exec(t, `UPDATE task_occurrences SET status = 'done', completed_at = now()`)
	check(lastWeek, 0, 0)
	check(currentWeek, 1, 1)
}
