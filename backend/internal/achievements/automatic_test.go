package achievements_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/migrations"
)

const (
	complete        = `{"completed":true}`
	reopen          = `{"completed":false}`
	completeGoal    = `{"status":"completed"}`
	activateGoal    = `{"status":"active"}`
	withCelebration = `{"title":"Milestone","celebrate":true}`
)

func TestCompletedGoal(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	p.wantTitles(t, "")
	date := completionDay(t, p.patch(t, goal, completeGoal))
	got := p.only(t)
	if got.Title != "Goal" || got.Source != "auto" || got.GoalID.String() != lastPart(goal) || got.MilestoneID.Valid ||
		got.AreaID.String() != p.area || got.Date != date || string(got.Evidence) != "[]" || got.ArchivedAt != nil {
		t.Fatalf("achievement = %+v", got)
	}
	// Changes that do not concern the achievement leave it alone.
	p.patch(t, goal, `{"status":"completed","description":"Done"}`)
	if again := p.only(t); again.ID != got.ID || !again.UpdatedAt.Equal(got.UpdatedAt) {
		t.Fatalf("after an unrelated change: %+v, want %+v", again, got)
	}
	// It still happened when the goal is put away.
	p.patch(t, goal, `{"archived":true}`)
	p.wantTitles(t, "", "Goal")

	for _, status := range []string{"active", "paused", "cancelled"} {
		p.patch(t, goal, `{"status":"`+status+`"}`)
		p.wantTitles(t, "")
		p.wantTitles(t, "?archived=true")
		p.refuse(t, http.MethodGet, path+"/"+got.ID.String(), "", 404, "not_found")
		p.refuse(t, http.MethodPatch, path+"/"+got.ID.String(), `{"inCv":true}`, 404, "not_found")
		p.patch(t, goal, completeGoal)
		if again := p.only(t); again.ID != got.ID {
			t.Fatalf("completing again made %+v", again)
		}
	}
	if n := p.count(t, "SELECT count(*) FROM timeline_events WHERE entity_type = 'achievement'"); n != 0 {
		t.Fatalf("%d duplicate timeline events", n)
	}
}

func TestCelebratedMilestone(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	plain := p.addMilestone(t, goal, `{"title":"Plain"}`)
	p.patch(t, plain, complete)
	p.wantTitles(t, "")

	milestone := p.addMilestone(t, goal, withCelebration)
	p.wantTitles(t, "")
	date := completionDay(t, p.patch(t, milestone, complete))
	got := p.only(t)
	if got.Title != "Milestone" || got.Source != "auto" || got.GoalID.String() != lastPart(goal) ||
		got.MilestoneID.String() != lastPart(milestone) || got.AreaID.String() != p.area || got.Date != date {
		t.Fatalf("achievement = %+v", got)
	}
	for _, step := range []struct {
		body   string
		titles []string
	}{
		{`{"archived":true}`, []string{"Milestone"}},
		{reopen, nil},
		{complete, []string{"Milestone"}},
		{`{"celebrate":false}`, nil},
		{reopen, nil},
		{complete, nil},
		{`{"celebrate":true}`, []string{"Milestone"}},
		{`{"celebrate":false,"completed":false}`, nil},
		{`{"celebrate":true,"completed":true}`, []string{"Milestone"}},
	} {
		p.patch(t, milestone, step.body)
		p.wantTitles(t, "", step.titles...)
	}
	if again := p.only(t); again.ID != got.ID {
		t.Fatalf("the milestone got a second achievement: %+v", again)
	}

	// The goal and each milestone are separate achievements.
	p.patch(t, plain, `{"celebrate":true}`)
	p.patch(t, goal, completeGoal)
	p.wantTitles(t, "", "Goal", "Plain", "Milestone")
	p.patch(t, goal, activateGoal)
	p.wantTitles(t, "", "Plain", "Milestone")
}

func TestDateIsTheUsersDayOfCompletion(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	for _, tt := range []struct{ zone, at, want string }{
		{"Asia/Jakarta", "2026-05-01T19:59:59Z", "2026-05-01"},
		{"Asia/Jakarta", "2026-05-01T20:00:00Z", "2026-05-02"},
		{"America/New_York", "2026-05-01T06:59:59Z", "2026-04-30"},
		{"America/New_York", "2026-05-01T07:00:00Z", "2026-05-01"},
	} {
		p.exec(t, "UPDATE users SET time_zone = $1", tt.zone)
		milestone := p.addMilestone(t, goal, `{"title":"`+tt.at+`"}`)
		at, err := time.Parse(time.RFC3339, tt.at)
		if err != nil {
			t.Fatal(err)
		}
		p.exec(t, "UPDATE milestones SET completed_at = $1 WHERE id = $2", at, lastPart(milestone))
		// Celebrating it later still counts for the day it was completed.
		p.patch(t, milestone, `{"celebrate":true}`)
		if got := p.only(t); got.Date != tt.want {
			t.Errorf("%s in %s: date = %s, want %s", tt.at, tt.zone, got.Date, tt.want)
		}
		// Neither a rename nor another time zone moves the date.
		p.exec(t, "UPDATE users SET time_zone = 'Pacific/Kiritimati'")
		p.patch(t, milestone, `{"title":"Renamed"}`)
		if got := p.only(t); got.Date != tt.want || got.Title != "Renamed" {
			t.Errorf("%s in %s: after a rename = %+v", tt.at, tt.zone, got)
		}
		p.patch(t, milestone, `{"celebrate":false}`)
	}
}

func TestEditsSurviveReopening(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	p.patch(t, goal, completeGoal)
	id := p.only(t).ID
	const evidence = `[{"url":"https://example.com/a","label":"Certificate"}]`
	want := p.edit(t, id, `{"description":"**How**","evidence":`+evidence+`,"inCv":true,"inPortfolio":true,"linkedinPostedOn":"2026-02-01"}`)

	// Unedited fields follow the goal, and the date is that of the last completion.
	p.exec(t, "UPDATE achievements SET achieved_on = '2026-02-01'")
	p.patch(t, goal, `{"status":"active","title":"Better goal"}`)
	want.Date = completionDay(t, p.patch(t, goal, completeGoal))
	got := p.only(t)
	want.Title, want.UpdatedAt = "Better goal", got.UpdatedAt
	if string(got.Evidence) != string(want.Evidence) || string(got.Evidence) != evidence {
		t.Fatalf("evidence = %s", got.Evidence)
	}
	got.Evidence, want.Evidence = nil, nil
	if got.ID != want.ID || got.Title != want.Title || got.Description != want.Description || got.Date != want.Date ||
		!got.InCV || !got.InPortfolio || got.LinkedInPostedOn != want.LinkedInPostedOn || !got.CreatedAt.Equal(want.CreatedAt) {
		t.Fatalf("after completing again = %+v, want %+v", got, want)
	}

	// Edited fields no longer follow it.
	p.edit(t, id, `{"title":"My words","date":"2026-01-05","areaId":null}`)
	other := p.addArea(t, "Other")
	p.patch(t, goal, `{"status":"active","title":"Third title","areaId":"`+other+`"}`)
	p.patch(t, goal, completeGoal)
	if got := p.only(t); got.ID != id || got.Title != "My words" || got.Date != "2026-01-05" || got.AreaID.Valid {
		t.Fatalf("edited fields changed: %+v", got)
	}
}

func TestTitleAndAreaFollowUntilEdited(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	milestone := p.addMilestone(t, goal, withCelebration)
	p.patch(t, milestone, complete)
	p.patch(t, goal, completeGoal)
	p.patch(t, goal, `{"title":"Renamed goal"}`)
	p.patch(t, milestone, `{"title":"Renamed milestone"}`)
	p.wantTitles(t, "", "Renamed goal", "Renamed milestone")

	// Sending the current values, as a full form does, is not an edit.
	for _, got := range p.list(t, "").Achievements {
		p.edit(t, got.ID, `{"title":"`+got.Title+`","date":"`+got.Date+`","areaId":"`+got.AreaID.String()+`"}`)
	}
	other := p.addArea(t, "Other")
	p.patch(t, goal, `{"title":"Moved goal","areaId":"`+other+`"}`)
	p.wantTitles(t, "?areaId="+other, "Moved goal", "Renamed milestone")

	id := p.list(t, "").Achievements[0].ID
	p.edit(t, id, `{"title":"Mine","areaId":"`+p.area+`"}`)
	p.patch(t, goal, `{"title":"Ignored"}`)
	third := p.addArea(t, "Third")
	p.patch(t, goal, `{"areaId":"`+third+`"}`)
	p.wantTitles(t, "?areaId="+p.area, "Mine")
	p.wantTitles(t, "?areaId="+third, "Renamed milestone")
}

func TestUserArchiveSurvivesReopening(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	p.patch(t, goal, completeGoal)
	id := p.only(t).ID
	p.edit(t, id, `{"archived":true}`)
	for range 2 {
		p.wantTitles(t, "")
		p.wantTitles(t, "?archived=true", "Goal")
		p.patch(t, goal, activateGoal)
		p.wantTitles(t, "?archived=true")
		p.patch(t, goal, completeGoal)
	}
	p.edit(t, id, `{"archived":false}`)
	p.wantTitles(t, "", "Goal")
}

func TestConcurrentCompletion(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	milestone := p.addMilestone(t, goal, withCelebration)
	start := make(chan struct{})
	responses := make(chan *httptest.ResponseRecorder, 8)
	for i := range cap(responses) {
		go func() {
			<-start
			if i%2 == 0 {
				responses <- p.request(t, http.MethodPatch, goal, completeGoal)
			} else {
				responses <- p.request(t, http.MethodPatch, milestone, complete)
			}
		}()
	}
	close(start)
	for range cap(responses) {
		if rec := <-responses; rec.Code != 200 {
			t.Errorf("status = %d, body = %s", rec.Code, rec.Body)
		}
	}
	if n := p.count(t, "SELECT count(*) FROM achievements"); n != 2 {
		t.Fatalf("%d achievements, want one for the goal and one for the milestone", n)
	}
}

func TestFailedRecordingRollsBack(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	milestone := p.addMilestone(t, goal, withCelebration)
	p.exec(t, "ALTER TABLE achievements ADD CONSTRAINT broken CHECK (false) NOT VALID")
	p.send(t, http.MethodPatch, goal, completeGoal, 500)
	p.send(t, http.MethodPatch, milestone, complete, 500)
	const completed = `SELECT (SELECT count(*) FROM goals WHERE completed_at IS NOT NULL) +
		(SELECT count(*) FROM milestones WHERE completed_at IS NOT NULL) + (SELECT count(*) FROM timeline_events)`
	if n := p.count(t, completed); n != 0 {
		t.Fatalf("a failed achievement left %d completed rows or events", n)
	}
	p.exec(t, "ALTER TABLE achievements DROP CONSTRAINT broken")
	p.patch(t, goal, completeGoal)
	p.exec(t, "ALTER TABLE achievements ADD CONSTRAINT broken CHECK (withdrawn_at IS NULL)")
	p.send(t, http.MethodPatch, goal, activateGoal, 500)
	if n := p.count(t, completed); n != 2 {
		t.Fatalf("a failed withdrawal reopened the goal: %d rows", n)
	}
	p.wantTitles(t, "", "Goal")
}

// Neither creating nor importing can produce something that is already completed.
func TestNewGoalsAreNotCompleted(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	p.refuse(t, http.MethodPost, "/api/goals", `{"areaId":"`+p.area+`","title":"Done","startDate":"2026-01-01",`+
		`"endDate":"2026-12-31","progressType":"manual","status":"completed"}`, 400, "invalid_json")
	p.refuse(t, http.MethodPost, goal+"/milestones", `{"title":"Done","celebrate":true,"completed":true}`, 400, "invalid_json")
	markdown := `---\nformat: viastra-goals/v1\nperiod: 2027\n---\n\n## Area: Area\n\n### Goal: Imported\n\n#### Milestone: First\n- celebrate: true\n`
	p.send(t, http.MethodPost, "/api/goals/import", `{"markdown":"`+markdown+`","dryRun":false}`, 200)
	if n := p.count(t, "SELECT count(*) FROM achievements"); n != 0 {
		t.Fatalf("%d achievements without a completion", n)
	}
	// What was imported counts once it is completed.
	var imported, first string
	err := p.db.QueryRow(t.Context(), `SELECT g.id, m.id FROM goals g JOIN milestones m ON m.goal_id = g.id
		WHERE g.title = 'Imported' AND m.title = 'First'`).Scan(&imported, &first)
	if err != nil {
		t.Fatal(err)
	}
	p.patch(t, "/api/milestones/"+first, complete)
	p.patch(t, "/api/goals/"+imported, completeGoal)
	p.wantTitles(t, "", "Imported", "First")
}

func TestMigrationBackfillAndDown(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	p.exec(t, "UPDATE users SET time_zone = 'America/New_York' WHERE google_id = 'other'")
	db := stdlib.OpenDBFromPool(p.db)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(t.Context(), 12); err != nil {
		t.Fatal(err)
	}
	if p.count(t, "SELECT count(*) FROM pg_tables WHERE schemaname = current_schema() AND tablename IN ('achievements', 'goals')") != 1 {
		t.Fatal("migrating down should only drop achievements")
	}
	insertGoal := `INSERT INTO goals (user_id, area_id, title, start_date, end_date, progress_type, status, completed_at, archived_at)
		SELECT user_id, id, $2, '2026-01-01', '2026-12-31', 'manual', $3, $4, $5 FROM areas WHERE id = $1`
	insertMilestone := `INSERT INTO milestones (user_id, goal_id, title, position, celebrate, completed_at)
		SELECT user_id, id, $2, 1, $3, $4 FROM goals WHERE title = $1`
	before := time.Date(2026, 5, 1, 19, 59, 59, 0, time.UTC) // The last second of 1 May in Jakarta.
	after := before.Add(time.Second)
	p.exec(t, insertGoal, p.area, "Open goal", "active", nil, nil)
	p.exec(t, insertGoal, p.area, "Done goal", "completed", after, nil)
	p.exec(t, insertGoal, p.area, "Archived goal", "completed", before.AddDate(0, 0, -1), after)
	p.exec(t, insertMilestone, "Open goal", "Celebrated", true, before)
	p.exec(t, insertMilestone, "Open goal", "Not celebrated", false, before)
	p.exec(t, insertMilestone, "Open goal", "Not completed", true, nil)
	p.exec(t, insertGoal, other.area, "Goal in New York", "completed", time.Date(2026, 5, 1, 6, 59, 0, 0, time.UTC), nil)
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	got := p.list(t, "").Achievements
	if len(got) != 3 {
		t.Fatalf("backfilled = %+v", got)
	}
	for i, want := range []struct {
		title, date string
		milestone   bool
	}{{"Done goal", "2026-05-02", false}, {"Celebrated", "2026-05-01", true}, {"Archived goal", "2026-04-30", false}} {
		if got[i].Title != want.title || got[i].Date != want.date || got[i].MilestoneID.Valid != want.milestone ||
			!got[i].GoalID.Valid || got[i].AreaID.String() != p.area || got[i].Source != "auto" {
			t.Errorf("backfilled %d = %+v, want %+v", i, got[i], want)
		}
	}
	if foreign := other.only(t); foreign.Title != "Goal in New York" || foreign.Date != "2026-04-30" {
		t.Errorf("the other user's = %+v", foreign)
	}
	// The app recognises backfilled rows as the achievement of their goal.
	p.patch(t, "/api/goals/"+got[0].GoalID.String(), activateGoal)
	p.wantTitles(t, "", "Celebrated", "Archived goal")
}
