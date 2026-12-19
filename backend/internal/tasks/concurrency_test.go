package tasks_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func raceRequests(first, second func() *httptest.ResponseRecorder) (*httptest.ResponseRecorder, *httptest.ResponseRecorder) {
	start := make(chan struct{})
	left := make(chan *httptest.ResponseRecorder, 1)
	right := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		<-start
		left <- first()
	}()
	go func() {
		<-start
		right <- second()
	}()
	close(start)
	return <-left, <-right
}

func TestConcurrentFocusReplacements(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	ids := make([]string, 0, 4)
	for _, title := range []string{"First", "Second", "Third", "Fourth"} {
		ids = append(ids, a.create(t, token, tasksPath, fmt.Sprintf(`{"title":%q}`, title)))
	}
	replace := func(wanted []string) *httptest.ResponseRecorder {
		return a.request(t, token, http.MethodPut, focusPath+today, fmt.Sprintf(`{"taskIds":[%q,%q,%q]}`, wanted[0], wanted[1], wanted[2]))
	}
	left, right := ids[:3], []string{ids[3], ids[1], ids[0]}
	for range 3 {
		first, second := raceRequests(func() *httptest.ResponseRecorder { return replace(left) }, func() *httptest.ResponseRecorder { return replace(right) })
		want(t, first, 200, "")
		want(t, second, 200, "")
		rec := a.request(t, token, http.MethodGet, dayPath+today, "")
		want(t, rec, 200, "")
		var got []string
		for _, task := range decode[dayView](t, rec).Focus {
			got = append(got, task.ID)
		}
		if !slices.Equal(got, left) && !slices.Equal(got, right) {
			t.Fatalf("focus = %v, want one complete replacement in order", got)
		}
	}
	rec := a.request(t, token, http.MethodPut, focusPath+today, `{"taskIds":[]}`)
	want(t, rec, 200, "")
	checkTasks(t, decode[dayView](t, rec).Focus)
	rec = a.request(t, token, http.MethodGet, dayPath+today, "")
	want(t, rec, 200, "")
	checkTasks(t, decode[dayView](t, rec).Focus)
}

func TestConcurrentAreaArchiveAndTaskLinks(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	for _, change := range []string{"create", "link", "restore"} {
		t.Run(change, func(t *testing.T) {
			area := a.create(t, token, "/api/areas", fmt.Sprintf(`{"name":%q,"color":"blue","icon":"circle"}`, change))
			link := fmt.Sprintf(`{"title":"Task","areaId":%q}`, area)
			method, path, body, success := http.MethodPost, tasksPath, link, 201
			const titleOnly = `{"title":"Task"}`
			switch change {
			case "link":
				path += "/" + a.create(t, token, tasksPath, titleOnly)
				method, body, success = http.MethodPatch, fmt.Sprintf(`{"areaId":%q}`, area), 200
			case "restore":
				path += "/" + a.create(t, token, tasksPath, link)
				want(t, a.request(t, token, http.MethodPatch, path, archive), 200, "")
				method, body, success = http.MethodPatch, restore, 200
			}
			linked, archived := raceRequests(func() *httptest.ResponseRecorder {
				return a.request(t, token, method, path, body)
			}, func() *httptest.ResponseRecorder {
				return a.request(t, token, http.MethodPatch, "/api/areas/"+area, archive)
			})
			want(t, archived, 200, "")
			if linked.Code == success {
				id := decode[taskView](t, linked).ID
				rec := a.request(t, token, http.MethodGet, tasksPath+"/"+id, "")
				want(t, rec, 200, "")
				if task := decode[taskView](t, rec); task.AreaID == nil || *task.AreaID != area {
					t.Fatalf("link missing: %s", rec.Body)
				}
			} else {
				want(t, linked, 409, "area_archived")
			}
			want(t, a.request(t, token, http.MethodPost, tasksPath, link), 409, "area_archived")
		})
	}
}
