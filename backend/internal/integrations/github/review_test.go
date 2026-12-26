package github

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

const newDay = "2026-12-26T05:00:00Z"

// one makes a repository with a commit today and one on 20 December.
func (a *app) one(id int, name string, private bool, pushed string) {
	a.hub.repo(id, name, private, pushed)
	a.hub.commits[name] = []time.Time{at(a.t, newDay), at(a.t, "2026-12-20T05:00:00Z")}
}

func TestRepoThatTurnsPrivateLeavesTheTimeline(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.one(1, "octocat/app", false, newDay)
	a.connect()
	a.sync()
	both := []string{"2026-12-26 octocat/app 1", "2026-12-20 octocat/app 1"}
	a.wantTimeline("public", both...)

	// Nothing was pushed, only the visibility changed.
	a.one(1, "octocat/app", true, newDay)
	told := a.told
	a.sync()
	a.wantTimeline("private")
	a.want(200, "GET", reposPath, "", `"inTimeline":false`)
	if a.told != told+1 {
		t.Error("the open pages were not told")
	}
	a.hub.commits["octocat/app"] = append([]time.Time{at(t, "2026-12-26T06:00:00Z")}, a.hub.commits["octocat/app"]...)
	a.hub.repo(1, "octocat/app", false, newDay)
	a.sync()
	a.wantTimeline("public again", "2026-12-26 octocat/app 2", "2026-12-20 octocat/app 1")

	// What the user chose stays, whatever GitHub says.
	a.want(200, "PATCH", reposPath+"/"+a.repoID("octocat/app"), `{"inTimeline":true}`)
	a.hub.repo(1, "octocat/app", true, newDay)
	a.sync()
	a.wantTimeline("chosen", "2026-12-26 octocat/app 2", "2026-12-20 octocat/app 1")
}

func TestRenamedRepo(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.one(1, "octocat/secret-client", false, newDay)
	a.connect()
	a.sync()
	a.one(1, "octocat/demo", false, newDay)
	a.sync()
	a.wantTimeline("renamed", "2026-12-26 octocat/demo 1", "2026-12-20 octocat/demo 1")
}

func TestForksStayOutUntilChosen(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.one(1, "octocat/app", false, newDay)
	a.one(2, "octocat/fork", false, newDay)
	a.hub.repos[1]["fork"] = true
	a.connect()
	a.sync()
	a.wantTimeline("default", "2026-12-26 octocat/app 1", "2026-12-20 octocat/app 1")
	a.want(200, "PATCH", reposPath+"/"+a.repoID("octocat/fork"), `{"inTimeline":true}`, `"fork":true`)
	a.sync()
	if body := a.want(200, "GET", "/api/timeline", ""); strings.Count(body, "octocat/fork") != 2 {
		t.Errorf("timeline = %s", body)
	}
}

// The trouble of one repository is not that of the others.
func TestRefusedRepoDoesNotStopTheOthers(t *testing.T) {
	t.Parallel()
	for _, status := range []int{403, 404, 451, 422, 301, 500, 502} {
		a := newApp(t)
		a.one(1, "octocat/bad", true, "2026-12-26T07:00:00Z")
		a.one(2, "octocat/good", false, "2026-12-26T06:00:00Z")
		const path = "/repos/octocat/bad/commits"
		a.hub.answers[path] = func() *http.Response { return reply(status, map[string]string{"message": "secret-name"}) }
		a.connect()
		a.sync()
		a.want(200, "PATCH", reposPath+"/"+a.repoID("octocat/bad"), `{"inTimeline":true}`)
		a.sync()
		good := []string{"2026-12-26 octocat/good 1", "2026-12-20 octocat/good 1"}
		a.wantTimeline("first", good...)
		refused := status == 403 || status == 404
		if refused {
			a.want(200, "GET", "/api/integrations", "", `"reason":"missing_permission"`)
			a.want(200, "GET", reposPath, "", `"commitsRefused":true`)
		} else {
			a.want(200, "GET", "/api/integrations", "", `"status":"connected"`)
		}

		// The good one goes on every hour, and the bad one is left alone for a while.
		a.hub.commits["octocat/good"] = append([]time.Time{at(t, "2026-12-26T06:30:00Z")}, a.hub.commits["octocat/good"]...)
		a.hub.repo(2, "octocat/good", false, "2026-12-26T06:30:00Z")
		a.sync()
		a.wantTimeline("next hour", "2026-12-26 octocat/good 2", "2026-12-20 octocat/good 1")
		if refused && slices.Contains(a.hub.requests, path) {
			t.Errorf("%d: asked again within a day", status)
		}
		if refused {
			a.want(200, "GET", "/api/integrations", "", `"reason":"missing_permission"`)
		}

		// It is not lost.
		delete(a.hub.answers, path)
		a.clock = a.clock.Add(24 * time.Hour)
		a.sync()
		if body := a.want(200, "GET", "/api/timeline", ""); !strings.Contains(body, "octocat/bad") {
			t.Errorf("%d: a day later the timeline is %s", status, body)
		}
		a.want(200, "GET", "/api/integrations", "", `"status":"connected","reason":null`)
		if strings.Contains(a.log.String(), "secret-name") || strings.Contains(a.log.String(), "octocat") {
			t.Errorf("the log tells too much: %s", a.log)
		}
	}
}

func TestLeavingOutTheRefusedRepoRepairsTheConnection(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.one(1, "octocat/bad", true, newDay)
	a.hub.answers["/repos/octocat/bad/commits"] = func() *http.Response { return reply(403, nil) }
	a.connect()
	a.sync()
	path := reposPath + "/" + a.repoID("octocat/bad")
	a.want(200, "PATCH", path, `{"inTimeline":true}`)
	a.sync()
	a.want(200, "GET", "/api/integrations", "", `"reason":"missing_permission"`)
	a.want(200, "PATCH", path, `{"inTimeline":false}`, `"commitsRefused":false`)
	a.clock = a.clock.Add(time.Minute)
	if err := a.job(t.Context()); err != nil {
		t.Error(err)
	}
	a.want(200, "GET", "/api/integrations", "", `"status":"connected","reason":null`)
}

func TestNewTimeZoneIsCountedAgain(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.repo(1, "octocat/app", false, newDay)
	// 02:30 on the 26th in Jakarta, so still the 25th. In Tokyo it is 04:30.
	a.hub.commits["octocat/app"] = []time.Time{at(t, "2026-12-25T19:30:00Z")}
	a.connect()
	a.sync()
	a.wantTimeline("Jakarta", "2026-12-25 octocat/app 1")
	a.exec("UPDATE users SET time_zone = 'Asia/Tokyo'")
	a.sync()
	a.wantTimeline("Tokyo", "2026-12-26 octocat/app 1")
}

func TestLongListTellsPagesOnlyOfChanges(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.pageSize = 1
	a.hub.repo(1, "octocat/a", false, "2026-01-01T00:00:00Z")
	a.hub.repo(2, "octocat/b", false, "2026-01-01T00:00:00Z")
	a.connect()
	a.sync()
	told := a.told
	a.sync()
	if told != 1 || a.told != told {
		t.Errorf("told %d times, then %d, want once", told, a.told)
	}
}

// A sync holds the connection and then takes a repository. A choice must not do it the
// other way round, or the database gives up one of the two.
func TestChoiceDuringASync(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.one(1, "octocat/bad", true, newDay)
	a.hub.answers["/repos/octocat/bad/commits"] = func() *http.Response { return reply(403, nil) }
	a.connect()
	a.sync()
	id := a.repoID("octocat/bad")
	a.want(200, "PATCH", reposPath+"/"+id, `{"inTimeline":true}`)
	a.sync()

	sync, err := a.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sync.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := sync.Exec(t.Context(), "SELECT 1 FROM integrations FOR NO KEY UPDATE"); err != nil {
		t.Fatal(err)
	}
	chosen := make(chan int, 1)
	go func() {
		code, _ := a.request(a.session, "PATCH", reposPath+"/"+id, `{"inTimeline":false}`)
		chosen <- code
	}()
	// Leaves the choice the time to take what it takes first.
	time.Sleep(500 * time.Millisecond)
	if _, err := sync.Exec(t.Context(), "SELECT 1 FROM github_repos FOR UPDATE"); err != nil {
		t.Errorf("the sync: %v", err)
	}
	if err := sync.Rollback(t.Context()); err != nil {
		t.Error(err)
	}
	if code := <-chosen; code != 200 {
		t.Errorf("the choice = %d", code)
	}
}

// After several wrong tokens GitHub refuses even /user with 403. A day of that is
// something that the user should see.
func TestLastingRefusalOfTheAccountIsShown(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.connect()
	a.hub.answers["/user"] = func() *http.Response { return reply(403, nil) }
	a.sync()
	a.want(200, "GET", "/api/integrations", "", `"status":"connected"`)
	if !strings.Contains(a.log.String(), "limits the requests") {
		t.Errorf("log = %s", a.log)
	}
	a.clock = a.clock.Add(24 * time.Hour)
	a.sync()
	a.want(200, "GET", "/api/integrations", "", `"status":"needs_reconnect","reason":"service_blocked"`)
}
