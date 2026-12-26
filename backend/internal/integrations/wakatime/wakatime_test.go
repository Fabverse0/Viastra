package wakatime

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

const testToken = "waka_tok_madeUpForTests123" //nolint:gosec // Made up.

// work is a time in one project that the fake service knows.
type work struct {
	project    string
	start, end time.Time
}

type fakeWakaTime struct {
	t    *testing.T
	work []work
	// status replaces the answer for a date, or for every date under "".
	status   map[string]int
	requests []string
	during   func()
}

// RoundTrip answers like the durations of one calendar date. Like the real service may,
// it returns a time that crosses midnight whole for both dates.
func (f *fakeWakaTime) RoundTrip(r *http.Request) (*http.Response, error) {
	query := r.URL.Query()
	if r.URL.Scheme != "https" || r.URL.Host != "api.wakatime.com" || r.URL.Path != "/api/v1/users/current/durations" {
		f.t.Errorf("request to %s", r.URL)
	}
	reply := func(status int, body any) (*http.Response, error) {
		raw, _ := json.Marshal(body)
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(raw))}, nil
	}
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		return reply(401, nil)
	}
	f.requests = append(f.requests, query.Get("date"))
	if f.during != nil {
		f.during()
	}
	for _, key := range []string{"", query.Get("date")} {
		if status := f.status[key]; status != 0 {
			return reply(status, map[string]string{"error": "secret-project"})
		}
	}
	loc, err := time.LoadLocation(query.Get("timezone"))
	if err != nil {
		f.t.Error(err)
	}
	date, err := time.ParseInLocation(time.DateOnly, query.Get("date"), loc)
	if err != nil {
		f.t.Error(err)
	}
	data := []map[string]any{}
	for _, w := range f.work {
		if w.end.After(date) && w.start.Before(date.AddDate(0, 0, 1)) {
			data = append(data, map[string]any{
				"project": w.project, "time": float64(w.start.UnixMilli()) / 1000, "duration": w.end.Sub(w.start).Seconds(), "ai_additions": 1,
			})
		}
	}
	return reply(200, map[string]any{"data": data, "timezone": query.Get("timezone")})
}

type app struct {
	t       *testing.T
	db      *pgxpool.Pool
	auth    *auth.Service
	router  http.Handler
	waka    *fakeWakaTime
	job     func(context.Context) error
	clock   time.Time
	log     *bytes.Buffer
	told    int
	session string
}

// newApp has an owner in Jakarta. The clock stands at 15:00 on 26 December 2026 there.
func newApp(t *testing.T) *app {
	t.Helper()
	db := dbtest.New(t)
	a := &app{t: t, db: db, clock: time.Date(2026, 12, 26, 8, 0, 0, 0, time.UTC), log: &bytes.Buffer{}, waka: &fakeWakaTime{t: t, status: map[string]int{}}}
	logger := slog.New(slog.NewTextHandler(a.log, nil))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	keys, err := secret.ParseKeys(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	a.auth = auth.NewService(db, []string{"owner@example.com", "other@example.com"})
	guard := auth.NewHandler(a.auth, nil, baseURL, logger).RequireUser
	now := func() time.Time { return a.clock }
	integrationService := integrations.NewService(db, keys)
	integrations.NewHandler(integrationService, logger).Register(router, guard)
	service := NewService(db, integrationService, a.waka, now, func(pgtype.UUID) { a.told++ }, logger)
	NewHandler(service, logger).Register(router, guard)
	timeline.NewHandler(timeline.NewService(db, nil), logger).Register(router, guard, func(ctx context.Context) (pgtype.UUID, string) {
		user := auth.CurrentUser(ctx)
		return user.ID, user.TimeZone
	})
	a.job = integrations.NewSyncer(integrationService, a.auth.Users, now, logger).Job(service.Source())
	a.router = router
	a.session = a.signIn("owner")
	return a
}

func (a *app) signIn(name string) string {
	a.t.Helper()
	session, err := a.auth.SignIn(a.t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		a.t.Fatal(err)
	}
	return session
}

func (a *app) request(session, method, path, body string) (int, string) {
	a.t.Helper()
	req := httptest.NewRequestWithContext(a.t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Cookie", "viastra_session="+session)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func (a *app) want(status int, method, path, body string, parts ...string) string {
	a.t.Helper()
	code, got := a.request(a.session, method, path, body)
	if code != status {
		a.t.Fatalf("%s %s = %d %s, want %d", method, path, code, got, status)
	}
	for _, part := range parts {
		if !strings.Contains(got, part) {
			a.t.Errorf("%s %s = %s, want %s", method, path, got, part)
		}
	}
	return got
}

func (a *app) connect() {
	a.t.Helper()
	a.want(200, "POST", "/api/integrations/wakatime/connect", `{"token":"`+testToken+`"}`, `"status":"connected"`, `"scopes":["read_heartbeats"]`)
	a.exec("UPDATE integrations SET next_sync_at = $1", a.clock)
}

func (a *app) exec(query string, args ...any) {
	a.t.Helper()
	if _, err := a.db.Exec(a.t.Context(), query, args...); err != nil {
		a.t.Fatalf("%s: %v", query, err)
	}
}

func (a *app) count(query string) int {
	a.t.Helper()
	var n int
	if err := a.db.QueryRow(a.t.Context(), query).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

func (a *app) syncAfter(pause time.Duration) {
	a.t.Helper()
	a.clock = a.clock.Add(pause)
	a.waka.requests = nil
	if err := a.job(a.t.Context()); err != nil {
		a.t.Errorf("job: %v", err)
	}
}

// code adds work, with times as they read on a clock in Jakarta.
func (a *app) code(project, from, to string) {
	a.t.Helper()
	loc := time.FixedZone("WIB", 7*60*60)
	parse := func(raw string) time.Time {
		at, err := time.ParseInLocation("2006-01-02 15:04:05", raw, loc)
		if err != nil {
			a.t.Fatal(err)
		}
		return at
	}
	a.waka.work = append(a.waka.work, work{project, parse(from), parse(to)})
}

// wantTimeline compares "day minutes projects" with the timeline, newest first.
func (a *app) wantTimeline(when string, want ...string) {
	a.t.Helper()
	var page struct {
		Items []struct {
			Type, Source, Day, EntityType, EntityDate string
			Title                                     *string
			Seconds                                   int
			Projects                                  []string
		}
	}
	if err := json.Unmarshal([]byte(a.want(200, "GET", "/api/timeline?limit=100", "")), &page); err != nil {
		a.t.Fatal(err)
	}
	got := []string{}
	for _, item := range page.Items {
		if item.Type != "coding.recorded" || item.Source != "wakatime" || item.EntityType != "coding_day" || item.EntityDate != item.Day || item.Title != nil || item.Seconds%60 != 0 {
			a.t.Errorf("%s: item = %+v", when, item)
		}
		got = append(got, fmt.Sprintf("%s %d %s", item.Day, item.Seconds/60, strings.Join(item.Projects, "+")))
	}
	if !slices.Equal(got, want) {
		a.t.Errorf("%s: timeline = %q, want %q", when, got, want)
	}
}

const timePath = "/api/integrations/wakatime/coding-time"

func TestDaysFollowTheBorder(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.code("night", "2026-12-24 23:30:00", "2026-12-25 04:00:00") // 3:30 on the 24th, 1:00 on the 25th.
	a.code("viastra", "2026-12-25 10:00:00", "2026-12-25 12:00:30")
	a.code("viastra", "2026-12-26 02:59:00", "2026-12-26 02:59:59")
	a.code("thesis\u0000\n", "2026-12-26 14:00:00", "2026-12-26 14:45:00")
	a.code("", "2026-12-26 03:00:00", "2026-12-26 03:10:00")
	a.code("old", "2026-12-21 02:00:00", "2026-12-21 03:05:00") // Only five minutes are on a counted day.
	a.connect()
	a.syncAfter(0)
	want := []string{"2026-12-26 55 thesis+Unknown", "2026-12-25 181 viastra+night", "2026-12-24 210 night", "2026-12-21 5 old"}
	a.wantTimeline("first", want...)
	if dates := []string{"2026-12-26", "2026-12-25", "2026-12-24", "2026-12-23", "2026-12-22", "2026-12-21"}; !slices.Equal(a.waka.requests, dates) {
		t.Errorf("asked for %q", a.waka.requests)
	}
	a.want(200, "GET", timePath+"?from=2026-12-24&to=2026-12-25", "",
		`{"from":"2026-12-24","to":"2026-12-25","totalSeconds":23489,"days":[{"date":"2026-12-24","seconds":12600},{"date":"2026-12-25","seconds":10889}],"projects":[{"name":"night","seconds":16200},{"name":"viastra","seconds":7289}]}`)

	events := a.count("SELECT count(*) FROM timeline_events")
	a.syncAfter(time.Hour)
	if len(a.waka.requests) != 0 {
		t.Error("asked again before the interval was over")
	}
	a.syncAfter(syncInterval)
	a.wantTimeline("again", want...)
	if n := a.count("SELECT count(*) FROM timeline_events"); n != events || a.told != 1 {
		t.Errorf("%d events after repeating, want %d, told %d times", n, events, a.told)
	}
	if strings.Contains(a.log.String(), "waka_tok") || strings.Contains(a.log.String(), "thesis") {
		t.Errorf("the log tells too much: %s", a.log)
	}
}

// Shortly before 03:00 the calendar is a day ahead of the user's day.
func TestAfterMidnight(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.clock = time.Date(2026, 12, 26, 19, 0, 0, 0, time.UTC) // 02:00 on the 27th.
	a.code("late", "2026-12-26 23:00:00", "2026-12-27 01:00:00")
	a.connect()
	a.syncAfter(0)
	a.wantTimeline("before 03:00", "2026-12-26 120 late")
	if len(a.waka.requests) != 7 {
		t.Errorf("asked for %q, want at most seven dates", a.waka.requests)
	}
}

func TestLateChangesReplaceTheNumbers(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.code("a", "2026-12-25 10:00:00", "2026-12-25 11:00:00")
	a.code("b", "2026-12-26 10:00:00", "2026-12-26 11:00:00")
	a.connect()
	a.syncAfter(0)
	// A laptop that was offline sends its time, today goes on, and a project gets another name.
	a.waka.work = nil
	a.code("renamed", "2026-12-25 10:00:00", "2026-12-25 11:00:00")
	a.code("plane", "2026-12-25 15:00:00", "2026-12-25 18:00:00")
	a.code("b", "2026-12-26 10:00:00", "2026-12-26 16:00:00")
	a.syncAfter(syncInterval)
	a.wantTimeline("later", "2026-12-26 360 b", "2026-12-25 240 plane+renamed")
	a.want(200, "GET", timePath+"?from=2026-12-01&to=2026-12-31", "", `"totalSeconds":36000`,
		`"projects":[{"name":"b","seconds":21600},{"name":"plane","seconds":10800},{"name":"renamed","seconds":3600}]`)

	// One day turns out to be empty, which counts because an earlier one has data. Nothing
	// at all is not believed.
	a.waka.work = a.waka.work[2:]
	a.code("a", "2026-12-24 10:00:00", "2026-12-24 10:00:20")
	a.syncAfter(syncInterval)
	a.wantTimeline("one empty day", "2026-12-26 360 b")
	a.want(200, "GET", timePath+"?from=2026-12-25&to=2026-12-25", "", `"totalSeconds":0,"days":[],"projects":[]`)
	a.waka.work = nil
	a.syncAfter(syncInterval)
	a.wantTimeline("nothing at all", "2026-12-26 360 b")
}

// Days that the plan no longer shows keep what was stored.
func TestShortHistoryOfTheFreePlan(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.code("a", "2026-12-22 10:00:00", "2026-12-22 11:00:00")
	a.code("a", "2026-12-23 10:00:00", "2026-12-23 11:00:00")
	a.code("a", "2026-12-26 10:00:00", "2026-12-26 11:00:00")
	a.connect()
	a.syncAfter(0)
	want := []string{"2026-12-26 60 a", "2026-12-23 60 a", "2026-12-22 60 a"}
	a.wantTimeline("first", want...)
	for _, status := range []int{402, 403} {
		a.waka.status["2026-12-23"] = status
		a.syncAfter(syncInterval)
		a.wantTimeline(fmt.Sprint(status), want...)
		if slices.Contains(a.waka.requests, "2026-12-22") {
			t.Error("asked for a date before one that is not shown")
		}
		a.want(200, "GET", "/api/integrations", "", `"status":"connected"`)
	}
	// Two weeks without a run: what is left is taken, the gap stays.
	a.waka.status = map[string]int{}
	a.code("b", "2027-01-02 10:00:00", "2027-01-02 11:00:00")
	a.code("b", "2027-01-08 10:00:00", "2027-01-08 11:00:00")
	a.syncAfter(14 * 24 * time.Hour)
	a.wantTimeline("two weeks later", append([]string{"2027-01-08 60 b"}, want...)...)
}

func TestConnect(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	const path = "/api/integrations/wakatime/connect"
	for token, code := range map[string]string{
		"":                    "invalid_token",
		"waka_sec":            "invalid_token",
		"waka_tok_with space": "invalid_token",
		"waka_" + "0123abcd-0123-4567-89ab-0123456789ab": "api_key_not_supported",
		"0123abcd-0123-4567-89ab-0123456789ab":           "api_key_not_supported",
		"waka_tok_somebodyElse":                          "token_refused",
	} {
		a.want(422, "POST", path, `{"token":"`+token+`"}`, `{"error":"`+code+`"}`)
	}
	if len(a.waka.requests) != 0 {
		t.Errorf("requests = %q", a.waka.requests)
	}
	for status, want := range map[int]struct {
		status int
		code   string
	}{403: {422, "missing_permission"}, 302: {503, "service_unavailable"}, 429: {503, "service_unavailable"}, 500: {503, "service_unavailable"}} {
		a.waka.status[""] = status
		a.want(want.status, "POST", path, `{"token":"`+testToken+`"}`, want.code)
	}
	if n := a.count("SELECT count(*) FROM integrations"); n != 0 {
		t.Errorf("%d connections after failures", n)
	}
	a.want(400, "POST", path, `{"key":"x"}`, "invalid_json")
}

func TestRefusedTokenAndLateNews(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.code("a", "2026-12-26 10:00:00", "2026-12-26 11:00:00")
	a.connect()
	a.waka.status[""] = 401
	a.syncAfter(0)
	a.want(200, "GET", "/api/integrations", "", `"status":"needs_reconnect","reason":"token_refused"`)
	a.waka.status = map[string]int{}
	a.connect()
	a.waka.during = func() { a.want(204, "POST", "/api/integrations/wakatime/disconnect", "") }
	a.syncAfter(0)
	a.wantTimeline("disconnected meanwhile")
	if a.count("SELECT count(*) FROM coding_days") != 0 {
		t.Error("stored after disconnecting")
	}
}

func TestSummaryLimitsAndOwnership(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.code("a", "2026-12-26 10:00:00", "2026-12-26 11:00:00")
	a.connect()
	a.syncAfter(0)
	for _, query := range []string{"", "?from=2026-12-26", "?from=x&to=2026-12-26", "?from=2026-12-27&to=2026-12-26", "?from=2025-12-25&to=2026-12-26", "?from=0000-01-01&to=0000-01-02"} {
		a.want(422, "GET", timePath+query, "", `{"error":"invalid_range"}`)
	}
	a.want(200, "GET", timePath+"?from=2025-12-26&to=2026-12-26", "", `"totalSeconds":3600`)
	if code, body := a.request(a.signIn("other"), "GET", timePath+"?from=2026-12-01&to=2026-12-31", ""); code != 200 || !strings.Contains(body, `"totalSeconds":0`) {
		t.Errorf("another user = %d %s", code, body)
	}
	if code, _ := a.request("", "GET", timePath+"?from=2026-12-01&to=2026-12-31", ""); code != 401 {
		t.Errorf("without a session = %d", code)
	}
}

// The clock change neither loses nor doubles time.
func TestSplitAcrossAClockChange(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	// 24 hours from noon on 24 October 2026, when the clock is turned back at night.
	start := time.Date(2026, 10, 24, 12, 0, 0, 0, loc)
	name := "x"
	long := []session{{&name, float64(start.Unix()), (24 * time.Hour).Seconds()}}
	days := map[time.Time]*codingDay{}
	for d := 23; d <= 26; d++ {
		split(days, long, time.Date(2026, 10, d, 0, 0, 0, 0, time.UTC), loc)
	}
	var total int32
	for date, day := range days {
		total += day.seconds()["x"]
		if want := map[int]int32{24: 16 * 3600, 25: 8 * 3600}[date.Day()]; day.seconds()["x"] != want {
			t.Errorf("%s = %d, want %d", date.Format(time.DateOnly), day.seconds()["x"], want)
		}
	}
	if total != 24*3600 {
		t.Errorf("total = %d", total)
	}
	// Numbers that make no sense are left out.
	clear(days)
	split(days, []session{{&name, float64(start.Unix()), -5}, {&name, 1e300, 5}, {nil, float64(start.Unix()), 1e300}}, time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC), loc)
	if len(days) != 0 {
		t.Errorf("days = %v", days)
	}
}

func (a *app) cancelled() (context.Context, context.CancelFunc) {
	return context.WithCancel(a.t.Context())
}
