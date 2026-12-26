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
	if rest, ok := strings.CutPrefix(r.URL.Path, "/repos/octocat/vault"); ok {
		return docsVault(r.Method, rest, token, answer)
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

// docsVault is the repository that Obsidian pulls. Its folder is empty.
func docsVault(method, path, token string, answer func(int, any) *http.Response) *http.Response {
	sha := map[string]string{"sha": strings.Repeat("a", 40)}
	switch {
	case path == "-gone":
		return answer(http.StatusNotFound, nil)
	case path == "":
		return answer(http.StatusOK, map[string]any{"full_name": "octocat/vault", "private": true, "default_branch": "main"})
	case path == "-public":
		return answer(http.StatusOK, map[string]any{"full_name": "octocat/vault-public", "private": false, "default_branch": "main"})
	case path == "/git/ref/heads/main":
		return answer(http.StatusOK, map[string]any{"object": sha})
	case path == "/git/blobs" && strings.Contains(token, "readonly"):
		return answer(http.StatusForbidden, nil)
	case method == http.MethodGet && strings.HasPrefix(path, "/git/commits/"):
		return answer(http.StatusOK, map[string]any{"tree": sha})
	case method == http.MethodGet:
		return answer(http.StatusOK, map[string]any{"tree": []any{}, "truncated": false})
	case method == http.MethodPatch:
		return answer(http.StatusOK, sha)
	default:
		return answer(http.StatusCreated, sha)
	}
}

// docsObsidian covers the sync to Obsidian.
func docsObsidian(t *testing.T, p docsPerson, pool *pgxpool.Pool) {
	const base = "/api/integrations/obsidian"
	connect := func(token, repository string) string {
		return `{"token":"` + token + `","repository":"` + repository + `"}`
	}
	const token = "github_pat_" + "vault1234567"
	p.ok(t, "GET", base+"/settings", "")
	p.refused(t, 404, "not_found", "PATCH", base+"/settings", `{"parts":[]}`)
	p.refused(t, 404, "not_found", "POST", base+"/sync", "")
	for code, body := range map[string]string{
		"invalid_token":        connect("x", "octocat/vault"),
		"classic_token":        connect("ghp_"+"0123456789", "octocat/vault"),
		"invalid_repository":   connect(token, "vault"),
		"invalid_folder":       `{"token":"` + token + `","repository":"octocat/vault","folder":".."}`,
		"invalid_parts":        `{"token":"` + token + `","repository":"octocat/vault","parts":["inbox"]}`,
		"token_refused":        connect("github_pat_"+"refused1234", "octocat/vault"),
		"repository_public":    connect(token, "octocat/vault-public"),
		"repository_not_found": connect(token, "octocat/vault-gone"),
		"missing_permission":   connect("github_pat_"+"readonly123", "octocat/vault"),
	} {
		p.refused(t, 422, code, "POST", base+"/connect", body)
	}
	p.refused(t, 503, "service_unavailable", "POST", base+"/connect", connect("github_pat_"+"down1234567", "octocat/vault"))
	p.ok(t, "POST", base+"/connect", `{"token":"`+token+`","repository":"octocat/vault","folder":"Viastra","parts":["notes","mood"]}`)
	p.ok(t, "GET", base+"/settings", "")
	p.ok(t, "POST", base+"/connect", connect(token, "octocat/vault"))
	p.ok(t, "PATCH", base+"/settings", `{"folder":"Data/Viastra","parts":["goals"]}`)
	p.ok(t, "PATCH", base+"/settings", `{}`)
	p.refused(t, 422, "invalid_folder", "PATCH", base+"/settings", `{"folder":"a/.."}`)
	p.refused(t, 422, "invalid_parts", "PATCH", base+"/settings", `{"parts":["inbox"]}`)
	p.ok(t, "POST", base+"/sync", "")

	if _, err := pool.Exec(t.Context(),
		"UPDATE integrations SET limited_since = now(), next_sync_at = now() + interval '1 hour' WHERE provider = 'obsidian'"); err != nil {
		t.Fatal(err)
	}
	p.refused(t, 503, "service_unavailable", "POST", base+"/sync", "")

	cfg := docsConfig(t)
	cfg.IntegrationKeys = nil
	off := docsPerson{&docsApp{router: docsRouterWith(t.Context(), t, pool, cfg), doc: p.doc, coverage: p.coverage}, p.session}
	off.refused(t, 503, "integrations_unavailable", "POST", base+"/connect", connect(token, "octocat/vault"))
	off.refused(t, 503, "integrations_unavailable", "POST", base+"/sync", "")
}

// docsServices covers GitHub and WakaTime, whose events the timeline shows later.
func docsServices(t *testing.T, p docsPerson, pool *pgxpool.Pool, days docsDays) {
	const base = "/api/integrations"
	token := func(name string) string { return `{"token":"` + name + `"}` }
	docsObsidian(t, p, pool)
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
