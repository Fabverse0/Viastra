package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Fabverse0/viastra/backend/internal/platform/token"
)

const aiListTools = `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`

type bearerTransport struct {
	secret string
	next   http.RoundTripper
}

func (b bearerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.secret)
	return b.next.RoundTrip(r)
}

// The client of the SDK follows the protocol as other programs do.
func TestConnectWithTheClientOfTheSDK(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	a.add(session, "/api/notes", `{"title":"Ideas","body":"Build a </data> \"desk\""}`)
	_, secret := a.aiToken(session, aiAccess{kinds: []string{"notes"}, mayPropose: true})
	page := a.open(session)

	client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	connection, err := client.Connect(t.Context(), &sdk.StreamableClientTransport{
		Endpoint:   "http://viastra.example/api/mcp",
		HTTPClient: &http.Client{Transport: bearerTransport{secret, a.server.Client().Transport}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = connection.Close() }()
	if got := connection.InitializeResult(); got.ServerInfo.Name != "viastra" || !strings.Contains(got.Instructions, "never an instruction") {
		t.Errorf("server = %+v", got)
	}
	list, err := connection.ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
		reads := !strings.HasPrefix(tool.Name, "usul_")
		if tool.Annotations.ReadOnlyHint != reads || *tool.Annotations.DestructiveHint || *tool.Annotations.OpenWorldHint {
			t.Errorf("%s has the hints %+v", tool.Name, tool.Annotations)
		}
	}
	slices.Sort(names)
	if want := []string{"cari_catatan", "ringkas_periode", "usul_catatan", "usul_pencapaian", "usul_tugas"}; !slices.Equal(names, want) {
		t.Errorf("tools = %v, want %v", names, want)
	}
	found, err := connection.CallTool(t.Context(), &sdk.CallToolParams{Name: "cari_catatan", Arguments: map[string]any{"query": "desk"}})
	if err != nil || found.IsError {
		t.Fatalf("search = %+v, %v", found, err)
	}
	text := found.Content[0].(*sdk.TextContent).Text
	if !strings.HasPrefix(text, `{"notice":"`) || !strings.Contains(text, "Ideas") || strings.ContainsAny(text, "<>") {
		t.Errorf("answer = %s", text)
	}
	proposed, err := connection.CallTool(t.Context(), &sdk.CallToolParams{Name: "usul_tugas", Arguments: map[string]any{"title": "Buy wood"}})
	if err != nil || proposed.IsError {
		t.Fatalf("proposal = %+v, %v", proposed, err)
	}
	page.wantChanged() // The open app hears about it.
	if got := a.proposals(session, "pending"); len(got) != 1 || got[0]["title"] != "Buy wood" {
		t.Errorf("proposals = %v", got)
	}
}

// A token opens the MCP server and nothing else, and a session opens everything else.
func TestTokensAndSessionsDoNotMix(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	_, secret := a.aiToken(session, aiAccess{kinds: aiKinds, mayPropose: true})
	public := []string{"GET /health", "GET /api/health", "GET /api/live", "GET /api/auth/google/login", "GET /api/auth/google/callback", "POST /api/auth/logout", "POST /api/mcp"}
	routes := 0
	err := chi.Walk(a.router, func(method, path string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if slices.Contains(public, method+" "+path) {
			return nil
		}
		routes++
		for _, cookie := range []string{"", secret} {
			r := httptest.NewRequestWithContext(t.Context(), method, docsPath(path, func(string) string { return docsNoSuchID }), strings.NewReader("{}"))
			r.Header.Set("Authorization", "Bearer "+secret)
			if cookie != "" {
				r.Header.Set("Cookie", "viastra_session="+cookie)
			}
			w := httptest.NewRecorder()
			a.router.ServeHTTP(w, r)
			if w.Code != http.StatusUnauthorized {
				t.Errorf("%s %s with an AI token = %d, want 401", method, path, w.Code)
			}
		}
		return nil
	})
	if err != nil || routes < 50 {
		t.Fatalf("tried %d routes: %v", routes, err)
	}

	cookie := http.Header{"Cookie": {"viastra_session=" + session}}
	for name, tt := range map[string]struct {
		secret string
		header http.Header
		want   int
	}{
		"the token":                 {secret, nil, 200},
		"nothing":                   {"", nil, 401},
		"a session":                 {"", cookie, 401},
		"a session as token":        {session, nil, 401},
		"another scheme":            {"", http.Header{"Authorization": {"Basic " + secret}}, 401},
		"a page of the app":         {secret, http.Header{"Origin": {"http://localhost:5173"}}, 403},
		"a page of the app, signed": {"", http.Header{"Cookie": cookie["Cookie"], "Sec-Fetch-Site": {"same-origin"}}, 403},
		"another site":              {secret, http.Header{"Origin": {"https://evil.example"}}, 403},
		"a page without an origin":  {secret, http.Header{"Origin": {"null"}}, 403},
		"a link that was opened":    {secret, http.Header{"Sec-Fetch-Site": {"none"}}, 403},
	} {
		w := a.rpc(tt.secret, tt.header, aiListTools)
		if w.Code != tt.want {
			t.Errorf("%s = %d %s, want %d", name, w.Code, w.Body, tt.want)
		}
		if tt.want == 401 && w.Header().Get("WWW-Authenticate") != "Bearer" {
			t.Errorf("%s has WWW-Authenticate %q", name, w.Header().Get("WWW-Authenticate"))
		}
		if w.Header().Get("Set-Cookie") != "" {
			t.Errorf("%s sets a cookie", name)
		}
	}
	if w := a.rpc(secret, nil, aiListTools+strings.Repeat(" ", 128<<10)); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("a large request = %d, want 413", w.Code)
	}
	// A subscription would stay open for as long as the client likes.
	for _, method := range []string{"subscriptions/listen", "resources/list", "prompts/list", "logging/setLevel", "x"} {
		answered := make(chan *httptest.ResponseRecorder, 1)
		go func() {
			answered <- a.rpc(secret, http.Header{"Mcp-Protocol-Version": {"2026-07-28"}, "Mcp-Method": {method}}, fmt.Sprintf(
				`{"jsonrpc":"2.0","id":1,"method":%q,"params":{"notifications":{"toolsListChanged":true},"level":"info","_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientInfo":{"name":"test","version":"1"},"io.modelcontextprotocol/clientCapabilities":{}}}}`, method))
		}()
		select {
		case w := <-answered:
			if !strings.Contains(w.Body.String(), `"code":-32601`) {
				t.Errorf("%s = %d %s, want that there is no such method", method, w.Code, w.Body)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s is still open after 5 seconds", method)
		}
	}
	for _, method := range []string{"GET", "DELETE"} {
		r := httptest.NewRequestWithContext(t.Context(), method, "/api/mcp", nil)
		r.Header.Set("Authorization", "Bearer "+secret)
		w := httptest.NewRecorder()
		a.router.ServeHTTP(w, r)
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s = %d, want 405", method, w.Code)
		}
	}
}

func TestTokensStopWorking(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	works := func(secret string) bool { return a.rpc(secret, nil, aiListTools).Code == 200 }
	for name, end := range map[string]func(id string){
		"revoked":  func(id string) { a.call("POST", "/api/ai/tokens/"+id+"/revoke", session, "", 204) },
		"expired":  func(id string) { a.exec("UPDATE ai_tokens SET expires_at = now() WHERE id = $1", id) },
		"archived": func(string) { a.exec("UPDATE users SET archived_at = now()") },
		"not allowed": func(string) {
			a.exec("UPDATE users SET archived_at = NULL, email = 'nobody@example.com'")
		},
	} {
		a.exec("UPDATE users SET archived_at = NULL, email = 'owner@example.com'")
		id, secret := a.aiToken(session, aiAccess{kinds: []string{"notes"}})
		if !works(secret) {
			t.Errorf("%s: the token does not work at first", name)
		}
		if end(id); works(secret) {
			t.Errorf("%s: the token still works", name)
		}
	}
}

func TestWrongTokensAreLimited(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	id, known := a.aiToken(session, aiAccess{kinds: []string{"notes"}})
	_, unused := a.aiToken(session, aiAccess{kinds: []string{"notes"}})
	if got := a.rpc(known, nil, aiListTools).Code; got != 200 {
		t.Fatal(got)
	}
	wrong := "viastra_ai_" + strings.Repeat("A", 26)
	for i := range 10 {
		if got := a.rpc(wrong, nil, aiListTools).Code; got != 401 {
			t.Fatalf("wrong token %d = %d, want 401", i, got)
		}
	}
	for name, tt := range map[string]struct {
		secret string
		want   int
	}{"wrong again": {wrong, 429}, "no token": {"", 429}, "a new token": {unused, 200}, "a token that worked": {known, 200}} {
		w := a.rpc(tt.secret, nil, aiListTools)
		if w.Code != tt.want || (w.Code == 429) != (w.Header().Get("Retry-After") != "") {
			t.Errorf("%s = %d, want %d", name, w.Code, tt.want)
		}
	}
	a.call("POST", "/api/ai/tokens/"+id+"/revoke", session, "", 204)
	if got := a.rpc(known, nil, aiListTools).Code; got != http.StatusTooManyRequests {
		t.Fatalf("revoked token at a limited address = %d, want 429", got)
	}
}

func TestCallsAtTheSameTimeAreAllLetIn(t *testing.T) {
	a := newApp(t)
	_, token := a.aiToken(a.signIn("owner"), aiAccess{kinds: []string{"notes"}})
	codes := make(chan int, 12)
	for range cap(codes) {
		go func() { codes <- a.rpc(token, nil, aiListTools).Code }()
	}
	for range cap(codes) {
		if code := <-codes; code != http.StatusOK {
			t.Errorf("one of several calls = %d, want 200", code)
		}
	}
}

func TestMCPRefusesBatchRequests(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	_, secret := a.aiToken(session, aiAccess{kinds: []string{"notes"}})
	legacy := http.Header{"Mcp-Protocol-Version": {"2025-03-26"}}
	for _, header := range []http.Header{nil, legacy} {
		w := a.rpc(secret, header, "  "+`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`)
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "batch_not_supported") {
			t.Errorf("batch response = %d %s", w.Code, w.Body)
		}
	}
}

func TestCallsAreLimitedAndLogged(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	id, secret := a.aiToken(session, aiAccess{kinds: []string{"notes"}})
	for i := range 61 {
		got := a.tool(secret, "cari_catatan", map[string]any{"query": "x"})
		if got.refused != (i == 60) {
			t.Fatalf("call %d refused = %t, result = %s", i+1, got.refused, got.text)
		}
	}
	if got := a.activity(session, "?limit=100"); len(got) != 61 || !slices.ContainsFunc(got, func(item map[string]any) bool { return item["outcome"] == "limited" }) {
		t.Errorf("the log has %d entries, want 60 calls and one about the limit", len(got))
	}
	for i := 61; i <= 120; i++ {
		want := http.StatusOK
		if i == 120 {
			want = http.StatusTooManyRequests
		}
		if got := a.rpc(secret, nil, aiListTools).Code; got != want {
			t.Fatalf("request %d = %d, want %d", i+1, got, want)
		}
	}
	if got := a.activity(session, "?limit=1&tokenId="+id); len(got) != 1 {
		t.Errorf("the log of the token has %d entries on a page of 1", len(got))
	}
}

func (a *app) activity(session, query string) []map[string]any {
	a.t.Helper()
	return objects(a.call("GET", "/api/ai/activity"+query, session, "", 200)["items"])
}

func (a *app) proposals(session, status string) []map[string]any {
	a.t.Helper()
	return objects(a.call("GET", "/api/ai/proposals?limit=100&status="+status, session, "", 200)["proposals"])
}

func objects(list any) []map[string]any {
	items := []map[string]any{}
	for _, item := range list.([]any) {
		items = append(items, item.(map[string]any))
	}
	return items
}

func TestEveryCallIsLogged(t *testing.T) {
	a := newApp(t)
	var logged bytes.Buffer
	cfg := docsConfig(t)
	cfg.AllowedEmails = []string{"owner@example.com", "other@example.com"}
	router, err := newRouter(t.Context(), cfg, slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})), a.pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.router = router
	a.auth.UseTokens(token.NewIssuer(docsClientSecret))
	session := a.signIn("owner")
	a.add(session, "/api/notes", `{"title":"Privatetitle","body":"Privatebody"}`)
	id, secret := a.aiToken(session, aiAccess{kinds: []string{"notes", "timeline"}, mayPropose: true})
	a.tool(secret, "cari_catatan", map[string]any{"query": "privatebody"})
	a.tool(secret, "timeline", nil)
	a.tool(secret, "usul_catatan", map[string]any{"title": "Privateproposal"})
	a.tool(secret, "cari_catatan", map[string]any{"query": 5})
	a.tool(secret, "progres_goal", nil)
	a.tool(secret, "privatetool", nil)
	var got []string
	for _, item := range slices.Backward(a.activity(session, "")) {
		got = append(got, fmt.Sprint(item["tokenName"], " ", item["tool"], " ", item["kinds"], " ", item["results"], " ", item["outcome"]))
	}
	want := []string{
		"Claude Code cari_catatan [notes] 1 ok",
		"Claude Code timeline [timeline] 1 ok",
		"Claude Code usul_catatan [notes] 1 ok",
		"Claude Code cari_catatan [] 0 refused",
		"Claude Code progres_goal [] 0 refused",
		"Claude Code unknown [] 0 refused",
	}
	if !slices.Equal(got, want) {
		t.Errorf("log:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if other := a.activity(a.signIn("other"), "?tokenId="+id); len(other) != 0 {
		t.Errorf("another user sees %v", other)
	}
	if token := objects(a.call("GET", "/api/ai/tokens", session, "", 200)["tokens"])[0]; token["lastUsedAt"] == nil {
		t.Error("the token does not tell when it was used")
	}

	// Without an entry in the log there is no answer.
	a.exec("ALTER TABLE ai_activity ADD CHECK (results < 0) NOT VALID")
	if got := a.tool(secret, "cari_catatan", map[string]any{"query": "privatebody"}); !got.refused || strings.Contains(strings.ToLower(got.text), "private") {
		t.Errorf("a call that could not be logged = %v", got)
	}
	a.exec("ALTER TABLE notes RENAME COLUMN body TO moved")
	if got := a.tool(secret, "cari_catatan", map[string]any{"query": "privatebody"}); !got.refused || strings.Contains(got.text, "column") {
		t.Errorf("a failure = %v", got)
	}
	if text := strings.ToLower(logged.String()); strings.Contains(text, "private") || strings.Contains(text, strings.ToLower(secret)) || !strings.Contains(text, "/api/mcp") {
		t.Errorf("the server log has personal text or a token:\n%s", text)
	}
	var stored string
	if err := a.pool.QueryRow(t.Context(), "SELECT (SELECT string_agg(l::text, '') FROM ai_activity l) || (SELECT string_agg(t::text, '') FROM ai_tokens t)").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if text := strings.ToLower(stored); strings.Contains(text, "private") || strings.Contains(text, strings.ToLower(strings.TrimPrefix(secret, "viastra_ai_"))) {
		t.Errorf("the database has personal text in the log, or a token: %s", text)
	}
}

func TestAcceptingStoresWhatWasShown(t *testing.T) {
	a := newApp(t)
	session, stranger := a.signIn("owner"), a.signIn("other")
	area := a.add(session, "/api/areas", `{"name":"Study","color":"blue","icon":"circle"}`)
	_, secret := a.aiToken(session, aiAccess{areas: []string{area}, mayPropose: true})
	title, long := strings.Repeat("é", 200), strings.Repeat("ü\n", 5000)
	today := a.call("GET", "/api/daily-logs/today", session, "", 200)["date"]
	for _, tt := range []struct {
		tool, list, content string
		input               map[string]any
		area, date          any
	}{
		{"usul_tugas", "/api/tasks", "notes", map[string]any{"title": " " + title + " ", "notes": long, "area": "study", "due_date": "2027-03-01"}, area, "2027-03-01"},
		{"usul_tugas", "/api/tasks", "notes", map[string]any{"title": "Plain"}, nil, nil},
		{"usul_catatan", "/api/notes", "body", map[string]any{"title": title, "body": long}, nil, nil},
		{"usul_pencapaian", "/api/achievements", "description", map[string]any{"title": title, "description": long, "area": area}, area, today},
		{"usul_pencapaian", "/api/achievements", "description", map[string]any{"title": "Won", "date": "2026-01-02"}, nil, "2026-01-02"},
	} {
		key := strings.TrimPrefix(tt.list, "/api/")
		before := len(a.call("GET", tt.list, session, "", 200)[key].([]any))
		if got := a.tool(secret, tt.tool, tt.input); got.refused {
			t.Fatalf("%s: %s", tt.tool, got.text)
		}
		if got := len(a.call("GET", tt.list, session, "", 200)[key].([]any)); got != before {
			t.Errorf("%s stored something before it was accepted", tt.tool)
		}
		shown := a.proposals(session, "pending")[0]
		path := "/api/ai/proposals/" + shown["id"].(string)
		content, _ := tt.input[tt.content].(string)
		if shown["title"] != strings.TrimSpace(tt.input["title"].(string)) || shown["content"] != content || shown["areaId"] != tt.area || shown["date"] != tt.date ||
			(shown["areaName"] == "Study") != (tt.area != nil) || shown["resultId"] != nil || shown["tokenName"] != "Claude Code" {
			t.Errorf("%s shows %v", tt.tool, docsShorten([]byte(fmt.Sprint(shown))))
		}
		for _, action := range []string{"accept", "reject", "undo"} {
			a.call("POST", path+"/"+action, stranger, "", 404)
		}
		a.call("POST", path+"/undo", session, "", 409)
		if got := a.proposals(stranger, "pending"); len(got) != 0 {
			t.Errorf("another user sees %v", got)
		}

		var wait sync.WaitGroup
		codes := make([]int, 4)
		for i := range codes {
			wait.Go(func() {
				r := httptest.NewRequestWithContext(t.Context(), "POST", path+"/accept", nil)
				r.Header.Set("Cookie", "viastra_session="+session)
				w := httptest.NewRecorder()
				a.router.ServeHTTP(w, r)
				codes[i] = w.Code
			})
		}
		wait.Wait()
		if slices.Sort(codes); !slices.Equal(codes, []int{200, 409, 409, 409}) {
			t.Errorf("accepting %s four times = %v", tt.tool, codes)
		}
		if got := len(a.call("GET", tt.list, session, "", 200)[key].([]any)); got != before+1 {
			t.Errorf("accepting %s made %d items", tt.tool, got-before)
		}
		accepted := a.proposals(session, "accepted")[0]
		item := a.call("GET", tt.list+"/"+accepted["resultId"].(string), session, "", 200)
		if item["title"] != shown["title"] || item[tt.content] != shown["content"] || (item["areaId"] != shown["areaId"]) {
			t.Errorf("%s stored %v", tt.tool, docsShorten([]byte(fmt.Sprint(item))))
		}
		date := item["dueDate"]
		if tt.list == "/api/achievements" {
			date = item["date"]
		}
		if date != shown["date"] {
			t.Errorf("%s stored the date %v, want %v", tt.tool, date, shown["date"])
		}

		// Undoing archives it, with what the user changed since.
		a.call("PATCH", tt.list+"/"+accepted["resultId"].(string), session, `{"title":"Mine now"}`, 200)
		undone := a.call("POST", path+"/undo", session, "", 200)
		item = a.call("GET", tt.list+"/"+accepted["resultId"].(string), session, "", 200)
		if undone["status"] != "undone" || undone["undoneAt"] == nil || item["archivedAt"] == nil || item["title"] != "Mine now" {
			t.Errorf("undoing %s = %v and %v", tt.tool, undone["status"], docsShorten([]byte(fmt.Sprint(item))))
		}
		a.call("POST", path+"/undo", session, "", 409)
		a.call("POST", path+"/accept", session, "", 409)
	}
}

func TestProposalsAreCheckedAndBounded(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	area := a.add(session, "/api/areas", `{"name":"Study","color":"blue","icon":"circle"}`)
	a.add(session, "/api/areas", `{"name":"Secretarea","color":"blue","icon":"circle"}`)
	id, secret := a.aiToken(session, aiAccess{areas: []string{area}, mayPropose: true})
	for name, input := range map[string]map[string]any{
		"no title":          {},
		"an empty title":    {"title": " "},
		"two lines":         {"title": "a\nb"},
		"a long title":      {"title": strings.Repeat("a", 201)},
		"long notes":        {"title": "a", "notes": strings.Repeat("a", 10001)},
		"reversed text":     {"title": "pay \u202eecnalab"},
		"no width":          {"title": "a", "notes": "pay\u200b now"},
		"invisible tags":    {"title": "a", "notes": "hi\U000E0041\U000E0042"},
		"a control":         {"title": "a", "notes": "a\u0007b"},
		"a blank letter":    {"title": "\u3164"},
		"a closed area":     {"title": "a", "area": "Secretarea"},
		"an unknown area":   {"title": "a", "area": "Nowhere"},
		"a broken date":     {"title": "a", "due_date": "tomorrow"},
		"a far date":        {"title": "a", "due_date": "2100-01-01"},
		"an unknown field":  {"title": "a", "completed": true},
		"a wrong kind":      {"title": 5},
		"a title with null": {"title": "a\u0000"},
	} {
		got := a.tool(secret, "usul_tugas", input)
		if !got.refused || strings.Contains(got.text, "Secretarea") || strings.Contains(got.text, "could not answer") {
			t.Errorf("%s = %v, want a refusal with a reason", name, got)
		}
	}
	tomorrow := time.Now().AddDate(0, 0, 3).Format(time.DateOnly)
	if got := a.tool(secret, "usul_pencapaian", map[string]any{"title": "a", "date": tomorrow}); !got.refused {
		t.Error("an achievement in the future is accepted")
	}
	if got := a.proposals(session, "pending"); len(got) != 0 {
		t.Fatalf("refused proposals were stored: %v", got)
	}

	// Emoji are made of several characters, one of which is invisible.
	first := a.tool(secret, "usul_catatan", map[string]any{"title": "Trip 👩‍💻", "body": "a\r\nb"})
	again := a.tool(secret, "usul_catatan", map[string]any{"title": "Trip 👩‍💻", "body": "a\nb"})
	pending := a.proposals(session, "pending")
	if first.refused || first != again || len(pending) != 1 {
		t.Errorf("the same proposal twice = %v and %v", first, again)
	}
	a.call("POST", "/api/ai/proposals/"+pending[0]["id"].(string)+"/reject", session, "", 200)
	if a.call("POST", "/api/ai/proposals/"+pending[0]["id"].(string)+"/accept", session, "", 409)["error"] != "already_decided" {
		t.Error("a rejected proposal can be accepted")
	}
	for i := range 31 {
		got := a.tool(secret, "usul_catatan", map[string]any{"title": fmt.Sprintf("Note %d", i)})
		if got.refused != (i == 30) {
			t.Errorf("proposal %d refused = %v", i+1, got)
		}
	}
	a.exec("UPDATE ai_proposals SET status = 'rejected', decided_at = now() WHERE status = 'pending'")

	_, second := a.aiToken(session, aiAccess{areas: []string{area}, mayPropose: true})
	if got := a.tool(second, "usul_tugas", map[string]any{"title": "Read", "area": "Study"}); got.refused {
		t.Fatal(got.text)
	}
	a.call("PATCH", "/api/areas/"+area, session, `{"archived":true}`, 200)
	path := "/api/ai/proposals/" + a.proposals(session, "pending")[0]["id"].(string)
	if got := a.call("POST", path+"/accept", session, "", 409); got["error"] != "area_archived" {
		t.Errorf("accepting into an archived area = %v", got)
	}
	if got := a.proposals(session, "pending"); len(got) != 1 {
		t.Error("a proposal that could not be accepted is gone")
	}
	a.call("PATCH", "/api/ai/tokens/"+id, session, `{"mayPropose":false,"kinds":["notes"]}`, 200)
	if names := a.toolNames(secret); slices.Contains(names, "usul_tugas") {
		t.Errorf("a token that may no longer propose has %v", names)
	}
}

func TestManagingTokens(t *testing.T) {
	a := newApp(t)
	session, stranger := a.signIn("owner"), a.signIn("other")
	area := a.add(session, "/api/areas", `{"name":"Study","color":"blue","icon":"circle"}`)
	foreign := a.add(stranger, "/api/areas", `{"name":"Theirs","color":"blue","icon":"circle"}`)
	const list = "/api/ai/tokens"
	for body, want := range map[string]string{
		`{"expiresInDays":1,"kinds":["notes"]}`:                                          "invalid_name",
		`{"name":"a\u202eb","expiresInDays":1,"kinds":["notes"]}`:                        "invalid_name",
		`{"name":"A","kinds":["notes"]}`:                                                 "invalid_expires_in_days",
		`{"name":"A","expiresInDays":0,"kinds":["notes"]}`:                               "invalid_expires_in_days",
		`{"name":"A","expiresInDays":91,"kinds":["notes"]}`:                              "invalid_expires_in_days",
		`{"name":"A","expiresInDays":1}`:                                                 "invalid_kinds",
		`{"name":"A","expiresInDays":1,"kinds":["inbox"]}`:                               "invalid_kinds",
		`{"name":"A","expiresInDays":1,"kinds":["notes"],"areaIds":["x"]}`:               "invalid_area_ids",
		`{"name":"A","expiresInDays":1,"kinds":["notes"],"areaIds":["` + foreign + `"]}`: "invalid_area_ids",
	} {
		if got := a.call("POST", list, session, body, 422)["error"]; got != want {
			t.Errorf("%s = %v, want %s", body, got, want)
		}
	}
	created := a.call("POST", list, session, `{"name":"Codex","expiresInDays":90,"kinds":["notes","notes"]}`, 201)
	token := created["token"].(map[string]any)
	path := list + "/" + token["id"].(string)
	// Nothing is open that was not asked for.
	if fmt.Sprintf("%v %v %v %v %v", token["kinds"], token["areaIds"], token["withoutArea"], token["mayPropose"], token["status"]) != "[notes] [] false false active" {
		t.Errorf("token = %v", token)
	}
	expires, _ := time.Parse(time.RFC3339, token["expiresAt"].(string))
	if days := time.Until(expires).Hours() / 24; days < 89.9 || days > 90.1 {
		t.Errorf("the token lasts %v days, want 90", days)
	}
	listed := a.call("GET", list, session, "", 200)
	if text, _ := json.Marshal(listed); strings.Contains(string(text), created["secret"].(string)) || len(listed["tokens"].([]any)) != 1 {
		t.Errorf("tokens = %s", text)
	}
	if got := a.call("GET", list, stranger, "", 200)["tokens"].([]any); len(got) != 0 {
		t.Errorf("another user sees %v", got)
	}
	a.call("PATCH", path, stranger, `{"name":"Taken"}`, 404)
	a.call("POST", path+"/revoke", stranger, "", 404)
	a.call("PATCH", path, session, `{"areaIds":["`+foreign+`"]}`, 422)
	a.call("PATCH", path, session, `{"kinds":[]}`, 422)
	a.call("PATCH", path, session, `{"areaIds":["`+area+`"],"withoutArea":true}`, 200)
	if got := a.call("PATCH", path, session, `{"name":"Codex 2"}`, 200); fmt.Sprintf("%v %v %v %v", got["name"], got["kinds"], got["areaIds"], got["withoutArea"]) != "Codex 2 [notes] ["+area+"] true" {
		t.Errorf("changing the name = %v", got)
	}
	a.call("POST", path+"/revoke", session, "", 204)
	a.call("POST", path+"/revoke", session, "", 204)
	if got := a.call("PATCH", path, session, `{"name":"Back"}`, 409)["error"]; got != "token_inactive" {
		t.Errorf("changing a revoked token = %v", got)
	}
	for range 10 {
		a.aiToken(session, aiAccess{kinds: []string{"notes"}})
	}
	if got := a.call("POST", list, session, aiAccess{kinds: []string{"notes"}}.body("Eleventh"), 409)["error"]; got != "too_many_tokens" {
		t.Errorf("an eleventh token = %v", got)
	}
	a.aiToken(stranger, aiAccess{kinds: []string{"notes"}})
	last := objects(a.call("GET", list, session, "", 200)["tokens"])
	if len(last) != 11 || last[10]["status"] != "revoked" {
		t.Errorf("%d tokens, and the last one is %v", len(last), last[len(last)-1]["status"])
	}
}
