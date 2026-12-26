package export

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestExportHoldsBothFormats(t *testing.T) {
	a := newTestApp(t)
	token, user := a.signIn(t, "owner")
	a.seed(t, user, "1")
	a.exec(t, "UPDATE users SET created_at = '2026-12-19 01:00:00+00', updated_at = '2026-12-19 01:00:00+00'")

	rec := a.get(t, token)
	for header, want := range map[string]string{
		"Content-Type":        "application/zip",
		"Content-Disposition": `attachment; filename="viastra-export-2026-12-23.zip"`,
		"Cache-Control":       "no-store",
	} {
		if got := rec.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	d := a.download(t, token)

	want := []string{
		"README.md", "data.json",
		"markdown/achievements/100 km pertama.md", "markdown/achievements/Juara lomba.md", "markdown/achievements/archived/Old goal.md",
		"markdown/affirmations.md",
		"markdown/daily-logs/2026-12-20.md",
		"markdown/events/archived.md", "markdown/events/once.md", "markdown/events/repeating.md",
		"markdown/goals/Lari 500 km.md", "markdown/goals/archived/Old goal.md", "markdown/inbox.md",
		"markdown/notes/Ide.md", "markdown/notes/archived/Old note.md",
		"markdown/reviews/2026-12.md", "markdown/reviews/2026-W53.md",
		"markdown/tasks/archived.md", "markdown/tasks/completed.md", "markdown/tasks/open.md", "markdown/tasks/recurring.md",
		"markdown/vision/Rumah -impian-.md", "markdown/vision/archived/Old vision.md",
		"markdown/wishlist/Jam lari.md", "markdown/wishlist/archived/Old wish.md",
	}
	if got := d.names(); !slices.Equal(got, want) {
		t.Errorf("files = %q\nwant %q", got, want)
	}

	wantText(t, "goal", d.files["markdown/goals/Lari 500 km.md"], `---
type: "goal"
id: "10000000-0000-7000-8000-0000000000b1"
title: "Lari 500 km"
area: "Kesehatan"
status: "active"
startDate: "2027-01-01"
endDate: "2027-12-31"
progressType: "target"
progress: 2
currentValue: 12.5
targetValue: 500
unit: "km"
createdAt: "2026-12-20T22:04:05+07:00"
updatedAt: "2026-12-20T22:04:05+07:00"
---

# Lari 500 km

> Pelan tapi *rutin*.

## Milestones

- [x] First 100 km · due 2027-03-31 · celebrate · completed 2026-12-20 22:04
- [ ] Dropped · archived 2026-12-20 22:04

## Progress entries

- 2027-01-05: 12.50 km

  Pagi

  Hujan
- 2027-01-06: 999999999999.99 km · archived 2026-12-20 22:04
`)
	wantText(t, "automatic achievement", d.files["markdown/achievements/100 km pertama.md"], `---
type: "achievement"
id: "10000000-0000-7000-8000-000000000051"
title: "100 km pertama"
date: "2026-12-20"
area: "Kesehatan"
source: "auto"
cv: false
portfolio: false
createdAt: "2026-12-20T22:04:05+07:00"
updatedAt: "2026-12-20T22:04:05+07:00"
---

# 100 km pertama

Milestone: [[goals/Lari 500 km|First 100 km]]
`)
	wantText(t, "manual achievement", d.files["markdown/achievements/Juara lomba.md"], `---
type: "achievement"
id: "10000000-0000-7000-8000-000000000052"
title: "Juara lomba"
date: "2026-12-19"
source: "manual"
cv: true
portfolio: true
linkedinPostedOn: "2026-12-20"
createdAt: "2026-12-20T22:04:05+07:00"
updatedAt: "2026-12-20T22:04:05+07:00"
---

# Juara lomba

> Lomba *kota*.

## Evidence

- [Foto \[asli\]](<https://example.com/a?b=%3Cc%3E&amp;copy;=1>)
`)
	if text := d.files["markdown/achievements/archived/Old goal.md"]; !strings.Contains(text, "\nGoal: [[goals/archived/Old goal|Old goal]]\n") {
		t.Errorf("achievement does not link to its goal:\n%s", text)
	}
	wantText(t, "affirmations", d.files["markdown/affirmations.md"], `# Affirmations

- 2026-12-20 22:04

  Aku tenang.

  Aku *cukup*.
- 2026-12-20 22:04 · archived 2026-12-20 22:04

  Old affirmation
`)
	wantText(t, "vision item", d.files["markdown/vision/Rumah -impian-.md"], `---
type: "vision"
id: "10000000-0000-7000-8000-000000000043"
title: "Rumah [impian]"
area: "Kesehatan"
position: 1
createdAt: "2026-12-20T22:04:05+07:00"
updatedAt: "2026-12-20T22:04:05+07:00"
---

# Rumah \[impian\]

![Rumah \[impian\]](<https://example.com/a.jpg?w=1&amp;copy=2>)

> Dekat *laut*.
`)
	wantText(t, "wish", d.files["markdown/wishlist/Jam lari.md"], `---
type: "wish"
id: "10000000-0000-7000-8000-000000000045"
title: "Jam lari"
estimatedPrice: 999999999999.90
fulfilledAt: "2026-12-20T22:04:05+07:00"
createdAt: "2026-12-20T22:04:05+07:00"
updatedAt: "2026-12-20T22:04:05+07:00"
---

# Jam lari

Reward for: [[goals/archived/Old goal|Old goal]]

Became goal: [[goals/Lari 500 km|Lari 500 km]]

Link: [https://example.com/jam?a=1\&b=2](<https://example.com/jam?a=1&amp;b=2>)

> Yang *ringan*.
`)
	wantText(t, "open tasks", d.files["markdown/tasks/open.md"], `# Open tasks

- [ ] Beli sepatu · milestone [[goals/Lari 500 km|First 100 km]] · due 2027-01-10 · planned 2027-01-09 23:00 to 01:30

  Ukuran 42
`)
	wantText(t, "recurring tasks", d.files["markdown/tasks/recurring.md"], `# Recurring tasks

- [ ] Peregangan · area Kesehatan · repeats FREQ=DAILY from 2026-12-01
  - Done: 2026-12-19, 2026-12-20
  - Skipped: 2026-12-21
  - Open: 2026-12-23
  - Planned: 2026-12-21 for 2026-12-22, 2026-12-23 for 2026-12-24
`)
	wantText(t, "archived tasks", d.files["markdown/tasks/archived.md"], `# Archived tasks

- [ ] Old task · archived 2026-12-20 22:04
`)
	wantText(t, "events", d.files["markdown/events/once.md"], "# Events\n\n"+
		"- 2027-01-08 01:00 to 2027-01-08 02:30 · Rapat \\[penting\\] · area Kesehatan\n\n  Bawa *laptop*\n\n  <!-- lalu\n"+
		"- 2027-01-08 to 2027-01-10 · Kemah\n")
	wantText(t, "repeating events", d.files["markdown/events/repeating.md"], `# Repeating events

- 2027-01-07 08:00 to 2027-01-07 09:40 · Kuliah · repeats FREQ=WEEKLY;BYDAY=TH
  - 2027-01-14 moved to 2027-01-15 10:00 to 2027-01-15 11:40
  - 2027-01-21 cancelled
`)
	wantText(t, "archived events", d.files["markdown/events/archived.md"], `# Archived events

- 2027-01-08 · Old event · archived 2026-12-20 22:04
`)
	// The body is byte for byte what the user wrote.
	wantText(t, "note", d.files["markdown/notes/Ide.md"], `---
big: 12345678901234567890
tags: ["work","true"]
draft: null
rating: 1.50
viastra_id: "10000000-0000-7000-8000-0000000000f1"
viastra_title: "Ide"
viastra_created: "2026-12-20T22:04:05+07:00"
viastra_updated: "2026-12-20T22:04:05+07:00"
---
# Ide`+"\r\n\nIsi tanpa baris akhir")
	wantText(t, "inbox", d.files["markdown/inbox.md"], `# Inbox

- [ ] 2026-12-20 22:04

  Beli kopi
- [x] 2026-12-20 22:04 · became note [[notes/Ide|Ide]]

  Ide
  baru
- [ ] 2026-12-20 22:04 · archived 2026-12-20 22:04

  Old item
- [x] 2026-12-20 22:04 · became wishlist item [[wishlist/Jam lari|Jam lari]]

  Jam
`)
	wantText(t, "daily log", d.files["markdown/daily-logs/2026-12-20.md"], `---
type: "daily-log"
id: "10000000-0000-7000-8000-000000000081"
date: "2026-12-20"
mood: 4
moodTags: ["produktif","a, b"]
createdAt: "2026-12-20T22:04:05+07:00"
updatedAt: "2026-12-20T22:04:05+07:00"
---

# 2026-12-20

## Gratitude

> Kopi

## Note

Hari yang baik
`)
	wantText(t, "review", d.files["markdown/reviews/2026-W53.md"], `---
type: "review"
id: "10000000-0000-7000-8000-000000000071"
kind: "weekly"
periodStart: "2026-12-28"
periodEnd: "2027-01-03"
nextFocus: "Tidur cukup"
completedAt: "2026-12-20T22:04:05+07:00"
createdAt: "2026-12-20T22:04:05+07:00"
updatedAt: "2026-12-20T22:04:05+07:00"
---

# Weekly review 2026-W53

Next focus: Tidur cukup

Lancar
`)
	if text := d.files["markdown/goals/archived/Old goal.md"]; !strings.Contains(text, "\narchivedAt: \"2026-12-20T22:04:05+07:00\"\n") {
		t.Errorf("archived goal has no archive date:\n%s", text)
	}

	// One row of each table in full. Decimals and microseconds must stay exact.
	for _, want := range []string{
		`"format": "viastra-export/v1"`,
		`"exportedAt": "2026-12-23T18:30:00Z"`,
		`"profile": {"id": "` + user.String() + `", "email": "owner@example.com", "name": "owner", "timeZone": "Asia/Jakarta", "locale": "id", "createdAt": "2026-12-19T01:00:00Z", "updatedAt": "2026-12-19T01:00:00Z", "archivedAt": null}`,
		`"notificationSettings": {"quietStart": "22:00", "quietEnd": "06:00", "checkInTime": "21:00", "morningSummaryTime": null, "telegramEnabled": false, "webPushEnabled": true, "createdAt": "2026-12-20T15:04:05.123456Z", "updatedAt": "2026-12-20T15:04:05.123456Z"}`,
		`{"id": "10000000-0000-7000-8000-0000000000d1", "goalId": "10000000-0000-7000-8000-0000000000b1", "value": 12.50, "note": "Pagi\n\nHujan", "entryDate": "2027-01-05", "createdAt": "2026-12-20T15:04:05.123456Z", "updatedAt": "2026-12-20T15:04:05.123456Z", "archivedAt": null}`,
		`"value": 999999999999.99`,
		`"estimatedPrice": 999999999999.90`,
		`"rating": 1.50`,
		`"big": 12345678901234567890`,
		`"body": "# Ide\r\n\nIsi tanpa baris akhir"`,
		`{"id": "10000000-0000-7000-8000-000000000031", "areaId": "10000000-0000-7000-8000-0000000000a1", "title": "Rapat [penting]", "notes": "Bawa *laptop*\n\n<!-- lalu", "startsAt": "2027-01-07T18:00:00Z", "endsAt": "2027-01-07T19:30:00Z", "startDate": null, "endDate": null, "startTime": null, "endTime": null, "recurrenceRule": null, "createdAt": `,
		`"plannedDate": "2027-01-09", "plannedStart": "23:00", "plannedEnd": "01:30"}`,
		`"eventType": "task.reopened"`,
		`"title": "Withdrawn"`,
		`"withdrawnAt": "2026-12-20T15:04:05.123456Z"`,
	} {
		if !strings.Contains(d.json, want) {
			t.Errorf("data.json lacks %s", want)
		}
	}
	for table, want := range map[string]int{
		"areas": 2, "achievements": 4, "goals": 2, "milestones": 2, "goalProgressEntries": 2, "tasks": 4, "taskOccurrences": 4, "dailyFocus": 1, "calendarEvents": 4, "calendarEventOccurrences": 2,
		"notes": 2, "inboxItems": 4, "affirmations": 2, "visionItems": 2, "wishlistItems": 2, "dailyLogs": 1, "reviews": 2, "timelineEvents": 2,
	} {
		if got := len(d.rows(t, table)); got != want {
			t.Errorf("%s has %d rows, want %d", table, got, want)
		}
	}
	if t.Failed() {
		t.Log(d.json)
	}
}

func TestExportIsTheSameEachTime(t *testing.T) {
	a := newTestApp(t)
	token, user := a.signIn(t, "owner")
	a.seed(t, user, "1")
	if first, second := a.download(t, token), a.download(t, token); !slices.Equal(first.raw, second.raw) {
		t.Error("two exports of the same data differ")
	}
}

func TestExportOfEmptyAccount(t *testing.T) {
	a := newTestApp(t)
	token, _ := a.signIn(t, "owner")
	d := a.download(t, token)
	if got := d.names(); !slices.Equal(got, []string{"README.md", "data.json"}) {
		t.Errorf("files = %q", got)
	}
	for name, value := range d.data {
		switch name {
		case "format", "exportedAt", "profile":
		case "notificationSettings":
			wantText(t, name, string(value), "null")
		default:
			wantText(t, name, string(value), "[]")
		}
	}
	// Reading areas through their API creates the default ones. An export must not.
	var count int
	if err := a.db.QueryRow(t.Context(), "SELECT count(*) FROM areas").Scan(&count); err != nil || count != 0 {
		t.Errorf("areas = %d, %v", count, err)
	}
}

func TestExportRequiresSession(t *testing.T) {
	a := newTestApp(t)
	for _, token := range []string{"", "wrong"} {
		a.wantError(t, a.get(t, token), http.StatusUnauthorized, "unauthenticated")
	}
}

func TestExportRefusesOtherSites(t *testing.T) {
	a := newTestApp(t)
	token, _ := a.signIn(t, "owner")
	for site, status := range map[string]int{
		"cross-site": http.StatusForbidden, "same-site": http.StatusForbidden,
		"same-origin": http.StatusOK, "none": http.StatusOK, // none: the user opened the address.
	} {
		req := newRequest(t, token, exportPath)
		req.Header.Set("Sec-Fetch-Site", site)
		rec := httptest.NewRecorder()
		a.router.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Errorf("%s: status = %d, want %d", site, rec.Code, status)
		}
		if status == http.StatusForbidden {
			a.wantError(t, rec, status, "cross_site_request")
		}
	}
}

func TestExportHoldsOnlyTheUsersOwnDataAndNoSecrets(t *testing.T) {
	a := newTestApp(t)
	ownerToken, owner := a.signIn(t, "owner")
	otherToken, other := a.signIn(t, "other")
	a.seed(t, owner, "1")
	a.seed(t, other, "2")
	a.exec(t, `INSERT INTO integrations (user_id, provider, scopes, access_token) SELECT id, 'github', '{repo}', 'sealed' FROM users`)

	for _, test := range []struct {
		token   string
		own     string
		foreign []string
	}{
		{ownerToken, "10000000-0000-", []string{"20000000-0000-", "other@example.com", other.String()}},
		{otherToken, "20000000-0000-", []string{"10000000-0000-", "owner@example.com", owner.String()}},
	} {
		var hash string
		err := a.db.QueryRow(t.Context(), "SELECT encode(sha256($1::text::bytea), 'hex')", test.token).Scan(&hash)
		if err != nil {
			t.Fatal(err)
		}
		d := a.download(t, test.token)
		if !strings.Contains(d.json, test.own) {
			t.Error("the user's own rows are missing")
		}
		secrets := []string{test.token, hash, "google-", "googleId", "google_id", "tokenHash", "token_hash", "sessions", "integrations", "accessToken", "access_token", "user_id", "userId"}
		for name, text := range d.files {
			for _, forbidden := range append(secrets, test.foreign...) {
				if strings.Contains(text, forbidden) {
					t.Errorf("%s contains %q", name, forbidden)
				}
			}
		}
	}
}

func TestExportReadsEveryPage(t *testing.T) {
	a := newTestApp(t)
	token, user := a.signIn(t, "owner")
	const count = 401 // Two full pages and one row.
	for _, statement := range []string{
		`INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, 'Area', 'blue', 'circle', 1)`,
		`INSERT INTO goals (user_id, area_id, title, start_date, end_date, progress_type, target_value)
			SELECT $1, id, 'Goal ' || n, '2027-01-01', '2027-12-31', 'target', 1 FROM areas, generate_series(1, 3) n`,
		`INSERT INTO goal_progress_entries (user_id, goal_id, value, entry_date)
			SELECT $1, id, n, DATE '2027-01-01' + n % 7 FROM goals, generate_series(1, 401) n`,
		`INSERT INTO achievements (user_id, source, title, achieved_on) SELECT $1, 'manual', 'Achievement', '2026-12-20' FROM generate_series(1, 401) n`,
		`INSERT INTO affirmations (user_id, content) SELECT $1, 'Affirmation' FROM generate_series(1, 401) n`,
		`INSERT INTO vision_items (user_id, title, position) SELECT $1, 'Vision', n FROM generate_series(1, 401) n`,
		`INSERT INTO wishlist_items (user_id, title) SELECT $1, 'Wish' FROM generate_series(1, 401) n`,
		`INSERT INTO tasks (user_id, title) SELECT $1, 'Task ' || n FROM generate_series(1, 401) n`,
		`INSERT INTO calendar_events (user_id, title, start_date, end_date) SELECT $1, 'Event', '2027-01-07', '2027-01-07' FROM generate_series(1, 401) n`,
		`INSERT INTO notes (user_id, title) SELECT $1, 'Note' FROM generate_series(1, 401) n`,
		`INSERT INTO inbox_items (user_id, content) SELECT $1, 'Item ' || n FROM generate_series(1, 401) n`,
		`INSERT INTO daily_logs (user_id, log_date) SELECT $1, DATE '2026-01-01' + n FROM generate_series(1, 401) n`,
		`INSERT INTO reviews (user_id, kind, period_start) SELECT $1, 'monthly', DATE '1990-01-01' + n * INTERVAL '1 month' FROM generate_series(1, 401) n`,
		`INSERT INTO reviews (user_id, kind, period_start) SELECT $1, 'weekly', DATE '2026-01-05' + n * 7 FROM generate_series(1, 401) n`,
		`INSERT INTO timeline_events (user_id, occurred_at, event_type, entity_type, entity_id, payload)
			SELECT $1, '2026-12-20', 'note.created', 'note', id, '{}' FROM notes`,
	} {
		a.exec(t, statement, user)
	}
	d := a.download(t, token)
	for table, want := range map[string]int{
		"goalProgressEntries": 3 * count, "achievements": count, "affirmations": count, "visionItems": count, "wishlistItems": count, "tasks": count, "calendarEvents": count, "notes": count, "inboxItems": count, "dailyLogs": count,
		"reviews": 2 * count, "timelineEvents": count,
	} {
		seen := map[any]bool{}
		for _, row := range d.rows(t, table) {
			seen[row["id"]] = true
		}
		if len(seen) != want {
			t.Errorf("%s has %d different rows, want %d", table, len(seen), want)
		}
	}
	for path, want := range map[string]int{"tasks/open.md": count, "events/once.md": count, "inbox.md": count, "affirmations.md": count, "goals/Goal 1.md": count, "goals/Goal 3.md": count} {
		if got := strings.Count(d.files["markdown/"+path], "\n- "); got != want {
			t.Errorf("%s has %d items, want %d", path, got, want)
		}
	}
	notes := 0
	for name := range d.files {
		if strings.HasPrefix(name, "markdown/notes/") {
			notes++
		}
	}
	if notes != count {
		t.Errorf("note files = %d, want %d", notes, count)
	}
}
