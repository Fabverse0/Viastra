package main

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// docsConnectedServices answers in place of GitHub and WakaTime. The token decides how.
// It returns nil for every other host.
func docsConnectedServices(r *http.Request) *http.Response {
	answer := func(status int, body any) *http.Response {
		raw, _ := json.Marshal(body)
		return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(raw)))}
	}
	now := time.Now().UTC()
	if r.URL.Host != "api.github.com" && r.URL.Host != "api.wakatime.com" {
		return nil
	}
	token := r.Header.Get("Authorization")
	switch {
	case strings.Contains(token, "refused"):
		return answer(http.StatusUnauthorized, nil)
	case strings.Contains(token, "forbidden"):
		return answer(http.StatusForbidden, nil)
	case strings.Contains(token, "down"):
		return answer(http.StatusBadGateway, nil)
	}
	repo := func(id int, name string, language, pushedAt any) map[string]any {
		return map[string]any{"id": id, "full_name": name, "language": language, "pushed_at": pushedAt}
	}
	switch path := r.URL.Path; {
	case path == "/user":
		return answer(http.StatusOK, map[string]string{"login": "octocat"})
	case path == "/user/repos" && strings.Contains(token, "second"):
		return answer(http.StatusOK, []any{repo(1, "octocat/app", "Go", now)})
	case path == "/user/repos":
		return answer(http.StatusOK, []any{repo(1, "octocat/app", "Go", now), repo(2, "octocat/empty", nil, nil)})
	case strings.HasSuffix(path, "/commits"):
		return answer(http.StatusOK, []any{map[string]any{"sha": "a", "commit": map[string]any{"author": map[string]any{"date": now}}}})
	default:
		return answer(http.StatusOK, map[string]any{"data": []any{map[string]any{
			"project": "viastra", "time": float64(now.Add(-time.Hour).Unix()), "duration": 1800.0,
		}}})
	}
}

// docsServices covers GitHub and WakaTime, whose events the timeline shows later.
func docsServices(t *testing.T, p docsPerson, pool *pgxpool.Pool, days docsDays) {
	const base = "/api/integrations"
	token := func(name string) string { return `{"token":"` + name + `"}` }
	runJobs := func() {
		t.Helper()
		if _, err := pool.Exec(t.Context(), "UPDATE integrations SET next_sync_at = now() - interval '1 hour' WHERE provider IN ('github', 'wakatime')"); err != nil {
			t.Fatal(err)
		}
		p.send(t, docsCall{method: "POST", path: "/api/internal/jobs/run", header: http.Header{"Authorization": {"Bearer " + docsJobsToken}}})
	}
	p.refused(t, 422, "invalid_token", "POST", base+"/github/connect", token("x"))
	p.refused(t, 422, "classic_token", "POST", base+"/github/connect", token("ghp_0123456789"))
	p.refused(t, 422, "token_refused", "POST", base+"/github/connect", token("github_pat_refused1234"))
	p.refused(t, 503, "service_unavailable", "POST", base+"/github/connect", token("github_pat_down1234567"))
	p.ok(t, "POST", base+"/github/connect", token("github_pat_first123456"))
	p.refused(t, 422, "invalid_token", "POST", base+"/wakatime/connect", token("x"))
	p.refused(t, 422, "api_key_not_supported", "POST", base+"/wakatime/connect", token("waka_"+docsNoSuchID))
	p.refused(t, 422, "token_refused", "POST", base+"/wakatime/connect", token("waka_tok_refused"))
	p.refused(t, 422, "missing_permission", "POST", base+"/wakatime/connect", token("waka_tok_forbidden"))
	p.refused(t, 503, "service_unavailable", "POST", base+"/wakatime/connect", token("waka_tok_down1"))
	p.ok(t, "POST", base+"/wakatime/connect", token("waka_tok_first"))
	runJobs()
	p.ok(t, "POST", base+"/github/connect", token("github_pat_second12345"))
	runJobs()

	repos := p.ok(t, "GET", base+"/github/repos", "")["repos"].([]any)
	if len(repos) != 2 {
		t.Fatalf("repositories = %v", repos)
	}
	repo := base + "/github/repos/" + repos[0].(map[string]any)["id"].(string)
	p.ok(t, "PATCH", repo, `{"portfolioCandidate":true,"inTimeline":true}`)
	p.ok(t, "PATCH", repo, `{}`)
	total := p.ok(t, "GET", base+"/wakatime/coding-time?from="+days.at(-7)+"&to="+days.at(0), "")["totalSeconds"].(float64)
	if total != 1800 {
		t.Errorf("coding time = %v seconds, want 1800", total)
	}
	p.refused(t, 422, "invalid_range", "GET", base+"/wakatime/coding-time?from="+days.at(0)+"&to="+days.at(-1), "")

	if _, err := pool.Exec(t.Context(), "UPDATE integrations SET refused_at = now(), refused_reason = 'token_refused' WHERE provider = 'github'"); err != nil {
		t.Fatal(err)
	}
	p.ok(t, "GET", base, "")

	cfg := docsConfig(t)
	cfg.IntegrationKeys = nil
	off := docsPerson{&docsApp{router: docsRouterWith(t.Context(), t, pool, cfg), doc: p.doc, coverage: p.coverage}, p.session}
	off.refused(t, 503, "integrations_unavailable", "POST", base+"/github/connect", token("github_pat_first123456"))
	off.refused(t, 503, "integrations_unavailable", "POST", base+"/wakatime/connect", token("waka_tok_first"))
}
