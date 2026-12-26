package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// These tests use the real router, so they also hold for how main.go puts the MCP server
// together. docs/adr/0022-server-mcp.md has the rules.

// aiKinds are all kinds that a token can open.
var aiKinds = []string{"goals", "tasks", "notes", "timeline", "daily_log", "mood", "reviews", "achievements"}

// call sends a request of the app and decodes the answer.
func (a *app) call(method, path, session, body string, want int) map[string]any {
	a.t.Helper()
	r := httptest.NewRequestWithContext(a.t.Context(), method, path, strings.NewReader(body))
	r.Header.Set("Cookie", "viastra_session="+session)
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, r)
	if w.Code != want {
		a.t.Fatalf("%s %s %s = %d %s, want %d", method, path, body, w.Code, w.Body, want)
	}
	var got map[string]any
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			a.t.Fatal(err)
		}
	}
	return got
}

func (a *app) add(session, path, body string) string {
	a.t.Helper()
	return a.call("POST", path, session, body, 201)["id"].(string)
}

type aiAccess struct {
	kinds       []string
	areas       []string
	withoutArea bool
	mayPropose  bool
}

func (access aiAccess) body(name string) string {
	body, _ := json.Marshal(map[string]any{
		"name": name, "expiresInDays": 30, "kinds": append([]string{}, access.kinds...), "areaIds": append([]string{}, access.areas...),
		"withoutArea": access.withoutArea, "mayPropose": access.mayPropose,
	})
	return string(body)
}

// aiToken returns the ID of a new token and the token itself.
func (a *app) aiToken(session string, access aiAccess) (id, secret string) {
	a.t.Helper()
	got := a.call("POST", "/api/ai/tokens", session, access.body("Claude Code"), 201)
	return got["token"].(map[string]any)["id"].(string), got["secret"].(string)
}

// rpc sends one message to the MCP server as an AI program does.
func (a *app) rpc(secret string, header http.Header, body string) *httptest.ResponseRecorder {
	a.t.Helper()
	r := httptest.NewRequestWithContext(a.t.Context(), http.MethodPost, "/api/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	r.Header.Set("MCP-Protocol-Version", "2025-11-25")
	if secret != "" {
		r.Header.Set("Authorization", "Bearer "+secret)
	}
	maps.Copy(r.Header, header)
	w := httptest.NewRecorder()
	a.router.ServeHTTP(w, r)
	return w
}

type toolResult struct {
	text    string
	refused bool
}

// tool calls a tool. A tool that the token does not have counts as refused.
func (a *app) tool(secret, name string, input map[string]any) toolResult {
	a.t.Helper()
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": input}})
	if err != nil {
		a.t.Fatal(err)
	}
	w := a.rpc(secret, nil, string(body))
	var got struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
		Error *struct{ Message string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 {
		a.t.Fatalf("%s %v = %d %s", name, input, w.Code, w.Body)
	}
	if got.Error != nil {
		return toolResult{got.Error.Message, true}
	}
	if len(got.Result.Content) != 1 {
		a.t.Fatalf("%s %v has %d contents, want 1", name, input, len(got.Result.Content))
	}
	return toolResult{got.Result.Content[0].Text, got.Result.IsError}
}

// data calls a tool that must work and returns its data.
func (a *app) data(secret, name string, input map[string]any) map[string]any {
	a.t.Helper()
	got := a.tool(secret, name, input)
	if got.refused {
		a.t.Fatalf("%s %v was refused: %s", name, input, got.text)
	}
	var answer struct {
		Notice string
		Data   map[string]any
	}
	if err := json.Unmarshal([]byte(got.text), &answer); err != nil {
		a.t.Fatal(err)
	}
	if answer.Notice == "" {
		a.t.Errorf("%s does not say what its data is", name)
	}
	return answer.Data
}

func (a *app) toolNames(secret string) []string {
	a.t.Helper()
	w := a.rpc(secret, nil, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	var got struct {
		Result struct{ Tools []struct{ Name string } }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		a.t.Fatalf("tools/list = %d %s", w.Code, w.Body)
	}
	names := []string{}
	for _, tool := range got.Result.Tools {
		names = append(names, tool.Name)
	}
	slices.Sort(names)
	return names
}

// aiWorld is an account in which every item has a word of its own.
type aiWorld struct {
	openArea, closedArea string
	// sees tells for every word which access may read it.
	sees map[string]func(aiAccess) bool
	// noteIDs and goalIDs are asked for one by one.
	noteIDs, goalIDs []string
	from, to         string
}

func (access aiAccess) opens(kinds ...string) bool {
	return !slices.ContainsFunc(kinds, func(kind string) bool { return !slices.Contains(access.kinds, kind) })
}

// newAIWorld fills an account through the API. Every word starts with owner.
func newAIWorld(a *app, session, owner string) aiWorld {
	a.t.Helper()
	world := aiWorld{sees: map[string]func(aiAccess) bool{}}
	never := func(aiAccess) bool { return false }
	// word registers a word that only some tokens may read.
	word := func(name string, visible func(aiAccess) bool) string {
		name = owner + name
		if world.sees[name] != nil {
			a.t.Fatalf("the word %s is used twice", name)
		}
		world.sees[name] = visible
		return name
	}
	inArea := func(area *string, kinds ...string) func(aiAccess) bool {
		return func(access aiAccess) bool { return slices.Contains(access.areas, *area) && access.opens(kinds...) }
	}

	today := a.call("GET", "/api/daily-logs/today", session, "", 200)["date"].(string)
	day, err := time.Parse(time.DateOnly, today)
	if err != nil {
		a.t.Fatal(err)
	}
	world.from, world.to = day.AddDate(0, 0, -40).Format(time.DateOnly), today
	daysAgo := func(n int) string { return day.AddDate(0, 0, -n).Format(time.DateOnly) }

	goals := map[*string]string{}
	for _, area := range []struct {
		id   *string
		name string
	}{{&world.openArea, "open"}, {&world.closedArea, "shut"}} {
		// Area names are in the answers about goals and in refused proposals.
		*area.id = a.add(session, "/api/areas", fmt.Sprintf(`{"name":%q,"color":"blue","icon":"circle"}`, word("areaname"+area.name, inArea(area.id))))
		goal := func(title, more string) string {
			id := a.add(session, "/api/goals", fmt.Sprintf(
				`{"areaId":%q,"title":%q,"description":%q,"startDate":"2026-01-01","endDate":"2027-12-31","progressType":"auto"}`,
				*area.id, title, word("goaltext"+area.name+more, never)))
			world.goalIDs = append(world.goalIDs, id)
			return id
		}
		goals[area.id] = goal(word("goal"+area.name, inArea(area.id, "goals")), "one")
		milestone := a.add(session, "/api/goals/"+goals[area.id]+"/milestones", fmt.Sprintf(`{"title":%q}`, word("milestone"+area.name, inArea(area.id, "goals"))))
		a.call("PATCH", "/api/milestones/"+milestone, session, `{"completed":true}`, 200)
		// Completing a goal also makes an achievement with its title.
		done := goal(word("donegoal"+area.name, inArea(area.id, "goals")), "two")
		a.call("PATCH", "/api/goals/"+done, session, `{"status":"completed"}`, 200)
		a.add(session, "/api/tasks", fmt.Sprintf(`{"title":%q,"notes":%q,"areaId":%q,"completed":true}`,
			word("task"+area.name, inArea(area.id, "tasks", "timeline")), word("tasktext"+area.name, never), *area.id))
		a.add(session, "/api/tasks", fmt.Sprintf(`{"title":%q,"milestoneId":%q,"completed":true}`,
			word("milestonetask"+area.name, inArea(area.id, "tasks", "timeline")), milestone))
		a.add(session, "/api/achievements", fmt.Sprintf(`{"title":%q,"description":%q,"areaId":%q}`,
			word("achievement"+area.name, inArea(area.id, "achievements")), word("achievementtext"+area.name, never), *area.id))
	}
	withoutArea := func(kinds ...string) func(aiAccess) bool {
		return func(access aiAccess) bool { return access.withoutArea && access.opens(kinds...) }
	}
	a.add(session, "/api/tasks", fmt.Sprintf(`{"title":%q,"completed":true}`, word("tasknone", withoutArea("tasks", "timeline"))))
	a.add(session, "/api/achievements", fmt.Sprintf(`{"title":%q}`, word("achievementnone", withoutArea("achievements"))))

	a.add(session, "/api/calendar/events", fmt.Sprintf(
		`{"title":%q,"notes":%q,"startDate":%q,"endDate":%q,"allDay":true,"areaId":%q}`,
		word("calendartitle", never), word("calendartext", never), today, today, world.openArea))

	wish := a.add(session, "/api/wishlist", fmt.Sprintf(`{"title":%q}`, word("wish", never)))
	a.call("PATCH", "/api/wishlist/"+wish, session, `{"fulfilled":true}`, 200)
	a.add(session, "/api/inbox", fmt.Sprintf(`{"content":%q}`, word("inbox", never)))
	a.add(session, "/api/affirmations", fmt.Sprintf(`{"content":%q}`, word("affirmation", never)))
	a.add(session, "/api/vision-items", fmt.Sprintf(`{"title":%q}`, word("vision", never)))

	// A text that links to something closed is closed as well, and so is one that links to it.
	note := func(name, link string, visible func(aiAccess) bool) string {
		id := a.add(session, "/api/notes", fmt.Sprintf(`{"title":%q,"body":%q,"frontmatter":{"secret":%q}}`,
			word("note"+name, visible), "katasama "+word("notebody"+name, visible)+" "+link, word("notematter"+name, never)))
		world.noteIDs = append(world.noteIDs, id)
		return id
	}
	link := func(kind, id, label string) string { return "[[" + kind + ":" + id + "|" + label + "]]" }
	note("plain", "", func(access aiAccess) bool { return access.opens("notes") })
	note("toopen", link("goal", goals[&world.openArea], word("labelopen", inArea(&world.openArea, "notes", "goals"))), inArea(&world.openArea, "notes", "goals"))
	shut := note("toshut", link("goal", goals[&world.closedArea], word("labelshut", inArea(&world.closedArea, "notes", "goals"))), inArea(&world.closedArea, "notes", "goals"))
	note("tonote", link("note", shut, word("labelnote", inArea(&world.closedArea, "notes", "goals"))), inArea(&world.closedArea, "notes", "goals"))
	note("towish", link("wishlist_item", wish, word("labelwish", never)), never)
	// The timeline of the app keeps an archived note, and so does this one.
	archived := a.add(session, "/api/notes", fmt.Sprintf(`{"title":%q,"body":%q}`,
		word("notearchived", func(access aiAccess) bool { return access.opens("notes", "timeline") }), "katasama "+word("notebodyarchived", never)))
	a.call("PATCH", "/api/notes/"+archived, session, `{"archived":true}`, 200)

	log := func(date, name, more string, visible func(aiAccess) bool) {
		a.call("PATCH", "/api/daily-logs/"+date, session, fmt.Sprintf(`{"mood":4,"moodTags":[%q],"note":%q,"gratitude":%q}`,
			word("tag"+name, func(access aiAccess) bool { return access.opens("mood") }), word("log"+name, visible)+more, word("thanks"+name, visible)), 200)
	}
	log(daysAgo(1), "plain", "", func(access aiAccess) bool { return access.opens("daily_log") })
	log(daysAgo(2), "toshut", " "+link("goal", goals[&world.closedArea], word("loglabel", inArea(&world.closedArea, "daily_log", "goals"))), inArea(&world.closedArea, "daily_log", "goals"))
	review := func(path, name, more string, visible func(aiAccess) bool) {
		a.call("PATCH", "/api/reviews/"+path, session, fmt.Sprintf(`{"content":%q,"nextFocus":%q}`, word("review"+name, visible)+more, word("focus"+name, visible)), 200)
	}
	review("weekly/"+daysAgo(7), "plain", "", func(access aiAccess) bool { return access.opens("reviews") })
	review("weekly/"+daysAgo(14), "toshut", " "+link("goal", goals[&world.closedArea], word("reviewlabel", inArea(&world.closedArea, "reviews", "goals"))), inArea(&world.closedArea, "reviews", "goals"))
	return world
}

// aiQuestions asks every tool in every way that could bring something out. A tool that is
// not here makes TestToolsShowOnlyWhatIsOpen fail.
func aiQuestions(worlds ...aiWorld) map[string][]map[string]any {
	period := map[string]any{"from": worlds[0].from, "to": worlds[0].to}
	questions := map[string][]map[string]any{
		"cari_catatan":    {{"query": "katasama", "limit": 20}},
		"ringkas_periode": {period},
		"progres_goal":    {{"limit": 50}, {"status": "completed"}},
		"timeline":        {{"limit": 100}, {"from": worlds[0].from, "to": worlds[0].to, "limit": 100}},
		"usul_tugas":      {{"title": "A task", "area": "no such area"}, {"title": "A task", "area": worlds[0].closedArea}},
		"usul_catatan":    {{"title": "A note"}},
		"usul_pencapaian": {{"title": "An achievement", "area": "no such area"}},
	}
	for _, world := range worlds {
		for _, id := range world.noteIDs {
			questions["cari_catatan"] = append(questions["cari_catatan"], map[string]any{"note_id": id})
		}
		for _, id := range world.goalIDs {
			questions["progres_goal"] = append(questions["progres_goal"], map[string]any{"goal_id": id})
		}
	}
	return questions
}

func TestToolsShowOnlyWhatIsOpen(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	world := newAIWorld(a, session, "mine")
	stranger := newAIWorld(a, a.signIn("other"), "theirs")
	questions := aiQuestions(world, stranger)

	var tests []aiAccess
	open := []string{world.openArea}
	for i, kind := range aiKinds {
		tests = append(tests,
			aiAccess{kinds: []string{kind}, areas: open},
			aiAccess{kinds: []string{kind, "timeline"}, areas: open},
			aiAccess{kinds: slices.Delete(slices.Clone(aiKinds), i, i+1), areas: open, withoutArea: true},
		)
	}
	for _, kinds := range [][]string{nil, aiKinds} {
		tests = append(tests,
			aiAccess{kinds: kinds},
			aiAccess{kinds: kinds, withoutArea: true},
			aiAccess{kinds: kinds, areas: open},
			aiAccess{kinds: kinds, areas: []string{world.closedArea}},
			aiAccess{kinds: kinds, areas: []string{world.openArea, world.closedArea}, withoutArea: true},
		)
	}
	for _, access := range tests {
		access.mayPropose = true
		access.kinds = slices.Compact(access.kinds)
		name := fmt.Sprintf("%s in %d areas, without %v", strings.Join(access.kinds, "+"), len(access.areas), access.withoutArea)
		id, secret := a.aiToken(session, access)
		offered := a.toolNames(secret)
		var all strings.Builder
		for _, tool := range offered {
			if questions[tool] == nil {
				t.Fatalf("aiQuestions has nothing about the tool %s, so nothing checks what it shows", tool)
			}
		}
		for tool, inputs := range questions {
			for _, input := range inputs {
				got := a.tool(secret, tool, input)
				if !got.refused && !slices.Contains(offered, tool) {
					t.Errorf("%s: %s works although it is not offered", name, tool)
				}
				all.WriteString(got.text)
				var answer struct {
					Data struct {
						Next *string `json:"next_cursor"`
					}
				}
				if !got.refused && json.Unmarshal([]byte(got.text), &answer) == nil && answer.Data.Next != nil {
					t.Fatalf("%s: %s %v has a second page, which this test does not read", name, tool, input)
				}
			}
		}
		seen := all.String()
		for word, visible := range world.sees {
			// Before a word there is a quote, a space or the ID of a link.
			shown := strings.Contains(seen, `"`+word) || strings.Contains(seen, " "+word) || strings.Contains(seen, "|"+word)
			if want := visible(access); shown != want {
				t.Errorf("%s: %s is visible: %v, want %v", name, word, shown, want)
			}
		}
		if strings.Contains(seen, "theirs") {
			t.Errorf("%s: shows data of another user", name)
		}
		if strings.Contains(strings.ToLower(seen), "hidden") {
			t.Errorf("%s: tells that something is hidden", name)
		}
		a.call("POST", "/api/ai/tokens/"+id+"/revoke", session, "", 204)
	}
}

// Numbers and pages must not tell that something was left out.
func TestToolsCountOnlyWhatIsOpen(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	world := newAIWorld(a, session, "mine")
	_, secret := a.aiToken(session, aiAccess{kinds: aiKinds, areas: []string{world.openArea}})
	period := map[string]any{"from": world.from, "to": world.to}

	numbers := a.data(secret, "ringkas_periode", period)["numbers"].(map[string]any)
	count := func(key string) any {
		if part, ok := numbers[key].(map[string]any); ok {
			return part["count"]
		}
		return numbers[key]
	}
	// The open area has a task and one of a milestone, and the notes are the plain one, the
	// one that links to the open goal and the archived one.
	for key, want := range map[string]float64{
		"tasks_completed": 2, "goals_completed": 1, "milestones_completed": 1, "achievements": 2, "notes_created": 3,
	} {
		if got := count(key); got != want {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
	}
	for limit := 1; limit <= 2; limit++ {
		notes := 0
		input := map[string]any{"query": "katasama", "limit": limit}
		for {
			page := a.data(secret, "cari_catatan", input)
			found := len(page["notes"].([]any))
			if notes += found; found == 0 {
				t.Error("a page of notes is empty")
			}
			if page["next_cursor"] == nil {
				break
			}
			input["cursor"] = page["next_cursor"]
		}
		if notes != 2 {
			t.Errorf("found %d notes in pages of %d, want 2", notes, limit)
		}
	}
	// A closed note, one of nobody and one that is no ID are all the same.
	closed := a.tool(secret, "cari_catatan", map[string]any{"note_id": world.noteIDs[2]})
	for _, id := range []string{docsNoSuchID, "x"} {
		if got := a.tool(secret, "cari_catatan", map[string]any{"note_id": id}); got != closed || !got.refused {
			t.Errorf("note %s = %v, want %v", id, got, closed)
		}
	}
}

func TestMovingAGoalClosesItsPast(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	world := newAIWorld(a, session, "mine")
	_, secret := a.aiToken(session, aiAccess{kinds: aiKinds, areas: []string{world.openArea}})
	timeline := func() string { return a.tool(secret, "timeline", map[string]any{"limit": 100}).text }
	if got := timeline(); !strings.Contains(got, "minemilestoneopen") || !strings.Contains(got, "minemilestonetaskopen") {
		t.Fatalf("timeline = %s", got)
	}
	a.call("PATCH", "/api/goals/"+world.goalIDs[0], session, fmt.Sprintf(`{"areaId":%q}`, world.closedArea), 200)
	if got := timeline(); strings.Contains(got, "minemilestoneopen") || strings.Contains(got, "minemilestonetaskopen") {
		t.Errorf("the timeline still shows a goal that moved to a closed area: %s", got)
	}
	if got := a.tool(secret, "cari_catatan", map[string]any{"query": "minenotebodytoopen"}); strings.Contains(got.text, "minenote") {
		t.Errorf("a note that links to the goal is still open: %s", got.text)
	}
	// An area that is made later is closed.
	later := a.add(session, "/api/areas", `{"name":"Later","color":"red","icon":"circle"}`)
	a.add(session, "/api/tasks", fmt.Sprintf(`{"title":"laterword","areaId":%q,"completed":true}`, later))
	if strings.Contains(timeline(), "laterword") {
		t.Error("an area that was made after the token is open")
	}
}

func TestPagesOfLongAnswers(t *testing.T) {
	a := newApp(t)
	session := a.signIn("owner")
	area := a.add(session, "/api/areas", `{"name":"Area","color":"blue","icon":"circle"}`)
	for i := range 5 {
		a.add(session, "/api/goals", fmt.Sprintf(`{"areaId":%q,"title":"Goal %d","startDate":"2026-01-01","endDate":"2027-12-31","progressType":"manual"}`, area, i))
		a.add(session, "/api/tasks", fmt.Sprintf(`{"title":"Task %d","areaId":%q,"completed":true}`, i, area))
	}
	body := strings.Repeat("é", 9000) + "end"
	note := a.add(session, "/api/notes", fmt.Sprintf(`{"title":"Long","body":%q}`, body))
	today, _ := time.Parse(time.DateOnly, a.call("GET", "/api/daily-logs/today", session, "", 200)["date"].(string))
	for i := range 20 {
		text := fmt.Sprintf("Day %d", i)
		if i == 3 {
			text = strings.Repeat("x", 2501)
		}
		date := today.AddDate(0, 0, -i).Format(time.DateOnly)
		a.call("PATCH", "/api/daily-logs/"+date, session, fmt.Sprintf(`{"note":%q}`, text), 200)
	}
	a.call("PATCH", "/api/reviews/weekly/"+today.Format(time.DateOnly), session, `{"content":"This week"}`, 200)
	_, secret := a.aiToken(session, aiAccess{kinds: aiKinds, areas: []string{area}})
	collect := func(tool, list string, input map[string]any) (items []any, pages int) {
		t.Helper()
		for {
			data := a.data(secret, tool, input)
			items, pages = append(items, data[list].([]any)...), pages+1
			if data["next_cursor"] == nil {
				return items, pages
			}
			input["cursor"] = data["next_cursor"]
		}
	}
	distinct := func(items []any, key string) int {
		seen := map[any]bool{}
		for _, item := range items {
			seen[fmt.Sprint(item.(map[string]any)["type"], item.(map[string]any)[key])] = true
		}
		return len(seen)
	}
	if goals, pages := collect("progres_goal", "goals", map[string]any{"limit": 2}); len(goals) != 5 || distinct(goals, "id") != 5 || pages != 3 {
		t.Errorf("%d goals on %d pages, want 5 on 3", len(goals), pages)
	}
	if events, pages := collect("timeline", "events", map[string]any{"limit": 2}); distinct(events, "item_id") != 6 || pages != 3 {
		t.Errorf("%d events on %d pages, want 6 on 3", len(events), pages)
	}
	texts, pages := collect("ringkas_periode", "texts", map[string]any{"from": today.AddDate(0, 0, -30).Format(time.DateOnly), "to": today.Format(time.DateOnly)})
	if len(texts) != 21 || distinct(texts, "day") != 21 || pages != 3 {
		t.Errorf("%d texts on %d pages, want 21 on 3", len(texts), pages)
	}
	cutOff := 0
	for _, text := range texts {
		if text.(map[string]any)["truncated"] == true {
			cutOff++
		}
	}
	if cutOff != 1 {
		t.Errorf("%d texts say that they are cut off, want 1", cutOff)
	}
	var read strings.Builder
	input := map[string]any{"note_id": note}
	for {
		data := a.data(secret, "cari_catatan", input)
		read.WriteString(data["note"].(map[string]any)["text"].(string))
		if data["next_cursor"] == nil {
			break
		}
		input["cursor"] = data["next_cursor"]
	}
	if read.String() != body {
		t.Errorf("the pieces of a note have %d bytes, want %d", read.Len(), len(body))
	}
	for tool, input := range map[string]map[string]any{
		"cari_catatan":    {"query": "x", "cursor": "?"},
		"progres_goal":    {"cursor": "eA"},
		"timeline":        {"cursor": "eA"},
		"ringkas_periode": {"from": "2027-01-01", "to": "2027-01-02", "cursor": "eA"},
	} {
		if got := a.tool(secret, tool, input); !got.refused || !strings.Contains(got.text, "cursor") {
			t.Errorf("%s with a broken cursor = %v", tool, got)
		}
	}
	for tool, inputs := range map[string][]map[string]any{
		"cari_catatan":    {{}, {"query": "x", "note_id": note}, {"query": "x", "limit": 21}, {"query": strings.Repeat("x", 201)}, {"query": "x", "extra": 1}},
		"progres_goal":    {{"status": "x"}, {"limit": -1}, {"goal_id": "x"}},
		"timeline":        {{"from": "x"}, {"from": "2027-01-02", "to": "2027-01-01"}, {"from": "2025-01-01", "to": "2027-01-01"}, {"limit": 101}},
		"ringkas_periode": {{}, {"from": "2027-01-01", "to": "2028-01-02"}},
	} {
		for _, input := range inputs {
			if got := a.tool(secret, tool, input); !got.refused || strings.Contains(got.text, "could not answer") {
				t.Errorf("%s %v = %v, want a refusal with a reason", tool, input, got)
			}
		}
	}
}

func (a *app) exec(sql string, args ...any) {
	a.t.Helper()
	if _, err := a.pool.Exec(a.t.Context(), sql, args...); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
}
