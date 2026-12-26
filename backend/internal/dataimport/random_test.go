package dataimport

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The seed holds rows that somebody thought of. Here the app itself writes them, with
// random requests, so that an account can never end up with data that its own export
// carries but the import refuses or changes. What differs on purpose is left out: a link
// inside code keeps its ID, and an ID is written in lower case.
func TestImportTakesWhateverTheAppStores(t *testing.T) {
	t.Parallel()
	laptop, server := newTestApp(t), newTestApp(t)
	const seeds, steps = 6, 700
	accepted := &answers{byRequest: map[string]int{}}
	t.Run("seeds", func(t *testing.T) {
		for i := range seeds {
			t.Run(strconv.Itoa(i), func(t *testing.T) {
				t.Parallel()
				w := &randomWriter{
					account: laptop.signIn(t, fmt.Sprintf("user%d", i)), t: t, ids: map[string][]string{}, answers: accepted,
					rand: rand.New(rand.NewPCG(uint64(i), 2027)), //nolint:gosec // The same data in every run.
				}
				w.remember("area", "/api/areas", "areas")
				for range steps {
					w.step()
				}
				w.checkMove(server.signIn(t, fmt.Sprintf("user%d", i)))
			})
		}
	})
	// A request that is never accepted would leave the test blind to what it writes.
	for request, n := range accepted.byRequest {
		if n < 3 {
			t.Errorf("%s was accepted %d times", request, n)
		}
	}
}

// answers counts the accepted requests. Every request that was sent has an entry.
type answers struct {
	sync.Mutex
	byRequest map[string]int
}

func (a *answers) add(request string, n int) {
	a.Lock()
	defer a.Unlock()
	a.byRequest[request] += n
}

// oneAtATime keeps the imports of this test below the limit of the server.
var oneAtATime sync.Mutex

// checkMove restores the account on a server that has none of its rows, and compares
// everything.
func (w *randomWriter) checkMove(target account) {
	t := w.t
	t.Helper()
	// A new account is looked at before anything is restored.
	target.get(t, "/api/areas")
	file, before := w.export(t)
	oneAtATime.Lock()
	target.restore(t, file)
	oneAtATime.Unlock()

	first := func(user account) (id string) {
		if err := user.db.QueryRow(t.Context(), "SELECT id::text FROM areas WHERE user_id = $1 ORDER BY id LIMIT 1", user.user).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	newID, oldID := first(target), first(w.account)
	// Rows without an ID of their own are in the order of the IDs that they refer to.
	sorted := func(text string) string {
		lines := strings.Split(strings.ReplaceAll(text, "},\n", "}\n"), "\n")
		slices.Sort(lines)
		return strings.Join(lines, "\n")
	}
	_, after := target.export(t)
	wantSame(t, "data.json", sorted(comparable(original(t, after, newID, oldID))), sorted(comparable(before)))
	wantSame(t, "database", sorted(original(t, target.dump(t), newID, oldID)), sorted(w.dump(t)))
}

type randomWriter struct {
	account
	t       *testing.T
	rand    *rand.Rand
	ids     map[string][]string
	answers *answers
}

func pick[T any](w *randomWriter, from ...T) T { return from[w.rand.IntN(len(from))] }

func (w *randomWriter) chance(percent int) bool { return w.rand.IntN(100) < percent }

// some returns the ID of a random row, archived ones included.
func (w *randomWriter) some(kind string) string {
	if len(w.ids[kind]) == 0 {
		return id(9999)
	}
	return pick(w, w.ids[kind]...)
}

// orNull returns the ID of a random row, or null.
func (w *randomWriter) orNull(kind string) any {
	if w.chance(40) || len(w.ids[kind]) == 0 {
		return nil
	}
	return w.some(kind)
}

func (w *randomWriter) date() string {
	return fmt.Sprintf("%d-%02d-%02d", pick(w, 2026, 2026, 2026, 2027), pick(w, 1, 6, 12, 12, 12), pick(w, 1, 7, 20, 21, 22, 23, 24, 25, 28))
}

// recent is a day on which a repeating row of this test can occur.
func (w *randomWriter) recent() string { return fmt.Sprintf("2026-12-%d", 19+w.rand.IntN(7)) }

func (w *randomWriter) clock() string {
	return fmt.Sprintf("%02d:%02d", w.rand.IntN(24), pick(w, 0, 30, 59))
}

func (w *randomWriter) title() string {
	return pick(w, "Lari pagi 🏃🏽‍♀️", "  Spasi di pinggir  ", strings.Repeat("é", 200), strings.Repeat("🎯", 200), `"Kutip" \ <b>&amp;</b>`,
		"[[Bukan tautan]] | tabel", "日本語 العربية", "a\u00a0b\u200d", "null", "{}", "e\u0301") + pick(w, "", "", "", fmt.Sprint(" ", w.rand.IntN(1000)))
}

func (w *randomWriter) text() string {
	var b strings.Builder
	for range w.rand.IntN(6) {
		kind := pick(w, "goal", "milestone", "task", "note", "achievement", "vision_item", "wishlist_item", "event", "daily_log", "review")
		b.WriteString(pick(w,
			"# Judul 🎉\r\n\r\nPanjang **tebal** dan `kode`.\n", "- [ ] satu\n\t- [x] dua\n", "| a | b |\n| - | - |\n| 1 | 2 |\n",
			"Baris\u2028pisah \\n \\u0041 \"kutip\" </script>\n", "\n```\n[[goal:kode]]\n```\n",
			"[["+kind+":"+w.some(kind)+"]] ", "Lihat [["+kind+":"+w.some(kind)+"|label 🌱]].\n", "[[goal:"+id(9998)+"]] tidak ada\n",
			strings.Repeat("Panjang 📚 ", 20), "   ", "\x01\x1b[0m",
		))
	}
	return b.String()
}

func (w *randomWriter) rule() any {
	return pick[any](w, nil, "FREQ=DAILY", "FREQ=WEEKLY;BYDAY=MO,TH", "FREQ=DAILY;INTERVAL=2", "FREQ=DAILY;COUNT=5", "rrule:freq=monthly;bymonthday=-1",
		"FREQ=WEEKLY;UNTIL=20270201", "FREQ=YEARLY", "FREQ=MONTHLY;BYDAY=2TU")
}

// step sends one request. Many are refused, because the rows are in any state.
func (w *randomWriter) step() {
	type body = map[string]any
	// fields keeps a random part of the fields for a change of a row.
	fields := func(all body) body {
		for name := range all {
			if w.rand.IntN(3) > 0 {
				delete(all, name)
			}
		}
		return all
	}
	area := func() any { return w.orNull("area") }
	archived := w.chance(35)
	goal := func() body {
		return body{
			"areaId": w.some("area"), "title": w.title(), "description": w.text(), "startDate": "2026-0" + fmt.Sprint(1+w.rand.IntN(9)) + "-01", "endDate": "2027-12-31",
			"progressType": pick(w, "auto", "manual", "target", "target"), "manualProgress": w.rand.IntN(101), "unit": pick(w, "", "km", "Rp 💰"),
			"targetValue": json.RawMessage(pick(w, "0.01", "12.50", "100000", "1e6", "999999999999.99", "42.195")),
		}
	}
	milestone := func() body {
		return body{"title": w.title(), "dueDate": pick[any](w, nil, w.date()), "celebrate": w.chance(60)}
	}
	entry := func() body {
		return body{"value": json.RawMessage(pick(w, "0.01", "5", "1e3", "2.50")), "note": w.text(), "date": w.date()}
	}
	task := func() body {
		all := body{"title": w.title(), "notes": w.text()}
		switch w.rand.IntN(3) {
		case 0:
			all["recurrenceRule"], all["recurrenceStart"] = w.rule(), pick(w, "2026-12-01", "2026-11-28", "2026-12-20")
		case 1:
			all["plan"] = body{"date": w.date(), "startTime": w.clock(), "endTime": w.clock()}
			all["dueDate"] = w.date()
		}
		if w.chance(50) {
			all["areaId"] = area()
		} else {
			all["milestoneId"] = w.orNull("milestone")
		}
		return all
	}
	event := func() body {
		from := w.date()
		all := body{"title": w.title(), "notes": w.text(), "areaId": area(), "allDay": w.chance(50), "startDate": from, "endDate": from, "recurrenceRule": w.rule()}
		if all["allDay"] == false {
			all["startTime"], all["endTime"] = fmt.Sprintf("0%d:15", w.rand.IntN(9)), fmt.Sprintf("1%d:45", w.rand.IntN(9))
		}
		return all
	}
	achievement := func() body {
		return body{
			"title": w.title(), "description": w.text(), "date": w.date(), "areaId": area(), "inCv": w.chance(50), "inPortfolio": w.chance(50),
			"linkedinPostedOn": pick[any](w, nil, w.date()),
			"evidence":         pick[any](w, []body{}, []body{{"label": "Bukti 📎 <a>", "url": "https://example.com/?a=1&b=<c>#é"}}),
		}
	}
	vision := func() body {
		return body{"title": w.title(), "description": w.text(), "areaId": area(), "imageUrl": pick[any](w, nil, "https://example.com/a b.jpg", "https://example.com/é.jpg?x=1&copy=2")}
	}
	wish := func() body {
		return body{
			"title": w.title(), "description": w.text(), "url": pick[any](w, nil, "https://example.com/jam"), "rewardGoalId": w.orNull("goal"),
			"estimatedPrice": pick[any](w, nil, json.RawMessage("1e6"), json.RawMessage("1500000.90")),
		}
	}
	note := func() body {
		return body{"title": w.title(), "body": w.text(), "frontmatter": json.RawMessage(pick(w,
			`{}`, `{"tags": ["a", "é🌱"], "n": 1.50, "big": 1e300, "small": 1E-20, "neg": -0.0, "deep": {"a": [[{"b": null}]]}}`,
			`{"a b": "[[goal:`+w.some("goal")+`]]", "": "\u2028\ud83c\udf31\\", "\"": true}`, `{"x": "`+strings.Repeat("p", 16000)+`"}`))}
	}
	review := func() string {
		return "/api/reviews/" + pick(w, "weekly/2026-12-21", "weekly/2026-12-14", "monthly/2026-12-01", "yearly/2026-01-01", "weekly/2026-12-23")
	}

	switch w.rand.IntN(33) {
	case 0:
		if w.chance(30) {
			w.do(http.MethodPost, "/api/areas", "area", body{"name": w.title(), "color": pick(w, "red", "gray"), "icon": pick(w, "circle", "wallet")})
		}
		w.remember("area", "/api/areas", "areas")
	case 1:
		w.do(http.MethodPatch, "/api/areas/"+w.some("area"), "", fields(body{"name": w.title(), "color": "teal", "archived": archived}))
	case 2, 3:
		w.do(http.MethodPost, "/api/goals", "goal", goal())
	case 4, 5, 6:
		all := goal()
		all["status"], all["archived"] = pick(w, "active", "paused", "completed", "completed", "cancelled"), archived
		w.do(http.MethodPatch, "/api/goals/"+w.some("goal"), "", fields(all))
	case 7, 8:
		w.do(http.MethodPost, "/api/goals/"+w.some("goal")+"/milestones", "milestone", milestone())
	case 9, 10:
		all := milestone()
		all["completed"], all["archived"] = w.chance(60), archived
		w.do(http.MethodPatch, "/api/milestones/"+w.some("milestone"), "", fields(all))
	case 11:
		w.do(http.MethodPost, "/api/goals/"+w.some("goal")+"/entries", "entry", entry())
	case 12:
		all := entry()
		all["archived"] = archived
		w.do(http.MethodPatch, "/api/goal-entries/"+w.some("entry"), "", fields(all))
	case 13, 14:
		w.do(http.MethodPost, "/api/tasks", "task", task())
		if w.chance(30) {
			w.do(http.MethodPost, "/api/tasks", "recurring", body{"title": w.title(), "recurrenceRule": "FREQ=DAILY", "recurrenceStart": "2026-12-01"})
		}
	case 15, 16:
		all := task()
		all["completed"], all["archived"] = w.chance(50), archived
		w.do(http.MethodPatch, "/api/tasks/"+w.some(pick(w, "task", "task", "recurring")), "", fields(all))
	case 17, 18:
		w.do(http.MethodPut, "/api/tasks/"+w.some(pick(w, "task", "recurring", "recurring"))+"/occurrences/"+w.recent(), "", body{"status": pick(w, "done", "skipped", "open")})
	case 19:
		plan := body{"date": w.recent()}
		if w.chance(60) {
			plan["startTime"], plan["endTime"] = w.clock(), w.clock()
		}
		w.do(http.MethodPatch, "/api/tasks/"+w.some("recurring")+"/occurrences/"+w.recent(), "", body{"plan": pick[any](w, nil, plan, plan)})
	case 20:
		w.do(http.MethodPut, "/api/focus/"+pick(w, "2026-12-23", "2026-12-24"), "", body{"taskIds": []string{w.some("task"), w.some("task")}[:1+w.rand.IntN(2)]})
	case 21:
		w.do(http.MethodPost, "/api/calendar/events", "event", event())
		w.do(http.MethodPost, "/api/calendar/events", "repeating", body{
			"title": w.title(), "allDay": false, "startDate": "2026-12-01", "endDate": "2026-12-01", "startTime": "08:00", "endTime": "09:40", "recurrenceRule": "FREQ=DAILY",
		})
	case 22:
		all := event()
		all["archived"] = archived
		w.do(http.MethodPatch, "/api/calendar/events/"+w.some(pick(w, "event", "repeating")), "", fields(all))
	case 23:
		to := w.recent()
		move := body{"startDate": to, "endDate": to}
		if w.chance(80) {
			move["startTime"], move["endTime"] = "10:00", "11:30"
		}
		w.do(http.MethodPatch, "/api/calendar/events/"+w.some("repeating")+"/occurrences/"+w.recent(), "", fields(body{"cancelled": w.chance(50), "move": pick[any](w, nil, move, move)}))
	case 24:
		w.do(http.MethodPost, "/api/achievements", "achievement", achievement())
		w.remember("achievement", "/api/achievements?limit=100", "achievements")
	case 25:
		all := achievement()
		all["archived"] = archived
		w.do(http.MethodPatch, "/api/achievements/"+w.some("achievement"), "", fields(all))
	case 26:
		if w.chance(50) {
			w.do(http.MethodPost, "/api/affirmations", "affirmation", body{"content": pick(w, "Aku bisa 💪", "Dua\n\nbaris", strings.Repeat("🌟", 500))})
		} else {
			w.do(http.MethodPatch, "/api/affirmations/"+w.some("affirmation"), "", body{"archived": archived})
			w.get(w.t, "/api/affirmations/today")
		}
	case 27:
		if w.chance(50) {
			w.do(http.MethodPost, "/api/vision-items", "vision_item", vision())
		} else {
			all := vision()
			all["archived"] = archived
			w.do(http.MethodPatch, "/api/vision-items/"+w.some("vision_item"), "", fields(all))
		}
	case 28:
		switch w.rand.IntN(3) {
		case 0:
			w.do(http.MethodPost, "/api/wishlist", "wishlist_item", wish())
		case 1:
			all := wish()
			all["fulfilled"], all["archived"] = w.chance(50), archived
			w.do(http.MethodPatch, "/api/wishlist/"+w.some("wishlist_item"), "", fields(all))
		default:
			all := goal()
			delete(all, "manualProgress")
			w.do(http.MethodPost, "/api/wishlist/"+w.some("wishlist_item")+"/promote", "", all)
			w.remember("goal", "/api/goals", "goals")
		}
	case 29:
		if w.chance(60) {
			w.do(http.MethodPost, "/api/notes", "note", note())
		} else {
			all := note()
			delete(all, "body") // A change of the body also needs its last version.
			all["archived"] = archived
			w.do(http.MethodPatch, "/api/notes/"+w.some("note"), "", fields(all))
		}
	case 30:
		w.do(http.MethodPost, "/api/inbox", "inbox", body{"content": "Ide 💡 " + w.title() + "\n" + w.text()})
		if w.chance(60) {
			w.do(http.MethodPost, "/api/inbox/"+w.some("inbox")+"/process", "", body{"type": pick(w, "task", "note", "achievement", "wishlist_item"), "title": w.title(), "content": w.text()})
		} else {
			w.do(http.MethodPatch, "/api/inbox/"+w.some("inbox"), "", fields(body{"content": w.title(), "archived": archived}))
		}
	case 31:
		w.do(http.MethodPatch, "/api/daily-logs/"+pick(w, "2026-12-23", "2026-12-20", "2026-12-01", "2026-06-07"), "daily_log", fields(body{
			"mood": pick[any](w, nil, 1, 5), "moodTags": []string{"produktif", "a, b", `"{}"`, "🙂"}[:w.rand.IntN(5)],
		}))
		w.do(http.MethodPatch, review(), "review", body{"completed": w.chance(50)})
	case 32:
		w.do(http.MethodPatch, "/api/me", "", body{"timeZone": pick(w, "Asia/Jakarta", "Pacific/Kiritimati", "America/Los_Angeles", "Asia/Kathmandu"), "locale": pick(w, "id", "en")})
		w.do(http.MethodPatch, "/api/settings/notifications", "", fields(body{
			"quietHours": pick[any](w, nil, body{"start": "22:00", "end": "00:00"}), "checkInTime": w.clock(), "morningSummaryTime": pick[any](w, nil, w.clock()),
			"telegramEnabled": w.chance(50), "webPushEnabled": w.chance(50),
		}))
	}
}

var datePattern = regexp.MustCompile(`\d{4}-\d{2}-\d{2}(/|$)`)

// do sends a request and remembers the row that it made.
func (w *randomWriter) do(method, path, kind string, body any) {
	w.t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		w.t.Fatal(err)
	}
	rec := w.send(w.t, method, path, raw)
	name := method + " " + uuidPattern.ReplaceAllString(datePattern.ReplaceAllString(path, "DATE"), "ID")
	switch {
	case rec.Code >= http.StatusInternalServerError:
		w.t.Fatalf("%s %.500s = %d %s", name, raw, rec.Code, rec.Body)
	case rec.Code >= http.StatusBadRequest:
		w.answers.add(name, 0)
		return
	}
	w.answers.add(name, 1)
	var row struct{ ID string }
	if kind != "" && json.Unmarshal(rec.Body.Bytes(), &row) == nil && row.ID != "" && !slices.Contains(w.ids[kind], row.ID) {
		w.ids[kind] = append(w.ids[kind], row.ID)
	}
}

// remember adds the rows of a list, for those that another request made.
func (w *randomWriter) remember(kind, path, list string) {
	w.t.Helper()
	var answer map[string]json.RawMessage
	if err := json.Unmarshal([]byte(w.get(w.t, path)), &answer); err != nil {
		w.t.Fatal(err)
	}
	var rows []struct{ ID string }
	if err := json.Unmarshal(answer[list], &rows); err != nil {
		w.t.Fatal(err)
	}
	for _, row := range rows {
		if !slices.Contains(w.ids[kind], row.ID) {
			w.ids[kind] = append(w.ids[kind], row.ID)
		}
	}
}
