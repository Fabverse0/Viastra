package tasks_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestDatesOutsideSupportedYears(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	for _, date := range []string{"0207-01-05", "1999-12-31", "2100-01-01"} {
		want(t, a.request(t, token, http.MethodPost, tasksPath, fmt.Sprintf(`{"title":"Due","dueDate":%q}`, date)), 422, "invalid_date")
		body := fmt.Sprintf(`{"title":"Rule","recurrenceRule":"FREQ=YEARLY;COUNT=5000","recurrenceStart":%q}`, date)
		want(t, a.request(t, token, http.MethodPost, tasksPath, body), 422, "invalid_date")
		want(t, a.request(t, token, http.MethodGet, dayPath+date, ""), 404, "not_found")
	}

	// A rule with COUNT is expanded from its start, the costliest case.
	a.create(t, token, tasksPath, `{"title":"Widest","recurrenceRule":"FREQ=DAILY;COUNT=100000","recurrenceStart":"2000-01-01"}`)
	rec := a.request(t, token, http.MethodGet, dayPath+"2099-12-31", "")
	want(t, rec, 200, "")
	if got := decode[dayView](t, rec).Occurrences; len(got) != 1 {
		t.Fatalf("occurrences = %+v, want one", got)
	}
}

func TestArchivedTaskLeavesDayAndFocus(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Read","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-01-01"}`)
	path := tasksPath + "/" + id
	focus := fmt.Sprintf(`{"taskIds":[%q]}`, id)
	want(t, a.request(t, token, http.MethodPut, focusPath+today, focus), 200, "")
	want(t, a.request(t, token, http.MethodPut, path+"/occurrences/2027-01-04", `{"status":"done"}`), 200, "")
	want(t, a.request(t, token, http.MethodPatch, path, archive), 200, "")

	for _, status := range []string{"done", "skipped", "open"} {
		body := fmt.Sprintf(`{"status":%q}`, status)
		for _, date := range []string{"2027-01-04", today} {
			want(t, a.request(t, token, http.MethodPut, path+"/occurrences/"+date, body), 409, "task_archived")
		}
	}
	want(t, a.request(t, token, http.MethodPut, focusPath+today, focus), 422, "invalid_focus_task")
	rec := a.request(t, token, http.MethodGet, dayPath+today, "")
	want(t, rec, 200, "")
	view := decode[dayView](t, rec)
	checkTasks(t, view.Focus)
	if len(view.Occurrences) != 0 {
		t.Fatalf("archived task still occurs: %+v", view.Occurrences)
	}
}

func TestFocusKeepsTaskWhoseRuleChanged(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z") // A Tuesday in Jakarta.
	token := a.signIn(t, "owner")
	id := a.create(t, token, tasksPath, `{"title":"Read","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-01-01"}`)
	other := a.create(t, token, tasksPath, `{"title":"Other"}`)
	want(t, a.request(t, token, http.MethodPut, focusPath+today, fmt.Sprintf(`{"taskIds":[%q]}`, id)), 200, "")
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+id, `{"recurrenceRule":"FREQ=WEEKLY;BYDAY=FR"}`), 200, "")

	rec := a.request(t, token, http.MethodPut, focusPath+today, fmt.Sprintf(`{"taskIds":[%q,%q]}`, id, other))
	want(t, rec, 200, "")
	checkTasks(t, decode[dayView](t, rec).Focus, id, other)
	want(t, a.request(t, token, http.MethodPut, focusPath+today, `{"taskIds":[]}`), 200, "")
	want(t, a.request(t, token, http.MethodPut, focusPath+today, fmt.Sprintf(`{"taskIds":[%q]}`, id)), 422, "invalid_focus_task")
}

// Each write must wait for the user's lock and then see what its holder
// committed, here an archived area or task.
func TestWritesCheckStateUnderLock(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	for _, write := range []string{"create", "link", "occurrence"} {
		t.Run(write, func(t *testing.T) {
			area := a.create(t, token, "/api/areas", fmt.Sprintf(`{"name":%q,"color":"blue","icon":"circle"}`, write))
			task := a.create(t, token, tasksPath, `{"title":"Read","recurrenceRule":"FREQ=DAILY","recurrenceStart":"2027-01-01"}`)
			method, path, body, code := http.MethodPost, tasksPath, fmt.Sprintf(`{"title":"Task","areaId":%q}`, area), "area_archived"
			switch write {
			case "link":
				method, path = http.MethodPatch, tasksPath+"/"+task
			case "occurrence":
				method, path = http.MethodPut, tasksPath+"/"+task+"/occurrences/"+today
				body, code = `{"status":"done"}`, "task_archived"
			}

			tx, err := a.pool.Begin(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback(t.Context()) }()
			var holder int32
			err = tx.QueryRow(t.Context(), `SELECT pg_backend_pid() FROM areas,
				LATERAL pg_advisory_xact_lock(hashtextextended('areas:' || user_id::text, 0)) WHERE id = $1`, area).Scan(&holder)
			if err != nil {
				t.Fatal(err)
			}
			response := make(chan *httptest.ResponseRecorder, 1)
			go func() { response <- a.request(t, token, method, path, body) }()
			for waiting := false; !waiting; {
				select {
				case rec := <-response:
					t.Fatalf("finished without waiting for the lock: %d %s", rec.Code, rec.Body)
				case <-time.After(5 * time.Millisecond):
				}
				err := a.pool.QueryRow(t.Context(), `SELECT EXISTS (
					SELECT FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`, holder).Scan(&waiting)
				if err != nil {
					t.Fatal(err)
				}
			}
			for _, update := range []struct{ query, id string }{
				{"UPDATE areas SET archived_at = now() WHERE id = $1", area},
				{"UPDATE tasks SET archived_at = now() WHERE id = $1", task},
			} {
				if write == "link" && update.id == task {
					continue
				}
				if _, err := tx.Exec(t.Context(), update.query, update.id); err != nil {
					t.Fatal(err)
				}
			}
			if err := tx.Commit(t.Context()); err != nil {
				t.Fatal(err)
			}
			want(t, <-response, 409, code)
		})
	}
}
