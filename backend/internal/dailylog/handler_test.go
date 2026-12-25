package dailylog

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	logsPath  = "/api/daily-logs"
	todayPath = logsPath + "/today"
)

type testApp struct {
	db     *pgxpool.Pool
	auth   *auth.Service
	router http.Handler
	logs   *bytes.Buffer
	now    time.Time // Change only between requests.
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	db := dbtest.New(t)
	logs := new(bytes.Buffer)
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelError}))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(db, []string{"owner@example.com", "other@example.com"})
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	authHandler.Register(router)
	// Noon on 20 December in Jakarta, the default time zone.
	a := &testApp{db: db, auth: authService, router: router, logs: logs, now: time.Date(2026, 12, 20, 5, 0, 0, 0, time.UTC)}
	service := NewService(db, func() time.Time { return a.now })
	NewHandler(service, logger).Register(router, authHandler.RequireUser)
	return a
}

func (a *testApp) signIn(t *testing.T, name string) string {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (a *testApp) request(t *testing.T, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Cookie", "viastra_session="+token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func decodeResponse[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return body
}

func wantResponse(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, status, rec.Body)
	}
	if code != "" {
		if got := decodeResponse[map[string]string](t, rec)["error"]; got != code {
			t.Fatalf("error = %q, want %q", got, code)
		}
	}
}

func wantBody(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()
	wantResponse(t, rec, http.StatusOK, "")
	if got := strings.TrimSpace(rec.Body.String()); got != want {
		t.Fatalf("body = %s, want %s", got, want)
	}
}

func emptyBody(date string) string {
	return fmt.Sprintf(`{"id":null,"date":%q,"mood":null,"moodTags":[],"note":"","gratitude":"","updatedAt":null}`, date)
}

func (a *testApp) get(t *testing.T, token, date string) Log {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, logsPath+"/"+date, "")
	wantResponse(t, rec, http.StatusOK, "")
	return decodeResponse[Log](t, rec)
}

func (a *testApp) patch(t *testing.T, token, date, body string) Log {
	t.Helper()
	rec := a.request(t, token, http.MethodPatch, logsPath+"/"+date, body)
	wantResponse(t, rec, http.StatusOK, "")
	return decodeResponse[Log](t, rec)
}

func (a *testApp) list(t *testing.T, token, from, to string) []string {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, logsPath+"?from="+from+"&to="+to, "")
	wantResponse(t, rec, http.StatusOK, "")
	logs := decodeResponse[listResponse](t, rec).DailyLogs
	if logs == nil {
		t.Fatal("dailyLogs is null or missing")
	}
	dates := make([]string, 0, len(logs))
	for _, log := range logs {
		dates = append(dates, log.Date)
	}
	return dates
}

func (a *testApp) today(t *testing.T, token string) string {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, todayPath, "")
	wantResponse(t, rec, http.StatusOK, "")
	return decodeResponse[Log](t, rec).Date
}

func (a *testApp) rowCount(t *testing.T) int {
	t.Helper()
	var count int
	if err := a.db.QueryRow(t.Context(), "SELECT count(*) FROM daily_logs").Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func wantContent(t *testing.T, log Log, mood int16, tags []string, note, gratitude string) {
	t.Helper()
	gotMood := int16(0) // Zero stands for null here.
	if log.Mood != nil {
		gotMood = *log.Mood
	}
	if gotMood != mood || log.MoodTags == nil || !slices.Equal(log.MoodTags, tags) ||
		log.Note != note || log.Gratitude != gratitude {
		t.Fatalf("log = mood %d, tags %q, note %q, gratitude %q; want %d, %q, %q, %q",
			gotMood, log.MoodTags, log.Note, log.Gratitude, mood, tags, note, gratitude)
	}
}

func TestReadingNeverCreates(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")

	wantBody(t, a.request(t, token, http.MethodGet, todayPath, ""), emptyBody("2026-12-20"))
	wantBody(t, a.request(t, token, http.MethodGet, logsPath+"/2020-02-29", ""), emptyBody("2020-02-29"))
	wantBody(t, a.request(t, token, http.MethodGet, logsPath+"?from=2026-12-01&to=2026-12-31", ""), `{"dailyLogs":[]}`)
	wantBody(t, a.request(t, token, http.MethodPatch, logsPath+"/2026-12-20", `{}`), emptyBody("2026-12-20"))
	if count := a.rowCount(t); count != 0 {
		t.Fatalf("row count = %d, want 0", count)
	}
}

func TestPatchChangesOnlySentFields(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	const date = "2026-12-20"

	wantContent(t, a.patch(t, token, date, `{"note":"# Day\n\n\tMarkdown"}`), 0, []string{}, "# Day\n\n\tMarkdown", "")
	wantContent(t, a.patch(t, token, date, `{"mood":4,"moodTags":["tired","happy"]}`),
		4, []string{"tired", "happy"}, "# Day\n\n\tMarkdown", "")
	full := a.patch(t, token, date, `{"gratitude":"coffee","note":"new"}`)
	wantContent(t, full, 4, []string{"tired", "happy"}, "new", "coffee")
	if full.Date != date || full.UpdatedAt == nil || full.UpdatedAt.Location() != time.UTC {
		t.Fatalf("stored log = %+v", full)
	}

	for _, again := range []Log{a.patch(t, token, date, `{}`), a.get(t, token, date)} {
		wantContent(t, again, 4, []string{"tired", "happy"}, "new", "coffee")
		if !again.UpdatedAt.Equal(*full.UpdatedAt) {
			t.Fatal("a request without changes moved updatedAt")
		}
	}

	wantContent(t, a.patch(t, token, date, `{"mood":null}`), 0, []string{"tired", "happy"}, "new", "coffee")
	wantContent(t, a.patch(t, token, date, `{"moodTags":[]}`), 0, []string{}, "new", "coffee")
	wantContent(t, a.patch(t, token, date, `{"note":"","gratitude":""}`), 0, []string{}, "", "")
	if count := a.rowCount(t); count != 1 {
		t.Fatalf("row count = %d, want 1", count)
	}
}

func TestList(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	for _, date := range []string{"2026-12-20", "2025-12-31", "2026-12-18", "2026-01-01"} {
		a.patch(t, token, date, `{"mood":3}`)
	}
	for _, tt := range []struct {
		from, to string
		want     []string
	}{
		{"2026-01-01", "2026-12-31", []string{"2026-01-01", "2026-12-18", "2026-12-20"}},
		{"2026-12-18", "2026-12-20", []string{"2026-12-18", "2026-12-20"}},
		{"2026-12-19", "2026-12-19", []string{}},
		{"2025-12-31", "2026-12-31", []string{"2025-12-31", "2026-01-01", "2026-12-18", "2026-12-20"}}, // 366 days
		{"2028-01-01", "2028-12-31", []string{}},                                                       // 366 days of a leap year
	} {
		if got := a.list(t, token, tt.from, tt.to); !slices.Equal(got, tt.want) {
			t.Fatalf("list %s to %s = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}

	for _, query := range []string{
		"", "?from=2026-01-01", "?to=2026-01-01", "?from=&to=",
		"?from=2026-1-1&to=2026-01-02", "?from=2026-01-01&to=2026-02-30",
		"?from=2026-01-02&to=2026-01-01",
		"?from=2025-12-31&to=2027-01-01", // 367 days
		"?from=0001-01-01&to=9999-12-31",
	} {
		t.Run(query, func(t *testing.T) {
			wantResponse(t, a.request(t, token, http.MethodGet, logsPath+query, ""), 422, "invalid_range")
		})
	}
}

func TestInvalidDateInPath(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	for _, date := range []string{"yesterday", "2026-13-01", "0000-01-01", "2026-02-29", "2026-1-1", "20261220", "2026-12-20T00:00:00Z"} {
		for _, method := range []string{http.MethodGet, http.MethodPatch} {
			wantResponse(t, a.request(t, token, method, logsPath+"/"+date, `{"mood":1}`), 404, "not_found")
		}
	}
}

func TestPatchValidation(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	const path = logsPath + "/2026-12-20"
	text := func(field string, length int) string {
		return fmt.Sprintf(`{%q:%q}`, field, strings.Repeat("é", length))
	}
	tags := func(values ...string) string {
		body, err := json.Marshal(map[string][]string{"moodTags": values})
		if err != nil {
			t.Fatal(err)
		}
		return string(body)
	}
	eleven := []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"}

	tests := []struct {
		name, body, code string
		status           int
	}{
		{"malformed", `{"mood":`, "invalid_json", 400},
		{"not an object", `[]`, "invalid_json", 400},
		{"unknown field", `{"userId":"other"}`, "invalid_json", 400},
		{"date in body", `{"date":"2026-12-01"}`, "invalid_json", 400},
		{"wrong case", `{"moodtags":[]}`, "invalid_json", 400},
		{"mood as text", `{"mood":"3"}`, "invalid_json", 400},
		{"fractional mood", `{"mood":3.5}`, "invalid_json", 400},
		{"huge mood", `{"mood":100000}`, "invalid_json", 400},
		{"null tags", `{"moodTags":null}`, "invalid_json", 400},
		{"tags as text", `{"moodTags":"happy"}`, "invalid_json", 400},
		{"null note", `{"note":null}`, "invalid_json", 400},
		{"null gratitude", `{"gratitude":null}`, "invalid_json", 400},
		{"oversize body", fmt.Sprintf(`{"note":%q}`, strings.Repeat("a", 64*1024)), "invalid_json", 400},
		{"mood zero", `{"mood":0}`, "invalid_mood", 422},
		{"mood six", `{"mood":6}`, "invalid_mood", 422},
		{"empty tag", tags(""), "invalid_mood_tags", 422},
		{"blank tag", tags("  "), "invalid_mood_tags", 422},
		{"null tag", `{"moodTags":[null]}`, "invalid_mood_tags", 422},
		{"long tag", tags(strings.Repeat("é", 31)), "invalid_mood_tags", 422},
		{"control in tag", `{"moodTags":["a\u0000b"]}`, "invalid_mood_tags", 422},
		{"eleven tags", tags(eleven...), "invalid_mood_tags", 422},
		{"long note", text("note", 20001), "invalid_note", 422},
		{"NUL in note", `{"note":"a\u0000b"}`, "invalid_note", 422},
		{"long gratitude", text("gratitude", 5001), "invalid_gratitude", 422},
		{"NUL in gratitude", `{"gratitude":"a\u0000b"}`, "invalid_gratitude", 422},
		{"one bad field", `{"mood":3,"note":"kept?","moodTags":[""]}`, "invalid_mood_tags", 422},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantResponse(t, a.request(t, token, http.MethodPatch, path, tt.body), tt.status, tt.code)
		})
	}
	if count := a.rowCount(t); count != 0 {
		t.Fatalf("refused requests stored %d rows", count)
	}

	longTag := strings.Repeat("é", 30)
	got := a.patch(t, token, "2026-12-20", tags("  Happy ", "happy", "HAPPY", longTag, "Été", "été"))
	wantContent(t, got, 0, []string{"Happy", longTag, "Été"}, "", "")
	// Duplicates are removed before the limit is applied.
	got = a.patch(t, token, "2026-12-20", tags(append(eleven[:10:10], "1", "10")...))
	wantContent(t, got, 0, eleven[:10], "", "")

	note, gratitude := strings.Repeat("é", 20000), strings.Repeat("é", 5000)
	a.patch(t, token, "2026-12-20", text("note", 20000))
	a.patch(t, token, "2026-12-20", text("gratitude", 5000))
	wantContent(t, a.patch(t, token, "2026-12-20", `{"mood":1}`), 1, eleven[:10], note, gratitude)
	wantContent(t, a.patch(t, token, "2026-12-20", `{"mood":5}`), 5, eleven[:10], note, gratitude)
}

func TestDayBoundary(t *testing.T) {
	a := newTestApp(t)
	jakarta := a.signIn(t, "owner")
	const path = logsPath + "/2026-12-20"

	// 02:59:59 on 20 December in Jakarta still belongs to the 19th.
	a.now = time.Date(2026, 12, 19, 19, 59, 59, 999_999_999, time.UTC)
	if got := a.today(t, jakarta); got != "2026-12-19" {
		t.Fatalf("today before the boundary = %s", got)
	}
	for _, request := range []struct{ method, body string }{
		{http.MethodGet, ""}, {http.MethodPatch, `{"mood":3}`}, {http.MethodPatch, `{}`},
	} {
		wantResponse(t, a.request(t, jakarta, request.method, path, request.body), 422, "date_in_future")
	}
	a.patch(t, jakarta, "2026-12-19", `{"mood":3}`)
	if count := a.rowCount(t); count != 1 {
		t.Fatalf("row count = %d, want 1", count)
	}

	a.now = time.Date(2026, 12, 19, 20, 0, 0, 0, time.UTC)
	if got := a.today(t, jakarta); got != "2026-12-20" {
		t.Fatalf("today at the boundary = %s", got)
	}
	a.patch(t, jakarta, "2026-12-20", `{"mood":4}`)

	// The same instant is still 19 December for someone in Los Angeles.
	other := a.signIn(t, "other")
	_, err := a.db.Exec(t.Context(), "UPDATE users SET time_zone = 'America/Los_Angeles' WHERE google_id = 'other'")
	if err != nil {
		t.Fatal(err)
	}
	if got := a.today(t, other); got != "2026-12-19" {
		t.Fatalf("today in Los Angeles = %s", got)
	}
	wantResponse(t, a.request(t, other, http.MethodPatch, path, `{"mood":3}`), 422, "date_in_future")
}

func TestUsersAreSeparate(t *testing.T) {
	a := newTestApp(t)
	owner := a.signIn(t, "owner")
	other := a.signIn(t, "other")
	const date = "2026-12-20"
	a.patch(t, owner, date, `{"mood":5,"moodTags":["mine"],"note":"private","gratitude":"secret"}`)
	a.patch(t, owner, "2026-12-19", `{"mood":5}`)

	wantBody(t, a.request(t, other, http.MethodGet, logsPath+"/"+date, ""), emptyBody(date))
	wantBody(t, a.request(t, other, http.MethodGet, todayPath, ""), emptyBody(date))
	if got := a.list(t, other, "2026-12-01", "2026-12-31"); len(got) != 0 {
		t.Fatalf("second user sees %v", got)
	}

	wantContent(t, a.patch(t, other, date, `{"mood":1}`), 1, []string{}, "", "")
	wantContent(t, a.get(t, owner, date), 5, []string{"mine"}, "private", "secret")
	if got := a.list(t, other, "2026-12-01", "2026-12-31"); !slices.Equal(got, []string{date}) {
		t.Fatalf("second user sees %v", got)
	}
	if count := a.rowCount(t); count != 3 {
		t.Fatalf("row count = %d, want 3", count)
	}
}

func TestConcurrentPartialPatches(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	bodies := []string{`{"mood":%d}`, `{"moodTags":["%d"]}`, `{"note":"%d"}`, `{"gratitude":"%d"}`}
	const days = 20
	first := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)

	// Round 1 races to create each row, round 2 to update it.
	for _, round := range []int16{1, 2} {
		for i := range days {
			date := first.AddDate(0, 0, i).Format(time.DateOnly)
			start := make(chan struct{})
			responses := make(chan *httptest.ResponseRecorder, len(bodies))
			for _, body := range bodies {
				go func() {
					<-start
					responses <- a.request(t, token, http.MethodPatch, logsPath+"/"+date, fmt.Sprintf(body, round))
				}()
			}
			close(start)
			for range bodies {
				wantResponse(t, <-responses, http.StatusOK, "")
			}
			value := fmt.Sprint(round)
			wantContent(t, a.get(t, token, date), round, []string{value}, value, value)
		}
	}
	if count := a.rowCount(t); count != days {
		t.Fatalf("row count = %d, want %d", count, days)
	}
}

func TestDailyLogsRequireSession(t *testing.T) {
	a := newTestApp(t)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, logsPath + "?from=2026-12-01&to=2026-12-31"},
		{http.MethodGet, todayPath},
		{http.MethodGet, logsPath + "/2026-12-20"},
		{http.MethodPatch, logsPath + "/2026-12-20"},
	} {
		wantResponse(t, a.request(t, "", route.method, route.path, `{"mood":1}`), 401, "unauthenticated")
	}
	if count := a.rowCount(t); count != 0 {
		t.Fatalf("row count = %d, want 0", count)
	}
}

func TestUnexpectedErrorDoesNotExposeContent(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	_, err := a.db.Exec(t.Context(), "ALTER TABLE daily_logs ADD CHECK (note <> 'private-note-marker')")
	if err != nil {
		t.Fatal(err)
	}
	rec := a.request(t, token, http.MethodPatch, logsPath+"/2026-12-20", `{"note":"private-note-marker"}`)
	wantResponse(t, rec, 500, "internal")
	if logs := a.logs.String(); !strings.Contains(logs, "23514") || strings.Contains(logs, "private-note-marker") {
		t.Fatalf("expected only safe database diagnostics, got: %s", logs)
	}
}

func TestDailyLogRejectsStaleFirstEdit(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	date := a.today(t, token)
	a.patch(t, token, date, `{"note":"Other device","expectedUpdatedAt":null}`)
	stale := a.request(t, token, http.MethodPatch, logsPath+"/"+date, `{"note":"Stale edit","expectedUpdatedAt":null}`)
	wantResponse(t, stale, http.StatusConflict, "stale_edit")
	if got := a.get(t, token, date).Note; got != "Other device" {
		t.Fatalf("stored note = %q", got)
	}
}
