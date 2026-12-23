package dailylog

import (
	"net/http"
	"testing"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/auth"
)

func TestCheckedIn(t *testing.T) {
	a := newTestApp(t)
	service := NewService(a.db, time.Now)
	users := map[string]auth.User{}
	tokens := map[string]string{}
	for _, name := range []string{"owner", "other"} {
		tokens[name] = a.signIn(t, name)
		user, _, err := a.auth.Authenticate(t.Context(), tokens[name])
		if err != nil {
			t.Fatal(err)
		}
		users[name] = user
	}
	date := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	want := func(step, name string, date time.Time, want bool) {
		t.Helper()
		if got, err := service.CheckedIn(t.Context(), users[name].ID, date); err != nil || got != want {
			t.Errorf("%s: CheckedIn() = %t, %v, want %t", step, got, err, want)
		}
	}
	want("nothing", "owner", date, false)
	for _, step := range []struct{ write, undo string }{
		{`{"mood":3}`, `{"mood":null}`},
		{`{"moodTags":["tired"]}`, `{"moodTags":[]}`},
		{`{"note":"x"}`, `{"note":""}`},
		{`{"gratitude":"x"}`, `{"gratitude":""}`},
	} {
		patch := func(body string) {
			t.Helper()
			if rec := a.request(t, tokens["owner"], http.MethodPatch, "/api/daily-logs/2026-12-01", body); rec.Code != http.StatusOK {
				t.Fatalf("%s = %d %s", body, rec.Code, rec.Body)
			}
		}
		patch(step.write)
		want(step.write, "owner", date, true)
		want(step.write, "other", date, false)
		want(step.write, "owner", date.AddDate(0, 0, 1), false)
		patch(step.undo)
		want(step.undo, "owner", date, false)
	}
}
