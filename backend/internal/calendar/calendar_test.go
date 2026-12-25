package calendar

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

func planned(items []tasks.CalendarTask) []string {
	list := make([]string, 0, len(items))
	for _, item := range items {
		text := item.Title + " " + item.Date
		if item.StartTime != nil {
			text += " " + *item.StartTime + "-" + *item.EndTime
		}
		if item.OccurrenceDate != nil {
			text += " of " + *item.OccurrenceDate
		}
		if item.Moved {
			text += " moved"
		}
		list = append(list, text+" "+item.Status)
	}
	return list
}

func (a account) wantTasks(t *testing.T, from, to string, expected ...string) []tasks.CalendarTask {
	t.Helper()
	items := a.calendar(t, from, to).Tasks
	if got := planned(items); !slices.Equal(got, slices.Concat([]string{}, expected)) {
		t.Errorf("tasks from %s to %s = %q, want %q", from, to, got, expected)
	}
	return items
}

func (a account) plan(t *testing.T, path, date, start, end string) {
	t.Helper()
	read[struct{}](t, a, http.MethodPatch, path, fmt.Sprintf(`{"plan":{"date":%q,"startTime":%q,"endTime":%q}}`, date, start, end))
}

func TestCalendarShowsEverythingWithItsArea(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	area, other := a.area(t, "Kuliah"), a.area(t, "Kesehatan")
	goal := a.add(t, "/api/goals", `{"areaId":"`+area+`","title":"Skripsi","startDate":"2027-01-01","endDate":"2027-01-10","progressType":"auto"}`)
	milestone := a.add(t, "/api/goals/"+goal+"/milestones", `{"title":"Bab 1","dueDate":"2027-01-08"}`)
	report := a.add(t, "/api/tasks", `{"title":"Laporan","milestoneId":"`+milestone+`","dueDate":"2027-01-08","plan":{"date":"2027-01-07","startTime":"19:00","endTime":"20:00"}}`)
	run := a.add(t, "/api/tasks", `{"title":"Lari","areaId":"`+other+`","recurrenceRule":"FREQ=WEEKLY;BYDAY=TU,TH","recurrenceStart":"2027-01-01"}`)
	a.add(t, "/api/tasks", `{"title":"Kapan-kapan"}`)
	a.plan(t, "/api/tasks/"+run+"/occurrences/2027-01-07", "2027-01-06", "06:00", "07:00")
	read[struct{}](t, a, http.MethodPut, "/api/tasks/"+run+"/occurrences/2027-01-05", `{"status":"done"}`)
	a.add(t, eventsPath, `{"title":"Rapat","areaId":"`+other+`","startDate":"2027-01-07","startTime":"15:00","endTime":"16:00"}`)

	view := a.calendar(t, "2027-01-04", "2027-01-10")
	if got := planned(view.Tasks); !slices.Equal(got, []string{
		"Lari 2027-01-05 of 2027-01-05 done", "Lari 2027-01-06 06:00-07:00 of 2027-01-07 moved open", "Laporan 2027-01-07 19:00-20:00 open",
	}) {
		t.Errorf("tasks = %q", got)
	}
	task := view.Tasks[2]
	if task.ID.String() != report || task.AreaID.String() != area || task.MilestoneID.String() != milestone ||
		task.StartsAt.Format(time.RFC3339) != "2027-01-07T12:00:00Z" || task.EndsAt.Format(time.RFC3339) != "2027-01-07T13:00:00Z" {
		t.Errorf("planned task = %+v", task)
	}
	if view.Tasks[0].AreaID.String() != other {
		t.Errorf("area of a recurring task = %s", view.Tasks[0].AreaID)
	}
	if len(view.Events) != 1 || view.Events[0].AreaID.String() != other {
		t.Errorf("events = %+v", view.Events)
	}
	want := []deadline{
		{Type: "milestone", Title: "Bab 1", Date: "2027-01-08"},
		{Type: "task", Title: "Laporan", Date: "2027-01-08"},
		{Type: "goal", Title: "Skripsi", Date: "2027-01-10"},
	}
	for i, got := range view.Deadlines {
		if i >= len(want) || got.Type != want[i].Type || got.Title != want[i].Title || got.Date != want[i].Date || got.Done || got.AreaID.String() != area {
			t.Errorf("deadline %d = %+v", i, got)
		}
		if got.Type == "task" == got.GoalID.Valid || got.GoalID.Valid && got.GoalID.String() != goal {
			t.Errorf("goal of %s = %s", got.Title, got.GoalID)
		}
	}
	if len(view.Deadlines) != len(want) {
		t.Errorf("deadlines = %+v", view.Deadlines)
	}

	// Moving the plan leaves the deadline where it is.
	a.plan(t, "/api/tasks/"+report, "2027-01-06", "08:00", "09:00")
	a.wantTasks(t, "2027-01-07", "2027-01-08")
	if got := a.calendar(t, "2027-01-08", "2027-01-08").Deadlines; len(got) != 2 {
		t.Errorf("deadlines = %+v", got)
	}

	read[struct{}](t, a, http.MethodPatch, "/api/tasks/"+report, `{"completed":true}`)
	read[struct{}](t, a, http.MethodPatch, "/api/milestones/"+milestone, `{"completed":true}`)
	read[struct{}](t, a, http.MethodPatch, "/api/goals/"+goal, `{"status":"completed"}`)
	for _, got := range a.calendar(t, "2027-01-08", "2027-01-10").Deadlines {
		if !got.Done {
			t.Errorf("not done: %+v", got)
		}
	}
	a.wantTasks(t, "2027-01-06", "2027-01-06", "Lari 2027-01-06 06:00-07:00 of 2027-01-07 moved open", "Laporan 2027-01-06 08:00-09:00 done")

	// What was given up or put away has no deadline.
	read[struct{}](t, a, http.MethodPatch, "/api/goals/"+goal, `{"status":"cancelled"}`)
	read[struct{}](t, a, http.MethodPatch, "/api/tasks/"+report, `{"archived":true}`)
	if view := a.calendar(t, "2027-01-04", "2027-01-10"); len(view.Deadlines) != 0 {
		t.Errorf("deadlines = %+v", view.Deadlines)
	}
	read[struct{}](t, a, http.MethodPatch, "/api/tasks/"+run, `{"archived":true}`)
	a.wantTasks(t, "2027-01-04", "2027-01-10", "Lari 2027-01-05 of 2027-01-05 done")
}

func TestCalendarRange(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	a.calendar(t, "2027-01-01", "2027-03-03") // 62 days.
	for _, query := range []string{
		"", "?from=2027-01-01", "?to=2027-01-01", "?from=2027-01-02&to=2027-01-01", "?from=2027-01-01&to=2027-03-04",
		"?from=2027-02-30&to=2027-03-01", "?from=1999-12-31&to=2000-01-01", "?from=2027-01-01&to=soon",
	} {
		a.refused(t, 422, "invalid_range", http.MethodGet, "/api/calendar"+query, "")
	}
}

// Thursday ends when Friday reaches 03:00.
func TestCalendarDayBoundary(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	const thursday, friday = "2027-01-07", "2027-01-08"
	for _, one := range []struct{ title, startDate, start, endDate, end string }{
		{"last", thursday, "02:58", thursday, "02:59"},
		{"until", thursday, "02:00", friday, "03:00"},
		{"across", thursday, "02:59", friday, "03:01"},
		{"first", friday, "03:00", friday, "04:00"},
	} {
		a.add(t, eventsPath, event(one.title, one.startDate, one.start, one.endDate, one.end))
		a.add(t, "/api/tasks", fmt.Sprintf(`{"title":%q,"plan":{"date":%q,"startTime":%q,"endTime":%q}}`, one.title, one.startDate, one.start, one.end))
	}
	a.wantEvents(t, "2027-01-06", "2027-01-06")
	a.wantEvents(t, thursday, thursday,
		"until 2027-01-07 02:00 to 2027-01-08 03:00", "last 2027-01-07 02:58 to 2027-01-07 02:59", "across 2027-01-07 02:59 to 2027-01-08 03:01")
	a.wantEvents(t, friday, friday, "across 2027-01-07 02:59 to 2027-01-08 03:01", "first 2027-01-08 03:00 to 2027-01-08 04:00")
	a.wantEvents(t, "2027-01-09", "2027-01-09")

	a.wantTasks(t, "2027-01-06", "2027-01-06")
	a.wantTasks(t, thursday, thursday, "until 2027-01-07 02:00-03:00 open", "last 2027-01-07 02:58-02:59 open", "across 2027-01-07 02:59-03:01 open")
	a.wantTasks(t, friday, friday, "across 2027-01-07 02:59-03:01 open", "first 2027-01-08 03:00-04:00 open")
	a.wantTasks(t, "2027-01-09", "2027-01-09")
}

// Around both clock changes every event and plan is there once for the whole period, and
// on no day that it does not touch.
func TestCalendarAcrossClockChanges(t *testing.T) {
	app := newApp(t)
	for i, tc := range []struct{ zone, change string }{
		{"America/New_York", "2027-03-14"}, {"America/New_York", "2027-11-07"},
		{"Europe/Berlin", "2027-03-28"}, {"Europe/Berlin", "2027-10-31"},
		{"Australia/Lord_Howe", "2027-10-03"},
	} {
		t.Run(tc.zone+" "+tc.change, func(t *testing.T) {
			a := app.signIn(t, fmt.Sprintf("user%d", i), tc.zone)
			change, err := time.Parse(time.DateOnly, tc.change)
			if err != nil {
				t.Fatal(err)
			}
			date := func(days int) string { return change.AddDate(0, 0, days).Format(time.DateOnly) }
			titles := map[string]bool{}
			for _, day := range []int{-1, 0} {
				for hour := range 24 {
					title := fmt.Sprintf("%d %02d", day, hour)
					titles[title] = true
					start, end := fmt.Sprintf("%02d:10", hour), fmt.Sprintf("%02d:40", hour)
					a.add(t, eventsPath, event(title, date(day), start, date(day), end))
					a.add(t, "/api/tasks", fmt.Sprintf(`{"title":%q,"plan":{"date":%q,"startTime":%q,"endTime":%q}}`, title, date(day), start, end))
				}
			}
			whole := a.calendar(t, date(-2), date(2))
			events, planned := map[string]int{}, map[string]int{}
			for _, item := range whole.Events {
				events[item.Title]++
				if !item.EndsAt.After(*item.StartsAt) {
					t.Errorf("%s ends at its start", item.Title)
				}
			}
			for _, item := range whole.Tasks {
				planned[item.Title]++
				if !item.EndsAt.After(*item.StartsAt) {
					t.Errorf("the plan %s ends at its start", item.Title)
				}
			}
			for title := range titles {
				if events[title] != 1 || planned[title] != 1 {
					t.Errorf("%s: %d events and %d plans in the whole period", title, events[title], planned[title])
				}
			}
			total := 0
			for day := -2; day <= 2; day++ {
				one := a.calendar(t, date(day), date(day))
				for _, item := range one.Tasks {
					if item.Date != date(day) {
						t.Errorf("the plan %s is on %s, shown on %s", item.Title, item.Date, date(day))
					}
				}
				total += len(one.Tasks)
				for _, item := range one.Events {
					if events[item.Title]--; events[item.Title] < -1 {
						t.Errorf("%s is on more than two days", item.Title)
					}
				}
			}
			if total != len(titles) {
				t.Errorf("%d plans over the single days, want %d", total, len(titles))
			}
			for title := range titles {
				if events[title] > 0 {
					t.Errorf("%s is on no single day", title)
				}
			}
		})
	}
}

// The number of queries must not grow with the data or the range.
func TestCalendarQueriesAreBounded(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	count := func(from, to string) int64 {
		before := a.queries.n.Load()
		a.calendar(t, from, to)
		return a.queries.n.Load() - before
	}
	empty := count("2027-01-01", "2027-01-01")
	area := a.area(t, "Kuliah")
	goal := a.add(t, "/api/goals", `{"areaId":"`+area+`","title":"G","startDate":"2027-01-01","endDate":"2027-01-10","progressType":"auto"}`)
	for i := range 4 {
		milestone := a.add(t, "/api/goals/"+goal+"/milestones", fmt.Sprintf(`{"title":"M","dueDate":"2027-01-1%d"}`, i))
		task := a.add(t, "/api/tasks", `{"title":"T","milestoneId":"`+milestone+`","recurrenceRule":"FREQ=WEEKLY;BYDAY=TH","recurrenceStart":"2027-01-01"}`)
		a.plan(t, "/api/tasks/"+task+"/occurrences/2027-01-07", "2027-01-08", "08:00", "09:00")
		a.add(t, eventsPath, `{"title":"E","allDay":true,"startDate":"2027-01-07"}`)
		lecture := a.add(t, eventsPath, lecture)
		read[Event](t, a, http.MethodPatch, eventsPath+"/"+lecture+"/occurrences/2027-01-14", `{"cancelled":true}`)
	}
	if full := count("2027-01-01", "2027-03-03"); full != empty || full > 12 {
		t.Errorf("%d queries for a full calendar and %d for an empty one", full, empty)
	}
}

func TestCalendarLeavesNotesOut(t *testing.T) {
	a := newApp(t).signIn(t, "owner", "Asia/Jakarta")
	a.add(t, eventsPath, `{"title":"E","notes":"private words","allDay":true,"startDate":"2027-01-07"}`)
	a.add(t, "/api/tasks", `{"title":"T","notes":"private words","dueDate":"2027-01-07","plan":{"date":"2027-01-07","startTime":"08:00","endTime":"09:00"}}`)
	if rec := a.send(t, http.MethodGet, "/api/calendar?from=2027-01-07&to=2027-01-07", ""); strings.Contains(rec.Body.String(), "private") {
		t.Errorf("the calendar has notes: %s", rec.Body)
	}
}
