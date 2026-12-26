package reviews

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

const (
	reviewsPath = "/api/reviews"
	currentWeek = reviewsPath + "/weekly/2026-12-27"
	focusPath   = reviewsPath + "/focus"
)

type testApp struct {
	pool  *pgxpool.Pool
	auth  *auth.Service
	http  http.Handler
	now   time.Time
	token string
	user  pgtype.UUID
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	pool := dbtest.New(t)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, pool, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	a := &testApp{
		pool: pool, auth: auth.NewService(pool, []string{"owner@example.com", "other@example.com"}),
		http: router, now: mustTime(t, time.RFC3339, "2026-12-22T05:00:00Z"),
	}
	authHandler := auth.NewHandler(a.auth, nil, baseURL, logger)
	areaService := areas.NewService(pool, goals.HasOpenGoals)
	goalService := goals.NewService(pool, areaService, tasks.CountMilestoneTasks, achievements.Sync)
	now := func() time.Time { return a.now }
	service := NewService(pool, now, areaService, goalService, timeline.NewService(pool, goalService.MilestoneGoals), dailylog.NewService(pool, now),
		tasks.NewService(pool, areaService, now), achievements.NewService(pool, areaService, now),
		manifesting.NewService(pool, areaService, now))
	NewHandler(service, logger).Register(router, authHandler.RequireUser)
	a.token, a.user = a.signIn(t, "owner")
	return a
}

func (a *testApp) signIn(t *testing.T, name string) (string, pgtype.UUID) {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := a.auth.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return token, user.ID
}

func (a *testApp) request(t *testing.T, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Cookie", "viastra_session="+token)
	}
	rec := httptest.NewRecorder()
	a.http.ServeHTTP(rec, req)
	return rec
}

func (a *testApp) detail(t *testing.T, method, path, body string) Detail {
	t.Helper()
	return decode[Detail](t, a.request(t, a.token, method, path, body))
}

func (a *testApp) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	wantStatus(t, rec, http.StatusOK, "")
	var value T
	if err := json.Unmarshal(rec.Body.Bytes(), &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func wantStatus(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, status, rec.Body)
	}
	if code != "" {
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] != code {
			t.Fatalf("body = %s, want error %q, decode error = %v", rec.Body, code, err)
		}
	}
}

func TestReviewReadAndCompletion(t *testing.T) {
	a := newTestApp(t)
	first := a.detail(t, http.MethodGet, currentWeek, "")
	empty := a.detail(t, http.MethodPatch, currentWeek, "{}")
	for _, got := range []Detail{first, empty} {
		if got.Review != (Review{Kind: weekly, PeriodStart: "2026-12-21", PeriodEnd: "2026-12-27"}) {
			t.Fatalf("unsaved review = %+v", got)
		}
		if got.Summary.Areas == nil || got.Summary.Activity.CompletedGoals == nil ||
			got.Summary.Activity.CompletedMilestones == nil || got.Summary.Achievements.Items == nil ||
			got.Summary.Achievements.Count != 0 || got.Summary.Mood.Average != nil ||
			got.Summary.Consistency != (tasks.ConsistencySummary{}) {
			t.Fatalf("empty summary = %+v", got.Summary)
		}
	}
	var reviewCount, areaCount, eventCount int
	if err := a.pool.QueryRow(t.Context(),
		"SELECT (SELECT count(*) FROM reviews), (SELECT count(*) FROM areas), (SELECT count(*) FROM timeline_events)",
	).Scan(&reviewCount, &areaCount, &eventCount); err != nil || reviewCount != 0 || areaCount != 0 || eventCount != 0 {
		t.Fatalf("read created rows: reviews %d, areas %d, events %d, err %v", reviewCount, areaCount, eventCount, err)
	}
	saved := a.detail(t, http.MethodPatch, currentWeek, `{"content":"  # Week\n","nextFocus":" Walk ","completed":true}`)
	if saved.CompletedAt == nil || saved.UpdatedAt == nil || saved.Content != "  # Week\n" || saved.NextFocus != "Walk" {
		t.Fatalf("saved review = %+v", saved)
	}
	canonical := reviewsPath + "/weekly/2026-12-21"
	repeated := a.detail(t, http.MethodPatch, canonical, `{"completed":true}`)
	if repeated.CompletedAt == nil || !repeated.CompletedAt.Equal(*saved.CompletedAt) {
		t.Fatalf("repeat changed completion: %+v", repeated)
	}
	unchanged := a.detail(t, http.MethodPatch, canonical, "{}")
	if unchanged.UpdatedAt == nil || !unchanged.UpdatedAt.Equal(*repeated.UpdatedAt) {
		t.Fatalf("empty patch changed updatedAt: %+v", unchanged)
	}
	reopened := a.detail(t, http.MethodPatch, canonical, `{"completed":false,"content":""}`)
	if reopened.CompletedAt != nil || reopened.Content != "" || reopened.NextFocus != "Walk" {
		t.Fatalf("reopened review = %+v", reopened)
	}
	if err := a.pool.QueryRow(t.Context(), "SELECT count(*) FROM timeline_events").Scan(&eventCount); err != nil || eventCount != 0 {
		t.Fatalf("review edits created timeline events: %d, err %v", eventCount, err)
	}
}

func TestReviewValidationAndAuth(t *testing.T) {
	a := newTestApp(t)
	for _, tc := range []struct {
		method, path, body, code string
		status                   int
	}{
		{"GET", reviewsPath + "/daily/2026-01-01", "", "not_found", 404},
		{"GET", reviewsPath + "/monthly/2026-02-29", "", "not_found", 404},
		{"PATCH", reviewsPath + "/weekly/2026-12-7", "{}", "not_found", 404},
		{"GET", reviewsPath + "/weekly/2026-12-28", "", "date_in_future", 422},
		{"PATCH", reviewsPath + "/monthly/2027-01-01", "{}", "date_in_future", 422},
		{"PATCH", currentWeek, `{"nextFocus":"a\nb"}`, "invalid_next_focus", 422},
		{"PATCH", currentWeek, `{"nextFocus":"` + strings.Repeat("é", maxFocusRunes+1) + `"}`, "invalid_next_focus", 422},
		{"PATCH", currentWeek, `{"content":"\u0000"}`, "invalid_content", 422},
		{"PATCH", currentWeek, `{"content":"` + strings.Repeat("x", maxContentBytes+1) + `"}`, "invalid_content", 422},
		{"PATCH", currentWeek, `{"completed":null}`, "invalid_json", 400},
		{"PATCH", currentWeek, `{"unexpected":true}`, "invalid_json", 400},
		{"GET", reviewsPath + "?kind=daily", "", "invalid_kind", 422},
		{"GET", reviewsPath, "", "invalid_kind", 422},
		{"GET", reviewsPath + "?kind=weekly&limit=0", "", "invalid_limit", 422},
		{"GET", reviewsPath + "?kind=weekly&cursor=!", "", "invalid_cursor", 422},
	} {
		wantStatus(t, a.request(t, a.token, tc.method, tc.path, tc.body), tc.status, tc.code)
	}
	for _, path := range []string{reviewsPath + "?kind=weekly", currentWeek, focusPath} {
		wantStatus(t, a.request(t, "", http.MethodGet, path, ""), http.StatusUnauthorized, "unauthenticated")
	}
	wantStatus(t, a.request(t, "", http.MethodPatch, currentWeek, "{}"), http.StatusUnauthorized, "unauthenticated")
}

func TestReviewFocusAndPagination(t *testing.T) {
	a := newTestApp(t)
	other, _ := a.signIn(t, "other")
	for _, date := range []string{"2026-12-07", "2026-12-21"} {
		a.detail(t, http.MethodPatch, reviewsPath+"/weekly/"+date, `{"nextFocus":"Older or current"}`)
	}
	previous := reviewsPath + "/weekly/2026-12-14"
	a.detail(t, http.MethodPatch, reviewsPath+"/monthly/2026-11-05", `{"nextFocus":"Read"}`)
	wantStatus(t, a.request(t, other, http.MethodPatch, previous, `{"nextFocus":"Other user"}`), http.StatusOK, "")
	focus := func(t *testing.T) CurrentFocus {
		t.Helper()
		return decode[CurrentFocus](t, a.request(t, a.token, http.MethodGet, focusPath, ""))
	}
	missing := focus(t)
	wantMonth := Focus{"Read", "2026-12-01"}
	if missing.Week != nil || missing.Month == nil || *missing.Month != wantMonth {
		t.Fatalf("focus with missing week = %+v", missing)
	}
	if got := a.detail(t, http.MethodGet, previous, ""); got.UpdatedAt != nil {
		t.Fatalf("other user's review was visible: %+v", got)
	}
	a.detail(t, http.MethodPatch, previous, `{"nextFocus":"Run"}`)
	if got := focus(t).Week; got == nil || *got != (Focus{"Run", "2026-12-21"}) {
		t.Fatalf("previous incomplete review focus = %+v", got)
	}
	a.detail(t, http.MethodPatch, previous, `{"nextFocus":"","completed":true}`)
	if got := focus(t).Week; got != nil {
		t.Fatalf("empty previous focus = %+v", got)
	}
	list := reviewsPath + "?kind=weekly&limit=2"
	rec := a.request(t, a.token, http.MethodGet, list, "")
	page := decode[Page](t, rec)
	if page.NextCursor == nil || len(page.Items) != 2 || page.Items[0].PeriodStart != "2026-12-21" ||
		page.Items[1].PeriodStart != "2026-12-14" || strings.Contains(rec.Body.String(), "summary") {
		t.Fatalf("first page = %s", rec.Body)
	}
	second := decode[Page](t, a.request(t, a.token, http.MethodGet, list+"&cursor="+*page.NextCursor, ""))
	if second.NextCursor != nil || len(second.Items) != 1 || second.Items[0].PeriodStart != "2026-12-07" {
		t.Fatalf("second page = %+v", second)
	}
	otherPage := decode[Page](t, a.request(t, other, http.MethodGet, list, ""))
	if len(otherPage.Items) != 1 || otherPage.Items[0].NextFocus != "Other user" {
		t.Fatalf("other user's page = %+v", otherPage)
	}
	wantStatus(t, a.request(t, a.token, http.MethodGet, reviewsPath+"?kind=monthly&cursor="+*page.NextCursor, ""), 422, "invalid_cursor")
}

func TestConcurrentReviewPatches(t *testing.T) {
	a := newTestApp(t)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for _, body := range []string{`{"content":"# Text"}`, `{"nextFocus":"Keep both"}`, `{"completed":true}`} {
		wg.Go(func() {
			<-start
			rec := a.request(t, a.token, http.MethodPatch, currentWeek, body)
			if rec.Code != http.StatusOK {
				t.Errorf("concurrent patch status = %d, body = %s", rec.Code, rec.Body)
			}
		})
	}
	close(start)
	wg.Wait()
	got := a.detail(t, http.MethodGet, currentWeek, "")
	if got.Content != "# Text" || got.NextFocus != "Keep both" || got.CompletedAt == nil {
		t.Fatalf("concurrent patch lost fields: %+v", got)
	}
}

func TestReviewRejectsStaleEdit(t *testing.T) {
	a := newTestApp(t)
	stamp := func(at *time.Time) string { return at.Format(time.RFC3339Nano) }
	wantStale := func(t *testing.T, body string) {
		t.Helper()
		wantStatus(t, a.request(t, a.token, http.MethodPatch, currentWeek, body), http.StatusConflict, "stale_edit")
	}
	wantStale(t, `{"content":"Mine","expectedUpdatedAt":"2026-12-22T05:00:00Z"}`)
	if got := a.detail(t, http.MethodGet, currentWeek, ""); got.UpdatedAt != nil {
		t.Fatalf("refused edit was stored: %+v", got.Review)
	}

	first := a.detail(t, http.MethodPatch, currentWeek, `{"content":"First","expectedUpdatedAt":null}`)
	wantStale(t, `{"content":"Stale","expectedUpdatedAt":null}`)
	second := a.detail(t, http.MethodPatch, currentWeek, `{"content":"Second","expectedUpdatedAt":"`+stamp(first.UpdatedAt)+`"}`)
	wantStale(t, `{"completed":true,"expectedUpdatedAt":"`+stamp(first.UpdatedAt)+`"}`)
	got := a.detail(t, http.MethodGet, currentWeek, "")
	if got.Content != "Second" || got.CompletedAt != nil || !got.UpdatedAt.Equal(*second.UpdatedAt) {
		t.Fatalf("stored review = %+v", got.Review)
	}
	// Without an expected version the last one wins, as before.
	if got := a.detail(t, http.MethodPatch, currentWeek, `{"content":"Third"}`); got.Content != "Third" {
		t.Fatalf("patch without a version = %+v", got.Review)
	}
}

func TestReviewVersionChangesWhenClockIsBehind(t *testing.T) {
	a := newTestApp(t)
	a.detail(t, http.MethodPatch, currentWeek, `{"content":"Imported"}`)
	a.exec(t, "UPDATE reviews SET updated_at = now() + interval '1 day' WHERE user_id = $1", a.user)
	before := a.detail(t, http.MethodGet, currentWeek, "")
	after := a.detail(t, http.MethodPatch, currentWeek, `{"content":"Changed"}`)
	if !after.UpdatedAt.After(*before.UpdatedAt) {
		t.Fatalf("updatedAt went from %s to %s", before.UpdatedAt, after.UpdatedAt)
	}
}

func TestOnlyOneDeviceCreatesReview(t *testing.T) {
	a := newTestApp(t)
	const devices = 6
	start := make(chan struct{})
	codes := make(chan int, devices)
	var wg sync.WaitGroup
	for i := range devices {
		wg.Go(func() {
			<-start
			body := fmt.Sprintf(`{"content":"Device %d","expectedUpdatedAt":null}`, i)
			codes <- a.request(t, a.token, http.MethodPatch, currentWeek, body).Code
		})
	}
	close(start)
	wg.Wait()
	close(codes)
	count := map[int]int{}
	for code := range codes {
		count[code]++
	}
	if count[http.StatusOK] != 1 || count[http.StatusConflict] != devices-1 {
		t.Fatalf("status codes = %v, want one 200 and the others 409", count)
	}
}
