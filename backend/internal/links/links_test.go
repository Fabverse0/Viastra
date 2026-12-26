package links_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/calendar"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/inbox"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
	"github.com/Fabverse0/viastra/backend/internal/reviews"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
	"github.com/Fabverse0/viastra/backend/migrations"
)

const missingID = "01900000-0000-7000-8000-000000000001"

type app struct {
	db     *pgxpool.Pool
	auth   *auth.Service
	router http.Handler
	logs   *bytes.Buffer
	// How often each type was looked up, and the error to answer with instead.
	lookups   map[string]int
	lookupErr error
}

func newApp(t *testing.T) *app {
	t.Helper()
	t.Parallel()
	db := dbtest.New(t)
	logs := new(bytes.Buffer)
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelError}))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	a := &app{db: db, router: router, logs: logs, lookups: map[string]int{}}
	a.auth = auth.NewService(db, []string{"owner@example.com", "other@example.com"})
	requireUser := auth.NewHandler(a.auth, nil, baseURL, logger).RequireUser
	areaService := areas.NewService(db, goals.HasOpenGoals)
	goalService := goals.NewService(db, areaService, tasks.CountMilestoneTasks, achievements.Sync)
	goals.NewHandler(goalService, logger).Register(router, requireUser)
	noteService := notes.NewService(db)
	notes.NewHandler(noteService, logger).Register(router, requireUser)
	inbox.NewHandler(inbox.NewService(db, map[string]inbox.CreateFunc{inbox.TypeNote: noteService.CreateInTx}, nil), logger).Register(router, requireUser)
	dailyLogService := dailylog.NewService(db, time.Now)
	dailylog.NewHandler(dailyLogService, logger).Register(router, requireUser)
	taskService := tasks.NewService(db, areaService, time.Now)
	achievementService := achievements.NewService(db, areaService, time.Now)
	reviewService := reviews.NewService(db, time.Now, areaService, goalService, timeline.NewService(db, goalService.MilestoneGoals), dailyLogService, taskService, achievementService, manifesting.NewService(db, areaService, time.Now))
	reviews.NewHandler(reviewService, logger).Register(router, requireUser)
	manifestingService := manifesting.NewService(db, areaService, time.Now)

	lookups := map[string]links.Lookup{
		links.TypeNote:         noteService.LookUp,
		links.TypeGoal:         goalService.LookUp,
		links.TypeMilestone:    goalService.LookUpMilestones,
		links.TypeTask:         taskService.LookUp,
		links.TypeDailyLog:     dailyLogService.LookUp,
		links.TypeReview:       reviewService.LookUp,
		links.TypeAchievement:  achievementService.LookUp,
		links.TypeVisionItem:   manifestingService.LookUpVisionItems,
		links.TypeWishlistItem: manifestingService.LookUpWishlist,
		links.TypeEvent:        calendar.NewService(db, areaService, a.auth.Location).LookUp,
	}
	for kind, lookup := range lookups {
		lookups[kind] = func(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) ([]links.Item, error) {
			a.lookups[kind]++
			if a.lookupErr != nil {
				return nil, a.lookupErr
			}
			return lookup(ctx, userID, ids)
		}
	}
	links.NewHandler(links.NewService(db, lookups), logger).Register(router, requireUser)
	return a
}

// A person is a signed-in user with one area.
type person struct {
	*app
	token, id, area string
}

func (a *app) signIn(t *testing.T, name string) *person {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	p := &person{app: a, token: token}
	p.id = a.query(t, "SELECT id::text FROM users WHERE google_id = $1", name)
	p.area = a.query(t, "INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, 'Area', 'blue', 'test', 1) RETURNING id::text", p.id)
	return p
}

// query returns the only text that a statement gives.
func (a *app) query(t *testing.T, sql string, args ...any) (text string) {
	t.Helper()
	if err := a.db.QueryRow(t.Context(), sql, args...).Scan(&text); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return text
}

func (a *app) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func (p *person) send(t *testing.T, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewReader(raw))
	if p.token != "" {
		req.Header.Set("Cookie", "viastra_session="+p.token)
	}
	rec := httptest.NewRecorder()
	p.router.ServeHTTP(rec, req)
	return rec
}

// save sends a request that must succeed, and returns the ID in the answer.
func (p *person) save(t *testing.T, method, path string, fields map[string]any) string {
	t.Helper()
	rec := p.send(t, method, path, fields)
	if rec.Code != http.StatusOK && rec.Code != http.StatusCreated {
		t.Fatalf("%s %s = %d %.300s", method, path, rec.Code, rec.Body)
	}
	var saved struct{ ID, ResultID string }
	if err := json.Unmarshal(rec.Body.Bytes(), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.ResultID != "" {
		return saved.ResultID
	}
	return saved.ID
}

func (p *person) addNote(t *testing.T, title, body string) string {
	t.Helper()
	return p.save(t, http.MethodPost, "/api/notes", map[string]any{"title": title, "body": body})
}

func (p *person) editNote(t *testing.T, id string, fields map[string]any) {
	t.Helper()
	p.save(t, http.MethodPatch, "/api/notes/"+id, fields)
}

func (p *person) addGoal(t *testing.T, title string) string {
	t.Helper()
	return p.query(t, `INSERT INTO goals (user_id, area_id, title, start_date, end_date, progress_type)
		VALUES ($1, $2, $3, '2027-01-01', '2027-12-31', 'auto') RETURNING id::text`, p.id, p.area, title)
}

type item struct {
	Type, ID          string
	Title, Date, Kind *string
	GoalID            *string
	Archived          bool
}

type list struct {
	Items   []item
	HasMore bool
}

type answer struct{ Links, Backlinks list }

func (p *person) links(t *testing.T, kind, id string) answer {
	t.Helper()
	rec := p.send(t, http.MethodGet, "/api/links/"+kind+"/"+id, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("links of %s = %d %s", kind, rec.Code, rec.Body)
	}
	var got answer
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Links.Items == nil || got.Backlinks.Items == nil {
		t.Fatalf("a list is null: %s", rec.Body)
	}
	return got
}

// describe lists items as type and title, with a mark on archived ones.
func describe(items []item) []string {
	texts := make([]string, 0, len(items))
	for _, it := range items {
		text := it.Type
		for _, field := range []*string{it.Title, it.Kind, it.Date} {
			if field != nil {
				text += " " + *field
			}
		}
		if it.Archived {
			text += " (archived)"
		}
		texts = append(texts, text)
	}
	return texts
}

func (p *person) wantLinks(t *testing.T, kind, id string, want ...string) {
	t.Helper()
	if got := describe(p.links(t, kind, id).Links.Items); !slices.Equal(got, want) {
		t.Fatalf("links of %s = %q, want %q", kind, got, want)
	}
}

func (p *person) wantBacklinks(t *testing.T, kind, id string, want ...string) {
	t.Helper()
	if got := describe(p.links(t, kind, id).Backlinks.Items); !slices.Equal(got, want) {
		t.Fatalf("backlinks of %s = %q, want %q", kind, got, want)
	}
}

func wantError(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if want := fmt.Sprintf(`{"error":%q}`, code); rec.Code != status || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("answer = %d %s, want %d %s", rec.Code, rec.Body, status, want)
	}
}

func link(kind, id string) string { return "[[" + kind + ":" + id + "|label]]" }

func body(text string) map[string]any { return map[string]any{"body": text} }

type target struct{ kind, id, want string }

// addTargets adds one item of every type.
func (p *person) addTargets(t *testing.T) []target {
	t.Helper()
	goal := p.addGoal(t, "Goal")
	return []target{
		{"wishlist_item", p.query(t, "INSERT INTO wishlist_items (user_id, title) VALUES ($1, 'Wish') RETURNING id::text", p.id), "wishlist_item Wish"},
		{"note", p.addNote(t, "Note", ""), "note Note"},
		{"goal", goal, "goal Goal"},
		{"milestone", p.query(t, "INSERT INTO milestones (user_id, goal_id, title, position) VALUES ($1, $2, 'Step', 1) RETURNING id::text", p.id, goal), "milestone Step"},
		{"task", p.query(t, "INSERT INTO tasks (user_id, title) VALUES ($1, 'Task') RETURNING id::text", p.id), "task Task"},
		{"achievement", p.query(t, "INSERT INTO achievements (user_id, source, title, achieved_on) VALUES ($1, 'manual', 'Prize', '2027-01-01') RETURNING id::text", p.id), "achievement Prize"},
		{"vision_item", p.query(t, "INSERT INTO vision_items (user_id, title, position) VALUES ($1, 'House', 1) RETURNING id::text", p.id), "vision_item House"},
		{"event", p.query(t, `INSERT INTO calendar_events (user_id, title, starts_at, ends_at)
			VALUES ($1, 'Meeting', '2027-01-07 18:00+00', '2027-01-07 19:00+00') RETURNING id::text`, p.id), "event Meeting 2027-01-07"},
		{"daily_log", p.save(t, http.MethodPatch, "/api/daily-logs/2026-12-20", map[string]any{"note": "x"}), "daily_log 2026-12-20"},
		{"review", p.save(t, http.MethodPatch, "/api/reviews/weekly/2026-12-14", map[string]any{"content": "x"}), "review weekly 2026-12-14"},
	}
}

func TestEveryType(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	targets := p.addTargets(t)
	goal := targets[2].id
	var text string
	var want []string
	for _, target := range targets {
		text += "- " + link(target.kind, target.id) + "\n"
		want = append(want, target.want)
	}
	source := p.addNote(t, "Source", text)
	clear(p.lookups)
	p.wantLinks(t, "note", source, want...)
	if len(p.lookups) != len(targets) {
		t.Errorf("lookups = %v, want one for each type", p.lookups)
	}
	for kind, n := range p.lookups {
		if n != 1 {
			t.Errorf("%s was looked up %d times", kind, n)
		}
	}
	for _, target := range targets {
		p.wantBacklinks(t, target.kind, target.id, "note Source")
	}
	if got := p.links(t, "note", source).Links.Items[3]; got.GoalID == nil || *got.GoalID != goal {
		t.Errorf("milestone = %+v, want the ID of its goal", got)
	}
	rec := p.send(t, http.MethodGet, "/api/links/goal/"+goal, nil)
	const format = `{"links":{"items":[],"hasMore":false},"backlinks":{"items":[{"type":"note","id":"%s","title":"Source","date":null,"kind":null,"goalId":null,"archived":false}],"hasMore":false}}`
	if got, want := strings.TrimSpace(rec.Body.String()), fmt.Sprintf(format, source); got != want {
		t.Errorf("answer = %s\nwant %s", got, want)
	}
}

func TestLinksFollowTheText(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	one, two, three := p.addGoal(t, "One"), p.addGoal(t, "Two"), p.addGoal(t, "Three")
	note := p.addNote(t, "Note", link("goal", one)+link("goal", two)+link("goal", strings.ToUpper(one)))
	p.wantLinks(t, "note", note, "goal One", "goal Two")

	// Other fields leave the links alone, and a new title shows at both ends.
	p.exec(t, "UPDATE goals SET title = 'First' WHERE id = $1", one)
	p.editNote(t, note, map[string]any{"title": "Renamed"})
	p.wantLinks(t, "note", note, "goal First", "goal Two")
	p.wantBacklinks(t, "goal", one, "note Renamed")

	p.editNote(t, note, body(link("goal", three)+" `"+link("goal", one)+"` "+link("goal", two)))
	p.wantLinks(t, "note", note, "goal Three", "goal Two")
	p.wantBacklinks(t, "goal", one)
	p.editNote(t, note, body(""))
	p.wantLinks(t, "note", note)
	if n := p.query(t, "SELECT count(*)::text FROM links"); n != "0" {
		t.Errorf("%s rows are left", n)
	}
}

func TestArchiveAndRestore(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	step := p.query(t, "INSERT INTO milestones (user_id, goal_id, title, position) VALUES ($1, $2, 'Step', 1) RETURNING id::text", p.id, goal)
	note := p.addNote(t, "Note", link("goal", goal)+link("milestone", step))
	p.editNote(t, note, map[string]any{"archived": true})
	p.wantBacklinks(t, "goal", goal, "note Note (archived)")
	p.editNote(t, note, map[string]any{"archived": false})
	p.wantBacklinks(t, "goal", goal, "note Note")

	p.save(t, http.MethodPatch, "/api/goals/"+goal, map[string]any{"archived": true})
	p.wantLinks(t, "note", note, "goal Goal (archived)", "milestone Step (archived)")
	p.wantBacklinks(t, "goal", goal, "note Note")
	p.save(t, http.MethodPatch, "/api/goals/"+goal, map[string]any{"archived": false})
	p.wantLinks(t, "note", note, "goal Goal", "milestone Step")
}

// Each type tells by itself that an item is archived.
func TestArchivedTargets(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	tables := map[string]string{
		"wishlist_item": "wishlist_items", "note": "notes", "goal": "goals", "milestone": "milestones",
		"task": "tasks", "achievement": "achievements", "vision_item": "vision_items", "event": "calendar_events",
	}
	for _, target := range p.addTargets(t) {
		table, ok := tables[target.kind]
		if !ok {
			continue // Daily logs and reviews are never archived.
		}
		note := p.addNote(t, "Source", link(target.kind, target.id))
		p.exec(t, "UPDATE "+table+" SET archived_at = now() WHERE id = $1", target.id)
		p.wantLinks(t, "note", note, target.want+" (archived)")
		p.exec(t, "UPDATE "+table+" SET archived_at = NULL WHERE id = $1", target.id)
		p.wantLinks(t, "note", note, target.want)
	}
}

func TestWithdrawnAchievement(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	p.save(t, http.MethodPatch, "/api/goals/"+goal, map[string]any{"status": "completed"})
	prize := p.query(t, "SELECT id::text FROM achievements")
	note := p.addNote(t, "Note", link("achievement", prize))
	p.wantLinks(t, "note", note, "achievement Goal")
	p.save(t, http.MethodPatch, "/api/goals/"+goal, map[string]any{"status": "active"})
	p.wantLinks(t, "note", note)
	wantError(t, p.send(t, http.MethodGet, "/api/links/achievement/"+prize, nil), http.StatusNotFound, "not_found")
	p.save(t, http.MethodPatch, "/api/goals/"+goal, map[string]any{"status": "completed"})
	p.wantLinks(t, "note", note, "achievement Goal")
}

func TestSelfAndCircularLinks(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	one := p.addNote(t, "One", "")
	two := p.addNote(t, "Two", link("note", one))
	p.editNote(t, one, body(link("note", one)+link("note", two)))
	p.wantLinks(t, "note", one, "note Two")
	p.wantBacklinks(t, "note", one, "note Two")
	p.wantLinks(t, "note", two, "note One")
	p.wantBacklinks(t, "note", two, "note One")
}

func TestOtherUsers(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	goal, theirs := p.addGoal(t, "Mine"), other.addGoal(t, "Theirs")
	hidden := other.addNote(t, "Hidden", link("goal", theirs)+link("goal", goal))

	// A note about someone else's goal is saved like one about no goal at all, and
	// neither the answers nor the lists differ.
	for name, id := range map[string]string{"theirs": theirs, "missing": missingID} {
		t.Run(name, func(t *testing.T) {
			note := p.addNote(t, "Note", link("goal", id)+link("nothing", id)+link("goal", goal))
			p.wantLinks(t, "note", note, "goal Mine")
			wantError(t, p.send(t, http.MethodGet, "/api/links/goal/"+id, nil), http.StatusNotFound, "not_found")
			p.editNote(t, note, body(""))
		})
	}
	p.addNote(t, "Spy", link("goal", theirs))
	other.wantBacklinks(t, "goal", theirs, "note Hidden")
	other.wantLinks(t, "note", hidden, "goal Theirs")
	p.wantBacklinks(t, "goal", goal)
	wantError(t, p.send(t, http.MethodGet, "/api/links/note/"+hidden, nil), http.StatusNotFound, "not_found")
}

// Every lookup keeps users apart by itself, so each is tried with someone else's item.
func TestOtherUsersItemsOfEveryType(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	for _, theirs := range other.addTargets(t) {
		note := p.addNote(t, "Note", link(theirs.kind, theirs.id))
		p.wantLinks(t, "note", note)
		wantError(t, p.send(t, http.MethodGet, "/api/links/"+theirs.kind+"/"+theirs.id, nil), http.StatusNotFound, "not_found")
		other.wantBacklinks(t, theirs.kind, theirs.id)
	}
}

// Rows of someone else are not even read. Otherwise enough of them would take the
// place of the user's own.
func TestOtherUsersRows(t *testing.T) {
	a := newApp(t)
	p, other := a.signIn(t, "owner"), a.signIn(t, "other")
	goal := p.addGoal(t, "Goal")
	source, unlinked := p.addNote(t, "Note", link("goal", goal)), p.addNote(t, "Unlinked", "")
	a.exec(t, `INSERT INTO links (user_id, source_type, source_id, target_type, target_id, position)
		SELECT $1, 'note', uuidv7(), 'goal', $2, 1 FROM generate_series(1, 101)`, other.id, goal)
	p.wantBacklinks(t, "goal", goal, "note Note")
	p.wantLinks(t, "note", source, "goal Goal")
	a.exec(t, "INSERT INTO links (user_id, source_type, source_id, target_type, target_id, position) VALUES ($1, 'note', $2, 'goal', $3, 1)", other.id, unlinked, goal)
	p.wantLinks(t, "note", unlinked)
}

func TestLinksBeforeTheirTarget(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	note := p.addNote(t, "Note", link("task", missingID))
	p.wantLinks(t, "note", note)
	p.exec(t, "INSERT INTO tasks (id, user_id, title) VALUES ($1, $2, 'Later')", missingID, p.id)
	p.wantLinks(t, "note", note, "task Later")
	p.wantBacklinks(t, "task", missingID, "note Note")
}

func TestLimits(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	p.exec(t, `INSERT INTO notes (id, user_id, title) SELECT format('01900000-0000-7000-8000-%s', lpad(n::text, 12, '0'))::uuid, $1, 'N' || n
		FROM generate_series(1, 4000) AS n`, p.id)
	target := func(n int) string { return fmt.Sprintf("01900000-0000-7000-8000-%012d", n) }

	// The longest note there is, with nothing but links to different notes.
	var text strings.Builder
	for n := 1; text.Len() < 200*1024-50; n++ {
		text.WriteString("[[note:" + target(n) + "]]")
	}
	start := time.Now()
	source := p.addNote(t, "Source", text.String())
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("saving took %v", took)
	}
	if n := p.query(t, "SELECT count(*)::text FROM links"); n != "200" {
		t.Errorf("%s rows are stored, want 200", n)
	}
	got := p.links(t, "note", source).Links
	if len(got.Items) != 100 || !got.HasMore || *got.Items[99].Title != "N100" {
		t.Errorf("%d links, more = %v", len(got.Items), got.HasMore)
	}

	link := func(count int) {
		p.exec(t, "DELETE FROM links")
		p.exec(t, `INSERT INTO links (user_id, source_type, source_id, target_type, target_id, position)
			SELECT $1, 'note', id, 'goal', $2, 1 FROM notes WHERE title LIKE 'N%' ORDER BY id LIMIT $3`, p.id, goal, count)
	}
	for _, count := range []int{100, 101} {
		link(count)
		got := p.links(t, "goal", goal).Backlinks
		if len(got.Items) != 100 || got.HasMore != (count > 100) || *got.Items[0].Title != fmt.Sprint("N", count) {
			t.Errorf("%d backlinks of %d, more = %v, first = %s", len(got.Items), count, got.HasMore, *got.Items[0].Title)
		}
	}
}

func TestDailyLogsAndReviews(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	one, two := p.addGoal(t, "One"), p.addGoal(t, "Two")
	const logPath, reviewPath = "/api/daily-logs/2026-12-20", "/api/reviews/weekly/2026-12-14"
	if rec := p.send(t, http.MethodGet, logPath, nil); !strings.Contains(rec.Body.String(), `"id":null`) {
		t.Errorf("a day without a log = %s", rec.Body)
	}

	// Code that is left open in one text does not hide the links of the other.
	log := p.save(t, http.MethodPatch, logPath, map[string]any{"note": link("goal", one) + "\n```", "gratitude": link("goal", two)})
	p.wantLinks(t, "daily_log", log, "goal One", "goal Two")
	p.save(t, http.MethodPatch, logPath, map[string]any{"mood": 4})
	p.save(t, http.MethodPatch, logPath, map[string]any{"note": "", "mood": 5})
	p.wantLinks(t, "daily_log", log, "goal Two")

	review := p.save(t, http.MethodPatch, reviewPath, map[string]any{"content": link("goal", two), "nextFocus": link("goal", one)})
	p.wantLinks(t, "review", review, "goal Two")
	p.save(t, http.MethodPatch, reviewPath, map[string]any{"completed": true})
	p.wantLinks(t, "review", review, "goal Two")
	p.wantBacklinks(t, "goal", two, "review weekly 2026-12-14", "daily_log 2026-12-20")
	p.wantBacklinks(t, "goal", one)
	if got := p.save(t, http.MethodGet, reviewPath, nil); got != review {
		t.Errorf("ID of the review = %q, want %q", got, review)
	}
}

func TestNoteFromTheInbox(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	entry := p.save(t, http.MethodPost, "/api/inbox", map[string]any{"content": "Idea for " + link("goal", goal)})
	p.wantBacklinks(t, "goal", goal)
	note := p.save(t, http.MethodPost, "/api/inbox/"+entry+"/process", map[string]any{"type": "note", "title": "Idea"})
	p.wantLinks(t, "note", note, "goal Goal")
	p.wantBacklinks(t, "goal", goal, "note Idea")
}

// A text and its links are stored together or not at all.
func TestFailedSave(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	note := p.addNote(t, "Note", "old")
	p.exec(t, "ALTER TABLE links ADD CHECK (target_type <> 'goal')")
	for method, path := range map[string]string{
		http.MethodPost: "/api/notes", http.MethodPatch: "/api/notes/" + note,
	} {
		rec := p.send(t, method, path, map[string]any{"title": "New", "body": link("goal", missingID)})
		wantError(t, rec, http.StatusInternalServerError, "internal")
	}
	wantError(t, p.send(t, http.MethodPatch, "/api/daily-logs/2026-12-20", map[string]any{"note": link("goal", missingID)}),
		http.StatusInternalServerError, "internal")
	wantError(t, p.send(t, http.MethodPatch, "/api/reviews/weekly/2026-12-14", map[string]any{"content": link("goal", missingID)}),
		http.StatusInternalServerError, "internal")
	if got := p.query(t, `SELECT string_agg(title || ' ' || body, ',') || (SELECT count(*) FROM daily_logs) || (SELECT count(*) FROM reviews)
		FROM notes`); got != "Note old00" {
		t.Errorf("stored = %q", got)
	}
	if strings.Contains(p.logs.String(), missingID) {
		t.Errorf("the log quotes the note: %s", p.logs)
	}
}

func TestConcurrentSaves(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goalIDs := make([]string, 6)
	for i := range goalIDs {
		goalIDs[i] = p.addGoal(t, fmt.Sprint(i))
	}
	note := p.addNote(t, "Note", "")
	const day, week = "/api/daily-logs/2026-12-20", "/api/reviews/weekly/2026-12-14"
	var wg sync.WaitGroup
	for i, goal := range goalIDs {
		for path, fields := range map[string]map[string]any{
			"/api/notes/" + note: body(link("goal", goal) + link("goal", goalIDs[0])),
			day:                  {[]string{"note", "gratitude"}[i%2]: link("goal", goal)},
			week:                 {"content": link("goal", goal)},
		} {
			wg.Go(func() {
				if rec := p.send(t, http.MethodPatch, path, fields); rec.Code != http.StatusOK {
					t.Errorf("PATCH %s = %d %s", path, rec.Code, rec.Body)
				}
			})
		}
	}
	wg.Wait()
	// Whichever save came last, the links are those of the text it left.
	for kind, query := range map[string]string{
		"note":      "SELECT id || ' ' || body FROM notes",
		"daily_log": "SELECT id || ' ' || note || gratitude FROM daily_logs",
		"review":    "SELECT id || ' ' || content FROM reviews",
	} {
		id, text, _ := strings.Cut(p.query(t, query), " ")
		var want []string
		for found := range wikilink.All(text) {
			if !slices.Contains(want, found.ID.String()) {
				want = append(want, found.ID.String())
			}
		}
		var got []string
		for _, it := range p.links(t, kind, id).Links.Items {
			got = append(got, it.ID)
		}
		if len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("links of the %s = %q, want %q", kind, got, want)
		}
	}
}

func TestRefusedRequests(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	wantError(t, (&person{app: a}).send(t, http.MethodGet, "/api/links/goal/"+goal, nil), http.StatusUnauthorized, "unauthenticated")
	for _, path := range []string{"goal/x", "goal/" + missingID, "note/" + goal, "nothing/" + goal, "inbox_item/" + goal} {
		wantError(t, p.send(t, http.MethodGet, "/api/links/"+path, nil), http.StatusNotFound, "not_found")
	}
	a.lookupErr = errors.New("broken")
	wantError(t, p.send(t, http.MethodGet, "/api/links/goal/"+goal, nil), http.StatusInternalServerError, "internal")
}

func TestMigrationDownAndUp(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	note := p.addNote(t, "Note", link("goal", goal))
	db := stdlib.OpenDBFromPool(p.db)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(t.Context(), 15); err != nil {
		t.Fatal(err)
	}
	if n := p.query(t, "SELECT count(*)::text FROM pg_tables WHERE schemaname = current_schema() AND tablename = 'links'"); n != "0" {
		t.Fatal("the table is still there")
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	// The texts are what counts. Saving one again brings its links back.
	p.wantLinks(t, "note", note)
	p.editNote(t, note, body(link("goal", goal)))
	p.wantLinks(t, "note", note, "goal Goal")
}
