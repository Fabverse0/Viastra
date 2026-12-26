package search_test

import (
	"bytes"
	"cmp"
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/calendar"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/inbox"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/reviews"
	"github.com/Fabverse0/viastra/backend/internal/search"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

type app struct {
	db     *pgxpool.Pool
	auth   *auth.Service
	router http.Handler
	logs   *bytes.Buffer
}

func newApp(t *testing.T) *app {
	t.Helper()
	db := dbtest.New(t)
	logs := new(bytes.Buffer)
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelError}))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(db, []string{"one@example.com", "two@example.com"})
	areaService := areas.NewService(db, goals.HasOpenGoals)
	goalService := goals.NewService(db, areaService, tasks.CountMilestoneTasks, achievements.Sync)
	dailyLogService := dailylog.NewService(db, time.Now)
	taskService := tasks.NewService(db, areaService, time.Now)
	achievementService := achievements.NewService(db, areaService, time.Now)
	manifestingService := manifesting.NewService(db, areaService, time.Now)
	service := search.NewService(db, map[string]search.Source{
		search.TypeNote:         notes.NewService(db).Search,
		search.TypeGoal:         goalService.Search,
		search.TypeMilestone:    goalService.SearchMilestones,
		search.TypeTask:         taskService.Search,
		search.TypeInboxItem:    inbox.NewService(db, nil, nil).Search,
		search.TypeDailyLog:     dailyLogService.Search,
		search.TypeReview:       reviews.NewService(db, time.Now, areaService, goalService, timeline.NewService(db, goalService.MilestoneGoals), dailyLogService, taskService, achievementService, manifestingService).Search,
		search.TypeAchievement:  achievementService.Search,
		search.TypeAffirmation:  manifestingService.SearchAffirmations,
		search.TypeVisionItem:   manifestingService.SearchVisionItems,
		search.TypeWishlistItem: manifestingService.SearchWishlist,
		search.TypeEvent:        calendar.NewService(db, areaService, authService.Location).Search,
	})
	search.NewHandler(service, logger).Register(router, auth.NewHandler(authService, nil, baseURL, logger).RequireUser)
	return &app{db: db, auth: authService, router: router, logs: logs}
}

// A person is a signed-in user with one area.
type person struct {
	*app
	token    string
	id, area pgtype.UUID
}

func (a *app) signIn(t *testing.T, name string) *person {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	p := &person{app: a, token: token}
	p.id = a.insert(t, "SELECT id FROM users WHERE google_id = $1", name)
	p.area = a.insert(t, "INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, 'Area', 'blue', 'test', 1) RETURNING id", p.id)
	return p
}

func (a *app) insert(t *testing.T, query string, args ...any) (id pgtype.UUID) {
	t.Helper()
	if err := a.db.QueryRow(t.Context(), query, args...).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (a *app) exec(t *testing.T, query string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), query, args...); err != nil {
		t.Fatal(err)
	}
}

func (p *person) addNote(t *testing.T, title, body string) pgtype.UUID {
	t.Helper()
	return p.insert(t, "INSERT INTO notes (user_id, title, body) VALUES ($1, $2, $3) RETURNING id", p.id, title, body)
}

func (p *person) addTask(t *testing.T, title, body string) pgtype.UUID {
	t.Helper()
	return p.insert(t, "INSERT INTO tasks (user_id, title, notes, due_date) VALUES ($1, $2, $3, '2027-02-03') RETURNING id", p.id, title, body)
}

func (p *person) addGoal(t *testing.T, title, body string) pgtype.UUID {
	t.Helper()
	return p.insert(t, `INSERT INTO goals (user_id, area_id, title, description, start_date, end_date, progress_type)
		VALUES ($1, $2, $3, $4, '2027-01-01', '2027-12-31', 'auto') RETURNING id`, p.id, p.area, title, body)
}

func (p *person) addMilestone(t *testing.T, goal pgtype.UUID, title string) pgtype.UUID {
	t.Helper()
	return p.insert(t, "INSERT INTO milestones (user_id, goal_id, title, position, due_date) VALUES ($1, $2, $3, 1, '2027-03-04') RETURNING id", p.id, goal, title)
}

func (p *person) addInboxItem(t *testing.T, content string) pgtype.UUID {
	t.Helper()
	return p.insert(t, "INSERT INTO inbox_items (user_id, content) VALUES ($1, $2) RETURNING id", p.id, content)
}

func (p *person) addLog(t *testing.T, date, note, gratitude string) pgtype.UUID {
	t.Helper()
	return p.insert(t, "INSERT INTO daily_logs (user_id, log_date, note, gratitude) VALUES ($1, $2::text::date, $3, $4) RETURNING id", p.id, date, note, gratitude)
}

func (p *person) addReview(t *testing.T, kind, start, content, focus string) pgtype.UUID {
	t.Helper()
	return p.insert(t, "INSERT INTO reviews (user_id, kind, period_start, content, next_focus) VALUES ($1, $2, $3::text::date, $4, $5) RETURNING id", p.id, kind, start, content, focus)
}

func (p *person) addAchievement(t *testing.T, title, body string) pgtype.UUID {
	t.Helper()
	return p.insert(t, `INSERT INTO achievements (user_id, source, title, description, achieved_on)
		VALUES ($1, 'manual', $2, $3, '2027-05-06') RETURNING id`, p.id, title, body)
}

func (p *person) addAffirmation(t *testing.T, content string) pgtype.UUID {
	t.Helper()
	return p.insert(t, "INSERT INTO affirmations (user_id, content) VALUES ($1, $2) RETURNING id", p.id, content)
}

func (p *person) addVisionItem(t *testing.T, title, body string) pgtype.UUID {
	t.Helper()
	return p.insert(t, "INSERT INTO vision_items (user_id, title, description, position) VALUES ($1, $2, $3, 1) RETURNING id", p.id, title, body)
}

func (p *person) addWish(t *testing.T, title, body string) pgtype.UUID {
	t.Helper()
	return p.insert(t, "INSERT INTO wishlist_items (user_id, title, description) VALUES ($1, $2, $3) RETURNING id", p.id, title, body)
}

// addEvent adds one that starts at 01:00 on Friday, which is still Thursday.
func (p *person) addEvent(t *testing.T, title, body string) pgtype.UUID {
	t.Helper()
	return p.insert(t, `INSERT INTO calendar_events (user_id, title, notes, starts_at, ends_at)
		VALUES ($1, $2, $3, '2027-01-07 18:00:00+00', '2027-01-07 19:00:00+00') RETURNING id`, p.id, title, body)
}

// addAll stores one item of every type that holds the word in its main text.
func (p *person) addAll(t *testing.T, word string) {
	t.Helper()
	p.addNote(t, word, "")
	p.addTask(t, word, "")
	p.addMilestone(t, p.addGoal(t, word, ""), word)
	p.addInboxItem(t, word)
	p.addLog(t, "2027-01-05", word, "")
	p.addReview(t, "weekly", "2027-01-04", word, "")
	p.addAchievement(t, word, "")
	p.addEvent(t, word, "")
	p.addManifesting(t, word)
}

func (p *person) addManifesting(t *testing.T, word string) {
	t.Helper()
	p.addAffirmation(t, word)
	p.addVisionItem(t, word, "")
	p.addWish(t, word, "")
}

type page struct {
	Results []search.Result `json:"results"`
	HasMore bool            `json:"hasMore"`
}

func (a *app) get(t *testing.T, token, query string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/search?"+query, nil)
	if token != "" {
		req.Header.Set("Cookie", "viastra_session="+token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func (p *person) search(t *testing.T, params url.Values) page {
	t.Helper()
	rec := p.get(t, p.token, params.Encode())
	if rec.Code != http.StatusOK {
		t.Fatalf("search %.200q: status = %d, body = %s", params, rec.Code, rec.Body)
	}
	var found page
	if err := json.Unmarshal(rec.Body.Bytes(), &found); err != nil {
		t.Fatal(err)
	}
	if found.Results == nil {
		t.Fatalf("results are missing: %s", rec.Body)
	}
	return found
}

func (p *person) find(t *testing.T, text string) page {
	t.Helper()
	return p.search(t, url.Values{"q": {text}})
}

func types(found page) []string {
	names := make([]string, 0, len(found.Results))
	for _, result := range found.Results {
		names = append(names, result.Type)
	}
	slices.Sort(names)
	return names
}

func titles(found page) []string {
	names := make([]string, 0, len(found.Results))
	for _, result := range found.Results {
		names = append(names, result.Title.String)
	}
	return names
}

var allTypes = []string{
	"achievement", "affirmation", "daily_log", "event", "goal", "inbox_item", "milestone", "note", "review", "task", "vision_item", "wishlist_item",
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != status || body["error"] != code {
		t.Fatalf("response = %d %s, want %d %s", rec.Code, rec.Body, status, code)
	}
}

func TestEveryType(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	goal := p.addGoal(t, "Lari pagi", "Target *kebugaran* tahun ini")
	milestone := p.addMilestone(t, goal, "Lari kebugaran 5 km")
	p.exec(t, "UPDATE milestones SET completed_at = now() WHERE id = $1", milestone)
	wish := p.addWish(t, "Sepeda", "Untuk kebugaran")
	p.exec(t, "UPDATE wishlist_items SET fulfilled_at = now() WHERE id = $1", wish)
	for _, want := range []struct {
		kind, id, title, snippet, date, reviewKind, goalID string
		completed                                          bool
	}{
		{kind: "milestone", id: milestone.String(), title: "Lari kebugaran 5 km", date: "2027-03-04", goalID: goal.String(), completed: true},
		{kind: "goal", id: goal.String(), title: "Lari pagi", snippet: "Target *kebugaran* tahun ini"},
		{kind: "note", id: p.addNote(t, "Catatan", "Artikel\n\ttentang  kebugaran").String(), title: "Catatan", snippet: "Artikel tentang kebugaran"},
		{kind: "task", id: p.addTask(t, "Daftar gym", "demi kebugaran").String(), title: "Daftar gym", snippet: "demi kebugaran", date: "2027-02-03"},
		{kind: "inbox_item", id: p.addInboxItem(t, "Cari kelas kebugaran").String(), snippet: "Cari kelas kebugaran"},
		{kind: "daily_log", id: p.addLog(t, "2027-01-05", "Hari biasa.", "Bersyukur atas kebugaran").String(), snippet: "Hari biasa. Bersyukur atas kebugaran", date: "2027-01-05"},
		{kind: "review", id: p.addReview(t, "weekly", "2027-01-04", "Minggu tenang.", "Jaga kebugaran").String(), snippet: "Minggu tenang. Jaga kebugaran", date: "2027-01-04", reviewKind: "weekly"},
		{kind: "achievement", id: p.addAchievement(t, "Juara lomba", "Lomba *kebugaran* kampus").String(), title: "Juara lomba", snippet: "Lomba *kebugaran* kampus", date: "2027-05-06"},
		{kind: "event", id: p.addEvent(t, "Senam", "Kelas *kebugaran* malam").String(), title: "Senam", snippet: "Kelas *kebugaran* malam", date: "2027-01-07"},
		{kind: "affirmation", id: p.addAffirmation(t, "Aku menjaga\nkebugaran").String(), snippet: "Aku menjaga kebugaran"},
		{kind: "vision_item", id: p.addVisionItem(t, "Rumah", "Ruang *kebugaran* sendiri").String(), title: "Rumah", snippet: "Ruang *kebugaran* sendiri"},
		{kind: "wishlist_item", id: wish.String(), title: "Sepeda", snippet: "Untuk kebugaran", completed: true},
	} {
		t.Run(want.kind, func(t *testing.T) {
			rec := p.get(t, p.token, "q=kebugaran&types="+want.kind)
			nullable := func(text string) any {
				if text == "" {
					return nil
				}
				return text
			}
			wantJSON, err := json.Marshal(map[string]any{"hasMore": false, "results": []any{map[string]any{
				"type": want.kind, "id": want.id, "title": nullable(want.title), "snippet": want.snippet,
				"date": nullable(want.date), "kind": nullable(want.reviewKind), "goalId": nullable(want.goalID),
				"completed": want.completed,
			}}})
			if err != nil {
				t.Fatal(err)
			}
			var got, expected any
			if json.Unmarshal(rec.Body.Bytes(), &got) != nil || json.Unmarshal(wantJSON, &expected) != nil || !reflect.DeepEqual(got, expected) {
				t.Fatalf("response = %s, want %s", rec.Body, wantJSON)
			}
		})
	}
	if got := types(p.find(t, "kebugaran")); !slices.Equal(got, allTypes) {
		t.Fatalf("types without a filter = %q", got)
	}
}

func TestArchivedAndCompletedItems(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	p.addAll(t, "Aktif")
	p.addTask(t, "Selesai", "")
	p.addMilestone(t, p.addGoal(t, "Selesai", ""), "Selesai")
	p.exec(t, "UPDATE goals SET status = 'completed', completed_at = now() WHERE title = 'Selesai'")
	p.exec(t, "UPDATE milestones SET completed_at = now() WHERE title = 'Selesai'")
	p.exec(t, "UPDATE tasks SET completed_at = now() WHERE title = 'Selesai'")
	found := p.find(t, "selesai")
	if got := types(found); !slices.Equal(got, []string{"goal", "milestone", "task"}) {
		t.Fatalf("completed types = %q", got)
	}
	for _, result := range found.Results {
		if !result.Completed {
			t.Errorf("%s is not marked completed", result.Type)
		}
	}

	// A sorted item is found as what it became.
	p.exec(t, "UPDATE inbox_items SET processed_at = now(), result_type = 'note', result_id = uuidv7()")
	// The milestone itself stays unarchived, but its goal does not.
	for _, table := range []string{"achievements", "affirmations", "calendar_events", "goals", "notes", "tasks", "vision_items", "wishlist_items"} {
		p.exec(t, "UPDATE "+table+" SET archived_at = now()")
	}
	if got := types(p.find(t, "aktif")); !slices.Equal(got, []string{"daily_log", "review"}) {
		t.Fatalf("types after archiving = %q", got)
	}
	p.exec(t, "UPDATE goals SET archived_at = NULL")
	p.exec(t, "UPDATE milestones SET archived_at = now()")
	p.exec(t, "UPDATE inbox_items SET processed_at = NULL, result_type = NULL, result_id = NULL, archived_at = now()")
	if got := types(p.find(t, "aktif")); !slices.Equal(got, []string{"daily_log", "goal", "review"}) {
		t.Fatalf("types after restoring the goal = %q", got)
	}

	// An achievement is hidden while its goal is open again.
	p.exec(t, `INSERT INTO achievements (user_id, source, goal_id, title, achieved_on, withdrawn_at)
		SELECT user_id, 'auto', id, 'Ditarik', '2027-05-06', now() FROM goals WHERE title = 'Aktif'`)
	if found := p.find(t, "ditarik"); len(found.Results) != 0 {
		t.Fatalf("withdrawn achievement = %+v", found.Results)
	}
	p.exec(t, "UPDATE achievements SET withdrawn_at = NULL")
	if got := types(p.find(t, "ditarik")); !slices.Equal(got, []string{"achievement"}) {
		t.Fatalf("types after completing the goal again = %q", got)
	}
}

func TestMatching(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	p.addNote(t, "Belajar Go", "channel dan goroutine")
	p.addNote(t, "Resep", "nasi goreng pedas, belajar masak")
	p.addNote(t, "Rencana", "jalan-jalan ke github.com/golang sambil improve my English")
	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"BELAJAR", []string{"Belajar Go", "Resep"}},
		{"belaj", []string{"Belajar Go", "Resep"}},
		{"belajar gorou", []string{"Belajar Go"}},
		{"gorou belajar", nil}, // Only the last word is a prefix.
		{"belajar english", nil},
		{"improve engl", []string{"Rencana"}},
		{"jalan-ja", []string{"Rencana"}},
		{"ke jalan-jal", []string{"Rencana"}},
		{"github.c", []string{"Rencana"}},
		{"github.com/gol", []string{"Rencana"}},
		{`"nasi gor`, []string{"Resep"}},
		{`"nasi goreng"`, []string{"Resep"}},
		{`"nasi gor"`, nil},
		{`"goreng nasi"`, nil},
		{`"nas gor`, nil},
		{`"nasi gor" .`, nil},
		{`masak "nasi gor`, []string{"Resep"}},
		{`"nasi goreng" mas`, []string{"Resep"}},
		{`belaj "`, []string{"Belajar Go", "Resep"}},
		{"belajar -mas", []string{"Belajar Go"}},
		{`belajar -"nasi goreng"`, []string{"Belajar Go"}},
		{"goroutine or engl", []string{"Belajar Go", "Rencana"}},
		{"  goroutine  ", []string{"Belajar Go"}},
		{"!!! ... ()", nil},
	} {
		got := titles(p.find(t, tt.query))
		slices.Sort(got)
		if !slices.Equal(got, tt.want) {
			t.Errorf("q %q: titles = %q, want %q", tt.query, got, tt.want)
		}
	}
}

func TestHostileInput(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	const text = `'; DROP TABLE notes; -- \ '' " :* & | ! <-> <b>tebal</b> a'b o''c https://x.id/it's?q='&r=\' naïve 猫`
	p.addAll(t, text)
	status := func(query string) int {
		t.Helper()
		rec := p.get(t, p.token, url.Values{"q": {query}}.Encode())
		if rec.Code != http.StatusOK && rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("q %q: status = %d, body = %s, logs = %s", query, rec.Code, rec.Body, p.logs)
		}
		return rec.Code
	}
	for _, query := range []string{
		`"`, `'`, `\`, `-`, `or`, `or or`, `- -`, `""`, `&`, `:*`, `a:*`, `<->`, `a <2> b`, `!(`, `')`, `%`, `_`, `$1`, `<b>`,
		`https://x.id/it's?q='&r=\'`, `a'b`, `naïv`, `猫`, "a\tb\nc", strings.Repeat("a", 200), strings.Repeat("a-", 100), strings.Repeat(`"a `, 66),
	} {
		if status(query) != http.StatusOK {
			t.Errorf("q %q was refused", query)
		}
	}
	// PostgreSQL cannot parse these, which is the caller's error and not ours.
	for _, query := range []string{strings.Repeat("-", 64), strings.Repeat("- ", 99) + "a"} {
		if status(query) != http.StatusUnprocessableEntity {
			t.Errorf("q %q was accepted", query)
		}
	}
	pieces := strings.Split(`' '' " \ & | ! ( ) : * < > - _ / . @ # ? = a b1 or 猫 é https:// x.id <-> 1.2`, " ")
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // Repeatable test input.
	for range 150 {
		var query strings.Builder
		for range 1 + random.IntN(12) {
			query.WriteString(pieces[random.IntN(len(pieces))])
			query.WriteString([]string{"", " "}[random.IntN(2)])
		}
		status(query.String())
	}
	if got := types(p.find(t, "drop table")); !slices.Equal(got, allTypes) {
		t.Fatalf("types = %q", got)
	}
	// What looks like a tag is part of the text.
	for _, result := range p.find(t, "drop table").Results {
		if result.Snippet != "" && !strings.Contains(result.Snippet, "<-> <b>tebal</b>") {
			t.Errorf("%s snippet = %q", result.Type, result.Snippet)
		}
	}
}

// Text of the largest accepted size must not make every search fail.
func TestLargeText(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	var words strings.Builder
	for i := 0; words.Len() < 200*1024-20; i++ {
		words.WriteString(strconv.FormatInt(int64(i+40000), 36) + "-" + strconv.FormatInt(int64(i+90000), 36) + " ")
	}
	words.WriteString("jarum")
	p.addNote(t, "Catatan", words.String())
	p.addTask(t, "Tugas", words.String())
	p.addReview(t, "monthly", "2027-01-01", words.String(), "")
	p.addInboxItem(t, strings.Repeat("https://example.com/", 50)+" jarum "+strings.Repeat("x", 1000))
	found := p.find(t, "jarum")
	if got := types(found); !slices.Equal(got, []string{"inbox_item", "note", "review", "task"}) {
		t.Fatalf("types = %q", got)
	}
	for _, result := range found.Results {
		if len(result.Snippet) > 200 || !strings.Contains(result.Snippet, "jarum") {
			t.Errorf("%s snippet = %q", result.Type, result.Snippet)
		}
	}
}

func TestOrderAndLimit(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	base := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	touch := func(table string, id pgtype.UUID, days int) pgtype.UUID {
		t.Helper()
		p.exec(t, "UPDATE "+table+" SET updated_at = $1 WHERE id = $2", base.AddDate(0, 0, days), id)
		return id
	}
	// From worst to best. A title match wins over a more relevant body.
	want := []pgtype.UUID{
		touch("inbox_items", p.addInboxItem(t, "fokus"), 1),
		touch("daily_logs", p.addLog(t, "2027-01-05", "fokus", ""), 2),
		touch("tasks", p.addTask(t, "Rapat", "fokus"), 3),
		touch("notes", p.addNote(t, "Buku", "fokus fokus fokus"), 0),
		touch("notes", p.addNote(t, "Fokus", ""), 4),
		touch("tasks", p.addTask(t, "Fokus", ""), 5),
	}
	twins := []pgtype.UUID{touch("goals", p.addGoal(t, "Fokus", ""), 6), touch("notes", p.addNote(t, "Fokus", ""), 6)}
	slices.SortFunc(twins, func(a, b pgtype.UUID) int { return cmp.Compare(a.String(), b.String()) })
	want = append(want, twins...)
	want = append(want, touch("tasks", p.addTask(t, "Fokus dan fokus", ""), 0))
	slices.Reverse(want)

	for limit := 1; limit <= len(want)+1; limit++ {
		found := p.search(t, url.Values{"q": {"fokus"}, "limit": {strconv.Itoa(limit)}})
		got := make([]pgtype.UUID, 0, len(found.Results))
		for _, result := range found.Results {
			got = append(got, result.ID)
		}
		if !slices.Equal(got, want[:min(limit, len(want))]) || found.HasMore != (limit < len(want)) {
			t.Fatalf("limit %d: hasMore = %v, results = %+v", limit, found.HasMore, found.Results)
		}
	}
	// Two tasks have the word in their title and one does not.
	if found := p.search(t, url.Values{"q": {"fokus"}, "types": {"task"}, "limit": {"2"}}); !found.HasMore ||
		!slices.Equal(titles(found), []string{"Fokus dan fokus", "Fokus"}) {
		t.Fatalf("limited tasks = %+v", found)
	}

	p.exec(t, "INSERT INTO notes (user_id, title) SELECT $1, 'banyak' FROM generate_series(1, 101)", p.id)
	if found := p.find(t, "banyak"); len(found.Results) != 30 || !found.HasMore {
		t.Fatalf("default limit gave %d results, hasMore = %v", len(found.Results), found.HasMore)
	}
	if found := p.search(t, url.Values{"q": {"banyak"}, "limit": {"100"}}); len(found.Results) != 100 || !found.HasMore {
		t.Fatalf("largest limit gave %d results, hasMore = %v", len(found.Results), found.HasMore)
	}
}

func TestParameters(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	p.addAll(t, "sama")
	for query, want := range map[string][]string{
		"types=":                   allTypes,
		"types=task":               {"task"},
		"types=review,note,review": {"note", "review"},
	} {
		rec := p.get(t, p.token, "q=sama&"+query)
		var found page
		if err := json.Unmarshal(rec.Body.Bytes(), &found); err != nil || !slices.Equal(types(found), want) {
			t.Errorf("%s: response = %d %s, want %q", query, rec.Code, rec.Body, want)
		}
	}
	for _, tt := range []struct{ query, code string }{
		{"", "invalid_query"},
		{"q=", "invalid_query"},
		{"q=%20%09", "invalid_query"},
		{"q=%00", "invalid_query"},
		{"q=a%00b", "invalid_query"},
		{"q=%ff", "invalid_query"},
		{"q=" + strings.Repeat("a", 201), "invalid_query"},
		{"q=" + strings.Repeat("a", 100_000), "invalid_query"},
		{"q=a&types=area", "invalid_types"},
		{"q=a&types=Note", "invalid_types"},
		{"q=a&types=note,", "invalid_types"},
		{"q=a&types=note,%20task", "invalid_types"},
		{"q=a&limit=0", "invalid_limit"},
		{"q=a&limit=101", "invalid_limit"},
		{"q=a&limit=-1", "invalid_limit"},
		{"q=a&limit=ten", "invalid_limit"},
		{"q=a&limit=99999999999999999999", "invalid_limit"},
	} {
		wantError(t, p.get(t, p.token, tt.query), http.StatusUnprocessableEntity, tt.code)
	}
	p.find(t, strings.Repeat("猫", 200))
}

func TestUsersAreSeparate(t *testing.T) {
	a := newApp(t)
	one, two := a.signIn(t, "one"), a.signIn(t, "two")
	one.addAll(t, "bersama rahasia")
	two.addAll(t, "bersama milikku")
	for _, p := range []*person{one, two} {
		if got := types(p.find(t, "bersama")); !slices.Equal(got, allTypes) {
			t.Fatalf("types = %q", got)
		}
	}
	if found := two.find(t, "rahasia"); len(found.Results) != 0 {
		t.Fatalf("another user's items = %+v", found.Results)
	}
}

func TestSearchRequiresSession(t *testing.T) {
	a := newApp(t)
	for _, token := range []string{"", "unknown-token"} {
		for _, query := range []string{"q=a", ""} {
			wantError(t, a.get(t, token, query), http.StatusUnauthorized, "unauthenticated")
		}
	}
}
