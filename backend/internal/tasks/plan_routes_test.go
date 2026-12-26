package tasks_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

type planView struct {
	Date               string
	StartTime, EndTime *string
}

func (p *planView) String() string {
	if p == nil {
		return ""
	}
	text := p.Date
	if p.StartTime != nil {
		text += " " + *p.StartTime + "-" + *p.EndTime
	}
	return text
}

type plannedTask struct {
	ID, Title                string
	DueDate, RecurrenceStart *string
	CompletedAt              *time.Time
	Plan                     *planView
}

type movedOccurrence struct {
	Task        struct{ ID string }
	Date        string
	Status      string
	CompletedAt *time.Time
	Plan        *planView
}

type plannedDay struct {
	DueTasks, PlannedTasks, OverdueTasks, Focus []plannedTask
	Occurrences                                 []movedOccurrence
}

const evening = `{"plan":{"date":"2027-01-07","startTime":"19:00","endTime":"20:00"}}`

func (a *testApp) patchTask(t *testing.T, token, id, body string) plannedTask {
	t.Helper()
	rec := a.request(t, token, http.MethodPatch, tasksPath+"/"+id, body)
	want(t, rec, 200, "")
	return decode[plannedTask](t, rec)
}

func occurrencePath(id, date string) string { return tasksPath + "/" + id + "/occurrences/" + date }

// move gives an occurrence a new day. An empty one puts it back.
func (a *testApp) move(t *testing.T, token, id, date, to string) movedOccurrence {
	t.Helper()
	body := `{"plan":null}`
	if to != "" {
		body = fmt.Sprintf(`{"plan":{"date":%q}}`, to)
	}
	rec := a.request(t, token, http.MethodPatch, occurrencePath(id, date), body)
	want(t, rec, 200, "")
	return decode[movedOccurrence](t, rec)
}

func (a *testApp) setStatus(t *testing.T, token, id, date, status string) {
	t.Helper()
	want(t, a.request(t, token, http.MethodPut, occurrencePath(id, date), fmt.Sprintf(`{"status":%q}`, status)), 200, "")
}

// onDay lists the occurrences of a day as "original date status".
func (a *testApp) onDay(t *testing.T, token, date string, expected ...string) plannedDay {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, dayPath+date, "")
	want(t, rec, 200, "")
	view := decode[plannedDay](t, rec)
	got := []string{}
	for _, one := range view.Occurrences {
		got = append(got, one.Date+" "+one.Status)
	}
	if !slices.Equal(got, slices.Concat([]string{}, expected)) {
		t.Errorf("occurrences on %s = %q, want %q", date, got, expected)
	}
	return view
}

func (a *testApp) score(t *testing.T, token string, days int) string {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, fmt.Sprintf("%s/consistency?days=%d", tasksPath, days), "")
	want(t, rec, 200, "")
	got := decode[struct{ Done, Scheduled int }](t, rec)
	return fmt.Sprintf("%d of %d", got.Done, got.Scheduled)
}

func ids(tasks []plannedTask) string {
	list := make([]string, 0, len(tasks))
	for _, task := range tasks {
		list = append(list, task.ID)
	}
	return strings.Join(list, " ")
}

func TestPlanLeavesTheDueDateAlone(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z") // Tuesday, January 5 at 03:00 in Jakarta.
	token := a.signIn(t, "owner")
	rec := a.request(t, token, http.MethodPost, tasksPath,
		`{"title":"Report","dueDate":"2027-01-08","plan":{"date":"2027-01-07","startTime":"19:00","endTime":"20:00"}}`)
	want(t, rec, 201, "")
	task := decode[plannedTask](t, rec)
	if task.Plan.String() != "2027-01-07 19:00-20:00" || *task.DueDate != "2027-01-08" {
		t.Fatalf("created = %+v", task)
	}

	moved := a.patchTask(t, token, task.ID, `{"plan":{"date":"2027-01-06","startTime":"23:00","endTime":"01:30"}}`)
	if moved.Plan.String() != "2027-01-06 23:00-01:30" || *moved.DueDate != "2027-01-08" {
		t.Fatalf("moved = %+v", moved)
	}
	// Another change keeps the plan, and so does completing it, before or after its time.
	for _, body := range []string{`{"title":"Big report"}`, `{"completed":true}`, `{"completed":false}`, `{"dueDate":"2027-01-09"}`} {
		if got := a.patchTask(t, token, task.ID, body); got.Plan.String() != "2027-01-06 23:00-01:30" {
			t.Errorf("plan after %s = %s", body, got.Plan)
		}
	}
	if got := a.patchTask(t, token, task.ID, `{"plan":null}`); got.Plan != nil || *got.DueDate != "2027-01-09" {
		t.Errorf("cleared = %+v", got)
	}
}

func TestPlanRules(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	once := a.create(t, token, tasksPath, `{"title":"Once"}`)
	daily := a.create(t, token, tasksPath, `{"title":"Daily","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-01-01"}`)
	for _, plan := range []string{
		`{}`, `{"date":"2027-01-07"}`, `{"date":"2027-01-07","startTime":"19:00"}`, `{"date":"2027-01-07","endTime":"19:00"}`,
		`{"startTime":"19:00","endTime":"20:00"}`, `{"date":"1999-01-07","startTime":"19:00","endTime":"20:00"}`,
		`{"date":"2027-02-30","startTime":"19:00","endTime":"20:00"}`, `{"date":"2027-01-07","startTime":"9:00","endTime":"20:00"}`,
		`{"date":"2027-01-07","startTime":"19:00","endTime":"24:00"}`, `{"date":"2027-01-07","startTime":"19:00","endTime":"19:00"}`,
	} {
		want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+once, `{"plan":`+plan+`}`), 422, "invalid_plan")
		want(t, a.request(t, token, http.MethodPost, tasksPath, `{"title":"A","plan":`+plan+`}`), 422, "invalid_plan")
	}
	for _, plan := range []string{`[]`, `"2027-01-07"`, `{"date":"2027-01-07","startTime":"19:00","endTime":"20:00","zone":"UTC"}`} {
		want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+once, `{"plan":`+plan+`}`), 400, "invalid_json")
	}
	// The occurrences of a recurring task have plans, not the task.
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+daily, evening), 422, "invalid_recurrence")
}

func TestUnscheduledTasks(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z") // January 5.
	token, other := a.signIn(t, "owner"), a.signIn(t, "other")
	planned := func(title, date string) string {
		return a.create(t, token, tasksPath, fmt.Sprintf(`{"title":%q,"plan":{"date":%q,"startTime":"19:00","endTime":"20:00"}}`, title, date))
	}
	a.create(t, other, tasksPath, `{"title":"Other"}`)
	none := a.create(t, token, tasksPath, `{"title":"None","dueDate":"2027-01-08"}`)
	over := planned("Over", "2027-01-04")
	planned("Today", today)
	planned("Later", "2027-01-20")
	a.create(t, token, tasksPath, `{"title":"Daily","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-01-01"}`)
	a.create(t, token, tasksPath, `{"title":"Done","completed":true}`)
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+a.create(t, token, tasksPath, `{"title":"Archived"}`), archive), 200, "")

	list := func(query string) string {
		t.Helper()
		rec := a.request(t, token, http.MethodGet, tasksPath+query, "")
		want(t, rec, 200, "")
		return ids(decode[struct{ Tasks []plannedTask }](t, rec).Tasks)
	}
	if got := list("?unscheduled=true"); got != over+" "+none {
		t.Errorf("unscheduled = %s, want %s %s", got, over, none)
	}
	if got := list("?unscheduled=false"); got != list("") {
		t.Errorf("unscheduled=false changes the list: %s", got)
	}
	want(t, a.request(t, token, http.MethodGet, tasksPath+"?unscheduled=x", ""), 422, "invalid_unscheduled")

	a.now = a.now.Add(24*time.Hour - time.Minute) // January 6 at 02:59 is still the 5th.
	if got := list("?unscheduled=true"); got != over+" "+none {
		t.Errorf("unscheduled at 02:59 = %s", got)
	}
	a.now = a.now.Add(time.Minute)
	if got := strings.Fields(list("?unscheduled=true")); len(got) != 3 {
		t.Errorf("unscheduled at 03:00 = %s, want the plan of yesterday too", got)
	}
}

func TestDayListsPlannedTasks(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	task := func(title, due, start, end string) string {
		return a.create(t, token, tasksPath, fmt.Sprintf(`{"title":%q,"dueDate":%s,"plan":{"date":%q,"startTime":%q,"endTime":%q}}`, title, due, today, start, end))
	}
	night := task("Night", "null", "01:00", "02:00") // The end of the day.
	morning := task("Morning", `"2027-01-08"`, "08:00", "09:00")
	due := task("Due", `"2027-01-05"`, "10:00", "11:00")
	late := task("Late", `"2027-01-02"`, "10:00", "11:00")
	hidden := task("Hidden", "null", "10:00", "11:00")
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+hidden, archive), 200, "")
	a.patchTask(t, token, morning, `{"completed":true}`)

	view := a.onDay(t, token, today)
	if ids(view.PlannedTasks) != morning+" "+night || ids(view.DueTasks) != due || ids(view.OverdueTasks) != late {
		t.Errorf("planned = %s, due = %s, overdue = %s", ids(view.PlannedTasks), ids(view.DueTasks), ids(view.OverdueTasks))
	}
	if view := a.onDay(t, token, "2027-01-06"); len(view.PlannedTasks) != 0 {
		t.Errorf("planned the day after = %+v", view.PlannedTasks)
	}
	plan, err := a.tasks.PlanDay(t.Context(), a.user(t, token), a.now)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.Tasks) != 2 || plan.Tasks[0].ID.String() != due || plan.Tasks[1].ID.String() != night {
		t.Errorf("summary lists %+v, want the open tasks that are due or planned", plan.Tasks)
	}
}

func TestMovedOccurrenceKeepsItsDate(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z") // Tuesday.
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=MO,TH","recurrenceStart":"2027-01-01"}`)

	rec := a.request(t, token, http.MethodPatch, occurrencePath(id, "2027-01-07"), `{"plan":{"date":"2027-01-06","startTime":"06:00","endTime":"07:00"}}`)
	want(t, rec, 200, "")
	if got := decode[movedOccurrence](t, rec); got.Date != "2027-01-07" || got.Status != "open" || got.Plan.String() != "2027-01-06 06:00-07:00" {
		t.Fatalf("moved = %+v %s", got, got.Plan)
	}
	a.onDay(t, token, "2027-01-06", "2027-01-07 open")
	a.onDay(t, token, "2027-01-07")
	a.onDay(t, token, "2027-01-11", "2027-01-11 open") // The others stay.
	a.onDay(t, token, "2027-01-14", "2027-01-14 open")

	// It can be done from its new day on, although its own date is still ahead.
	path := occurrencePath(id, "2027-01-07")
	want(t, a.request(t, token, http.MethodPut, path, `{"status":"done"}`), 422, "date_in_future")
	a.now = a.now.Add(24*time.Hour - time.Minute) // 02:59.
	want(t, a.request(t, token, http.MethodPut, path, `{"status":"done"}`), 422, "date_in_future")
	a.now = a.now.Add(time.Minute) // 03:00, before the planned time.
	a.setStatus(t, token, id, "2027-01-07", "done")
	view := a.onDay(t, token, "2027-01-06", "2027-01-07 done")
	if got := view.Occurrences[0]; got.Plan.String() != "2027-01-06 06:00-07:00" || got.CompletedAt == nil {
		t.Errorf("done = %+v", got)
	}

	// The status goes along when it moves again, but not into the future.
	want(t, a.request(t, token, http.MethodPatch, path, `{"plan":{"date":"2027-01-08"}}`), 422, "date_in_future")
	want(t, a.request(t, token, http.MethodPatch, path, `{"plan":null}`), 422, "date_in_future")
	if got := a.move(t, token, id, "2027-01-07", today); got.Status != "done" || got.CompletedAt == nil || got.Plan.String() != today {
		t.Errorf("moved after it was done = %+v", got)
	}
	a.onDay(t, token, today, "2027-01-07 done")
	a.setStatus(t, token, id, "2027-01-07", "open")
	if got := a.move(t, token, id, "2027-01-07", ""); got.Plan != nil {
		t.Errorf("put back = %+v", got)
	}
	a.onDay(t, token, today)
	a.onDay(t, token, "2027-01-07", "2027-01-07 open")

	a.setStatus(t, token, id, "2027-01-11", "skipped")
	a.move(t, token, id, "2027-01-11", "2027-01-12")
	a.onDay(t, token, "2027-01-12", "2027-01-11 skipped")
}

func TestMoveNeedsAFreeDay(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=MO,TH","recurrenceStart":"2027-01-01"}`)
	refuse := func(date, to string) {
		t.Helper()
		body := `{"plan":null}`
		if to != "" {
			body = fmt.Sprintf(`{"plan":{"date":%q}}`, to)
		}
		want(t, a.request(t, token, http.MethodPatch, occurrencePath(id, date), body), 409, "occurrence_exists")
	}
	refuse("2027-01-07", "2027-01-11")
	a.move(t, token, id, "2027-01-07", "2027-01-08")
	refuse("2027-01-11", "2027-01-08") // A moved one takes the day too.
	a.setStatus(t, token, id, "2027-01-14", "skipped")
	refuse("2027-01-11", "2027-01-14") // So does a skipped one.

	// The day that an occurrence left is free, and then it cannot come back.
	a.move(t, token, id, "2027-01-11", "2027-01-07")
	refuse("2027-01-07", "")
	a.onDay(t, token, "2027-01-07", "2027-01-11 open")
	a.onDay(t, token, "2027-01-11")
	a.move(t, token, id, "2027-01-11", "")
	a.move(t, token, id, "2027-01-07", "")

	// Hours on its own day are no move.
	rec := a.request(t, token, http.MethodPatch, occurrencePath(id, "2027-01-07"), `{"plan":{"date":"2027-01-07","startTime":"01:00","endTime":"02:00"}}`)
	want(t, rec, 200, "")
	a.onDay(t, token, "2027-01-07", "2027-01-07 open")
	// Its own day without hours is the same as no plan.
	if got := a.move(t, token, id, "2027-01-07", "2027-01-07"); got.Plan != nil {
		t.Errorf("plan = %s, want none", got.Plan)
	}

	want(t, a.request(t, token, http.MethodPatch, occurrencePath(id, "2027-01-08"), `{"plan":{"date":"2027-01-09"}}`), 422, "invalid_occurrence")
	want(t, a.request(t, token, http.MethodPatch, occurrencePath(id, "2027-01-08"), `{"plan":null}`), 422, "invalid_occurrence")
	for _, plan := range []string{`{}`, `{"date":"x"}`, `{"date":"2027-01-08","startTime":"08:00"}`, `{"date":"2027-01-08","startTime":"08:00","endTime":"08:00"}`} {
		want(t, a.request(t, token, http.MethodPatch, occurrencePath(id, "2027-01-07"), `{"plan":`+plan+`}`), 422, "invalid_plan")
	}
	rec = a.request(t, token, http.MethodPatch, occurrencePath(id, "2027-01-07"), `{}`)
	want(t, rec, 200, "")

	once := a.create(t, token, tasksPath, `{"title":"Once"}`)
	want(t, a.request(t, token, http.MethodPatch, occurrencePath(once, "2027-01-07"), `{"plan":{"date":"2027-01-08"}}`), 422, "invalid_occurrence")
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+id, archive), 200, "")
	want(t, a.request(t, token, http.MethodPatch, occurrencePath(id, "2027-01-07"), `{"plan":{"date":"2027-01-08"}}`), 409, "task_archived")
}

func TestPlansBelongToTheirUser(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token, other := a.signIn(t, "owner"), a.signIn(t, "other")
	once := a.create(t, token, tasksPath, `{"title":"Once"}`)
	daily := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=TH","recurrenceStart":"2027-01-01"}`)
	a.move(t, token, daily, "2027-01-07", "2027-01-06")
	want(t, a.request(t, other, http.MethodPatch, tasksPath+"/"+once, evening), 404, "not_found")
	want(t, a.request(t, other, http.MethodPatch, occurrencePath(daily, "2027-01-07"), `{"plan":null}`), 404, "not_found")
	want(t, a.request(t, "", http.MethodPatch, occurrencePath(daily, "2027-01-07"), `{"plan":null}`), 401, "unauthenticated")
	a.onDay(t, other, "2027-01-06")
	a.onDay(t, token, "2027-01-06", "2027-01-07 open")
}

// A moved occurrence counts once, on the day it was moved to.
func TestConsistencyFollowsMoves(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z") // Tuesday, January 5.
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=MO","recurrenceStart":"2027-01-01"}`)
	check := func(days int, expected string) {
		t.Helper()
		if got := a.score(t, token, days); got != expected {
			t.Errorf("score of %d days = %s, want %s", days, got, expected)
		}
	}
	check(2, "0 of 1") // Monday was missed.
	a.move(t, token, id, "2027-01-04", "2027-01-06")
	check(2, "0 of 0") // Now it is not due before Wednesday.
	a.now = a.now.Add(24 * time.Hour)
	check(3, "0 of 0")
	a.setStatus(t, token, id, "2027-01-04", "done")
	check(3, "1 of 1")
	check(1, "1 of 1") // On Wednesday, not on Monday.
	a.setStatus(t, token, id, "2027-01-04", "open")
	a.now = a.now.Add(24 * time.Hour)
	check(2, "0 of 1") // Wednesday is over.
	check(7, "0 of 1") // And it is not missed on Monday as well.
	a.setStatus(t, token, id, "2027-01-04", "skipped")
	check(7, "0 of 0")
}

func TestFocusFollowsMoves(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z") // Tuesday, January 5.
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=TH","recurrenceStart":"2027-01-01"}`)
	focus := fmt.Sprintf(`{"taskIds":[%q]}`, id)
	want(t, a.request(t, token, http.MethodPut, focusPath+today, focus), 422, "invalid_focus_task")
	a.move(t, token, id, "2027-01-07", today)
	a.focusOn(t, token, today, id)
	a.focusDays(t, token, today, today, focusDayView{today, 1, 0})
	plan, err := a.tasks.PlanDay(t.Context(), a.user(t, token), a.now)
	if err != nil || len(plan.Focus) != 1 || plan.Focus[0].Status != "open" || len(plan.Tasks) != 0 {
		t.Fatalf("plan = %+v, %v", plan, err)
	}
	a.setStatus(t, token, id, "2027-01-07", "done")
	a.focusDays(t, token, today, today, focusDayView{today, 1, 1})

	// Moved away it stays chosen, like a task whose rule changed, but it is not done here.
	a.setStatus(t, token, id, "2027-01-07", "open")
	a.move(t, token, id, "2027-01-07", "2027-01-08")
	view := a.onDay(t, token, today)
	if ids(view.Focus) != id {
		t.Errorf("focus = %+v", view.Focus)
	}
	a.focusDays(t, token, today, today, focusDayView{today, 1, 0})
	want(t, a.request(t, token, http.MethodPut, focusPath+today, `{"taskIds":[]}`), 200, "")
	want(t, a.request(t, token, http.MethodPut, focusPath+today, focus), 422, "invalid_focus_task")
}

func TestRuleChangeSettlesMoves(t *testing.T) {
	const mondays = `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=MO","recurrenceStart":"2026-12-01"}`
	for _, tc := range []struct{ name, change, from, to, onNewDay, onOldDay string }{
		{"kept while the rule has its date", `{"recurrenceRule":"FREQ=WEEKLY;BYDAY=MO,FR"}`, "2027-01-11", "2027-01-13", "2027-01-11 open", ""},
		{"dropped with its date", `{"recurrenceRule":"FREQ=WEEKLY;BYDAY=FR"}`, "2027-01-11", "2027-01-13", "", ""},
		{"dropped when the new rule takes its day", `{"recurrenceRule":"FREQ=WEEKLY;BYDAY=MO,WE"}`, "2027-01-11", "2027-01-13", "2027-01-13 open", "2027-01-11 open"},
		{"a missed one stays ahead", `{"recurrenceRule":"FREQ=WEEKLY;BYDAY=FR"}`, "2027-01-04", "2027-01-06", "2027-01-04 open", ""},
		{"a missed one gives way to the new rule", `{"recurrenceRule":"FREQ=DAILY"}`, "2027-01-04", "2027-01-06", "2027-01-06 open", ""},
		{"a later start", `{"recurrenceStart":"2027-01-12"}`, "2027-01-11", "2027-01-13", "", ""},
		{"no rule", `{"recurrenceRule":null}`, "2027-01-11", "2027-01-13", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp(t, "2027-01-04T20:00:00Z") // Tuesday, January 5.
			token := a.signIn(t, "owner")
			id := a.create(t, token, tasksPath, mondays)
			a.move(t, token, id, tc.from, tc.to)
			a.patchTask(t, token, id, tc.change)
			for date, expected := range map[string]string{tc.to: tc.onNewDay, tc.from: tc.onOldDay} {
				if expected == "" {
					a.onDay(t, token, date)
				} else {
					a.onDay(t, token, date, expected)
				}
			}
		})
	}
}

func TestRuleChangeKeepsWhatIsDone(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z") // Tuesday, January 5.
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=MO","recurrenceStart":"2027-01-01"}`)
	a.move(t, token, id, "2027-01-04", today)
	a.setStatus(t, token, id, "2027-01-04", "done")
	a.patchTask(t, token, id, `{"recurrenceRule":"FREQ=DAILY"}`)
	// Both are on this day now, told apart by their own dates.
	a.onDay(t, token, today, "2027-01-04 done", "2027-01-05 open")
	if got := a.score(t, token, 1); got != "1 of 1" {
		t.Errorf("score = %s", got)
	}
	a.setStatus(t, token, id, today, "done")
	if got := a.score(t, token, 1); got != "2 of 2" {
		t.Errorf("score = %s", got)
	}
	// Hours do not move it, so the other one is not in the way.
	rec := a.request(t, token, http.MethodPatch, occurrencePath(id, today), `{"plan":{"date":"2027-01-05","startTime":"18:00","endTime":"19:00"}}`)
	want(t, rec, 200, "")
	a.patchTask(t, token, id, `{"recurrenceRule":null}`)
	a.onDay(t, token, today, "2027-01-04 done", "2027-01-05 done")
}

func TestPlanGoesAlongWhenATaskStartsToRecur(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	create := func() string {
		return a.create(t, token, tasksPath, `{"title":"Read","plan":{"date":"2027-01-07","startTime":"19:00","endTime":"20:00"}}`)
	}
	id := create()
	if got := a.patchTask(t, token, id, `{"recurrenceRule":"FREQ=WEEKLY;BYDAY=TH","recurrenceStart":"2027-01-05"}`); got.Plan != nil {
		t.Errorf("a recurring task has a plan: %s", got.Plan)
	}
	view := a.onDay(t, token, "2027-01-07", "2027-01-07 open")
	if got := view.Occurrences[0].Plan.String(); got != "2027-01-07 19:00-20:00" {
		t.Errorf("plan of the occurrence = %q", got)
	}
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+id, archive), 200, "")

	id = create()
	a.patchTask(t, token, id, `{"recurrenceRule":"FREQ=WEEKLY;BYDAY=FR","recurrenceStart":"2027-01-05"}`)
	a.onDay(t, token, "2027-01-07")
	// Back to a task that happens once, it can have a plan again.
	if got := a.patchTask(t, token, id, `{"recurrenceRule":null,"plan":{"date":"2027-01-09","startTime":"08:00","endTime":"09:00"}}`); got.Plan.String() != "2027-01-09 08:00-09:00" {
		t.Errorf("plan = %s", got.Plan)
	}
}

func TestArchivingKeepsPlans(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=TH","recurrenceStart":"2027-01-01"}`)
	a.move(t, token, id, "2027-01-07", "2027-01-06")
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+id, archive), 200, "")
	a.onDay(t, token, "2027-01-06")
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+id, restore), 200, "")
	a.onDay(t, token, "2027-01-06", "2027-01-07 open")
	a.onDay(t, token, "2027-01-07")
}

// A row that is left of an occurrence does not bring back a date that the rule lost.
func TestLostDatesCannotBeMoved(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=TH","recurrenceStart":"2027-01-01"}`)
	a.setStatus(t, token, id, "2027-01-07", "skipped")
	a.setStatus(t, token, id, "2027-01-07", "open")
	for _, change := range []string{`{"recurrenceRule":"FREQ=WEEKLY;BYDAY=MO"}`, `{"recurrenceRule":null}`} {
		a.patchTask(t, token, id, change)
		want(t, a.request(t, token, http.MethodPatch, occurrencePath(id, "2027-01-07"), `{"plan":{"date":"2027-01-08"}}`), 422, "invalid_occurrence")
		a.onDay(t, token, "2027-01-08")
	}
}

// Without its rule a reopened occurrence is nowhere, so its move must not hold the day.
func TestReopenedMoveDoesNotHoldItsDay(t *testing.T) {
	a := newApp(t, "2027-01-19T20:00:00Z") // January 20.
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=MO","recurrenceStart":"2027-01-01"}`)
	a.move(t, token, id, "2027-01-04", "2027-01-05")
	a.move(t, token, id, "2027-01-11", "2027-01-12")
	a.setStatus(t, token, id, "2027-01-04", "done")
	a.setStatus(t, token, id, "2027-01-11", "done")
	a.patchTask(t, token, id, `{"recurrenceRule":null}`)
	rec := a.request(t, token, http.MethodPut, occurrencePath(id, "2027-01-11"), `{"status":"open"}`)
	want(t, rec, 200, "")
	if got := decode[movedOccurrence](t, rec); got.Plan != nil {
		t.Errorf("the reopened occurrence keeps %s", got.Plan)
	}
	a.move(t, token, id, "2027-01-04", "2027-01-12")
	a.onDay(t, token, "2027-01-12", "2027-01-04 done")
}

// A file or an old row can still hold a day that no view shows.
func TestHiddenMoveIsAConflictAndNoFault(t *testing.T) {
	a := newApp(t, "2027-01-19T20:00:00Z")
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=MO","recurrenceStart":"2027-01-01"}`)
	a.setStatus(t, token, id, "2027-01-04", "done")
	a.patchTask(t, token, id, `{"recurrenceRule":null}`)
	if _, err := a.pool.Exec(t.Context(), `INSERT INTO task_occurrences (user_id, task_id, occurrence_date, status, planned_date)
		SELECT user_id, id, '2027-01-11', 'open', '2027-01-12' FROM tasks`); err != nil {
		t.Fatal(err)
	}
	want(t, a.request(t, token, http.MethodPatch, occurrencePath(id, "2027-01-04"), `{"plan":{"date":"2027-01-12"}}`), 409, "occurrence_exists")
}

func TestReopeningAMovedOccurrenceAfterARuleChange(t *testing.T) {
	for _, tc := range []struct {
		name, rule string
		later      int // Days after January 5.
		onNewDay   string
		score      string
	}{
		{"a rule without its date", "FREQ=WEEKLY;BYDAY=FR", 2, "", "0 of 0"},
		{"a rule that has its new day", "FREQ=DAILY", 0, "2027-01-05 open", "0 of 0"},
		{"still today", "FREQ=WEEKLY;BYDAY=FR", 0, "2027-01-04 open", "0 of 0"},
		{"a rule that still has its date", "FREQ=WEEKLY;BYDAY=MO;INTERVAL=1", 2, "2027-01-04 open", "0 of 1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newApp(t, "2027-01-04T20:00:00Z") // Tuesday, January 5.
			token := a.signIn(t, "owner")
			id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=MO","recurrenceStart":"2027-01-01"}`)
			a.move(t, token, id, "2027-01-04", today)
			a.setStatus(t, token, id, "2027-01-04", "done")
			a.patchTask(t, token, id, fmt.Sprintf(`{"recurrenceRule":%q}`, tc.rule))
			a.now = a.now.AddDate(0, 0, tc.later)
			a.setStatus(t, token, id, "2027-01-04", "open")
			if tc.onNewDay == "" {
				a.onDay(t, token, today)
			} else {
				a.onDay(t, token, today, tc.onNewDay)
			}
			if got := a.score(t, token, tc.later+1); got != tc.score {
				t.Errorf("score = %s, want %s", got, tc.score)
			}
		})
	}
}

// Its own date is gone, so putting it back would lose the occurrence.
func TestMovedOccurrenceCannotGoBackToALostDate(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z") // Tuesday, January 5.
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=MO","recurrenceStart":"2027-01-01"}`)
	a.move(t, token, id, "2027-01-04", "2027-01-06")
	a.patchTask(t, token, id, `{"recurrenceRule":"FREQ=WEEKLY;BYDAY=FR"}`)
	path := occurrencePath(id, "2027-01-04")
	refuse := func(status string) {
		t.Helper()
		for _, plan := range []string{`null`, `{"date":"2027-01-04"}`, `{"date":"2027-01-04","startTime":"08:00","endTime":"09:00"}`} {
			want(t, a.request(t, token, http.MethodPatch, path, `{"plan":`+plan+`}`), 422, "invalid_occurrence")
		}
		a.onDay(t, token, "2027-01-06", "2027-01-04 "+status)
	}
	refuse("open")
	a.now = a.now.Add(24 * time.Hour)
	a.setStatus(t, token, id, "2027-01-04", "done")
	refuse("done")
	a.setStatus(t, token, id, "2027-01-04", "open")
	refuse("open")
	a.move(t, token, id, "2027-01-04", "2027-01-07") // Any other free day is fine.
}

func TestArchivedTaskKeepsItsPlanWhenItStartsToRecur(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Read","plan":{"date":"2027-01-07","startTime":"19:00","endTime":"20:00"}}`)
	a.patchTask(t, token, id, archive)
	a.patchTask(t, token, id, `{"recurrenceRule":"FREQ=WEEKLY;BYDAY=TH","recurrenceStart":"2027-01-05"}`)
	a.patchTask(t, token, id, restore)
	view := a.onDay(t, token, "2027-01-07", "2027-01-07 open")
	if len(view.Occurrences) == 1 && view.Occurrences[0].Plan.String() != "2027-01-07 19:00-20:00" {
		t.Errorf("plan = %q", view.Occurrences[0].Plan)
	}
}

// A day that another occurrence left is free, also when the one on it is reopened.
func TestReopenedMoveStaysOnALeftDay(t *testing.T) {
	a := newApp(t, "2027-01-11T20:00:00Z") // January 12.
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Run","recurrenceRule":"FREQ=WEEKLY;BYDAY=MO","recurrenceStart":"2027-01-01"}`)
	a.move(t, token, id, "2027-01-11", "2027-01-12")
	a.move(t, token, id, "2027-01-04", "2027-01-11")
	a.setStatus(t, token, id, "2027-01-04", "done")
	a.setStatus(t, token, id, "2027-01-04", "open")
	a.onDay(t, token, "2027-01-11", "2027-01-04 open")
}
