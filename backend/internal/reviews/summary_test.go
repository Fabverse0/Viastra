package reviews

import (
	"net/http"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
)

func TestReviewSummaryAreasAndMood(t *testing.T) {
	a := newTestApp(t)
	_, other := a.signIn(t, "other")
	a.exec(t, `INSERT INTO areas (user_id, name, color, icon, position, archived_at)
		VALUES ($1, 'Later', 'blue', 'test', 2, NULL), ($1, 'First', 'blue', 'test', 1, NULL),
		       ($1, 'Empty', 'blue', 'test', 3, NULL), ($1, 'Archived area', 'blue', 'test', 4, now()),
		       ($2, 'Other user', 'blue', 'test', 1, NULL)`, a.user, other)
	a.exec(t, `INSERT INTO goals
		(user_id, area_id, title, start_date, end_date, status, progress_type, manual_progress, archived_at)
		SELECT area.user_id, area.id, fixture.title, '2026-01-01', '2026-12-31',
		       fixture.status, fixture.progress_type, fixture.progress, fixture.archived_at
		FROM areas AS area JOIN (VALUES
			('First', 'Paused manual', 'paused', 'manual', 17, NULL::timestamptz),
			('First', 'Archived goal', 'active', 'manual', 65, now()),
			('First', 'Cancelled goal', 'cancelled', 'manual', 65, NULL),
			('Later', 'Automatic goal', 'active', 'auto', 0, NULL),
			('Archived area', 'Open in archived area', 'active', 'manual', 65, NULL),
			('Other user', 'Other goal', 'active', 'manual', 65, NULL)
		) AS fixture(area, title, status, progress_type, progress, archived_at) ON area.name = fixture.area`)
	a.exec(t, `INSERT INTO milestones (user_id, goal_id, title, position, completed_at)
		SELECT user_id, id, 'Complete', 1, now() FROM goals WHERE title = 'Automatic goal'
		UNION ALL
		SELECT user_id, id, 'Open', 2, NULL FROM goals WHERE title = 'Automatic goal'`)
	a.exec(t, `INSERT INTO daily_logs (user_id, log_date, mood)
		VALUES ($1, '2026-12-13', 1), ($1, '2026-12-14', 3), ($1, '2026-12-18', 4),
		       ($1, '2026-12-20', 4), ($1, '2026-12-19', NULL), ($1, '2026-12-21', 1), ($2, '2026-12-20', 1)`,
		a.user, other)
	path := reviewsPath + "/weekly/2026-12-14"
	got := a.detail(t, http.MethodGet, path, "").Summary
	if len(got.Areas) != 2 || got.Areas[0].Name != "First" || got.Areas[1].Name != "Later" {
		t.Fatalf("areas = %+v", got.Areas)
	}
	manual, automatic := got.Areas[0].Goals, got.Areas[1].Goals
	if len(manual) != 1 || manual[0].Title != "Paused manual" || manual[0].Status != "paused" ||
		manual[0].Progress == nil || *manual[0].Progress != 17 {
		t.Fatalf("manual goals = %+v", manual)
	}
	if len(automatic) != 1 || automatic[0].Title != "Automatic goal" || automatic[0].Progress == nil || *automatic[0].Progress != 50 {
		t.Fatalf("automatic goals = %+v", automatic)
	}
	if got.Mood.DaysRecorded != 3 || got.Mood.Average == nil || *got.Mood.Average != 3.667 {
		t.Fatalf("mood = %+v", got.Mood)
	}
	a.exec(t, "UPDATE goals SET manual_progress = 21 WHERE user_id = $1 AND title = 'Paused manual'", a.user)
	if latest := a.detail(t, http.MethodGet, path, "").Summary.Areas[0].Goals[0].Progress; latest == nil || *latest != 21 {
		t.Fatalf("past review did not show current progress: %v", latest)
	}
}

func TestReviewSummaryActivityBoundsAndLatestState(t *testing.T) {
	a := newTestApp(t)
	_, other := a.signIn(t, "other")
	const old = "2026-12-13T19:59:59Z"
	const start = "2026-12-13T20:00:00Z"
	const last = "2026-12-20T19:59:59Z"
	const until = "2026-12-20T20:00:00Z"
	const taskID = "a1b2c3d4-1111-2222-3333-444455556666"
	add := func(user pgtype.UUID, entity, event, at, date, title string) {
		t.Helper()
		a.exec(t, `INSERT INTO timeline_events
			(user_id, entity_type, event_type, occurred_at, entity_id, entity_date, payload)
			VALUES ($1, $2, $3, $4, $5::uuid, NULLIF($6::text, '')::date, jsonb_build_object('title', $7::text))`,
			user, entity, event, mustTime(t, "2006-01-02T15:04:05Z07:00", at), taskID, date, title)
	}
	add(a.user, "task", "task.completed", start, "2026-12-14", "Reopened later")
	add(a.user, "task", "task.completed", start, "2026-12-15", "At period start")
	add(a.user, "task", "task.reopened", until, "2026-12-14", "Reopened later")
	add(a.user, "task", "task.completed", until, "2026-12-16", "At next period start")
	add(other, "task", "task.reopened", last, "2026-12-15", "Other user's reopen")
	add(other, "task", "task.completed", last, "2026-12-17", "Other user's task")
	add(a.user, "note", "note.created", old, "", "Too early")
	add(a.user, "note", "note.created", last, "", "Inside")
	add(a.user, "milestone", "milestone.completed", last, "", "Milestone")
	add(a.user, "goal", "goal.completed", start, "", "Superseded goal")
	add(a.user, "goal", "goal.reopened", last, "", "Superseded goal")
	// All 21 events share one timestamp, so the timeline write order breaks ties.
	for i := range 21 {
		a.exec(t, `INSERT INTO timeline_events (user_id, entity_type, event_type, occurred_at, entity_id, payload)
			VALUES ($1, 'goal', 'goal.completed', $2, uuidv7(), jsonb_build_object('title', $3::int::text))`,
			a.user, mustTime(t, "2006-01-02T15:04:05Z07:00", start), i)
	}
	activity := a.detail(t, http.MethodGet, reviewsPath+"/weekly/2026-12-14", "").Summary.Activity
	if activity.TasksCompleted != 1 || activity.NotesCreated != 1 || activity.MilestonesCompleted != 1 ||
		activity.GoalsCompleted != 21 {
		t.Fatalf("activity counts = %+v", activity)
	}
	if len(activity.CompletedGoals) != 20 || !activity.CompletedGoals[0].ID.Valid ||
		activity.CompletedGoals[0].Title != "20" || activity.CompletedGoals[19].Title != "1" {
		t.Fatalf("completed goals = %+v", activity.CompletedGoals)
	}
	if len(activity.CompletedMilestones) != 1 || activity.CompletedMilestones[0].ID.String() != taskID ||
		activity.CompletedMilestones[0].Title != "Milestone" {
		t.Fatalf("completed milestones = %+v", activity.CompletedMilestones)
	}
	next := a.detail(t, http.MethodGet, currentWeek, "").Summary.Activity
	if next.TasksCompleted != 1 || next.NotesCreated != 0 || next.GoalsCompleted != 0 {
		t.Fatalf("activity next period = %+v", next)
	}
}

func TestReviewSummaryAchievements(t *testing.T) {
	a := newTestApp(t)
	_, other := a.signIn(t, "other")
	a.exec(t, `INSERT INTO achievements (user_id, source, title, achieved_on, archived_at)
		VALUES ($1, 'manual', 'Too early', '2026-12-13', NULL), ($1, 'manual', 'First day', '2026-12-14', NULL),
		       ($1, 'manual', 'Last day', '2026-12-20', NULL), ($1, 'manual', 'Next period', '2026-12-21', NULL),
		       ($1, 'manual', 'Archived', '2026-12-15', now()), ($2, 'manual', 'Other user', '2026-12-15', NULL)`, a.user, other)
	a.exec(t, `WITH area AS (
			INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, 'Area', 'blue', 'test', 1) RETURNING id
		), goal AS (
			INSERT INTO goals (user_id, area_id, title, start_date, end_date, progress_type)
			SELECT $1, id, 'Withdrawn', '2026-01-01', '2026-12-31', 'manual' FROM area RETURNING id
		)
		INSERT INTO achievements (user_id, source, goal_id, title, achieved_on, withdrawn_at)
		SELECT $1, 'auto', id, 'Withdrawn', '2026-12-15', now() FROM goal`, a.user)
	path := reviewsPath + "/weekly/2026-12-14"
	got := a.detail(t, http.MethodGet, path, "").Summary.Achievements
	if got.Count != 2 || len(got.Items) != 2 || !got.Items[0].ID.Valid ||
		got.Items[0].Title != "Last day" || got.Items[0].Date != "2026-12-20" ||
		got.Items[1].Title != "First day" || got.Items[1].Date != "2026-12-14" {
		t.Fatalf("achievements = %+v", got)
	}
	a.exec(t, `INSERT INTO achievements (user_id, source, title, achieved_on)
		SELECT $1, 'manual', 'Many', '2026-12-16' FROM generate_series(1, 25)`, a.user)
	got = a.detail(t, http.MethodGet, path, "").Summary.Achievements
	if got.Count != 27 || len(got.Items) != 20 || got.Items[0].Title != "Last day" {
		t.Fatalf("count = %d with %d items, first = %+v", got.Count, len(got.Items), got.Items[0])
	}
}

func wishTitles(wishes []manifesting.FulfilledWish) []string {
	titles := make([]string, 0, len(wishes))
	for _, wish := range wishes {
		titles = append(titles, wish.Title+" "+wish.Date)
	}
	return titles
}

func TestReviewSummaryFulfilledWishes(t *testing.T) {
	a := newTestApp(t)
	_, other := a.signIn(t, "other")
	add := func(user pgtype.UUID, title, fulfilledAt string, archived bool) {
		t.Helper()
		a.exec(t, `INSERT INTO wishlist_items (user_id, title, fulfilled_at, archived_at)
			VALUES ($1, $2, NULLIF($3::text, '')::timestamptz, CASE WHEN $4 THEN now() END)`,
			user, title, fulfilledAt, archived)
	}
	// The week of 14 December starts at 03.00 in Jakarta, which is 20:00 UTC the day before.
	add(a.user, "Too early", "2026-12-13T19:59:59Z", false)
	add(a.user, "At start", "2026-12-13T20:00:00Z", false)
	add(a.user, "Before three", "2026-12-17T19:59:59Z", false)
	add(a.user, "Last moment", "2026-12-20T19:59:59Z", false)
	add(a.user, "Next period", "2026-12-20T20:00:00Z", false)
	add(a.user, "Open", "", false)
	add(a.user, "Archived", "2026-12-15T05:00:00Z", true)
	add(other, "Other user", "2026-12-15T05:00:00Z", false)

	path := reviewsPath + "/weekly/2026-12-14"
	check := func(when string, want ...string) {
		t.Helper()
		got := a.detail(t, http.MethodGet, path, "").Summary.FulfilledWishes
		if got.Count != int64(len(want)) || !slices.Equal(wishTitles(got.Items), want) {
			t.Fatalf("%s: %d fulfilled wishes %v, want %v", when, got.Count, wishTitles(got.Items), want)
		}
		for _, item := range got.Items {
			if !item.ID.Valid {
				t.Fatalf("%s: wish without an ID: %+v", when, item)
			}
		}
	}
	check("Jakarta", "Last moment 2026-12-20", "Before three 2026-12-17", "At start 2026-12-14")

	// The days move with the time zone. New York starts them at 08:00 UTC.
	a.exec(t, "UPDATE users SET time_zone = 'America/New_York' WHERE id = $1", a.user)
	check("New York", "Next period 2026-12-20", "Last moment 2026-12-20", "Before three 2026-12-17")
	a.exec(t, "UPDATE users SET time_zone = 'Asia/Jakarta' WHERE id = $1", a.user)

	a.exec(t, "UPDATE wishlist_items SET fulfilled_at = NULL WHERE title = 'Before three'")
	check("after undoing", "Last moment 2026-12-20", "At start 2026-12-14")
	a.exec(t, "UPDATE wishlist_items SET archived_at = now() WHERE title = 'Last moment'")
	check("after archiving", "At start 2026-12-14")

	a.exec(t, `INSERT INTO wishlist_items (user_id, title, fulfilled_at)
		SELECT $1, 'Many', '2026-12-16T05:00:00Z' FROM generate_series(1, 25)`, a.user)
	a.exec(t, "UPDATE wishlist_items SET archived_at = NULL WHERE title = 'Last moment'")
	got := a.detail(t, http.MethodGet, path, "").Summary.FulfilledWishes
	if got.Count != 27 || len(got.Items) != 20 || got.Items[0].Title != "Last moment" {
		t.Fatalf("count = %d with %d items, first = %+v", got.Count, len(got.Items), got.Items[0])
	}
}

func TestReviewMoodAverageKeepsItsSide(t *testing.T) {
	a := newTestApp(t)
	// 9 times 2 and 8 times 3 is 2.47, which is closer to 2. One decimal would make it 2.5.
	a.exec(t, `INSERT INTO daily_logs (user_id, log_date, mood)
		SELECT $1, DATE '2026-11-01' + n, CASE WHEN n < 9 THEN 2 ELSE 3 END FROM generate_series(0, 16) AS n`, a.user)
	month := a.detail(t, http.MethodGet, reviewsPath+"/monthly/2026-11-01", "").Summary.Mood
	year := a.detail(t, http.MethodGet, reviewsPath+"/yearly/2026-11-01", "").Summary.Year.Months[10].Mood
	for name, mood := range map[string]dailylog.MoodSummary{"month": month, "month of the year": year} {
		if mood.DaysRecorded != 17 || mood.Average == nil || *mood.Average != 2.471 {
			t.Errorf("mood of the %s = %+v", name, mood)
		}
	}
}
