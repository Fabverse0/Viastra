package tasks_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"
)

type focusDayView struct {
	Date        string
	Total, Done int
}

type focusRangeView struct {
	From, To string
	Days     []focusDayView
}

func (a *testApp) focusOn(t *testing.T, token, date string, ids ...string) {
	t.Helper()
	body, err := json.Marshal(map[string][]string{"taskIds": ids})
	if err != nil {
		t.Fatal(err)
	}
	want(t, a.request(t, token, http.MethodPut, focusPath+date, string(body)), 200, "")
}

func (a *testApp) focusDays(t *testing.T, token, from, to string, expected ...focusDayView) {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, "/api/focus?from="+from+"&to="+to, "")
	want(t, rec, 200, "")
	got := decode[focusRangeView](t, rec)
	if got.From != from || got.To != to || got.Days == nil || !slices.Equal(got.Days, expected) {
		t.Fatalf("focus days = %s, want %v", rec.Body, expected)
	}
}

// The day changes at 03.00, also on the night the clock jumps.
func TestFocusDaysCountDoneAcrossTheDayBoundary(t *testing.T) {
	for _, tc := range []struct{ zone, instant, first, next string }{
		{"Asia/Jakarta", "2027-01-04T19:59:00Z", "2027-01-04", "2027-01-05"},
		{"America/New_York", "2027-03-14T06:59:00Z", "2027-03-13", "2027-03-14"},
	} {
		t.Run(tc.zone, func(t *testing.T) {
			a := newApp(t, tc.instant) // 02:59 local, still the first day.
			token := a.signIn(t, "owner")
			if _, err := a.pool.Exec(t.Context(), "UPDATE users SET time_zone = $1 WHERE google_id = 'owner'", tc.zone); err != nil {
				t.Fatal(err)
			}
			once := a.create(t, token, tasksPath, `{"title":"Once"}`)
			daily := a.create(t, token, tasksPath, fmt.Sprintf(`{"title":"Daily","recurrenceRule":"FREQ=DAILY","recurrenceStart":%q}`, tc.first))
			occurrence := func(date, status string, code int, refused string) {
				t.Helper()
				path := tasksPath + "/" + daily + "/occurrences/" + date
				want(t, a.request(t, token, http.MethodPut, path, fmt.Sprintf(`{"status":%q}`, status)), code, refused)
			}
			a.focusOn(t, token, tc.first, once, daily)
			a.focusOn(t, token, tc.next, daily)
			occurrence(tc.first, "done", 200, "")
			occurrence(tc.next, "done", 422, "date_in_future")
			a.focusDays(t, token, tc.first, tc.next,
				focusDayView{tc.first, 2, 1}, focusDayView{tc.next, 1, 0})

			a.now = a.now.Add(time.Minute) // 03:00, the next day.
			occurrence(tc.next, "done", 200, "")
			want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+once, `{"completed":true}`), 200, "")
			a.focusDays(t, token, tc.first, tc.next,
				focusDayView{tc.first, 2, 2}, focusDayView{tc.next, 1, 1})

			// Nothing is stored: a reopened or skipped focus is not done any more.
			occurrence(tc.next, "skipped", 200, "")
			want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+once, `{"completed":false}`), 200, "")
			a.focusDays(t, token, tc.first, tc.next,
				focusDayView{tc.first, 2, 1}, focusDayView{tc.next, 1, 0})
			a.focusDays(t, token, tc.next, tc.next, focusDayView{tc.next, 1, 0})
		})
	}
}

func TestFocusDaysLeaveOutArchivedTasksAndOtherUsers(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token, other := a.signIn(t, "owner"), a.signIn(t, "other")
	kept := a.create(t, token, tasksPath, `{"title":"Kept"}`)
	gone := a.create(t, token, tasksPath, `{"title":"Gone"}`)
	a.focusOn(t, token, today, kept, gone)
	a.focusOn(t, token, "2027-01-06", gone)
	want(t, a.request(t, token, http.MethodPatch, tasksPath+"/"+gone, archive), 200, "")

	a.focusDays(t, token, "2027-01-01", "2027-01-31", focusDayView{today, 1, 0})
	a.focusDays(t, other, "2027-01-01", "2027-01-31")
	want(t, a.request(t, "", http.MethodGet, "/api/focus?from=2027-01-01&to=2027-01-31", ""), 401, "unauthenticated")
}

func TestFocusDaysRange(t *testing.T) {
	a := newApp(t, "2027-01-04T20:00:00Z")
	token := a.signIn(t, "owner")
	a.focusDays(t, token, "2027-01-01", "2028-01-01") // 366 days
	for _, query := range []string{
		"", "?from=2027-01-01", "?to=2027-01-01", "?from=2027-01-02&to=2027-01-01",
		"?from=2027-02-30&to=2027-03-01", "?from=2027-01-01&to=soon", "?from=2027-01-01&to=2028-01-02",
	} {
		want(t, a.request(t, token, http.MethodGet, "/api/focus"+query, ""), 422, "invalid_range")
	}
}
