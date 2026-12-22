package reviews

import (
	"net/http"
	"testing"
	"time"
)

func TestYearlyReviewDayBoundary(t *testing.T) {
	a := newTestApp(t)
	a.now = mustTime(t, time.RFC3339, "2026-12-31T19:59:59Z") // 1 January 02:59:59 in Jakarta.
	wantStatus(t, a.request(t, a.token, http.MethodGet, reviewsPath+"/yearly/2027-01-01", ""),
		http.StatusUnprocessableEntity, "date_in_future")
	old := a.detail(t, http.MethodPatch, reviewsPath+"/yearly/2026-12-31", `{"nextFocus":"Health"}`)
	other, _ := a.signIn(t, "other")
	wantStatus(t, a.request(t, other, http.MethodPatch, reviewsPath+"/yearly/2026-01-01", `{"nextFocus":"Theirs"}`),
		http.StatusOK, "")
	if old.Kind != "yearly" || old.PeriodStart != "2026-01-01" || old.PeriodEnd != "2026-12-31" {
		t.Fatalf("review before the boundary = %+v", old.Review)
	}
	focus := func() *Focus {
		t.Helper()
		return decode[map[string]*Focus](t, a.request(t, a.token, http.MethodGet, focusPath, ""))["year"]
	}
	if got := focus(); got != nil {
		t.Fatalf("focus before the boundary = %+v", got)
	}

	a.now = a.now.Add(time.Second) // 1 January 03:00.
	started := a.detail(t, http.MethodGet, reviewsPath+"/yearly/2027-06-15", "")
	if started.PeriodStart != "2027-01-01" || started.PeriodEnd != "2027-12-31" {
		t.Fatalf("review after the boundary = %+v", started.Review)
	}
	if got := focus(); got == nil || *got != (Focus{Focus: "Health", PeriodStart: "2027-01-01"}) {
		t.Fatalf("focus after the boundary = %+v", got)
	}
	wantStatus(t, a.request(t, a.token, http.MethodPatch, reviewsPath+"/yearly/2028-01-01", "{}"),
		http.StatusUnprocessableEntity, "date_in_future")
}
