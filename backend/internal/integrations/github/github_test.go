package github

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
	"strconv"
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

const testToken = "github_pat_madeUpForTests1234567890" //nolint:gosec // Made up.

// fakeGitHub answers like api.github.com for one account.
type fakeGitHub struct {
	t     *testing.T
	login string
	repos []map[string]any
	// commits holds the author dates per repository, newest first.
	commits map[string][]time.Time
	// answers replaces the answer of a path.
	answers  map[string]func() *http.Response
	requests []string
	pageSize int
	during   func(path string)
}

func reply(status int, body any, header ...string) *http.Response {
	raw, _ := json.Marshal(body)
	res := &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(raw))}
	for pair := range slices.Chunk(header, 2) {
		res.Header.Set(pair[0], pair[1])
	}
	return res
}

func (f *fakeGitHub) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Scheme != "https" || r.URL.Host != "api.github.com" || r.Header.Get("X-GitHub-Api-Version") != apiVersion {
		f.t.Errorf("request to %s with %v", r.URL, r.Header)
	}
	if r.Header.Get("Authorization") != "Bearer "+testToken {
		return reply(http.StatusUnauthorized, map[string]string{"message": "Bad credentials"}), nil
	}
	f.requests = append(f.requests, r.URL.Path)
	if f.during != nil {
		f.during(r.URL.Path)
	}
	if err := r.Context().Err(); err != nil {
		return nil, err
	}
	if answer := f.answers[r.URL.Path]; answer != nil {
		return answer(), nil
	}
	switch path := r.URL.Path; {
	case path == "/user":
		return reply(200, map[string]any{"login": f.login, "id": 1}), nil
	case path == "/user/repos":
		raw, _ := json.Marshal(f.repos)
		etag := fmt.Sprintf(`W/"%x"`, raw)
		if r.Header.Get("If-None-Match") == etag {
			return reply(http.StatusNotModified, nil), nil
		}
		return page(r, f.repos, f.pageSize, "Etag", etag), nil
	case strings.HasPrefix(path, "/repos/"):
		name := strings.TrimSuffix(strings.TrimPrefix(path, "/repos/"), "/commits")
		since, err := time.Parse(time.RFC3339, r.URL.Query().Get("since"))
		if err != nil || r.URL.Query().Get("author") != f.login {
			f.t.Errorf("query = %v", r.URL.Query())
		}
		commits := []map[string]any{}
		for i, at := range f.commits[name] {
			if !at.Before(since) {
				commits = append(commits, map[string]any{"sha": strconv.Itoa(i), "commit": map[string]any{"author": map[string]any{"date": at}, "message": "private words"}})
			}
		}
		return page(r, commits, f.pageSize), nil
	}
	f.t.Errorf("unexpected request to %s", r.URL)
	return reply(404, nil), nil
}

func page(r *http.Request, items []map[string]any, size int, header ...string) *http.Response {
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	n = max(n, 1)
	from := min((n-1)*size, len(items))
	to := min(from+size, len(items))
	if to < len(items) {
		next := *r.URL
		query := next.Query()
		query.Set("page", strconv.Itoa(n+1))
		next.RawQuery = query.Encode()
		header = append(header, "Link", "<"+next.String()+`>; rel="next"`)
	}
	return reply(200, items[from:to], header...)
}

func (f *fakeGitHub) repo(id int, name string, private bool, pushed string) {
	repo := map[string]any{
		"id": id, "full_name": name, "private": private, "pushed_at": pushed, "language": "Go",
		"description": "About\u0000 " + name + "\n", "html_url": "javascript:alert(1)",
	}
	f.repos = slices.DeleteFunc(f.repos, func(r map[string]any) bool { return r["id"] == id })
	f.repos = append(f.repos, repo)
}

type app struct {
	t       *testing.T
	db      *pgxpool.Pool
	auth    *auth.Service
	router  http.Handler
	hub     *fakeGitHub
	service *Service
	job     func(context.Context) error
	clock   time.Time
	log     *bytes.Buffer
	told    int
	session string
	user    pgtype.UUID
}

func at(t *testing.T, raw string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

// newApp has an owner in Jakarta (UTC+7), whose day changes at 20:00 UTC. The clock
// stands in the afternoon of 26 December 2026 there.
func newApp(t *testing.T) *app {
	t.Helper()
	db := dbtest.New(t)
	a := &app{t: t, db: db, clock: at(t, "2026-12-26T08:00:00Z"), log: &bytes.Buffer{}}
	a.hub = &fakeGitHub{t: t, login: "octocat", commits: map[string][]time.Time{}, answers: map[string]func() *http.Response{}, pageSize: 100}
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
	a.service = NewService(db, integrationService, a.hub, now, func(pgtype.UUID) { a.told++ }, logger)
	NewHandler(a.service, logger).Register(router, guard)
	timeline.NewHandler(timeline.NewService(db, nil), logger).Register(router, guard, func(ctx context.Context) (pgtype.UUID, string) {
		user := auth.CurrentUser(ctx)
		return user.ID, user.TimeZone
	})
	a.job = integrations.NewSyncer(integrationService, a.auth.Users, now, logger).Job(a.service.Source())
	a.router = router
	a.session, a.user = a.signIn("owner")
	return a
}

func (a *app) signIn(name string) (string, pgtype.UUID) {
	a.t.Helper()
	session, err := a.auth.SignIn(a.t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		a.t.Fatal(err)
	}
	user, _, err := a.auth.Authenticate(a.t.Context(), session)
	if err != nil {
		a.t.Fatal(err)
	}
	return session, user.ID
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
	a.want(200, "POST", "/api/integrations/github/connect", `{"token":" `+testToken+` "}`, `"account":"octocat"`, `"status":"connected"`)
	a.exec("UPDATE integrations SET next_sync_at = $1", a.clock)
}

func (a *app) exec(query string, args ...any) {
	a.t.Helper()
	if _, err := a.db.Exec(a.t.Context(), query, args...); err != nil {
		a.t.Fatalf("%s: %v", query, err)
	}
}

func (a *app) count(query string, args ...any) int {
	a.t.Helper()
	var n int
	if err := a.db.QueryRow(a.t.Context(), query, args...).Scan(&n); err != nil {
		a.t.Fatal(err)
	}
	return n
}

// sync makes the connection due and runs the job. It returns how many requests it took.
func (a *app) sync() int {
	a.t.Helper()
	a.clock = a.clock.Add(time.Hour)
	a.hub.requests = nil
	if err := a.job(a.t.Context()); err != nil {
		a.t.Errorf("job: %v", err)
	}
	return len(a.hub.requests)
}

// wantTimeline compares "day repository commits" with the timeline, newest first.
func (a *app) wantTimeline(when string, want ...string) {
	a.t.Helper()
	var page struct {
		Items []struct {
			Type, Source, Day, EntityType, EntityDate, Title string
			Commits                                          int
		}
	}
	if err := json.Unmarshal([]byte(a.want(200, "GET", "/api/timeline?limit=100", "")), &page); err != nil {
		a.t.Fatal(err)
	}
	got := []string{}
	for _, item := range page.Items {
		if item.Type != "commits.recorded" || item.Source != "github" || item.EntityType != "github_repo" || item.EntityDate != item.Day {
			a.t.Errorf("%s: item = %+v", when, item)
		}
		got = append(got, fmt.Sprintf("%s %s %d", item.Day, item.Title, item.Commits))
	}
	if !slices.Equal(got, want) {
		a.t.Errorf("%s: timeline = %q, want %q", when, got, want)
	}
}

func (a *app) repoID(name string) string {
	a.t.Helper()
	var id string
	if err := a.db.QueryRow(a.t.Context(), "SELECT id::text FROM github_repos WHERE full_name = $1 AND user_id = $2", name, a.user).Scan(&id); err != nil {
		a.t.Fatal(err)
	}
	return id
}

const reposPath = "/api/integrations/github/repos"

func TestCommitsPerDayFollowTheBorder(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.repo(1, "octocat/app", false, "2026-12-26T08:00:00Z")
	a.hub.commits["octocat/app"] = []time.Time{
		at(t, "2027-01-20T00:00:00Z"),      // A clock that is ahead.
		at(t, "2026-12-26T07:00:00Z"),      // The 26th, 14:00.
		at(t, "2026-12-25T20:00:00Z"),      // The 26th, 03:00.
		at(t, "2026-12-25T19:59:59Z"),      // Still the 25th, 02:59.
		at(t, "2026-12-25T05:00:00+07:00"), // The 25th.
		at(t, "2026-11-25T20:00:00Z"),      // The first moment of the first counted day.
		at(t, "2026-11-25T19:59:59Z"),      // Too old.
	}
	a.connect()
	a.sync()
	want := []string{"2026-12-26 octocat/app 2", "2026-12-25 octocat/app 2", "2026-11-26 octocat/app 1"}
	a.wantTimeline("first", want...)
	events := a.count("SELECT count(*) FROM timeline_events")
	if events != 3 || a.told != 1 {
		t.Errorf("%d events, told %d times, want 3 and once", events, a.told)
	}
	// The same again, also when everything is counted again, adds nothing.
	if n := a.sync(); n != 2 {
		t.Errorf("%d requests without a push, want 2: %q", n, a.hub.requests)
	}
	a.exec("UPDATE github_repos SET counted_pushed_at = NULL")
	a.sync()
	a.wantTimeline("again", want...)
	if n := a.count("SELECT count(*) FROM timeline_events"); n != events || a.told != 1 {
		t.Errorf("%d events after repeating, told %d times", n, a.told)
	}

	// The day goes on, a branch from yesterday is merged, and history is rewritten.
	a.hub.commits["octocat/app"] = []time.Time{
		at(t, "2026-12-26T09:00:00Z"), at(t, "2026-12-26T07:00:00Z"), at(t, "2026-12-25T20:00:00Z"),
		at(t, "2026-12-25T19:59:59Z"), at(t, "2026-12-25T05:00:00Z"), at(t, "2026-12-25T04:00:00Z"),
	}
	a.hub.repo(1, "octocat/app", false, "2026-12-26T09:00:00Z")
	a.sync()
	a.wantTimeline("later", "2026-12-26 octocat/app 3", "2026-12-25 octocat/app 3")
	if n := a.count("SELECT count(*) FROM timeline_events"); n != events+3 {
		t.Errorf("%d events, want one more for each changed day", n)
	}
	if strings.Contains(a.log.String(), "octocat") || strings.Contains(a.log.String(), "github_pat") {
		t.Errorf("the log tells too much: %s", a.log)
	}
}

func TestPrivateReposStayOutUntilChosen(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.repo(1, "octocat/open", false, "2026-12-26T05:00:00Z")
	a.hub.repo(2, "octocat/diary", true, "2026-12-26T06:00:00Z")
	a.hub.commits["octocat/open"] = []time.Time{at(t, "2026-12-26T05:00:00Z")}
	a.hub.commits["octocat/diary"] = []time.Time{at(t, "2026-12-26T06:00:00Z"), at(t, "2026-12-20T06:00:00Z")}
	a.connect()
	a.sync()
	if slices.Contains(a.hub.requests, "/repos/octocat/diary/commits") {
		t.Error("asked for the commits of a private repository without permission")
	}
	a.wantTimeline("default", "2026-12-26 octocat/open 1")
	list := a.want(200, "GET", reposPath, "", `"name":"octocat/diary","description":"About  octocat/diary","language":"Go","url":"https://github.com/octocat/diary","private":true,"pushedAt":"2026-12-26T06:00:00Z","portfolioCandidate":false,"inTimeline":false,"missingSince":null`)
	if strings.Contains(list, "javascript") {
		t.Errorf("list = %s", list)
	}

	diary := reposPath + "/" + a.repoID("octocat/diary")
	a.want(200, "PATCH", diary, `{"inTimeline":true}`, `"inTimeline":true`, `"portfolioCandidate":false`)
	a.sync()
	all := []string{"2026-12-26 octocat/diary 1", "2026-12-26 octocat/open 1", "2026-12-20 octocat/diary 1"}
	a.wantTimeline("chosen", all...)
	a.want(200, "PATCH", diary, `{"portfolioCandidate":true}`, `"inTimeline":true`, `"portfolioCandidate":true`)
	a.wantTimeline("candidate", all...)

	a.want(200, "PATCH", diary, `{"inTimeline":false}`, `"inTimeline":false`, `"portfolioCandidate":true`)
	a.wantTimeline("left out", "2026-12-26 octocat/open 1")
	a.hub.repo(2, "octocat/diary", true, "2026-12-26T07:00:00Z")
	a.sync()
	a.wantTimeline("left out after a push", "2026-12-26 octocat/open 1")
	a.want(200, "PATCH", diary, `{"inTimeline":true}`)
	a.wantTimeline("back at once", all...)

	// A public repository that becomes private is no longer read, and can still be hidden.
	a.hub.repo(1, "octocat/open", true, "2026-12-26T09:00:00Z")
	a.sync()
	a.want(200, "PATCH", reposPath+"/"+a.repoID("octocat/open"), `{"inTimeline":false}`)
	a.wantTimeline("hidden", "2026-12-26 octocat/diary 1", "2026-12-20 octocat/diary 1")
	a.want(200, "PATCH", diary, `{}`, `"inTimeline":true`)
}

func TestReposOfOthersAreOutOfReach(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.repo(1, "octocat/app", false, "2026-12-26T05:00:00Z")
	a.connect()
	a.sync()
	other, _ := a.signIn("other")
	path := reposPath + "/" + a.repoID("octocat/app")
	if code, body := a.request(other, "GET", reposPath, ""); code != 200 || body != `{"repos":[]}` {
		t.Errorf("list of another user = %d %s", code, body)
	}
	if code, body := a.request(other, "PATCH", path, `{"inTimeline":false}`); code != 404 || body != `{"error":"not_found"}` {
		t.Errorf("change by another user = %d %s", code, body)
	}
	a.want(404, "PATCH", reposPath+"/x", `{}`)
	a.want(400, "PATCH", path, `{"inTimeline":null}`, "invalid_json")
	a.want(400, "PATCH", path, `{"name":"x"}`, "invalid_json")
	for _, call := range [][2]string{{"GET", reposPath}, {"PATCH", path}, {"POST", "/api/integrations/github/connect"}} {
		if code, _ := a.request("", call[0], call[1], "{}"); code != 401 {
			t.Errorf("%s %s without a session = %d", call[0], call[1], code)
		}
	}
}

func TestConnect(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	const path = "/api/integrations/github/connect"
	send := func(status int, token, code string) {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"token": token})
		a.want(status, "POST", path, string(body), `{"error":"`+code+`"}`)
	}
	send(422, "", "invalid_token")
	send(422, "github_pat_with\r\nHeader: x", "invalid_token")
	send(422, "ghp_abcdefghijklmnopqrstuvwxyz0123456789", "classic_token")
	send(422, strings.Repeat("a1", 20), "classic_token")
	if len(a.hub.requests) != 0 {
		t.Errorf("a token that cannot work was sent: %q", a.hub.requests)
	}
	send(422, "github_pat_somebodyElse123456", "token_refused")
	for _, tt := range []struct {
		answer  int
		message string
		status  int
		code    string
	}{
		{502, "", 503, "service_unavailable"},
		{403, "You have exceeded a secondary rate limit.", 503, "service_unavailable"},
		{403, "", 503, "service_unavailable"},
		{301, "", 500, "internal"},
	} {
		a.hub.answers["/user"] = func() *http.Response {
			return reply(tt.answer, map[string]string{"message": tt.message}, "Location", "https://evil.example/")
		}
		send(tt.status, testToken, tt.code)
	}
	if n := a.count("SELECT count(*) FROM integrations"); n != 0 {
		t.Errorf("%d connections after failures", n)
	}
	delete(a.hub.answers, "/user")
	a.connect()
	if strings.Contains(a.log.String()+a.want(200, "GET", "/api/integrations", ""), "github_pat") {
		t.Error("the token shows up")
	}
}

func TestRefusalAndLimits(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.repo(1, "octocat/app", false, "2026-12-26T05:00:00Z")
	a.hub.commits["octocat/app"] = []time.Time{at(t, "2026-12-26T05:00:00Z")}
	a.connect()
	const commits = "/repos/octocat/app/commits"

	// A limit stops the requests until the time that GitHub names.
	reset := a.clock.Add(4 * time.Hour)
	a.hub.answers[commits] = func() *http.Response {
		return reply(403, nil, "X-RateLimit-Remaining", "0", "X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
	}
	a.sync()
	if n := a.sync(); n != 0 {
		t.Errorf("%d requests while limited", n)
	}
	a.want(200, "GET", "/api/integrations", "", `"status":"connected"`)
	a.clock = reset

	// The token may list repositories, but not read them.
	a.hub.answers[commits] = func() *http.Response {
		return reply(403, map[string]string{"message": "Resource not accessible by personal access token"}, "X-RateLimit-Remaining", "4000")
	}
	a.sync()
	a.want(200, "GET", "/api/integrations", "", `"status":"needs_reconnect","reason":"missing_permission"`)
	if n := a.sync(); n != 0 {
		t.Errorf("%d requests with a refused token", n)
	}
	delete(a.hub.answers, commits)
	a.connect()
	a.want(200, "GET", "/api/integrations", "", `"status":"connected","reason":null`)
	a.sync()
	a.wantTimeline("connected again", "2026-12-26 octocat/app 1")

	a.hub.answers["/user"] = func() *http.Response { return reply(401, nil) }
	a.sync()
	a.want(200, "GET", "/api/integrations", "", `"status":"needs_reconnect","reason":"token_refused"`)
	a.wantTimeline("refused", "2026-12-26 octocat/app 1")
}

func TestCutOffRunGoesOn(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for i := range 3 {
		name := fmt.Sprintf("octocat/app%d", i)
		a.hub.repo(i+1, name, false, fmt.Sprintf("2026-12-26T0%d:00:00Z", 6-i))
		a.hub.commits[name] = []time.Time{at(t, fmt.Sprintf("2026-12-26T0%d:00:00Z", 6-i))}
	}
	a.connect()
	ctx, cancel := context.WithCancel(t.Context())
	a.hub.during = func(path string) {
		if path == "/repos/octocat/app1/commits" {
			cancel()
		}
	}
	a.clock = a.clock.Add(time.Hour)
	_ = a.job(ctx)
	a.wantTimeline("cut off", "2026-12-26 octocat/app0 1")
	a.hub.during = nil
	a.sync()
	if slices.Contains(a.hub.requests, "/repos/octocat/app0/commits") {
		t.Error("the finished repository was read again")
	}
	a.wantTimeline("next run", "2026-12-26 octocat/app0 1", "2026-12-26 octocat/app1 1", "2026-12-26 octocat/app2 1")
}

func TestNewsAfterDisconnectingIsDropped(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.repo(1, "octocat/app", false, "2026-12-26T05:00:00Z")
	a.hub.commits["octocat/app"] = []time.Time{at(t, "2026-12-26T05:00:00Z")}
	a.connect()
	a.hub.during = func(path string) {
		if strings.HasSuffix(path, "/commits") {
			a.want(204, "POST", "/api/integrations/github/disconnect", "")
		}
	}
	a.sync()
	a.wantTimeline("disconnected")
	a.hub.during = func(path string) {
		if strings.HasSuffix(path, "/commits") {
			a.want(200, "PATCH", reposPath+"/"+a.repoID("octocat/app"), `{"inTimeline":false}`)
		}
	}
	a.connect()
	a.sync()
	a.wantTimeline("left out meanwhile")
}

func TestListOfRepos(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.pageSize = 2
	for i := range 5 {
		a.hub.repo(i+1, fmt.Sprintf("octocat/app%d", i), false, "2026-01-01T00:00:00Z")
	}
	a.hub.repo(9, "octocat/../../evil", false, "2026-01-01T00:00:00Z")
	a.connect()
	// The account and three pages. An old push needs no request for commits.
	if n := a.sync(); n != 4 {
		t.Errorf("requests = %q", a.hub.requests)
	}
	if n := a.count("SELECT count(*) FROM github_repos WHERE counted_pushed_at = pushed_at"); n != 5 {
		t.Errorf("%d repositories, want 5", n)
	}
	id := a.repoID("octocat/app0")
	a.want(200, "PATCH", reposPath+"/"+id, `{"portfolioCandidate":true}`)

	// One is renamed, one is gone, and later it is back.
	a.hub.repos = a.hub.repos[:4]
	a.hub.repo(1, "octocat/renamed", false, "2026-01-01T00:00:00Z")
	gone := a.hub.repos[0]
	a.hub.repos = a.hub.repos[1:]
	a.sync()
	if a.repoID("octocat/renamed") != id || a.count("SELECT count(*) FROM github_repos WHERE missing_since IS NOT NULL") != 2 {
		t.Errorf("list = %s", a.want(200, "GET", reposPath, ""))
	}
	a.want(200, "GET", reposPath, "", `"name":"octocat/renamed"`, `"portfolioCandidate":true`)
	a.hub.repos = append(a.hub.repos, gone)
	a.sync()
	if n := a.count("SELECT count(*) FROM github_repos WHERE missing_since IS NOT NULL"); n != 1 {
		t.Errorf("%d are missing, want 1", n)
	}

	// The address of the next page must not lead elsewhere.
	a.hub.answers["/user/repos"] = func() *http.Response {
		return reply(200, []any{}, "Link", `<https://evil.example/>; rel="next"`)
	}
	a.clock = a.clock.Add(time.Hour)
	if err := a.job(t.Context()); err == nil || strings.Contains(err.Error(), "evil") {
		t.Errorf("error = %v", err)
	}
	if n := a.count("SELECT count(*) FROM github_repos WHERE missing_since IS NOT NULL"); n != 1 {
		t.Error("a failed list hid repositories")
	}
}

func TestStrangeAnswersOfOneRepo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	for i, name := range []string{"octocat/broken", "octocat/empty", "octocat/fine"} {
		a.hub.repo(i+1, name, false, fmt.Sprintf("2026-12-26T0%d:00:00Z", 7-i))
	}
	a.hub.commits["octocat/fine"] = []time.Time{at(t, "2026-12-26T05:00:00Z")}
	a.hub.answers["/repos/octocat/broken/commits"] = func() *http.Response { return reply(200, map[string]string{"x": "secret"}) }
	a.hub.answers["/repos/octocat/empty/commits"] = func() *http.Response { return reply(409, nil) }
	a.connect()
	a.clock = a.clock.Add(time.Hour)
	if err := a.job(t.Context()); err == nil || strings.Contains(err.Error(), "octocat") || strings.Contains(err.Error(), "secret") {
		t.Errorf("error = %v, want one without names", err)
	}
	a.wantTimeline("the others", "2026-12-26 octocat/fine 1")
	a.sync() // Not reported again before the next push.
}

func TestTooManyCommitsNeverLowerANumber(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.pageSize = 1
	a.hub.repo(1, "octocat/app", false, "2026-12-26T05:00:00Z")
	yesterday := []time.Time{at(t, "2026-12-25T05:00:00Z"), at(t, "2026-12-25T04:00:00Z")}
	a.hub.commits["octocat/app"] = yesterday
	a.connect()
	a.sync()
	var today []time.Time
	for i := range maxPages - 1 {
		today = append(today, at(t, "2026-12-26T06:00:00Z").Add(-time.Duration(i)*time.Minute))
	}
	a.hub.commits["octocat/app"] = append(today, yesterday...)
	a.hub.repo(1, "octocat/app", false, "2026-12-26T06:00:00Z")
	a.sync()
	a.wantTimeline("only the newest were read", "2026-12-26 octocat/app 9", "2026-12-25 octocat/app 2")
}
