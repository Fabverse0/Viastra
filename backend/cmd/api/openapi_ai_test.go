package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// docsAI covers the tokens, proposals and activity of AI programs, and the MCP server.
func docsAI(t *testing.T, p docsPerson, pool *pgxpool.Pool) {
	const access, proposals, activity = "/api/ai/tokens", "/api/ai/proposals", "/api/ai/activity"
	area := p.add(t, "/api/areas", `{"name":"Garden","color":"green","icon":"circle"}`)
	created := p.ok(t, "POST", access, fmt.Sprintf(
		`{"name":"Claude Code","expiresInDays":30,"kinds":["notes"],"areaIds":[%q],"withoutArea":true,"mayPropose":true}`, area))
	secret := created["secret"].(string)
	id := created["token"].(map[string]any)["id"].(string)
	p.ok(t, "POST", access, `{"name":"Codex","expiresInDays":1,"mayPropose":true}`)
	p.ok(t, "POST", access, `{"name":"Reader","expiresInDays":1,"kinds":["mood"]}`)
	p.ok(t, "PATCH", access+"/"+id, fmt.Sprintf(`{"name":"Claude","kinds":["notes","goals"],"areaIds":[%q],"withoutArea":false,"mayPropose":true}`, area))
	p.ok(t, "PATCH", access+"/"+id, `{}`)
	for _, c := range [][2]string{
		{"invalid_name", `"name":""`},
		{"invalid_kinds", `"name":"A","kinds":["inbox"]`},
		{"invalid_area_ids", `"name":"A","areaIds":["x"]`},
	} {
		p.refused(t, 422, c[0], "PATCH", access+"/"+id, "{"+c[1]+"}")
		p.refused(t, 422, c[0], "POST", access, `{"expiresInDays":1,"mayPropose":true,`+c[1]+"}")
	}
	p.refused(t, 422, "invalid_expires_in_days", "POST", access, `{"name":"A","kinds":["notes"],"expiresInDays":91}`)

	// ask sends a message to the MCP server.
	header := func(secret string) http.Header {
		return http.Header{"Authorization": {"Bearer " + secret}, "Accept": {"application/json, text/event-stream"}}
	}
	ask := func(body string, want int) {
		t.Helper()
		if got := p.send(t, docsCall{method: "POST", path: "/api/mcp", body: body, header: header(secret)}); got.Code != want {
			t.Errorf("%s = %d %s, want %d", body, got.Code, docsShorten(got.Body.Bytes()), want)
		}
	}
	propose := func(tool, input string) string {
		t.Helper()
		ask(fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, tool, input), 200)
		newest := p.ok(t, "GET", proposals+"?limit=1", "")["proposals"].([]any)[0].(map[string]any)
		return proposals + "/" + newest["id"].(string)
	}
	ask(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`, 200)
	ask(`{"jsonrpc":"2.0","method":"notifications/initialized"}`, 202)
	ask(`{`, 400)
	ask(`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`, 400)
	ask(`{"padding":"`+strings.Repeat("a", 128<<10)+`"}`, 413)
	call := docsCall{method: "POST", path: "/api/mcp", header: header(secret)}
	if got := p.send(t, call); got.Code != http.StatusUnsupportedMediaType {
		t.Errorf("MCP without a content type = %d", got.Code)
	}
	call.header = header(secret)
	call.header.Set("Sec-Fetch-Site", "same-origin")
	docsWantError(t, "MCP from a page", p.send(t, call), 403, "cross_site_request")
	call.header, call.upload = header(secret), docsBrokenUpload{}
	docsWantError(t, "broken MCP upload", p.send(t, call), 400, "upload_failed")

	task := propose("usul_tugas", `{"title":"Water the plants","notes":"Twice a week","area":"Garden","due_date":"2027-05-01"}`)
	note := propose("usul_catatan", `{"title":"Soil"}`)
	other := propose("usul_tugas", `{"title":"Buy seeds","area":"Garden"}`)
	p.pages(t, proposals+"?")
	p.refused(t, 409, "not_accepted", "POST", task+"/undo", "")
	p.ok(t, "POST", task+"/accept", "")
	p.refused(t, 409, "already_decided", "POST", task+"/accept", "")
	p.ok(t, "POST", task+"/undo", "")
	p.ok(t, "GET", proposals+"?status=undone", "")
	p.ok(t, "POST", note+"/reject", "")
	p.refused(t, 409, "already_decided", "POST", note+"/reject", "")
	p.ok(t, "PATCH", "/api/areas/"+area, `{"archived":true}`)
	p.refused(t, 409, "area_archived", "POST", other+"/accept", "")
	p.refused(t, 422, "invalid_status", "GET", proposals+"?status=x", "")
	p.refused(t, 422, "invalid_limit", "GET", proposals+"?limit=0", "")
	p.refused(t, 422, "invalid_cursor", "GET", proposals+"?cursor=x", "")

	p.pages(t, activity+"?")
	p.ok(t, "GET", activity+"?tokenId="+id, "")
	p.refused(t, 422, "invalid_token_id", "GET", activity+"?tokenId=x", "")
	p.refused(t, 422, "invalid_limit", "GET", activity+"?limit=0", "")
	p.refused(t, 422, "invalid_cursor", "GET", activity+"?cursor=x", "")

	p.ok(t, "POST", access+"/"+id+"/revoke", "")
	p.refused(t, 409, "token_inactive", "PATCH", access+"/"+id, `{}`)
	p.ok(t, "GET", access, "")
	for i := range 8 {
		p.ok(t, "POST", access, fmt.Sprintf(`{"name":"More %d","expiresInDays":1,"kinds":["notes"]}`, i))
	}
	p.refused(t, 409, "too_many_tokens", "POST", access, `{"name":"Extra","expiresInDays":1,"kinds":["notes"]}`)

	// Another server, because this one stops listening to the address for a while.
	flooded := &docsApp{router: docsRouter(t.Context(), t, pool), doc: p.doc, coverage: p.coverage}
	for range 10 {
		flooded.send(t, docsCall{method: "POST", path: "/api/mcp", header: header("wrong")})
	}
	docsWantError(t, "an eleventh wrong token", flooded.send(t, docsCall{method: "POST", path: "/api/mcp", header: header("wrong")}), 429, "too_many_requests")
}
