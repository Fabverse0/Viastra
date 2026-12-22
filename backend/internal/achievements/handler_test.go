package achievements_test

import (
	"fmt"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestManualAchievement(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	rec := p.send(t, http.MethodPost, path, `{"title":"  Won a contest ","description":"**First**","date":"2026-03-04","areaId":"`+p.area+`",
		"evidence":[{"label":" Photo ","url":" https://example.com/a?b=1&c=<2> "},{"label":"Site","url":"HTTP://example.com"}],
		"inCv":true,"inPortfolio":true,"linkedinPostedOn":"2026-03-05"}`, 201)
	body := decode[map[string]any](t, rec)
	id, _ := body["id"].(string)
	for _, key := range []string{"id", "createdAt", "updatedAt"} {
		if text, _ := body[key].(string); text == "" {
			t.Errorf("%s = %v", key, body[key])
		}
		delete(body, key)
	}
	want := map[string]any{
		"title": "Won a contest", "description": "**First**", "date": "2026-03-04", "areaId": p.area,
		"source": "manual", "goalId": nil, "milestoneId": nil, "inCv": true, "inPortfolio": true,
		"evidence": []any{
			map[string]any{"label": "Photo", "url": "https://example.com/a?b=1&c=<2>"},
			map[string]any{"label": "Site", "url": "HTTP://example.com"},
		},
		"linkedinPostedOn": "2026-03-05", "archivedAt": nil,
	}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("created = %v, want %v", body, want)
	}
	if got := decode[map[string]any](t, p.send(t, http.MethodGet, path+"/"+id, "", 200)); got["title"] != "Won a contest" {
		t.Fatalf("read back = %v", got)
	}

	const events = "SELECT count(*) FROM timeline_events WHERE event_type = 'achievement.created' AND entity_type = 'achievement'" +
		" AND entity_date = '2026-03-04' AND payload = '{\"title\": \"Won a contest\"}'"
	before := p.only(t)
	if same := p.edit(t, before.ID, `{}`); !same.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatal("an empty patch changed updatedAt")
	}
	got := p.edit(t, before.ID, `{"title":"Renamed","description":"","date":"2026-03-01","areaId":null,"evidence":[],`+
		`"inCv":false,"inPortfolio":false,"linkedinPostedOn":null}`)
	if got.Title != "Renamed" || got.Description != "" || got.Date != "2026-03-01" || got.AreaID.Valid ||
		string(got.Evidence) != "[]" || got.InCV || got.InPortfolio || got.LinkedInPostedOn.Valid {
		t.Fatalf("patched = %+v", got)
	}
	archived := p.edit(t, before.ID, `{"archived":true}`)
	if archived.ArchivedAt == nil || !archived.ArchivedAt.Equal(*p.edit(t, before.ID, `{"archived":true}`).ArchivedAt) {
		t.Fatal("archiving again changed archivedAt")
	}
	if got := p.edit(t, before.ID, `{"archived":false}`); got.ArchivedAt != nil {
		t.Fatalf("restored = %+v", got)
	}
	// Editing and archiving write nothing to the timeline.
	if p.count(t, events) != 1 || p.count(t, "SELECT count(*) FROM timeline_events") != 1 {
		t.Fatal("want exactly the creation event")
	}
}

func TestFailedTimelineWriteRollsBack(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	p.exec(t, "ALTER TABLE timeline_events ADD CHECK (event_type <> 'achievement.created')")
	p.send(t, http.MethodPost, path, `{"title":"Rolled back"}`, 500)
	if p.count(t, "SELECT count(*) FROM achievements") != 0 {
		t.Fatal("a failed timeline write left an achievement")
	}
}

func TestDatesFollowTheUsersDay(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	a.now = time.Date(2026, 5, 1, 19, 59, 0, 0, time.UTC) // 02.59 on 2 May in Jakarta.
	id := p.create(t, path, `{"title":"Default date"}`)
	if got := p.only(t); got.Date != "2026-05-01" {
		t.Fatalf("default date = %s", got.Date)
	}
	for _, method := range []string{http.MethodPost, http.MethodPatch} {
		target := path
		if method == http.MethodPatch {
			target += "/" + id
		}
		p.refuse(t, method, target, `{"title":"Later","date":"2026-05-02"}`, 422, "date_in_future")
		p.refuse(t, method, target, `{"title":"Later","linkedinPostedOn":"2026-05-02"}`, 422, "invalid_linkedin_posted_on")
	}
	a.now = a.now.Add(time.Minute)
	id = p.create(t, path, `{"title":"New day","date":"2026-05-02","linkedinPostedOn":"2026-05-02"}`)

	// It is still 1 May in New York. Sending the stored dates again changes nothing.
	p.exec(t, "UPDATE users SET time_zone = 'America/New_York'")
	p.patch(t, path+"/"+id, `{"title":"Edited","date":"2026-05-02","linkedinPostedOn":"2026-05-02"}`)
	p.refuse(t, http.MethodPatch, path+"/"+id, `{"date":"2026-05-03"}`, 422, "date_in_future")
	p.refuse(t, http.MethodPatch, path+"/"+id, `{"linkedinPostedOn":"2026-05-03"}`, 422, "invalid_linkedin_posted_on")
}

func TestInvalidInput(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	id := p.create(t, path, `{"title":"Kept"}`)
	links := func(n int, label, address string) string {
		link := fmt.Sprintf(`{"label":%q,"url":%q}`, label, address)
		return `"evidence":[` + strings.TrimSuffix(strings.Repeat(link+",", n), ",") + `]`
	}
	for _, tt := range []struct{ field, code string }{
		{`"title":" "`, "invalid_title"},
		{`"title":"a\nb"`, "invalid_title"},
		{`"title":"` + strings.Repeat("a", 201) + `"`, "invalid_title"},
		{`"description":"\u0000"`, "invalid_description"},
		{`"description":"` + strings.Repeat("a", 10001) + `"`, "invalid_description"},
		{`"date":"2026-02-30"`, "invalid_date"},
		{`"date":"0000-01-01"`, "invalid_date"},
		{`"date":"9999-01-01"`, "date_in_future"},
		{`"linkedinPostedOn":"soon"`, "invalid_linkedin_posted_on"},
		{`"areaId":"area"`, "invalid_area_id"},
		{links(11, "a", "https://a.id"), "invalid_evidence"},
		{links(1, "", "https://a.id"), "invalid_evidence"},
		{links(1, strings.Repeat("a", 101), "https://a.id"), "invalid_evidence"},
		{links(1, "a", "https://a.id/"+strings.Repeat("a", 2000)), "invalid_evidence"},
		{links(1, "a", "javascript:alert(1)"), "invalid_evidence"},
		{links(1, "a", "ftp://a.id"), "invalid_evidence"},
		{links(1, "a", "//a.id"), "invalid_evidence"},
		{links(1, "a", "https:a.id"), "invalid_evidence"},
		{links(1, "a", "https://:80"), "invalid_evidence"},
		{links(1, "a", "https://a.id/b c"), "invalid_evidence"},
		{links(1, "a", "https://user:secret@a.id"), "invalid_evidence"},
		{`"evidence":{}`, "invalid_evidence"},
		{`"evidence":[null]`, "invalid_evidence"},
		{`"evidence":["https://a.id"]`, "invalid_evidence"},
		{`"evidence":[{"label":"a","url":"https://a.id","size":1}]`, "invalid_evidence"},
	} {
		title := `"title":"New",`
		if strings.HasPrefix(tt.field, `"title"`) {
			title = ""
		}
		p.refuse(t, http.MethodPost, path, "{"+title+tt.field+"}", 422, tt.code)
		p.refuse(t, http.MethodPatch, path+"/"+id, "{"+tt.field+"}", 422, tt.code)
	}
	p.refuse(t, http.MethodPost, path, `{}`, 422, "invalid_title")
	for _, body := range []string{
		`{"title":null}`, `{"evidence":null}`, `{"inCv":null}`, `{"inCv":"true"}`, `[]`, ``,
		// Where an achievement comes from cannot be chosen.
		`{"title":"New","source":"auto"}`, `{"title":"New","goalId":"` + missingID + `"}`, `{"title":"New","milestoneId":null}`,
	} {
		p.refuse(t, http.MethodPost, path, body, 400, "invalid_json")
		p.refuse(t, http.MethodPatch, path+"/"+id, body, 400, "invalid_json")
	}
	p.refuse(t, http.MethodPost, path, `{"title":"New","archived":true}`, 400, "invalid_json")
	p.wantTitles(t, "", "Kept")

	// The largest accepted input fits in the request limit.
	p.edit(t, p.only(t).ID, `{"description":"`+strings.Repeat("😀", 10000)+`",`+
		links(10, strings.Repeat("😀", 100), "https://a.id/"+strings.Repeat("a", 1987))+`}`)
}

func TestAreaRules(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	inArea := func(area string) string { return `{"title":"New","areaId":"` + area + `"}` }
	id := p.create(t, path, inArea(p.area))
	empty := p.addArea(t, "Empty")
	for _, area := range []string{p.area, empty} {
		p.patch(t, "/api/areas/"+area, `{"archived":true}`)
	}
	for _, tt := range []struct {
		area, code string
		status     int
	}{{empty, "area_archived", 409}, {other.area, "not_found", 404}, {missingID, "not_found", 404}} {
		p.refuse(t, http.MethodPost, path, inArea(tt.area), tt.status, tt.code)
		p.refuse(t, http.MethodPatch, path+"/"+id, inArea(tt.area), tt.status, tt.code)
	}
	// It may stay in its area after that area was archived.
	p.patch(t, path+"/"+id, inArea(p.area))

	_, err := p.db.Exec(t.Context(), `INSERT INTO achievements (user_id, source, title, achieved_on, area_id)
		SELECT id, 'manual', 'Foreign', '2026-01-01', $1 FROM users WHERE google_id = 'owner'`, other.area)
	if err == nil {
		t.Fatal("the database accepted another user's area")
	}
}

func TestFilters(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	other := p.addArea(t, "Other")
	add := func(title, date, rest string) {
		t.Helper()
		p.create(t, path, `{"title":"`+title+`","date":"`+date+`"`+rest+`}`)
	}
	add("a", "2024-12-31", "")
	add("b", "2025-01-01", `,"areaId":"`+other+`","inCv":true`)
	add("c", "2025-06-01", `,"areaId":"`+p.area+`","inPortfolio":true`)
	add("d", "2025-12-31", `,"linkedinPostedOn":"2026-01-02"`)
	add("e", "2026-01-01", `,"inCv":true,"inPortfolio":true,"linkedinPostedOn":"2026-01-02"`)
	goal := p.addGoal(t, "f")
	p.patch(t, goal, completeGoal)
	add("g", "2025-07-01", `,"inCv":true`)
	p.edit(t, p.list(t, "?year=2025").Achievements[1].ID, `{"archived":true}`)

	for query, want := range map[string]string{
		"":                                "f e d c b a",
		"?archived=false":                 "f e d c b a",
		"?archived=true":                  "g",
		"?archived=true&inCv=false":       "",
		"?year=2025":                      "d c b",
		"?year=2024":                      "a",
		"?year=2023":                      "",
		"?areaId=" + other:                "b",
		"?areaId=" + missingID:            "",
		"?source=auto":                    "f",
		"?source=manual":                  "e d c b a",
		"?inCv=true":                      "e b",
		"?inCv=false":                     "f d c a",
		"?inPortfolio=true":               "e c",
		"?inPortfolio=false":              "f d b a",
		"?posted=true":                    "e d",
		"?posted=false":                   "f c b a",
		"?year=2025&inCv=true":            "b",
		"?inCv=true&posted=false":         "b",
		"?source=manual&inPortfolio=true": "e c",
	} {
		p.wantTitles(t, query, strings.Fields(want)...)
	}
	for query, code := range map[string]string{
		"year=0": "invalid_year", "year=26": "invalid_year", "year=0000": "invalid_year", "year=20261": "invalid_year",
		"areaId=x": "invalid_area_id", "source=Auto": "invalid_source", "inCv=1": "invalid_in_cv",
		"inPortfolio=yes": "invalid_in_portfolio", "posted=TRUE": "invalid_posted", "archived=all": "invalid_archived",
		"limit=0": "invalid_limit", "limit=101": "invalid_limit", "limit=x": "invalid_limit",
		"cursor=%21": "invalid_cursor", "cursor=MjAyNi0wMS0wMQ": "invalid_cursor",
	} {
		p.refuse(t, http.MethodGet, path+"?"+query, "", 422, code)
	}
}

func TestPaging(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	p.exec(t, `INSERT INTO achievements (user_id, source, title, achieved_on, in_cv)
		SELECT id, 'manual', n::text, '2026-01-01'::date + n / 3, n % 2 = 0
		FROM users, generate_series(1, 35) AS n`)
	for _, tt := range []struct {
		query url.Values
		total int
	}{
		{url.Values{"limit": {"4"}}, 35}, {url.Values{"limit": {"35"}}, 35}, {url.Values{}, 35},
		{url.Values{"limit": {"5"}, "inCv": {"true"}}, 17},
	} {
		seen := map[string]bool{}
		last := "9999"
		for {
			page := p.list(t, "?"+tt.query.Encode())
			for _, got := range page.Achievements {
				if seen[got.Title] || got.Date > last {
					t.Fatalf("%v: %q on %s is repeated or out of order", tt.query, got.Title, got.Date)
				}
				seen[got.Title], last = true, got.Date
			}
			if page.NextCursor == nil {
				break
			}
			if len(page.Achievements) == 0 {
				t.Fatal("an empty page has a cursor")
			}
			tt.query.Set("cursor", *page.NextCursor)
		}
		if len(seen) != tt.total {
			t.Errorf("%v: saw %d achievements, want %d", tt.query, len(seen), tt.total)
		}
	}
	if page := p.list(t, ""); len(page.Achievements) != 30 {
		t.Errorf("default page has %d achievements", len(page.Achievements))
	}
}

func TestUsersAreSeparate(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	id := p.create(t, path, `{"title":"Mine"}`)
	goal := p.addGoal(t, "My goal")
	p.patch(t, goal, completeGoal)
	other.wantTitles(t, "")
	other.wantTitles(t, "?areaId="+p.area)
	other.refuse(t, http.MethodGet, path+"/"+id, "", 404, "not_found")
	other.refuse(t, http.MethodPatch, path+"/"+id, `{"title":"Stolen"}`, 404, "not_found")
	other.refuse(t, http.MethodPatch, goal, activateGoal, 404, "not_found")
	p.wantTitles(t, "", "My goal", "Mine")
	for _, bad := range []string{missingID, "x"} {
		p.refuse(t, http.MethodGet, path+"/"+bad, "", 404, "not_found")
		p.refuse(t, http.MethodPatch, path+"/"+bad, `{"title":"New"}`, 404, "not_found")
	}
	// Deleting an account removes its achievements and no others.
	other.create(t, path, `{"title":"Theirs"}`)
	p.exec(t, "DELETE FROM users WHERE google_id = 'owner'")
	other.wantTitles(t, "", "Theirs")
}

func TestSessionRequired(t *testing.T) {
	stranger := &person{app: newApp(t)}
	for _, token := range []string{"", "unknown"} {
		stranger.token = token
		stranger.refuse(t, http.MethodGet, path, "", 401, "unauthenticated")
		stranger.refuse(t, http.MethodPost, path, `{"title":"New"}`, 401, "unauthenticated")
		stranger.refuse(t, http.MethodGet, path+"/"+missingID, "", 401, "unauthenticated")
		stranger.refuse(t, http.MethodPatch, path+"/"+missingID, `{}`, 401, "unauthenticated")
	}
}
