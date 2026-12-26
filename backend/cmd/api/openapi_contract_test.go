package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
	"github.com/Fabverse0/viastra/backend/internal/platform/token"
)

const docsNoSuchID = "019b0000-0000-7000-8000-000000000000"

// docsPerson is a signed-in user of a docsApp.
type docsPerson struct {
	*docsApp
	session string
}

// ok sends a request that must succeed and returns the JSON object in the answer.
func (p docsPerson) ok(t *testing.T, method, path, body string) map[string]any {
	t.Helper()
	got := p.send(t, docsCall{method: method, path: path, body: body, session: p.session})
	if got.Code >= 400 {
		t.Fatalf("%s %s %s = %d %s", method, path, body, got.Code, docsShorten(got.Body.Bytes()))
	}
	if got.Code == http.StatusNoContent {
		return nil
	}
	return docsDecode(t, got.Body.Bytes()).(map[string]any)
}

// add creates something and returns its ID.
func (p docsPerson) add(t *testing.T, path, body string, args ...any) string {
	t.Helper()
	return p.ok(t, http.MethodPost, path, fmt.Sprintf(body, args...))["id"].(string)
}

// refused sends a request that must fail with this status and code.
func (p docsPerson) refused(t *testing.T, status int, code, method, path, body string) {
	t.Helper()
	got := p.send(t, docsCall{method: method, path: path, body: body, session: p.session})
	docsWantError(t, docsNote(method, path, body), got, status, code)
}

func docsWantError(t *testing.T, request string, got *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if got.Code != status || !strings.Contains(got.Body.String(), `"error":"`+code+`"`) {
		t.Errorf("%s = %d %s, want %d %s", docsShorten([]byte(request)), got.Code, docsShorten(got.Body.Bytes()), status, code)
	}
}

// pages reads the first two pages of a list that has more than one item.
func (p docsPerson) pages(t *testing.T, path string) {
	t.Helper()
	next, more := p.ok(t, "GET", path+"limit=1", "")["nextCursor"].(string)
	if !more {
		t.Fatalf("%s has no second page", path)
	}
	p.ok(t, "GET", path+"cursor="+url.QueryEscape(next), "")
}

// TestDocsMatchTheServer uses every operation and holds each request and answer against
// docs/api/openapi.yaml. In the end everything in that file must have been seen.
func TestDocsMatchTheServer(t *testing.T) {
	pool := dbtest.New(t)
	doc := docsLoad(t)
	app := &docsApp{router: docsRouter(t.Context(), t, pool), doc: doc, coverage: docsExpect(t, doc)}
	session, userID := docsSignIn(t, pool, docsEmails[0])
	p := docsPerson{app, session}

	keys := docsKeys(t)
	for _, provider := range []string{"one", "two"} {
		err := integrations.NewService(pool, keys).Connect(t.Context(), userID, provider, []string{"read"}, integrations.Tokens{Access: secret.New("made up")})
		if err != nil {
			t.Fatal(err)
		}
	}

	openapi3filter.RegisterBodyDecoder("text/event-stream", openapi3filter.PlainBodyDecoder)
	days := docsToday(t, time.Now())
	docsAccount(t, p, days)
	docsPush(t, p, pool)
	docsPlanning(t, p, days)
	docsWriting(t, p, days)
	docsServices(t, p, pool, days)
	docsLookingBack(t, p, days)
	docsListening(t, p, pool)
	docsAI(t, p, pool)
	docsMoveData(t, p, pool)
	docsFromNotion(t, p, pool)
	docsCommonErrors(t, p, days)
	docsLeave(t, p)
	app.coverage.report(t)

	operations := docsOperations(doc)
	var succeeded, failed int
	for name, operation := range operations {
		var ok, refused bool
		for status := range operation.Responses.Map() {
			if app.coverage.seen[docsNote(name, status)] {
				ok, refused = ok || status < "400", refused || status >= "400"
			}
		}
		if ok {
			succeeded++
		}
		if refused {
			failed++
		}
	}
	t.Logf("%d operations: %d seen succeeding, %d seen failing, %d facts checked", len(operations), succeeded, failed, len(app.coverage.documented))
}

// docsDays are dates around today for a user in a time zone.
type docsDays struct {
	zone  string
	today time.Time
}

// docsToday picks a time zone where no new day starts within the hour, so that today
// stays the same during the test. Days start at 03:00.
func docsToday(t *testing.T, now time.Time) docsDays {
	t.Helper()
	for _, zone := range []string{"Asia/Jakarta", "Europe/London"} {
		loc, err := time.LoadLocation(zone)
		if err != nil {
			t.Fatal(err)
		}
		if today := day.Of(now, loc); today.Equal(day.Of(now.Add(time.Hour), loc)) {
			return docsDays{zone, today}
		}
	}
	t.Fatal("a new day starts within the hour in every time zone")
	return docsDays{}
}

func TestDocsTodayStaysTheSame(t *testing.T) {
	for at, want := range map[string]string{
		"2026-12-22T18:59:00Z": "Asia/Jakarta", // 01:59 there.
		"2026-12-22T19:30:00Z": "Europe/London",
		"2026-12-22T20:00:00Z": "Asia/Jakarta", // 03:00 there.
		"2026-12-23T02:30:00Z": "Asia/Jakarta", // 02:30 in London.
	} {
		now, err := time.Parse(time.RFC3339, at)
		if err != nil {
			t.Fatal(err)
		}
		if got := docsToday(t, now); got.zone != want {
			t.Errorf("zone at %s = %s, want %s", at, got.zone, want)
		}
	}
}

func (d docsDays) at(days int) string { return d.today.AddDate(0, 0, days).Format(time.DateOnly) }

func docsAccount(t *testing.T, p docsPerson, days docsDays) {
	p.ok(t, "PATCH", "/api/me", fmt.Sprintf(`{"timeZone":%q,"locale":"en"}`, days.zone))
	p.ok(t, "PATCH", "/api/me", `{}`)
	p.ok(t, "GET", "/api/me", "")
	p.refused(t, 422, "invalid_time_zone", "PATCH", "/api/me", `{"timeZone":"Mars/Base"}`)
	p.refused(t, 422, "invalid_locale", "PATCH", "/api/me", `{"locale":"xx"}`)

	const settings = "/api/settings/notifications"
	p.ok(t, "GET", settings, "")
	p.ok(t, "PATCH", settings, `{"quietHours":{"start":"22:00","end":"06:30"},"checkInTime":"21:00","morningSummaryTime":"07:00","telegramEnabled":true,"webPushEnabled":true}`)
	p.ok(t, "PATCH", settings, `{"quietHours":null,"morningSummaryTime":null}`)
	p.ok(t, "PATCH", settings, `{}`)
	p.refused(t, 422, "invalid_quiet_hours", "PATCH", settings, `{"quietHours":{"start":"22:00","end":"22:00"}}`)
	p.refused(t, 422, "invalid_check_in_time", "PATCH", settings, `{"checkInTime":"9:00"}`)
	p.refused(t, 422, "invalid_morning_summary_time", "PATCH", settings, `{"morningSummaryTime":"24:00"}`)

	p.ok(t, "POST", "/api/integrations/one/disconnect", "")
	p.ok(t, "GET", "/api/integrations", "")

	for _, path := range []string{"/health", "/api/health", "/api/live", "/api/live?%zz", "/api/auth/google/login"} {
		p.send(t, docsCall{method: "GET", path: path})
	}
	docsPlainAnswers(t, p)
	const callback = "/api/auth/google/callback"
	p.send(t, docsCall{method: "GET", path: callback + "?code=x"})
	cookie := http.Header{"Cookie": {"viastra_login=state.nonce.verifier"}}
	p.send(t, docsCall{method: "GET", path: callback + "?state=state&error=access_denied", header: cookie})
	p.send(t, docsCall{method: "GET", path: callback + "?state=state&error=server_error", header: cookie})
	p.send(t, docsCall{method: "POST", path: "/api/internal/jobs/run", header: http.Header{"Authorization": {"Bearer " + docsJobsToken}}})
}

// docsSubscription is what a browser registers. Its push service answers like docsPushServices.
func docsSubscription(t *testing.T, answer string) string {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encode := base64.RawURLEncoding.EncodeToString
	return fmt.Sprintf(`{"endpoint":"https://fcm.googleapis.com/fcm/send/%s","keys":{"p256dh":%q,"auth":%q}}`,
		answer, encode(key.PublicKey().Bytes()), encode(make([]byte, 16)))
}

// docsPush covers the devices that get notifications.
func docsPush(t *testing.T, p docsPerson, pool *pgxpool.Pool) {
	const devices, test = "/api/push/devices", "/api/push/test"
	subscription := func(answer string) string { return docsSubscription(t, answer) }
	onAnotherDevice := func() docsPerson {
		session, _ := docsSignIn(t, pool, docsEmails[0])
		return docsPerson{p.docsApp, session}
	}
	p.refused(t, 409, "no_devices", "POST", test, "")
	p.refused(t, 422, "invalid_endpoint", "POST", devices, `{"endpoint":"https://example.com/x","keys":{"p256dh":"x","auth":"x"}}`)
	p.refused(t, 422, "invalid_keys", "POST", devices, `{"endpoint":"https://fcm.googleapis.com/x","keys":{"p256dh":"x","auth":"x"}}`)
	id := p.add(t, devices, "%s", subscription("1/201"))
	p.add(t, devices, "%s", subscription("1/201"))
	for _, answer := range []string{"2/410", "3/403", "4/503"} {
		onAnotherDevice().add(t, devices, "%s", subscription(answer))
	}
	statuses := map[any]bool{}
	for _, result := range p.ok(t, "POST", test, "")["results"].([]any) {
		statuses[result.(map[string]any)["status"]] = true
	}
	if len(statuses) != 4 {
		t.Errorf("results of a test notification = %v, want one of each", statuses)
	}
	p.refused(t, 429, "too_many_tests", "POST", test, "")
	p.ok(t, "GET", "/api/push", "")
	for i := range 6 {
		onAnotherDevice().add(t, devices, "%s", subscription(fmt.Sprintf("more-%d/201", i)))
	}
	onAnotherDevice().refused(t, 409, "too_many_devices", "POST", devices, subscription("extra/201"))
	p.ok(t, "POST", devices+"/"+id+"/remove", "")

	cfg := docsConfig(t)
	cfg.PushKey = nil
	off := docsPerson{&docsApp{router: docsRouterWith(t.Context(), t, pool, cfg), doc: p.doc, coverage: p.coverage}, p.session}
	off.ok(t, "GET", "/api/push", "")
	off.refused(t, 503, "push_unavailable", "POST", devices, subscription("off/201"))
	off.refused(t, 503, "push_unavailable", "POST", test, "")
}

// docsPlainAnswers checks the answers that belong to no operation.
func docsPlainAnswers(t *testing.T, p docsPerson) {
	for path, want := range map[string]struct {
		status            int
		contentType, body string
	}{
		"/api/unknown": {404, "text/plain; charset=utf-8", "404 page not found\n"},
		"/api/me":      {405, "", ""},
	} {
		got := httptest.NewRecorder()
		p.router.ServeHTTP(got, httptest.NewRequestWithContext(t.Context(), http.MethodDelete, path, nil))
		if got.Code != want.status || got.Header().Get("Content-Type") != want.contentType || got.Body.String() != want.body {
			t.Errorf("DELETE %s = %d %q %q, want %+v", path, got.Code, got.Header().Get("Content-Type"), got.Body, want)
		}
		if allowed := len(got.Header()["Allow"]) > 0; allowed != (want.status == 405) {
			t.Errorf("DELETE %s has Allow %v", path, got.Header()["Allow"])
		}
	}
}

// docsPlanning covers areas, goals, tasks and the wishlist.
func docsPlanning(t *testing.T, p docsPerson, days docsDays) {
	p.ok(t, "GET", "/api/areas", "")
	area := p.add(t, "/api/areas", `{"name":"Sport","color":"green","icon":"heart-pulse"}`)
	oldArea := p.add(t, "/api/areas", `{"name":"Old","color":"gray","icon":"circle"}`)
	areaPath := "/api/areas/" + area
	p.ok(t, "PATCH", areaPath, `{"name":"Sports","color":"teal","icon":"users"}`)
	p.ok(t, "PATCH", "/api/areas/"+oldArea, `{"archived":true}`)
	p.ok(t, "GET", "/api/areas?archived=true", "")
	var ids []string
	for _, item := range p.ok(t, "GET", "/api/areas", "")["areas"].([]any) {
		ids = append(ids, item.(map[string]any)["id"].(string))
	}
	p.ok(t, "PUT", "/api/areas/order", `{"ids":["`+strings.Join(ids, `","`)+`"]}`)
	p.refused(t, 409, "order_outdated", "PUT", "/api/areas/order", `{"ids":[]}`)
	p.refused(t, 409, "name_taken", "POST", "/api/areas", `{"name":"sports","color":"red","icon":"circle"}`)
	other := p.add(t, "/api/areas", `{"name":"Other","color":"red","icon":"wallet"}`)
	p.refused(t, 409, "name_taken", "PATCH", "/api/areas/"+other, `{"name":"sports"}`)
	for _, target := range [][2]string{{"POST", "/api/areas"}, {"PATCH", areaPath}} {
		p.refused(t, 422, "invalid_name", target[0], target[1], `{"name":" ","color":"red","icon":"circle"}`)
		p.refused(t, 422, "invalid_color", target[0], target[1], `{"name":"New","color":"pinkish","icon":"circle"}`)
		p.refused(t, 422, "invalid_icon", target[0], target[1], `{"name":"New","color":"red","icon":"star"}`)
	}

	year := days.today.Year()
	period := fmt.Sprintf(`"startDate":"%d-01-01","endDate":"%d-12-31"`, year, year)
	auto := p.add(t, "/api/goals", `{"areaId":%q,"title":"Join a club",%s,"progressType":"auto"}`, area, period)
	p.refused(t, 409, "area_has_open_goals", "PATCH", areaPath, `{"archived":true}`)
	manual := p.add(t, "/api/goals", `{"areaId":%q,"title":"Stretch","description":"Daily",%s,"progressType":"manual","manualProgress":40}`, area, period)
	target := p.add(t, "/api/goals", `{"areaId":%q,"title":"Run 500 km",%s,"progressType":"target","targetValue":500,"unit":"km"}`, area, period)
	cancelled := p.add(t, "/api/goals", `{"areaId":%q,"title":"Swim",%s,"progressType":"auto"}`, area, period)
	p.ok(t, "PATCH", "/api/goals/"+cancelled, fmt.Sprintf(`{"areaId":%q,"title":"Swim more","description":"Pool",%s,"progressType":"target","manualProgress":1,"targetValue":9.5,"unit":"h","status":"cancelled"}`, other, period))
	next := fmt.Sprintf(`"startDate":"%d-01-01","endDate":"%d-12-31"`, year+1, year+1)
	p.add(t, "/api/goals", `{"areaId":%q,"title":"Next year",%s,"progressType":"auto"}`, area, next)
	archived := p.add(t, "/api/goals", `{"areaId":%q,"title":"Climb",%s,"progressType":"auto"}`, area, period)
	p.ok(t, "PATCH", "/api/goals/"+archived, `{"archived":true}`)
	soon := fmt.Sprintf(`"startDate":%q,"endDate":%q`, days.at(-30), days.at(5))
	p.add(t, "/api/goals", `{"areaId":%q,"title":"Sign up",%s,"progressType":"auto"}`, area, soon)
	p.add(t, "/api/goals", `{"areaId":%q,"title":"Rest",%s,"progressType":"manual","manualProgress":50}`, area, soon)
	p.ok(t, "GET", "/api/goals?archived=true", "")
	p.ok(t, "GET", "/api/goals?status=active&areaId="+area, "")
	p.refused(t, 422, "invalid_area_id", "GET", "/api/goals?areaId=x", "")
	p.refused(t, 422, "invalid_status", "GET", "/api/goals?status=x", "")
	p.refused(t, 422, "invalid_archived", "GET", "/api/goals?archived=x", "")

	goal := func(change string) string {
		fields := map[string]string{
			"areaId": `"` + area + `"`, "title": `"New"`, "startDate": `"2027-01-01"`, "endDate": `"2027-12-31"`, "progressType": `"auto"`,
		}
		key, value, _ := strings.Cut(change, "=")
		fields[key] = value
		var body []string
		for key, value := range fields {
			body = append(body, `"`+key+`":`+value)
		}
		return "{" + strings.Join(body, ",") + "}"
	}
	wish := p.add(t, "/api/wishlist", `{"title":"Shoes"}`)
	promote := "/api/wishlist/" + wish + "/promote"
	for _, target := range [][2]string{{"POST", "/api/goals"}, {"PATCH", "/api/goals/" + auto}, {"POST", promote}} {
		for _, c := range [][2]string{
			{"invalid_area_id", `areaId="x"`},
			{"invalid_title", `title=""`},
			{"invalid_description", `description="` + strings.Repeat("a", 10001) + `"`},
			{"invalid_date", `startDate="soon"`},
			{"invalid_date_range", `startDate="2028-01-01"`},
			{"invalid_progress_type", `progressType="x"`},
			{"invalid_manual_progress", `manualProgress=101`},
			{"invalid_target_value", `targetValue="5"`},
			{"invalid_unit", `unit="a\nb"`},
		} {
			if target[1] == promote && c[0] == "invalid_manual_progress" {
				continue // Promoting has no such field.
			}
			p.refused(t, 422, c[0], target[0], target[1], goal(c[1]))
		}
		p.refused(t, 404, "not_found", target[0], target[1], goal(`areaId="`+docsNoSuchID+`"`))
		p.refused(t, 409, "area_archived", target[0], target[1], goal(`areaId="`+oldArea+`"`))
	}
	p.refused(t, 422, "invalid_status", "PATCH", "/api/goals/"+auto, `{"status":"x"}`)

	docsMilestonesAndEntries(t, p, days, auto, target)
	docsTasks(t, p, days, area, oldArea, auto)
	docsCalendar(t, p, days, area, oldArea, auto)

	// The wishlist, with rewards in every state.
	achieved := p.add(t, "/api/goals", `{"areaId":%q,"title":"Sleep early",%s,"progressType":"manual","manualProgress":100}`, area, period)
	p.ok(t, "PATCH", "/api/goals/"+achieved, `{"status":"completed"}`)
	reward := p.add(t, "/api/wishlist", `{"title":"Watch","description":"Trail running","url":"https://example.com/watch","estimatedPrice":249.5,"rewardGoalId":%q}`, achieved)
	p.ok(t, "PATCH", "/api/goals/"+achieved, `{"archived":true}`)
	rewardPath := "/api/wishlist/" + reward
	p.ok(t, "PATCH", rewardPath, `{"fulfilled":true}`)
	p.refused(t, 409, "reward_locked", "PATCH", rewardPath, `{"rewardGoalId":"`+auto+`"}`)
	p.refused(t, 409, "item_fulfilled", "POST", rewardPath+"/promote", goal(`unit="km"`))
	locked := "/api/wishlist/" + p.add(t, "/api/wishlist", `{"title":"Trip","url":null,"estimatedPrice":null,"rewardGoalId":null}`)
	p.ok(t, "PATCH", locked, fmt.Sprintf(`{"title":"Long trip","description":"By train","url":"https://example.com/trip","estimatedPrice":900,"rewardGoalId":%q}`, manual))
	p.refused(t, 409, "reward_locked", "PATCH", locked, `{"fulfilled":true}`)
	p.ok(t, "PATCH", locked, `{"url":null,"estimatedPrice":null,"rewardGoalId":null}`)
	p.ok(t, "PATCH", "/api/goals/"+manual, `{"status":"completed"}`)
	for _, target := range [][2]string{{"POST", "/api/wishlist"}, {"PATCH", locked}} {
		for _, c := range [][2]string{
			{"invalid_title", `"title":""`},
			{"invalid_description", `"title":"A","description":"\u0000"`},
			{"invalid_url", `"title":"A","url":"ftp://example.com"`},
			{"invalid_estimated_price", `"title":"A","estimatedPrice":-1`},
			{"invalid_estimated_price", `"title":"A","estimatedPrice":"5"`},
			{"invalid_reward_goal_id", `"title":"A","rewardGoalId":"x"`},
		} {
			p.refused(t, 422, c[0], target[0], target[1], "{"+c[1]+"}")
		}
		p.refused(t, 404, "not_found", target[0], target[1], `{"title":"A","rewardGoalId":"`+docsNoSuchID+`"}`)
		p.refused(t, 409, "goal_archived", target[0], target[1], `{"title":"A","rewardGoalId":"`+archived+`"}`)
		p.refused(t, 409, "goal_cancelled", target[0], target[1], `{"title":"A","rewardGoalId":"`+cancelled+`"}`)
	}
	p.ok(t, "PATCH", locked, `{"archived":true}`)
	p.refused(t, 409, "item_archived", "POST", locked+"/promote", goal(`unit="km"`))
	p.ok(t, "POST", promote, fmt.Sprintf(`{"areaId":%q,%s,"progressType":"target","title":"Buy shoes","description":"Good ones","targetValue":120,"unit":"EUR"}`, area, period))
	plain := p.add(t, "/api/wishlist", `{"title":"Bicycle"}`)
	p.ok(t, "POST", "/api/wishlist/"+plain+"/promote", fmt.Sprintf(`{"areaId":%q,%s,"progressType":"auto"}`, area, period))
	p.refused(t, 409, "already_promoted", "POST", promote, goal(`unit="km"`))
	p.ok(t, "GET", "/api/wishlist/"+wish, "")
	p.ok(t, "GET", "/api/wishlist?archived=true", "")
	p.ok(t, "GET", "/api/wishlist?fulfilled=true", "")
	p.refused(t, 422, "invalid_archived", "GET", "/api/wishlist?archived=x", "")
	p.refused(t, 422, "invalid_fulfilled", "GET", "/api/wishlist?fulfilled=x", "")

	board := "/api/vision-items"
	first := p.add(t, board, `{"title":"House","description":"Near the sea","areaId":%q,"imageUrl":"https://example.com/house.jpg"}`, area)
	second := p.add(t, board, `{"title":"Garden"}`)
	p.ok(t, "PUT", board+"/order", fmt.Sprintf(`{"ids":[%q,%q]}`, second, first))
	p.refused(t, 409, "order_outdated", "PUT", board+"/order", `{"ids":[]}`)
	for _, target := range [][2]string{{"POST", board}, {"PATCH", board + "/" + first}} {
		p.refused(t, 422, "invalid_title", target[0], target[1], `{"title":""}`)
		p.refused(t, 422, "invalid_description", target[0], target[1], `{"title":"A","description":"\u0000"}`)
		p.refused(t, 422, "invalid_area_id", target[0], target[1], `{"title":"A","areaId":"x"}`)
		p.refused(t, 422, "invalid_image_url", target[0], target[1], `{"title":"A","imageUrl":"x"}`)
		p.refused(t, 404, "not_found", target[0], target[1], `{"title":"A","areaId":"`+docsNoSuchID+`"}`)
		p.refused(t, 409, "area_archived", target[0], target[1], `{"title":"A","areaId":"`+oldArea+`"}`)
	}
	p.ok(t, "PATCH", board+"/"+second, `{"title":"Big garden","description":"","areaId":null,"imageUrl":null,"archived":true}`)
	p.ok(t, "PATCH", board+"/"+second, `{}`)
	p.ok(t, "GET", board+"/"+first, "")
	p.ok(t, "GET", board+"?archived=true", "")
	p.ok(t, "GET", board+"?areaId="+area, "")
	p.refused(t, 422, "invalid_archived", "GET", board+"?archived=x", "")
	p.refused(t, 422, "invalid_area_id", "GET", board+"?areaId=x", "")

	docsAchievements(t, p, days, area, oldArea)
	docsGoalImport(t, p)
}

func docsMilestonesAndEntries(t *testing.T, p docsPerson, days docsDays, auto, target string) {
	milestones := "/api/goals/" + auto + "/milestones"
	first := p.add(t, milestones, `{"title":"First visit","dueDate":%q,"celebrate":true}`, days.at(3))
	second := p.add(t, milestones, `{"title":"First month","dueDate":null}`)
	p.ok(t, "PUT", milestones+"/order", fmt.Sprintf(`{"ids":[%q,%q]}`, second, first))
	p.refused(t, 409, "order_outdated", "PUT", milestones+"/order", `{"ids":[]}`)
	p.ok(t, "PATCH", "/api/milestones/"+first, `{"completed":true}`)
	p.ok(t, "PATCH", "/api/milestones/"+second, fmt.Sprintf(`{"title":"Month one","dueDate":%q,"celebrate":false}`, days.at(9)))
	third := p.add(t, milestones, `{"title":"Extra"}`)
	p.ok(t, "PATCH", "/api/milestones/"+third, `{"dueDate":null,"archived":true}`)
	for _, target := range [][2]string{{"POST", milestones}, {"PATCH", "/api/milestones/" + first}} {
		p.refused(t, 422, "invalid_title", target[0], target[1], `{"title":""}`)
		p.refused(t, 422, "invalid_date", target[0], target[1], `{"title":"A","dueDate":"x"}`)
	}
	p.ok(t, "GET", "/api/goals/"+auto, "")

	entries := "/api/goals/" + target + "/entries"
	entry := p.add(t, entries, `{"value":5.25,"note":"Easy","date":%q}`, days.at(-1))
	extra := p.add(t, entries, `{"value":7}`)
	p.add(t, entries, `{"value":10}`)
	p.ok(t, "PATCH", "/api/goals/"+target, `{"status":"paused"}`)
	p.add(t, entries, `{"value":1}`)
	p.ok(t, "PATCH", "/api/goals/"+target, `{"status":"active"}`)
	p.pages(t, entries+"?")
	p.ok(t, "PATCH", "/api/goal-entries/"+entry, fmt.Sprintf(`{"value":6,"note":"","date":%q}`, days.at(-2)))
	p.ok(t, "PATCH", "/api/goal-entries/"+extra, `{"archived":true}`)
	p.ok(t, "GET", entries+"?archived=true", "")
	p.refused(t, 422, "invalid_archived", "GET", entries+"?archived=x", "")
	p.refused(t, 422, "invalid_limit", "GET", entries+"?limit=0", "")
	p.refused(t, 422, "invalid_cursor", "GET", entries+"?cursor=x", "")
	p.refused(t, 409, "goal_not_loggable", "POST", "/api/goals/"+auto+"/entries", `{"value":1}`)
	for _, target := range [][2]string{{"POST", entries}, {"PATCH", "/api/goal-entries/" + entry}} {
		p.refused(t, 422, "invalid_entry_value", target[0], target[1], `{"value":0}`)
		p.refused(t, 422, "invalid_entry_value", target[0], target[1], `{"value":"5"}`)
		p.refused(t, 422, "invalid_entry_note", target[0], target[1], `{"value":1,"note":"\u0000"}`)
		p.refused(t, 422, "invalid_date", target[0], target[1], `{"value":1,"date":"x"}`)
		p.refused(t, 422, "future_entry_date", target[0], target[1], `{"value":1,"date":"`+days.at(2)+`"}`)
	}
}

func docsTasks(t *testing.T, p docsPerson, days docsDays, area, oldArea, goal string) {
	milestone := p.add(t, "/api/goals/"+goal+"/milestones", `{"title":"Buy gear"}`)
	oldMilestone := p.add(t, "/api/goals/"+goal+"/milestones", `{"title":"Old gear"}`)
	p.ok(t, "PATCH", "/api/milestones/"+oldMilestone, `{"archived":true}`)

	const tasks = "/api/tasks"
	task := p.add(t, tasks, `{"title":"Buy shoes","notes":"Two pairs","areaId":%q,"milestoneId":null,"dueDate":%q,"recurrenceRule":null,"recurrenceStart":null,"completed":false}`, area, days.at(0))
	p.add(t, tasks, `{"title":"Late","milestoneId":%q,"areaId":null,"dueDate":%q}`, milestone, days.at(-2))
	daily := p.add(t, tasks, `{"title":"Stretch","dueDate":null,"recurrenceRule":"FREQ=DAILY","recurrenceStart":%q}`, days.at(-5))
	finished := p.add(t, tasks, `{"title":"Finished","completed":true}`)
	p.add(t, tasks, `{"title":"Buy socks","dueDate":%q}`, days.at(0))
	hidden := p.add(t, tasks, `{"title":"Hidden","recurrenceRule":"FREQ=DAILY","recurrenceStart":%q}`, days.at(1))
	p.ok(t, "PATCH", tasks+"/"+hidden, `{"archived":true}`)
	p.ok(t, "GET", "/api/tasks/consistency?days=1", "")
	p.refused(t, 422, "invalid_days", "GET", "/api/tasks/consistency?days=0", "")

	occurrence := func(id, date string) string { return tasks + "/" + id + "/occurrences/" + date }
	p.ok(t, "PUT", occurrence(daily, days.at(-1)), `{"status":"done"}`)
	p.ok(t, "PUT", occurrence(daily, days.at(-2)), `{"status":"skipped"}`)
	p.ok(t, "PUT", occurrence(daily, days.at(0)), `{"status":"open"}`)
	p.refused(t, 409, "task_archived", "PUT", occurrence(hidden, days.at(1)), `{"status":"skipped"}`)
	p.refused(t, 422, "invalid_status", "PUT", occurrence(daily, days.at(0)), `{"status":"x"}`)
	p.refused(t, 422, "invalid_occurrence", "PUT", occurrence(daily, days.at(-9)), `{"status":"done"}`)
	p.refused(t, 422, "date_in_future", "PUT", occurrence(daily, days.at(3)), `{"status":"done"}`)
	p.ok(t, "GET", "/api/tasks/consistency", "")

	focus := "/api/focus/" + days.at(0)
	p.ok(t, "PUT", focus, fmt.Sprintf(`{"taskIds":[%q,%q]}`, task, daily))
	p.refused(t, 422, "invalid_focus", "PUT", focus, `{"taskIds":["x"]}`)
	p.refused(t, 422, "invalid_focus_task", "PUT", focus, `{"taskIds":["`+finished+`"]}`)
	p.refused(t, 422, "invalid_focus_date", "PUT", "/api/focus/"+days.at(5), `{"taskIds":[]}`)
	p.ok(t, "GET", "/api/focus?from="+days.at(-7)+"&to="+days.at(1), "")
	p.refused(t, 422, "invalid_range", "GET", "/api/focus", "")
	p.ok(t, "GET", "/api/tasks/day/"+days.at(0), "")

	docsPlans(t, p, days, task, milestone)

	p.ok(t, "GET", tasks+"/"+task, "")
	p.pages(t, tasks+"?")
	p.ok(t, "GET", tasks+"?archived=true", "")
	p.ok(t, "GET", tasks+"?status=completed", "")
	p.ok(t, "GET", tasks+"?areaId="+area, "")
	p.ok(t, "GET", tasks+"?milestoneId="+milestone, "")
	for _, c := range [][2]string{
		{"invalid_area_id", "areaId=x"}, {"invalid_milestone_id", "milestoneId=x"}, {"invalid_archived", "archived=x"},
		{"invalid_status", "status=x"}, {"invalid_limit", "limit=101"}, {"invalid_cursor", "cursor=x"}, {"invalid_unscheduled", "unscheduled=x"},
	} {
		p.refused(t, 422, c[0], "GET", tasks+"?"+c[1], "")
	}

	p.ok(t, "PATCH", tasks+"/"+task, fmt.Sprintf(`{"title":"Buy running shoes","notes":"One pair","areaId":null,"milestoneId":%q,"dueDate":null,"recurrenceRule":"FREQ=WEEKLY","recurrenceStart":%q,"completed":false}`, milestone, days.at(0)))
	p.ok(t, "PATCH", tasks+"/"+task, fmt.Sprintf(`{"areaId":%q,"milestoneId":null,"dueDate":%q,"recurrenceRule":null,"recurrenceStart":null}`, area, days.at(4)))
	for _, target := range [][2]string{{"POST", tasks}, {"PATCH", tasks + "/" + task}} {
		for _, c := range [][2]string{
			{"invalid_title", `"title":""`},
			{"invalid_notes", `"title":"A","notes":"\u0000"`},
			{"invalid_area_id", `"title":"A","areaId":"x"`},
			{"invalid_milestone_id", `"title":"A","milestoneId":"x"`},
			{"invalid_task_link", `"title":"A","areaId":"` + area + `","milestoneId":"` + milestone + `"`},
			{"invalid_date", `"title":"A","dueDate":"1999-01-01"`},
			{"invalid_recurrence_rule", `"title":"A","recurrenceRule":"x"`},
			{"invalid_recurrence", `"title":"A","recurrenceRule":"FREQ=DAILY"`},
			{"invalid_plan", `"title":"A","plan":{"date":"2027-01-07","startTime":"08:00","endTime":"08:00"}`},
		} {
			p.refused(t, 422, c[0], target[0], target[1], "{"+c[1]+"}")
		}
		p.refused(t, 404, "not_found", target[0], target[1], `{"title":"A","areaId":"`+docsNoSuchID+`"}`)
		p.refused(t, 409, "area_archived", target[0], target[1], `{"title":"A","areaId":"`+oldArea+`"}`)
		p.refused(t, 409, "milestone_archived", target[0], target[1], `{"title":"A","areaId":null,"milestoneId":"`+oldMilestone+`"}`)
	}
}

// docsPlans covers when the user means to do a task, and occurrences on another day.
func docsPlans(t *testing.T, p docsPerson, days docsDays, task, milestone string) {
	const tasks = "/api/tasks"
	p.ok(t, "PATCH", tasks+"/"+task, fmt.Sprintf(`{"plan":{"date":%q,"startTime":"19:00","endTime":"20:30"}}`, days.at(0)))
	p.add(t, tasks, `{"title":"Read","milestoneId":%q,"plan":{"date":%q,"startTime":"23:00","endTime":"01:00"}}`, milestone, days.at(0))
	p.ok(t, "GET", tasks+"?unscheduled=true", "")
	p.ok(t, "PATCH", tasks+"/"+p.add(t, tasks, `{"title":"Someday","plan":null}`), `{"plan":null}`)

	weekday := strings.ToUpper(days.today.Weekday().String()[:2])
	weekly := p.add(t, tasks, `{"title":"Call home","recurrenceRule":"FREQ=WEEKLY;BYDAY=%s","recurrenceStart":%q}`, weekday, days.at(-14))
	occurrence := func(days string) string { return tasks + "/" + weekly + "/occurrences/" + days }
	plan := func(date string) string { return fmt.Sprintf(`{"plan":{"date":%q}}`, date) }
	p.ok(t, "PATCH", occurrence(days.at(0)), fmt.Sprintf(`{"plan":{"date":%q,"startTime":"18:00","endTime":"18:30"}}`, days.at(1)))
	p.refused(t, 409, "occurrence_exists", "PATCH", occurrence(days.at(7)), plan(days.at(1)))
	p.ok(t, "PATCH", occurrence(days.at(0)), `{"plan":null}`)
	p.ok(t, "PATCH", occurrence(days.at(0)), `{}`)
	p.ok(t, "PATCH", occurrence(days.at(7)), plan(days.at(8)))
	p.ok(t, "PATCH", occurrence(days.at(-7)), fmt.Sprintf(`{"plan":{"date":%q,"startTime":null,"endTime":null}}`, days.at(-1)))
	p.ok(t, "PUT", occurrence(days.at(-7)), `{"status":"done"}`)
	p.refused(t, 422, "date_in_future", "PATCH", occurrence(days.at(-7)), plan(days.at(1)))
	p.refused(t, 422, "invalid_plan", "PATCH", occurrence(days.at(0)), plan("1999-01-01"))
	p.refused(t, 422, "invalid_occurrence", "PATCH", occurrence(days.at(1)), plan(days.at(2)))
	hidden := p.add(t, tasks, `{"title":"Hidden","recurrenceRule":"FREQ=DAILY","recurrenceStart":%q}`, days.at(0))
	p.ok(t, "PATCH", tasks+"/"+hidden, `{"archived":true}`)
	p.refused(t, 409, "task_archived", "PATCH", tasks+"/"+hidden+"/occurrences/"+days.at(0), `{"plan":null}`)
	p.ok(t, "GET", "/api/tasks/day/"+days.at(0), "")
}

// docsCalendar covers events, and the calendar with everything that docsTasks added.
func docsCalendar(t *testing.T, p docsPerson, days docsDays, area, oldArea, goal string) {
	const events = "/api/calendar/events"
	p.add(t, "/api/goals/"+goal+"/milestones", `{"title":"Soon","dueDate":%q}`, days.at(4))
	meeting := p.add(t, events, `{"title":"Meeting","notes":"Bring *laptop*","areaId":%q,"allDay":false,"startDate":%q,"startTime":"15:00","endDate":%q,"endTime":"16:00","recurrenceRule":null}`, area, days.at(0), days.at(0))
	camp := p.add(t, events, `{"title":"Camp","allDay":true,"startDate":%q}`, days.at(1))
	lecture := p.add(t, events, `{"title":"Lecture","startDate":%q,"startTime":"08:00","endTime":"09:40","recurrenceRule":"FREQ=WEEKLY"}`, days.at(0))
	duty := p.add(t, events, `{"title":"Duty","allDay":true,"startDate":%q,"recurrenceRule":"FREQ=WEEKLY"}`, days.at(0))

	occurrence := func(event string, day int) string { return events + "/" + event + "/occurrences/" + days.at(day) }
	p.ok(t, "PATCH", occurrence(lecture, 7), fmt.Sprintf(`{"move":{"startDate":%q,"startTime":"10:00","endDate":%q,"endTime":"11:40"}}`, days.at(8), days.at(8)))
	p.ok(t, "PATCH", occurrence(lecture, 7), `{"move":{"startTime":"10:15"}}`)
	p.ok(t, "PATCH", occurrence(lecture, 7), fmt.Sprintf(`{"move":{"endDate":%q}}`, days.at(8)))
	p.ok(t, "PATCH", occurrence(lecture, 14), `{"cancelled":true}`)
	p.ok(t, "PATCH", occurrence(duty, 7), fmt.Sprintf(`{"move":{"startDate":%q,"startTime":null,"endDate":%q,"endTime":null}}`, days.at(8), days.at(9)))
	p.refused(t, 422, "invalid_occurrence", "PATCH", occurrence(lecture, 1), `{"cancelled":true}`)
	p.refused(t, 422, "invalid_date", "PATCH", occurrence(lecture, 7), `{"move":{"startDate":"x"}}`)
	p.refused(t, 422, "invalid_time", "PATCH", occurrence(lecture, 7), `{"move":{"startTime":"x"}}`)
	p.refused(t, 422, "invalid_schedule", "PATCH", occurrence(lecture, 7), `{"move":{"endTime":"09:00"}}`)
	p.ok(t, "GET", "/api/calendar?from="+days.at(-3)+"&to="+days.at(20), "")
	p.refused(t, 422, "invalid_range", "GET", "/api/calendar", "")

	p.ok(t, "GET", events+"/"+lecture, "")
	p.ok(t, "GET", events+"/"+camp, "")
	p.ok(t, "GET", events+"/"+duty, "")
	p.ok(t, "PATCH", occurrence(lecture, 7), `{"move":null}`)
	p.ok(t, "PATCH", events+"/"+meeting, fmt.Sprintf(`{"title":"Big meeting","notes":"","areaId":null,"allDay":true,"startDate":%q,"startTime":null,"endDate":%q,"endTime":null,"recurrenceRule":null}`, days.at(1), days.at(2)))
	p.ok(t, "PATCH", events+"/"+meeting, `{"allDay":false,"startTime":"15:00","endTime":"16:00","recurrenceRule":"FREQ=DAILY"}`)
	p.pages(t, events+"?")
	p.ok(t, "PATCH", events+"/"+lecture, `{"archived":true}`)
	p.refused(t, 409, "event_archived", "PATCH", occurrence(lecture, 7), `{"cancelled":true}`)
	p.ok(t, "GET", events+"?archived=true", "")
	for _, c := range [][2]string{{"invalid_archived", "archived=x"}, {"invalid_limit", "limit=x"}, {"invalid_cursor", "cursor=x"}} {
		p.refused(t, 422, c[0], "GET", events+"?"+c[1], "")
	}
	p.ok(t, "GET", "/api/links/event/"+camp, "")
	p.ok(t, "GET", "/api/search?q=camp&types=event", "")

	for _, target := range [][2]string{{"POST", events}, {"PATCH", events + "/" + camp}} {
		for _, c := range [][2]string{
			{"invalid_title", `"title":""`},
			{"invalid_notes", `"title":"A","notes":"\u0000"`},
			{"invalid_area_id", `"title":"A","areaId":"x"`},
			{"invalid_date", `"title":"A","startDate":"x"`},
			{"invalid_time", `"title":"A","startTime":"x"`},
			{"invalid_schedule", `"title":"A","endTime":"07:00"`},
			{"invalid_recurrence_rule", `"title":"A","recurrenceRule":"x"`},
			{"invalid_recurrence", `"title":"A","recurrenceRule":"FREQ=DAILY;UNTIL=20000101"`},
		} {
			fields := map[string]any{}
			body := fmt.Sprintf(`{"allDay":false,"startDate":%q,"startTime":"08:00","endDate":%q,"endTime":"09:00"}`, days.at(1), days.at(1))
			for _, text := range []string{body, "{" + c[1] + "}"} {
				if err := json.Unmarshal([]byte(text), &fields); err != nil {
					t.Fatal(err)
				}
			}
			merged, err := json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			p.refused(t, 422, c[0], target[0], target[1], string(merged))
		}
		whole := fmt.Sprintf(`{"title":"A","allDay":true,"startDate":%q,"endDate":%q,"areaId":"`, days.at(1), days.at(1))
		p.refused(t, 404, "not_found", target[0], target[1], whole+docsNoSuchID+`"}`)
		p.refused(t, 409, "area_archived", target[0], target[1], whole+oldArea+`"}`)
	}
}

func docsAchievements(t *testing.T, p docsPerson, days docsDays, area, oldArea string) {
	const path = "/api/achievements"
	id := p.add(t, path, `{"title":"First race","description":"10 km","date":%q,"areaId":%q,"evidence":[{"label":"Results","url":"https://example.com/results"}],"inCv":true,"inPortfolio":true,"linkedinPostedOn":%q}`, days.at(-1), area, days.at(0))
	p.add(t, path, `{"title":"Second race"}`)
	p.pages(t, path+"?")
	p.ok(t, "GET", path+"/"+id, "")
	for _, filter := range []string{"year=" + days.at(-1)[:4], "areaId=" + area, "source=auto", "inCv=true", "inPortfolio=true", "posted=true"} {
		p.ok(t, "GET", path+"?"+filter, "")
	}
	for _, c := range [][2]string{
		{"invalid_year", "year=x"}, {"invalid_area_id", "areaId=x"}, {"invalid_source", "source=x"}, {"invalid_in_cv", "inCv=x"},
		{"invalid_in_portfolio", "inPortfolio=x"}, {"invalid_posted", "posted=x"}, {"invalid_archived", "archived=x"},
		{"invalid_limit", "limit=x"}, {"invalid_cursor", "cursor=x"},
	} {
		p.refused(t, 422, c[0], "GET", path+"?"+c[1], "")
	}
	for _, target := range [][2]string{{"POST", path}, {"PATCH", path + "/" + id}} {
		for _, c := range [][2]string{
			{"invalid_title", `"title":""`},
			{"invalid_description", `"title":"A","description":"\u0000"`},
			{"invalid_date", `"title":"A","date":"x"`},
			{"date_in_future", `"title":"A","date":"` + days.at(2) + `"`},
			{"invalid_area_id", `"title":"A","areaId":"x"`},
			{"invalid_evidence", `"title":"A","evidence":[{"label":"","url":"x"}]`},
			{"invalid_evidence", `"title":"A","evidence":[{"label":"A","url":"https://example.com","surprise":1}]`},
			{"invalid_linkedin_posted_on", `"title":"A","linkedinPostedOn":"` + days.at(2) + `"`},
		} {
			p.refused(t, 422, c[0], target[0], target[1], "{"+c[1]+"}")
		}
		p.refused(t, 404, "not_found", target[0], target[1], `{"title":"A","areaId":"`+docsNoSuchID+`"}`)
		p.refused(t, 409, "area_archived", target[0], target[1], `{"title":"A","areaId":"`+oldArea+`"}`)
	}
	p.ok(t, "PATCH", path+"/"+id, fmt.Sprintf(`{"title":"Race one","description":"","date":%q,"areaId":null,"evidence":[],"inCv":false,"inPortfolio":false,"linkedinPostedOn":null,"archived":true}`, days.at(0)))
	p.ok(t, "PATCH", path+"/"+id, `{}`)
	p.ok(t, "GET", path+"?archived=true", "")
}

func docsGoalImport(t *testing.T, p docsPerson) {
	operation := p.doc.Paths.Value("/api/goals/import").Post
	example, err := json.Marshal(operation.RequestBody.Value.Content["application/json"].Example)
	if err != nil {
		t.Fatal(err)
	}
	if got := p.ok(t, "POST", "/api/goals/import", string(example)); len(got["warnings"].([]any)) != 0 {
		t.Errorf("the example of POST /api/goals/import in docs/api/openapi.yaml has warnings: %v", got["warnings"])
	}
	const document = `---\nformat: viastra-goals/v1\nperiod: 2027\n---\n\n## Area: Reading\n\nIgnored text.\n\n### Goal: Read\n\n#### Milestone: First book\n`
	p.ok(t, "POST", "/api/goals/import", `{"markdown":"`+document+`","dryRun":false}`)
	p.ok(t, "POST", "/api/goals/import", `{"markdown":"`+document+`"}`)
	p.refused(t, 422, "invalid_document", "POST", "/api/goals/import", `{"markdown":"### Goal: Alone"}`)
	p.refused(t, 422, "document_too_large", "POST", "/api/goals/import", `{"markdown":"`+strings.Repeat("a", 200<<10+1)+`"}`)
}

// docsWriting covers the inbox, daily logs, notes and affirmations.
func docsWriting(t *testing.T, p docsPerson, days docsDays) {
	const inbox = "/api/inbox"
	thought := p.add(t, inbox, `{"content":"Find a running club"}`)
	hidden := p.add(t, inbox, `{"content":"Old thought"}`)
	p.pages(t, inbox+"?")
	p.refused(t, 422, "invalid_content", "POST", inbox, `{"content":" "}`)
	p.refused(t, 422, "invalid_content", "PATCH", inbox+"/"+thought, `{"content":" "}`)
	process := inbox + "/" + thought + "/process"
	p.refused(t, 422, "invalid_type", "POST", process, `{"type":"x","title":"A"}`)
	p.refused(t, 422, "invalid_title", "POST", process, `{"type":"task","title":""}`)
	p.refused(t, 422, "invalid_content", "POST", process, `{"type":"task","title":"A","content":"\u0000"}`)
	p.ok(t, "POST", process, `{"type":"note","title":"Clubs","content":"Two nearby"}`)
	p.refused(t, 409, "already_processed", "POST", process, `{"type":"task","title":"A"}`)
	p.refused(t, 409, "already_processed", "PATCH", inbox+"/"+thought, `{"content":"New"}`)
	p.ok(t, "PATCH", inbox+"/"+hidden, `{"content":"Older thought","archived":true}`)
	p.ok(t, "PATCH", inbox+"/"+hidden, `{}`)
	lamp := p.add(t, inbox, `{"content":"A better lamp"}`)
	p.ok(t, "POST", inbox+"/"+lamp+"/process", `{"type":"wishlist_item","title":"Lamp"}`)
	p.refused(t, 409, "item_archived", "POST", inbox+"/"+hidden+"/process", `{"type":"task","title":"A"}`)
	p.ok(t, "GET", inbox+"?status=processed", "")
	p.refused(t, 422, "invalid_status", "GET", inbox+"?status=x", "")
	p.refused(t, 422, "invalid_limit", "GET", inbox+"?limit=x", "")
	p.refused(t, 422, "invalid_cursor", "GET", inbox+"?cursor=x", "")

	const notes = "/api/notes"
	note := p.add(t, notes, `{"title":"Shoes","body":"Compare two pairs.","frontmatter":{"tags":["running"]}}`)
	noteVersion := p.ok(t, "GET", notes+"/"+note, "")["updatedAt"].(string)
	p.pages(t, notes+"?")
	p.ok(t, "GET", notes+"?q=pairs", "")
	for _, target := range [][2]string{{"POST", notes}, {"PATCH", notes + "/" + note}} {
		p.refused(t, 422, "invalid_title", target[0], target[1], `{"title":""}`)
		p.refused(t, 422, "invalid_body", target[0], target[1], `{"title":"A","body":"\u0000"}`)
		p.refused(t, 422, "invalid_frontmatter", target[0], target[1], `{"title":"A","frontmatter":[]}`)
	}
	p.refused(t, 422, "invalid_query", "GET", notes+"?q="+strings.Repeat("a", 201), "")
	p.refused(t, 422, "invalid_limit", "GET", notes+"?limit=x", "")
	p.refused(t, 422, "invalid_cursor", "GET", notes+"?cursor=x", "")
	p.ok(t, "PATCH", notes+"/"+note, fmt.Sprintf(`{"title":"Old shoes","body":"","frontmatter":{},"archived":true,"expectedUpdatedAt":%q}`, noteVersion))
	p.refused(t, 409, "stale_edit", "PATCH", notes+"/"+note, fmt.Sprintf(`{"title":"Stale","expectedUpdatedAt":%q}`, noteVersion))
	p.ok(t, "PATCH", notes+"/"+note, `{}`)
	p.ok(t, "GET", notes+"?archived=true", "")

	const logs = "/api/daily-logs"
	today := logs + "/" + days.at(0)
	p.ok(t, "GET", logs+"/today", "")
	logVersion := p.ok(t, "PATCH", today, `{"mood":4,"moodTags":["calm"],"note":"A quiet day.","gratitude":"Sunshine","expectedUpdatedAt":null}`)["updatedAt"].(string)
	p.ok(t, "PATCH", today, fmt.Sprintf(`{"note":"A quiet day.","expectedUpdatedAt":%q}`, logVersion))
	p.refused(t, 409, "stale_edit", "PATCH", today, `{"note":"Stale","expectedUpdatedAt":null}`)
	p.ok(t, "PATCH", logs+"/"+days.at(-1), `{"mood":null,"note":"Forgot the mood."}`)
	p.ok(t, "PATCH", today, `{}`)
	p.ok(t, "GET", today, "")
	p.ok(t, "GET", logs+"?from="+days.at(-3)+"&to="+days.at(0), "")
	p.refused(t, 422, "invalid_range", "GET", logs, "")
	p.refused(t, 422, "date_in_future", "GET", logs+"/"+days.at(2), "")
	p.refused(t, 422, "date_in_future", "PATCH", logs+"/"+days.at(2), `{"mood":4}`)
	p.refused(t, 422, "invalid_mood", "PATCH", today, `{"mood":6}`)
	p.refused(t, 422, "invalid_mood_tags", "PATCH", today, `{"moodTags":[""]}`)
	p.refused(t, 422, "invalid_note", "PATCH", today, `{"note":"\u0000"}`)
	p.refused(t, 422, "invalid_gratitude", "PATCH", today, `{"gratitude":"\u0000"}`)

	const affirmations = "/api/affirmations"
	p.ok(t, "GET", affirmations+"/today", "")
	docsMorning(t, p, days, false)
	affirmation := p.add(t, affirmations, `{"content":"I finish what I start."}`)
	p.ok(t, "GET", affirmations+"/today", "")
	p.ok(t, "GET", affirmations+"/"+affirmation, "")
	p.refused(t, 422, "invalid_content", "POST", affirmations, `{"content":""}`)
	p.refused(t, 422, "invalid_content", "PATCH", affirmations+"/"+affirmation, `{"content":""}`)
	p.add(t, affirmations, `{"content":"I have time."}`)
	docsMorning(t, p, days, true)
	p.ok(t, "PATCH", affirmations+"/"+affirmation, `{"content":"I finish things.","archived":true}`)
	p.ok(t, "PATCH", affirmations+"/"+affirmation, `{}`)
	p.ok(t, "GET", affirmations+"?archived=true", "")
	p.ok(t, "GET", affirmations, "")
	p.refused(t, 422, "invalid_archived", "GET", affirmations+"?archived=x", "")
}

// docsMorning checks that no list of the morning summary is empty, because the file says
// what is in each of them.
func docsMorning(t *testing.T, p docsPerson, days docsDays, affirmation bool) {
	t.Helper()
	got := p.ok(t, "GET", "/api/summaries/morning", "")
	data := got["data"].(map[string]any)
	for _, list := range []string{"focus", "tasks", "overdue", "goals"} {
		if len(data[list].([]any)) == 0 {
			t.Errorf("the morning summary has no %s", list)
		}
	}
	if got["empty"] != false || data["date"] != days.at(0) || (data["affirmation"] != nil) != affirmation {
		t.Errorf("morning summary = %v", got)
	}
}

// docsLookingBack covers reviews, the weekly summary, the timeline, search and links, which read what the
// other parts have made.
func docsLookingBack(t *testing.T, p docsPerson, days docsDays) {
	p.ok(t, "GET", "/api/reviews/focus", "")
	firstOfMonth := days.today.AddDate(0, 0, 1-days.today.Day())
	for _, path := range []string{
		"weekly/" + days.at(-7), "monthly/" + firstOfMonth.AddDate(0, 0, -1).Format(time.DateOnly), "yearly/" + days.today.AddDate(-1, 0, 0).Format(time.DateOnly),
	} {
		p.ok(t, "PATCH", "/api/reviews/"+path, `{"nextFocus":"Sleep before eleven"}`)
	}
	p.ok(t, "GET", "/api/reviews/focus", "")
	monday := docsDays{today: days.today.AddDate(0, 0, -7-(int(days.today.Weekday())+6)%7)}
	if week := p.ok(t, "GET", "/api/summaries/weekly", "")["data"].(map[string]any); week["periodStart"] != monday.at(0) || week["periodEnd"] != monday.at(6) {
		t.Errorf("weekly summary from %v to %v, want the week of %s", week["periodStart"], week["periodEnd"], monday.at(0))
	}
	goals := p.ok(t, "GET", "/api/goals", "")["goals"].([]any)
	var goal, milestone string
	for _, item := range goals {
		if goal = item.(map[string]any)["id"].(string); item.(map[string]any)["title"] == "Join a club" {
			break
		}
	}
	milestone = p.ok(t, "GET", "/api/goals/"+goal, "")["milestones"].([]any)[0].(map[string]any)["id"].(string)
	links := fmt.Sprintf(`Joined! [[goal:%s]] and [[milestone:%s]]`, goal, milestone)
	thisWeek := "/api/reviews/weekly/" + days.at(0)
	p.ok(t, "GET", "/api/reviews/monthly/"+days.at(0), "")
	created := p.ok(t, "PATCH", thisWeek, `{"content":"`+links+`","nextFocus":"","completed":true,"expectedUpdatedAt":null}`)
	review := created["id"].(string)
	p.ok(t, "PATCH", thisWeek, fmt.Sprintf(`{"completed":true,"expectedUpdatedAt":%q}`, created["updatedAt"]))
	p.ok(t, "PATCH", thisWeek, `{}`)
	p.ok(t, "GET", "/api/reviews/yearly/"+days.at(0), "")
	p.refused(t, 409, "stale_edit", "PATCH", thisWeek, `{"content":"Stale","expectedUpdatedAt":null}`)
	p.pages(t, "/api/reviews?kind=weekly&")
	p.refused(t, 422, "invalid_kind", "GET", "/api/reviews", "")
	p.refused(t, 422, "invalid_limit", "GET", "/api/reviews?kind=weekly&limit=x", "")
	p.refused(t, 422, "invalid_cursor", "GET", "/api/reviews?kind=weekly&cursor=x", "")
	p.refused(t, 422, "date_in_future", "GET", "/api/reviews/weekly/"+days.at(14), "")
	p.refused(t, 422, "date_in_future", "PATCH", "/api/reviews/weekly/"+days.at(14), `{"content":"A"}`)
	p.refused(t, 422, "invalid_content", "PATCH", thisWeek, `{"content":"\u0000"}`)
	p.refused(t, 422, "invalid_next_focus", "PATCH", thisWeek, `{"nextFocus":"a\nb"}`)

	p.ok(t, "PATCH", "/api/daily-logs/"+days.at(0), `{"note":"`+links+`"}`)
	p.ok(t, "GET", "/api/links/goal/"+goal, "")
	p.ok(t, "GET", "/api/links/review/"+review, "")

	p.ok(t, "GET", "/api/search?q=joined", "")
	p.ok(t, "GET", "/api/search?q=first&types=milestone,achievement&limit=5", "")
	p.refused(t, 422, "invalid_query", "GET", "/api/search", "")
	p.refused(t, 422, "invalid_types", "GET", "/api/search?q=a&types=x", "")
	p.refused(t, 422, "invalid_limit", "GET", "/api/search?q=a&limit=0", "")

	p.pages(t, "/api/timeline?")
	p.ok(t, "GET", "/api/timeline?from="+days.at(-1)+"&to="+days.at(0), "")
	p.refused(t, 422, "invalid_range", "GET", "/api/timeline?from=x", "")
	p.refused(t, 422, "invalid_limit", "GET", "/api/timeline?limit=x", "")
	p.refused(t, 422, "invalid_cursor", "GET", "/api/timeline?cursor=x", "")
}

// docsListening covers the event stream.
func docsListening(t *testing.T, p docsPerson, pool *pgxpool.Pool) {
	const events = "/api/events"
	userID := p.ok(t, "GET", "/api/me", "")["id"].(string)
	p.refused(t, 401, "unauthenticated", "GET", events+"?user="+docsNoSuchID, "")
	listen := docsCall{method: "GET", path: events + "?client=a-page_with-an-ID&user=" + userID, session: p.session, stream: true}
	if got := p.send(t, listen); got.Code != 200 || got.Body.String() != "event: changed\ndata: {}\n\n" {
		t.Errorf("GET %s = %d %q, want one event", events, got.Code, got.Body)
	}
	p.refused(t, 400, "invalid_client_id", "GET", events+"?client=short", "")
	foreign := docsCall{method: "GET", path: events, session: p.session, header: http.Header{"Sec-Fetch-Site": {"cross-site"}}}
	docsWantError(t, events+" from another site", p.send(t, foreign), 403, "cross_site_request")

	ctx, leave := context.WithCancel(t.Context())
	var pages sync.WaitGroup
	for range 10 {
		answered := make(chan struct{})
		once := sync.OnceFunc(func() { close(answered) })
		pages.Go(func() {
			defer once()
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, events, nil)
			r.Header.Set("Cookie", docsCookie+p.session)
			p.router.ServeHTTP(docsListener{httptest.NewRecorder(), once}, r)
		})
		<-answered
	}
	p.refused(t, 429, "too_many_streams", "GET", events, "")
	leave()
	pages.Wait()

	stopping, stop := context.WithCancel(t.Context())
	stop()
	stopped := docsPerson{&docsApp{router: docsRouter(stopping, t, pool), doc: p.doc, coverage: p.coverage}, p.session}
	stopped.refused(t, 503, "live_unavailable", "GET", events, "")
}

// docsMoveData covers the export and the import.
func docsMoveData(t *testing.T, p docsPerson, pool *pgxpool.Pool) {
	exported := p.send(t, docsCall{method: "GET", path: "/api/export", session: p.session})
	if _, err := zip.NewReader(bytes.NewReader(exported.Body.Bytes()), int64(exported.Body.Len())); err != nil {
		t.Fatalf("the export is not a zip: %v", err)
	}
	docsWantError(t, "export from another site", p.send(t, docsCall{method: "GET", path: "/api/export", session: p.session, header: http.Header{"Sec-Fetch-Site": {"cross-site"}}}), 403, "cross_site_request")

	// A client that stops reading keeps its export unfinished.
	stuck := &docsStuckWriter{ResponseRecorder: httptest.NewRecorder(), writing: make(chan struct{}), release: make(chan struct{})}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/export", nil)
		r.Header.Set("Cookie", docsCookie+p.session)
		p.router.ServeHTTP(stuck, r)
	}()
	<-stuck.writing
	p.refused(t, 409, "export_in_progress", "GET", "/api/export", "")
	close(stuck.release)
	<-finished

	var sessions [2]docsPerson
	for i, email := range docsEmails[1:] {
		session, _ := docsSignIn(t, pool, email)
		sessions[i] = docsPerson{p.docsApp, session}
	}
	empty, busy := sessions[0], sessions[1]
	upload := func(who docsPerson, query string, body io.Reader) *httptest.ResponseRecorder {
		t.Helper()
		return who.send(t, docsCall{
			method: "POST", path: "/api/import" + query, session: who.session, upload: body, header: http.Header{"Content-Type": {"application/zip"}},
		})
	}
	sample, err := os.ReadFile("../../internal/dataimport/testdata/export-v1.json")
	if err != nil {
		t.Fatal(err)
	}
	broken := strings.Replace(string(sample), `"color": "green"`, `"surprise": 1, "color": "green"`, 1)
	for _, c := range []struct {
		query, body string
		status      int
		code        string
	}{
		{"?dryRun=x", "", 422, "invalid_dry_run"},
		{"", "x", 422, "invalid_file"},
		{"", `{"format":"x"}`, 422, "unsupported_format"},
		{"", `{"format":"viastra-export/v1",`, 422, "invalid_data"},
		{"", broken, 422, "invalid_data"},
	} {
		docsWantError(t, "import of "+c.body, upload(empty, c.query, strings.NewReader(c.body)), c.status, c.code)
	}
	docsWantError(t, "import", upload(empty, "", io.LimitReader(docsZeroes{}, 64<<20+1)), 413, "file_too_large")

	// Two uploads that do not end take both places. The pipe is read once a place is taken.
	var uploads [2]*io.PipeWriter
	answers := make(chan *httptest.ResponseRecorder, 2)
	for i, who := range []docsPerson{empty, busy} {
		reader, writer := io.Pipe()
		uploads[i] = writer
		go func() {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/import", reader)
			r.Header.Set("Cookie", docsCookie+who.session)
			got := httptest.NewRecorder()
			p.router.ServeHTTP(got, r)
			answers <- got
		}()
		if _, err := writer.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	docsWantError(t, "import", upload(empty, "", strings.NewReader("x")), 409, "import_in_progress")
	docsWantError(t, "import", upload(p, "", strings.NewReader("x")), 503, "server_busy")
	for _, writer := range uploads {
		_ = writer.CloseWithError(errors.New("connection lost"))
		docsWantError(t, "broken import", <-answers, 400, "upload_failed")
	}
	docsWantError(t, "import", upload(empty, "", docsBrokenUpload{}), 400, "upload_failed")

	if got := upload(empty, "?dryRun=false", exported.Body); got.Code != 200 {
		t.Fatalf("import = %d %s", got.Code, docsShorten(got.Body.Bytes()))
	}
	docsWantError(t, "import", upload(empty, "", bytes.NewReader(sample)), 409, "account_not_empty")
}

// docsFromNotion covers the import of notes from Notion.
func docsFromNotion(t *testing.T, p docsPerson, pool *pgxpool.Pool) {
	const path = "/api/import/notion"
	upload := func(who docsPerson, query string, body io.Reader) *httptest.ResponseRecorder {
		t.Helper()
		return who.send(t, docsCall{
			method: "POST", path: path + query, session: who.session, upload: body, header: http.Header{"Content-Type": {"application/zip"}},
		})
	}
	html, crowded := map[string]string{"index.html": "x"}, map[string]string{}
	link := "[P](P%20152bb52ee2b580179846fd78b2b60ea9.md) "
	for i := range 501 {
		crowded[fmt.Sprintf("P %032x.md", i)] = strings.Repeat(link, 200)
	}
	crowded["P 152bb52ee2b580179846fd78b2b60ea9.md"] = "x"
	for _, c := range []struct {
		name, query string
		body        io.Reader
		status      int
		code        string
	}{
		{"with a wrong option", "?dryRun=x", strings.NewReader(""), 422, "invalid_dry_run"},
		{"of text", "", strings.NewReader("x"), 422, "invalid_file"},
		{"without pages", "", bytes.NewReader(docsZip(t, html)), 422, "unsupported_format"},
		{"with many links", "", bytes.NewReader(docsZip(t, crowded)), 422, "too_many_links"},
		{"of a large file", "", io.LimitReader(docsZeroes{}, 100<<20+1), 413, "file_too_large"},
		{"that breaks off", "", docsBrokenUpload{}, 400, "upload_failed"},
	} {
		docsWantError(t, "import "+c.name, upload(p, c.query, c.body), c.status, c.code)
	}

	// Two uploads that do not end take both places. The pipe is read once a place is taken.
	session, _ := docsSignIn(t, pool, docsEmails[1])
	other := docsPerson{p.docsApp, session}
	third, _ := docsSignIn(t, pool, docsEmails[2])
	var uploads [2]*io.PipeWriter
	answers := make(chan *httptest.ResponseRecorder, 2)
	for i, who := range []docsPerson{p, other} {
		reader, writer := io.Pipe()
		uploads[i] = writer
		go func() {
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, reader)
			r.Header.Set("Cookie", docsCookie+who.session)
			got := httptest.NewRecorder()
			p.router.ServeHTTP(got, r)
			answers <- got
		}()
		if _, err := writer.Write([]byte("x")); err != nil {
			t.Fatal(err)
		}
	}
	docsWantError(t, "import", upload(p, "", strings.NewReader("x")), 409, "import_in_progress")
	docsWantError(t, "import", upload(docsPerson{p.docsApp, third}, "", strings.NewReader("x")), 503, "server_busy")
	for _, writer := range uploads {
		_ = writer.CloseWithError(errors.New("connection lost"))
		docsWantError(t, "broken import", <-answers, 400, "upload_failed")
	}

	for _, query := range []string{"", "?dryRun=false"} {
		if got := upload(p, query, bytes.NewReader(docsNotionExport(t))); got.Code != 200 {
			t.Fatalf("import = %d %s", got.Code, docsShorten(got.Body.Bytes()))
		}
	}
}

// docsNotionExport returns a small export of Notion.
func docsNotionExport(t *testing.T) []byte {
	t.Helper()
	return docsZip(t, map[string]string{
		"Page 152bb52ee2b580179846fd78b2b60ea9.md":  "# Page\n\n[Gone](Gone%20152bb52ee2b5804da922efa8c3194444.md) ![x](x.png)",
		"Empty 25592a85546546a48b02dfa4fb545e1d.md": "# Empty",
		"x.png": "x",
	})
}

func docsZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var file bytes.Buffer
	w := zip.NewWriter(&file)
	for name, text := range files {
		out, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(out, text); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

type docsStuckWriter struct {
	*httptest.ResponseRecorder
	writing, release chan struct{}
}

func (w *docsStuckWriter) Write(data []byte) (int, error) {
	if w.writing != nil {
		close(w.writing)
		w.writing = nil
		<-w.release
	}
	return w.ResponseRecorder.Write(data)
}

type docsZeroes struct{}

func (docsZeroes) Read(data []byte) (int, error) { clear(data); return len(data), nil }

type docsBrokenUpload struct{}

func (docsBrokenUpload) Read([]byte) (int, error) { return 0, errors.New("connection lost") }

// docsCommonErrors gives every operation the errors that come before its own code runs.
func docsCommonErrors(t *testing.T, p docsPerson, days docsDays) {
	closed := docsUnusedPool(t)
	closed.Close()
	offline := &docsApp{router: docsRouter(t.Context(), t, closed), doc: p.doc, coverage: p.coverage}
	exists := func(parameter string) string {
		return map[string]string{"date": days.at(0), "kind": "weekly", "type": "note", "provider": "one"}[parameter]
	}
	valid := func(parameter string) string {
		if parameter == "id" {
			return docsNoSuchID
		}
		return exists(parameter)
	}
	malformed := func(string) string { return "x" }
	tooLarge := strings.Repeat(" ", 2<<20)

	for name, operation := range docsOperations(p.doc) {
		method, pattern, _ := strings.Cut(name, " ")
		path := docsPath(pattern, valid)
		documents := func(status, code string) bool { return p.coverage.documented[docsNote(name, status, code)] }
		session, header := p.session, http.Header{}
		signIn := operation.Security == nil // The default of the file is a session.
		if pattern == "/api/internal/jobs/run" {
			signIn, session, header = true, "", http.Header{"Authorization": {"Bearer " + docsJobsToken}}
		}
		if pattern == "/api/mcp" {
			signIn, session, header = true, "", http.Header{"Authorization": {"Bearer viastra_ai_" + token.NewIssuer(docsClientSecret).New()}}
		}

		got := p.send(t, docsCall{method: method, path: path})
		if (got.Code == http.StatusUnauthorized) != signIn {
			t.Errorf("%s without signing in = %d, but docs/api/openapi.yaml has security %v", name, got.Code, operation.Security)
		}
		if method != http.MethodGet {
			foreign := header.Clone()
			foreign.Set("Sec-Fetch-Site", "cross-site")
			if got := p.send(t, docsCall{method: method, path: path, session: session, header: foreign}); got.Code != http.StatusForbidden {
				t.Errorf("%s from another site = %d, want 403", name, got.Code)
			}
		}
		if documents("400", "invalid_query_string") {
			docsWantError(t, name, p.send(t, docsCall{method: method, path: path + "?a=%zz", session: session, header: header}), 400, "invalid_query_string")
		}
		if documents("400", "invalid_json") {
			for _, body := range []string{"{", `{"surprise":1}`, tooLarge} {
				docsWantError(t, name, p.send(t, docsCall{method: method, path: path, body: body, session: session}), 400, "invalid_json")
			}
		}
		if documents("404", "not_found") && strings.Contains(pattern, "{") {
			docsWantError(t, name, p.send(t, docsCall{method: method, path: docsPath(pattern, malformed), session: session}), 404, "not_found")
		}
		if documents("500", "internal") {
			docsWantError(t, name+" without a database", offline.send(t, docsCall{method: method, path: path, session: session, header: header}), 500, "internal")
		}
		if operation.Responses.Value("503") != nil && method == http.MethodGet || pattern == "/api/internal/jobs/run" {
			offline.send(t, docsCall{method: method, path: path, header: header})
		}
	}
}

func docsLeave(t *testing.T, p docsPerson) {
	otherOwner := docsCall{method: "POST", path: "/api/auth/logout", session: p.session, header: http.Header{"X-Viastra-User": {docsNoSuchID}}}
	docsWantError(t, "sign out from a different account", p.send(t, otherOwner), 401, "unauthenticated")
	p.ok(t, "POST", "/api/auth/logout-all", "")
	p.ok(t, "POST", "/api/auth/logout", "")
}
