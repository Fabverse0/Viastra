package reviews

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

const year2026 = reviewsPath + "/yearly/2026-01-01"

func goalTitles(list YearGoals) []string {
	titles := make([]string, 0, len(list.Items))
	for _, goal := range list.Items {
		titles = append(titles, goal.Title)
	}
	return titles
}

func TestYearlySummaryGoals(t *testing.T) {
	a := newTestApp(t)
	_, other := a.signIn(t, "other")
	a.exec(t, `INSERT INTO areas (user_id, name, color, icon, position, archived_at)
		VALUES ($1, 'Active area', 'blue', 'test', 1, NULL), ($1, 'Old area', 'blue', 'test', 2, now()),
		       ($2, 'Other area', 'blue', 'test', 1, NULL)`, a.user, other)
	a.exec(t, `INSERT INTO goals
		(user_id, area_id, title, start_date, end_date, status, progress_type, manual_progress, completed_at, archived_at)
		SELECT area.user_id, area.id, fixture.title, fixture.start_date, fixture.end_date, fixture.status,
		       'manual', 40, CASE fixture.status WHEN 'completed' THEN '2026-06-01T00:00:00Z'::timestamptz END, fixture.archived_at
		FROM areas AS area JOIN (VALUES
			('Active area', 'From last year', '2025-03-01'::date, '2026-01-01'::date, 'completed', NULL::timestamptz),
			('Active area', 'Ended last year', '2025-01-01', '2025-12-31', 'completed', NULL),
			('Active area', 'Whole decade', '2020-01-01', '2030-12-31', 'paused', NULL),
			('Old area', 'Dropped', '2026-05-01', '2026-06-30', 'cancelled', NULL),
			('Active area', 'Into next year', '2026-12-31', '2027-06-30', 'active', NULL),
			('Active area', 'Archived goal', '2026-01-01', '2026-12-31', 'active', now()),
			('Active area', 'Next January', '2027-01-01', '2027-12-31', 'active', NULL),
			('Active area', 'Next December', '2027-12-31', '2028-12-31', 'active', NULL),
			('Active area', 'Two years ahead', '2028-01-01', '2028-12-31', 'active', NULL),
			('Other area', 'Other goal', '2026-01-01', '2027-12-31', 'active', NULL)
		) AS fixture(area, title, start_date, end_date, status, archived_at) ON area.name = fixture.area`)
	got := a.detail(t, http.MethodGet, year2026, "").Summary.Year
	if got == nil {
		t.Fatal("yearly summary is missing")
	}
	want := []string{"Whole decade", "From last year", "Dropped", "Into next year"}
	if titles := goalTitles(got.Goals); !slices.Equal(titles, want) {
		t.Fatalf("goals = %v, want %v", titles, want)
	}
	if got.Goals.Count != 4 || got.Goals.ArchivedCount != 1 ||
		got.Goals.Statuses != (goals.StatusCounts{Active: 1, Paused: 1, Completed: 1, Cancelled: 1}) {
		t.Fatalf("goal counts = %+v", got.Goals)
	}
	finished, dropped := got.Goals.Items[1], got.Goals.Items[2]
	if finished.AreaName != "Active area" || !finished.AreaID.Valid || finished.StartDate != "2025-03-01" ||
		finished.EndDate != "2026-01-01" || finished.Status != "completed" || finished.CompletedAt == nil ||
		finished.Progress == nil || *finished.Progress != 40 {
		t.Fatalf("completed goal = %+v", finished)
	}
	if dropped.AreaName != "Old area" || dropped.CompletedAt != nil {
		t.Fatalf("goal in an archived area = %+v", dropped)
	}
	next := []string{"Next January", "Next December"}
	if titles := goalTitles(got.NextGoals); !slices.Equal(titles, next) || got.NextGoals.Count != 2 {
		t.Fatalf("next goals = %v of %d, want %v", titles, got.NextGoals.Count, next)
	}
}

func TestYearlySummaryGoalLimit(t *testing.T) {
	a := newTestApp(t)
	a.exec(t, `WITH area AS (
			INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, 'Area', 'blue', 'test', 1) RETURNING id
		)
		INSERT INTO goals (user_id, area_id, title, start_date, end_date, progress_type)
		SELECT $1, area.id, 'Goal ' || n, '2026-01-01', '2026-12-31', 'auto' FROM area, generate_series(1, 201) AS n`, a.user)
	got := a.detail(t, http.MethodGet, year2026, "").Summary.Year.Goals
	if got.Count != 201 || got.Statuses.Active != 201 || len(got.Items) != 200 {
		t.Fatalf("count = %d, statuses = %+v, items = %d", got.Count, got.Statuses, len(got.Items))
	}
}

func TestYearlySummaryMonths(t *testing.T) {
	a := newTestApp(t)
	_, other := a.signIn(t, "other")
	a.now = mustTime(t, time.RFC3339, "2027-03-10T05:00:00Z")
	// 03.00 on the first of January, February and April in Jakarta.
	const janStart, febStart = "2026-12-31T20:00:00Z", "2027-01-31T20:00:00Z"
	complete := func(user pgtype.UUID, event, at, date string) {
		t.Helper()
		a.exec(t, `INSERT INTO timeline_events
			(user_id, entity_type, event_type, occurred_at, entity_id, entity_date, payload)
			VALUES ($1, 'task', $2, $3, 'a1b2c3d4-1111-2222-3333-444455556666', $4::text::date, '{"title": "Task"}')`,
			user, event, mustTime(t, time.RFC3339, at), date)
	}
	complete(a.user, "task.completed", "2026-12-31T19:59:59Z", "2026-12-31") // Still 2026.
	complete(a.user, "task.completed", janStart, "2027-01-01")
	complete(a.user, "task.completed", "2027-01-31T19:59:59Z", "2027-01-31")
	complete(a.user, "task.completed", febStart, "2027-02-01")
	complete(a.user, "task.completed", febStart, "2027-02-02")
	complete(a.user, "task.reopened", "2027-03-01T05:00:00Z", "2027-02-02")
	complete(other, "task.completed", febStart, "2027-02-03")
	a.exec(t, `INSERT INTO daily_logs (user_id, log_date, mood)
		VALUES ($1, '2026-12-31', 1), ($1, '2027-01-01', 4), ($1, '2027-01-31', 5), ($1, '2027-02-01', NULL),
		       ($1, '2027-03-01', 2), ($2, '2027-01-02', 1)`, a.user, other)
	a.exec(t, `INSERT INTO achievements (user_id, source, title, achieved_on, archived_at)
		VALUES ($1, 'manual', 'Old year', '2026-12-31', NULL), ($1, 'manual', 'January', '2027-01-01', NULL),
		       ($1, 'manual', 'February', '2027-02-28', NULL), ($1, 'manual', 'Also February', '2027-02-01', NULL),
		       ($1, 'manual', 'Archived', '2027-01-02', now()), ($2, 'manual', 'Other', '2027-01-02', NULL)`, a.user, other)
	a.exec(t, `INSERT INTO tasks (user_id, title, recurrence_rule, recurrence_start) VALUES
		($1, 'Daily', 'FREQ=DAILY', '2027-01-30'), ($2, 'Other', 'FREQ=DAILY', '2027-01-01')`, a.user, other)
	a.exec(t, `INSERT INTO wishlist_items (user_id, title, fulfilled_at, archived_at)
		VALUES ($1, 'Old year', '2026-12-31T19:59:59Z', NULL), ($1, 'January', '2026-12-31T20:00:00Z', NULL),
		       ($1, 'Late January', '2027-01-31T19:59:59Z', NULL), ($1, 'February', '2027-01-31T20:00:00Z', NULL),
		       ($1, 'March', '2027-03-01T05:00:00Z', NULL), ($1, 'Open', NULL, NULL),
		       ($1, 'Archived', '2027-02-10T05:00:00Z', now()), ($2, 'Other', '2027-02-10T05:00:00Z', NULL)`, a.user, other)
	a.exec(t, `INSERT INTO task_occurrences (user_id, task_id, occurrence_date, status, completed_at)
		SELECT user_id, id, '2027-01-31', 'done', now() FROM tasks WHERE title = 'Daily'`)

	summary := a.detail(t, http.MethodGet, reviewsPath+"/yearly/2027-12-31", "").Summary
	months := summary.Year.Months
	if len(months) != 3 || months[0].PeriodStart != "2027-01-01" || months[2].PeriodStart != "2027-03-01" {
		t.Fatalf("months = %+v", months)
	}
	for i, want := range []struct {
		tasks, achievements, wishes, days int64
		mood                              float64
		done, scheduled                   int
	}{
		{2, 1, 2, 2, 4.5, 1, 2},
		{1, 2, 1, 0, 0, 0, 28},
		{0, 0, 1, 1, 2, 0, 9}, // Today is not missed yet.
	} {
		got := months[i]
		mood := 0.0
		if got.Mood.Average != nil {
			mood = *got.Mood.Average
		}
		if got.TasksCompleted != want.tasks || got.AchievementCount != want.achievements ||
			got.FulfilledWishCount != want.wishes || got.Mood.DaysRecorded != want.days || mood != want.mood ||
			got.Consistency.Done != want.done || got.Consistency.Scheduled != want.scheduled {
			t.Errorf("month %d = %+v, mood %v, want %+v", i+1, got, mood, want)
		}
	}
	if summary.Activity.TasksCompleted != 3 || summary.Achievements.Count != 3 ||
		summary.FulfilledWishes.Count != 4 || summary.Mood.DaysRecorded != 3 ||
		summary.Consistency.Done != 1 || summary.Consistency.Scheduled != 39 {
		t.Fatalf("totals: activity %+v, achievements %d, wishes %d, mood %+v, consistency %+v",
			summary.Activity, summary.Achievements.Count, summary.FulfilledWishes.Count, summary.Mood, summary.Consistency)
	}
}

// A month in the yearly review must show what the monthly review shows, also
// where the clock changes during the year.
func TestYearlyMonthsMatchMonthlyReviews(t *testing.T) {
	for _, zone := range []string{"Asia/Jakarta", "America/New_York"} {
		t.Run(zone, func(t *testing.T) {
			a := newTestApp(t)
			loc, err := time.LoadLocation(zone)
			if err != nil {
				t.Fatal(err)
			}
			a.exec(t, "UPDATE users SET time_zone = $2 WHERE id = $1", a.user, zone)
			a.now = time.Date(2028, 1, 10, 12, 0, 0, 0, loc)
			event := func(entity, event string, at time.Time) {
				t.Helper()
				a.exec(t, `INSERT INTO timeline_events (user_id, entity_type, event_type, occurred_at, entity_id, payload)
					VALUES ($1, $2, $3, $4, gen_random_uuid(), '{"title": "Test"}')`, a.user, entity, event, at)
			}
			// Three tasks a month: at its first moment, in the middle and at its last second.
			for month := time.January; month <= time.December; month++ {
				event("task", "task.completed", time.Date(2027, month, 1, 3, 0, 0, 0, loc))
				event("task", "task.completed", time.Date(2027, month, 15, 12, 0, 0, 0, loc))
				event("task", "task.completed", time.Date(2027, month+1, 1, 2, 59, 59, 0, loc))
				event("milestone", "milestone.completed", time.Date(2027, month, 15, 12, 0, 0, 0, loc))
				event("goal", "goal.completed", time.Date(2027, month, 15, 12, 0, 0, 0, loc))
				event("note", "note.created", time.Date(2027, month, 15, 12, 0, 0, 0, loc))
			}
			// One wish at the first moment of each month and one at its last second.
			wish := func(at time.Time) {
				t.Helper()
				a.exec(t, "INSERT INTO wishlist_items (user_id, title, fulfilled_at) VALUES ($1, 'Wish', $2)", a.user, at)
			}
			for month := time.January; month <= time.December; month++ {
				wish(time.Date(2027, month, 1, 3, 0, 0, 0, loc))
				wish(time.Date(2027, month+1, 1, 2, 59, 59, 0, loc))
			}
			wish(time.Date(2027, 1, 1, 2, 59, 59, 0, loc))
			wish(time.Date(2028, 1, 1, 3, 0, 0, 0, loc))
			event("task", "task.completed", time.Date(2027, 1, 1, 2, 59, 59, 0, loc))
			event("task", "task.completed", time.Date(2028, 1, 1, 3, 0, 0, 0, loc))
			a.exec(t, `INSERT INTO daily_logs (user_id, log_date, mood)
				SELECT $1, date, 1 + EXTRACT(DOY FROM date)::int % 5
				FROM generate_series('2026-12-20'::date, '2028-01-05', '4 days') AS date`, a.user)
			a.exec(t, `INSERT INTO tasks (user_id, title, recurrence_rule, recurrence_start)
				VALUES ($1, 'Daily', 'FREQ=DAILY', '2027-02-10')`, a.user)
			a.exec(t, `INSERT INTO task_occurrences (user_id, task_id, occurrence_date, status, completed_at)
				SELECT $1, tasks.id, date, 'done', now()
				FROM tasks, generate_series('2027-02-10'::date, '2027-12-31', '3 days') AS date`, a.user)
			// The second goal was reopened, so its achievement is withdrawn.
			a.exec(t, `WITH area AS (
					INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, 'Area', 'blue', 'test', 1) RETURNING id
				), goal AS (
					INSERT INTO goals (user_id, area_id, title, start_date, end_date, progress_type)
					SELECT $1, area.id, title, '2027-01-01', '2027-12-31', 'auto'
					FROM area, unnest(ARRAY['Done', 'Reopened']) AS title RETURNING id, title
				)
				INSERT INTO achievements (user_id, source, goal_id, title, achieved_on, withdrawn_at)
				SELECT $1, 'auto', id, title, '2027-05-31', CASE title WHEN 'Reopened' THEN now() END FROM goal`, a.user)

			months := a.detail(t, http.MethodGet, reviewsPath+"/yearly/2027-01-01", "").Summary.Year.Months
			if len(months) != 12 {
				t.Fatalf("months = %+v", months)
			}
			if percent := months[2].Consistency.Percent; percent == nil || *percent == 0 || *percent == 100 {
				t.Fatalf("March consistency = %+v", months[2].Consistency)
			}
			if months[4].AchievementCount != 1 {
				t.Fatalf("achievements in May = %d, want 1", months[4].AchievementCount)
			}
			for i, got := range months {
				start := time.Date(2027, time.Month(i+1), 1, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
				monthly := a.detail(t, http.MethodGet, reviewsPath+"/monthly/"+start, "").Summary
				want := MonthSummary{
					PeriodStart: start, Mood: monthly.Mood, TasksCompleted: monthly.Activity.TasksCompleted,
					AchievementCount: monthly.Achievements.Count, FulfilledWishCount: monthly.FulfilledWishes.Count,
					Consistency: monthly.Consistency,
				}
				if got.TasksCompleted != 3 || got.FulfilledWishCount != 2 || !reflect.DeepEqual(got, want) {
					t.Errorf("month %s = %+v, monthly review shows %+v", start, got, want)
				}
			}
		})
	}
}

func TestYearlySummaryLeapYear(t *testing.T) {
	a := newTestApp(t)
	a.now = mustTime(t, time.RFC3339, "2029-01-02T05:00:00Z")
	a.exec(t, `INSERT INTO tasks (user_id, title, recurrence_rule, recurrence_start)
		VALUES ($1, 'Daily', 'FREQ=DAILY', '2027-01-01')`, a.user)
	got := a.detail(t, http.MethodGet, reviewsPath+"/yearly/2028-02-29", "").Summary
	if got.Consistency.Scheduled != 366 || len(got.Year.Months) != 12 || got.Year.Months[1].Consistency.Scheduled != 29 {
		t.Fatalf("leap year: consistency = %+v, months = %+v", got.Consistency, got.Year.Months)
	}
}

func TestYearlySummaryEmptyAccountAndShorterPeriods(t *testing.T) {
	a := newTestApp(t)
	got := a.detail(t, http.MethodGet, year2026, "")
	if got.UpdatedAt != nil || got.Summary.Year == nil {
		t.Fatalf("empty yearly review = %+v", got)
	}
	year := got.Summary.Year
	for _, list := range []YearGoals{year.Goals, year.NextGoals} {
		if list.Items == nil || len(list.Items) != 0 || list.Count != 0 || list.ArchivedCount != 0 {
			t.Fatalf("empty goals = %+v", list)
		}
	}
	if wishes := got.Summary.FulfilledWishes; wishes.Items == nil || len(wishes.Items) != 0 || wishes.Count != 0 {
		t.Fatalf("empty wishes = %+v", wishes)
	}
	if len(year.Months) != 12 || year.Months[0].Mood.Average != nil ||
		year.Months[0].Consistency != (tasks.ConsistencySummary{}) {
		t.Fatalf("empty months = %+v", year.Months)
	}
	for _, path := range []string{currentWeek, reviewsPath + "/monthly/2026-12-01"} {
		var body struct{ Summary map[string]any }
		if err := json.Unmarshal(a.request(t, a.token, http.MethodGet, path, "").Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if _, found := body.Summary["year"]; found || len(body.Summary) != 6 {
			t.Fatalf("%s summary has other fields: %v", path, body.Summary)
		}
	}
}

func TestYearlyReviewListAndOtherUsers(t *testing.T) {
	a := newTestApp(t)
	other, _ := a.signIn(t, "other")
	for _, date := range []string{"2024-07-01", "2025-07-01", "2026-07-01"} {
		a.detail(t, http.MethodPatch, reviewsPath+"/yearly/"+date, `{"content":"Mine","completed":true}`)
	}
	wantStatus(t, a.request(t, other, http.MethodPatch, year2026, `{"nextFocus":"Theirs"}`), http.StatusOK, "")
	list := reviewsPath + "?kind=yearly&limit=2"
	page := decode[Page](t, a.request(t, a.token, http.MethodGet, list, ""))
	if len(page.Items) != 2 || page.NextCursor == nil || page.Items[0].PeriodStart != "2026-01-01" ||
		page.Items[0].PeriodEnd != "2026-12-31" || page.Items[0].CompletedAt == nil || page.Items[0].NextFocus != "" {
		t.Fatalf("first page = %+v", page)
	}
	last := decode[Page](t, a.request(t, a.token, http.MethodGet, list+"&cursor="+*page.NextCursor, ""))
	if len(last.Items) != 1 || last.NextCursor != nil || last.Items[0].PeriodStart != "2024-01-01" {
		t.Fatalf("last page = %+v", last)
	}
}
