package inbox

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	inboxPath = "/api/inbox"
	missingID = "00000000-0000-0000-0000-000000000001"
)

var errFakeRefused = errors.New("fake task refused")

// fakeTasks stands in for the tasks module. It writes inside the transaction it
// is given, so the tests can tell whether that write survived.
type fakeTasks struct {
	calls atomic.Int32
	// fail is returned after the row was written.
	fail error
	// noID makes storing the result fail, after a successful creation.
	noID bool
}

func (f *fakeTasks) create(ctx context.Context, tx pgx.Tx, user auth.User, title, content string) (pgtype.UUID, error) {
	f.calls.Add(1)
	var id pgtype.UUID
	err := tx.QueryRow(ctx, "INSERT INTO fake_tasks (user_id, title, notes) VALUES ($1, $2, $3) RETURNING id",
		user.ID, title, content).Scan(&id)
	if err == nil {
		err = f.fail
	}
	if f.noID {
		id = pgtype.UUID{}
	}
	return id, err
}

type testApp struct {
	db      *pgxpool.Pool
	auth    *auth.Service
	router  http.Handler
	logs    *bytes.Buffer
	tasks   *fakeTasks
	service *Service
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	db := dbtest.New(t)
	_, err := db.Exec(t.Context(), `CREATE TABLE fake_tasks (
		id uuid PRIMARY KEY DEFAULT uuidv7(), user_id uuid NOT NULL, title text NOT NULL, notes text NOT NULL)`)
	if err != nil {
		t.Fatal(err)
	}
	logs := new(bytes.Buffer)
	logger := slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelError}))
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(db, []string{"one@example.com", "two@example.com"})
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	authHandler.Register(router)
	tasks := new(fakeTasks)
	noteService := notes.NewService(db)
	notes.NewHandler(noteService, logger).Register(router, authHandler.RequireUser)
	now := func() time.Time { return time.Date(2027, 1, 2, 19, 0, 0, 0, time.UTC) } // 02:00 on 3 January in Jakarta.
	service := NewService(db, map[string]CreateFunc{
		TypeTask: tasks.create, TypeNote: noteService.CreateInTx,
		TypeAchievement:  achievements.NewService(db, areas.NewService(db, goals.HasOpenGoals), now).CreateInTx,
		TypeWishlistItem: manifesting.CreateWishlistItemInTx,
	}, func(err error) bool {
		return errors.Is(err, errFakeRefused) || errors.Is(err, notes.ErrInvalidInput) ||
			errors.Is(err, achievements.ErrInvalidInput) || errors.Is(err, manifesting.ErrInvalidInput)
	})
	NewHandler(service, logger).Register(router, authHandler.RequireUser)
	return &testApp{db: db, auth: authService, router: router, logs: logs, tasks: tasks, service: service}
}

func (a *testApp) signIn(t *testing.T, name string) string {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func (a *testApp) request(t *testing.T, token, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Cookie", "viastra_session="+token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func decodeResponse[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var body T
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return body
}

func wantResponse(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d, body = %.300s", rec.Code, status, rec.Body)
	}
	if code != "" {
		if got := decodeResponse[map[string]string](t, rec)["error"]; got != code {
			t.Fatalf("error = %q, want %q", got, code)
		}
	}
}

func encode(t *testing.T, value any) string {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

func (a *testApp) create(t *testing.T, token, content string) Item {
	t.Helper()
	rec := a.request(t, token, http.MethodPost, inboxPath, encode(t, map[string]string{"content": content}))
	wantResponse(t, rec, http.StatusCreated, "")
	return decodeResponse[Item](t, rec)
}

func (a *testApp) patch(t *testing.T, token string, item Item, body string) Item {
	t.Helper()
	rec := a.request(t, token, http.MethodPatch, itemPath(item), body)
	wantResponse(t, rec, http.StatusOK, "")
	return decodeResponse[Item](t, rec)
}

func (a *testApp) process(t *testing.T, token string, item Item, body string) Item {
	t.Helper()
	rec := a.request(t, token, http.MethodPost, processPath(item), body)
	wantResponse(t, rec, http.StatusOK, "")
	return decodeResponse[Item](t, rec)
}

func (a *testApp) list(t *testing.T, token string, params url.Values) Page {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, inboxPath+"?"+params.Encode(), "")
	wantResponse(t, rec, http.StatusOK, "")
	page := decodeResponse[Page](t, rec)
	if page.Items == nil {
		t.Fatal("items is null or missing")
	}
	return page
}

// stored reads an item through the list that holds it.
func (a *testApp) stored(t *testing.T, token string, item Item) Item {
	t.Helper()
	for _, status := range []string{"pending", "processed", "archived"} {
		for _, got := range a.list(t, token, url.Values{"status": {status}, "limit": {"100"}}).Items {
			if got.ID == item.ID {
				return got
			}
		}
	}
	t.Fatalf("item %q is in no list", item.Content)
	return Item{}
}

func (a *testApp) count(t *testing.T, table string) (n int) {
	t.Helper()
	if err := a.db.QueryRow(t.Context(), "SELECT count(*) FROM "+pgx.Identifier{table}.Sanitize()).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (a *testApp) wantNoTargets(t *testing.T) {
	t.Helper()
	if tasks, noteCount := a.count(t, "fake_tasks"), a.count(t, "notes"); tasks != 0 || noteCount != 0 {
		t.Fatalf("created %d tasks and %d notes, want none", tasks, noteCount)
	}
}

func itemPath(item Item) string    { return inboxPath + "/" + item.ID.String() }
func processPath(item Item) string { return itemPath(item) + "/process" }

func contents(page Page) []string {
	got := make([]string, 0, len(page.Items))
	for _, item := range page.Items {
		got = append(got, item.Content)
	}
	return got
}

func wantContents(t *testing.T, page Page, want ...string) {
	t.Helper()
	if got := contents(page); !slices.Equal(got, want) {
		t.Fatalf("contents = %q, want %q", got, want)
	}
}

func TestCreate(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")

	rec := a.request(t, token, http.MethodPost, inboxPath, `{"content":" \n\t beli susu\n\n  dan roti \r\n "}`)
	wantResponse(t, rec, http.StatusCreated, "")
	item := decodeResponse[Item](t, rec)
	if item.Content != "beli susu\n\n  dan roti" || item.Source != "app" || !item.ID.Valid ||
		item.ResultType != nil || item.ResultID.Valid || item.ProcessedAt != nil || item.ArchivedAt != nil ||
		item.CreatedAt.IsZero() || !item.UpdatedAt.Equal(item.CreatedAt) {
		t.Fatalf("created item = %+v", item)
	}
	raw := decodeResponse[map[string]any](t, rec)
	for _, key := range []string{"id", "content", "source", "resultType", "resultId", "processedAt", "createdAt", "updatedAt", "archivedAt"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("response is missing %q", key)
		}
	}
	if len(raw) != 9 || raw["resultId"] != nil || raw["resultType"] != nil {
		t.Fatalf("response = %v", raw)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("item can be cached")
	}
	if got := a.stored(t, token, item); !reflect.DeepEqual(got, item) {
		t.Fatalf("listed = %+v, created = %+v", got, item)
	}
}

func TestContentValidation(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	item := a.create(t, token, "Original")

	for _, tt := range []struct {
		name, value, code string
		status            int
	}{
		{"empty", `""`, "invalid_content", 422},
		{"only whitespace", `" \n\t "`, "invalid_content", 422},
		{"too long", encode(t, strings.Repeat("猫", maxContentRunes+1)), "invalid_content", 422},
		{"NUL", `"a\u0000b"`, "invalid_content", 422},
		{"null", `null`, "invalid_json", 400},
		{"number", `1`, "invalid_json", 400},
		{"raw invalid UTF-8", "\"a\xffb\"", "invalid_json", 400},
		{"oversize request", encode(t, strings.Repeat("a", maxRequestBytes)), "invalid_json", 400},
	} {
		t.Run(tt.name, func(t *testing.T) {
			wantResponse(t, a.request(t, token, http.MethodPost, inboxPath, `{"content":`+tt.value+`}`), tt.status, tt.code)
			// A valid field sent along with an invalid one must not be saved.
			body := `{"archived":true,"content":` + tt.value + `}`
			wantResponse(t, a.request(t, token, http.MethodPatch, itemPath(item), body), tt.status, tt.code)
		})
	}
	wantResponse(t, a.request(t, token, http.MethodPost, inboxPath, `{}`), 422, "invalid_content")
	for _, body := range []string{
		``, `[]`, `{"content":`, `{"content":"a"}{}`, `{"Content":"a"}`, `{"content":"a","userId":"x"}`,
		`{"content":"a","source":"telegram"}`, `{"content":"a","source":"app"}`, `{"content":"a","archived":true}`,
	} {
		wantResponse(t, a.request(t, token, http.MethodPost, inboxPath, body), 400, "invalid_json")
	}
	for _, body := range []string{`{"archived":null}`, `{"source":"mcp"}`, `{"processedAt":null}`, `{"resultType":"note"}`} {
		wantResponse(t, a.request(t, token, http.MethodPatch, itemPath(item), body), 400, "invalid_json")
	}
	if got := a.stored(t, token, item); !reflect.DeepEqual(got, item) {
		t.Fatalf("rejected requests changed the item: %+v", got)
	}
	wantContents(t, a.list(t, token, nil), "Original")

	longest := strings.Repeat("😀", maxContentRunes)
	// Trimmed space does not count against the limit.
	if got := a.create(t, token, "  "+longest+"\n"); got.Content != longest {
		t.Fatalf("content has %d bytes, want %d", len(got.Content), len(longest))
	}

	// Escaped the way some JSON encoders do, one emoji takes twelve bytes.
	escaped := `"content":"` + strings.Repeat(`\ud83d\ude00`, maxContentRunes) + `"`
	wantResponse(t, a.request(t, token, http.MethodPost, inboxPath, `{`+escaped+`}`), 201, "")
	wantResponse(t, a.request(t, token, http.MethodPatch, itemPath(item), `{`+escaped+`}`), 200, "")
	wantResponse(t, a.request(t, token, http.MethodPost, processPath(item), `{"type":"task","title":"a",`+escaped+`}`), 200, "")
}

func TestPatch(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	item := a.create(t, token, "Awal")
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	setOld := func() {
		t.Helper()
		if _, err := a.db.Exec(t.Context(), "UPDATE inbox_items SET updated_at = $1 WHERE id = $2", old, item.ID); err != nil {
			t.Fatal(err)
		}
		item.UpdatedAt = old
	}
	setOld()

	unchanged := func(body string) {
		t.Helper()
		if got := a.patch(t, token, item, body); !reflect.DeepEqual(got, item) {
			t.Fatalf("patch %s changed the item: %+v", body, got)
		}
	}
	for _, body := range []string{`{}`, `{"content":" Awal\n"}`, `{"archived":false}`} {
		unchanged(body)
	}

	step := func(body, content string, archived bool) {
		t.Helper()
		setOld()
		got := a.patch(t, token, item, body)
		if got.Content != content || (got.ArchivedAt != nil) != archived || !got.UpdatedAt.After(old) {
			t.Fatalf("patch %s = %+v", body, got)
		}
		item = got
	}
	step(`{"content":" Baru\ndua "}`, "Baru\ndua", false)
	step(`{"archived":true}`, "Baru\ndua", true)
	archivedAt := *item.ArchivedAt
	unchanged(`{"archived":true}`)
	step(`{"content":"Diubah di arsip"}`, "Diubah di arsip", true)
	if !item.ArchivedAt.Equal(archivedAt) {
		t.Fatalf("editing moved archivedAt from %v to %v", archivedAt, item.ArchivedAt)
	}
	step(`{"archived":false,"content":"Kembali"}`, "Kembali", false)

	for _, id := range []string{missingID, "bad-id"} {
		for _, body := range []string{`{}`, `{"content":"x","archived":true}`} {
			wantResponse(t, a.request(t, token, http.MethodPatch, inboxPath+"/"+id, body), 404, "not_found")
		}
		wantResponse(t, a.request(t, token, http.MethodPost, inboxPath+"/"+id+"/process", `{"type":"note","title":"x"}`), 404, "not_found")
	}
	a.wantNoTargets(t)
}

func TestProcessIntoNote(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")

	for name, tt := range map[string]struct{ body, want string }{
		"content defaults to the item's": {`{"type":"note","title":" Judul "}`, "baris satu\nbaris dua"},
		"content replaces the item's":    {`{"type":"note","title":"Judul","content":"  lain\n"}`, "  lain\n"},
		"content can be cleared":         {`{"type":"note","title":"Judul","content":""}`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			item := a.create(t, token, "baris satu\nbaris dua")
			got := a.process(t, token, item, tt.body)
			if got.ResultType == nil || *got.ResultType != "note" || !got.ResultID.Valid || got.ProcessedAt == nil ||
				got.Content != item.Content || !got.UpdatedAt.After(item.UpdatedAt) || got.ArchivedAt != nil {
				t.Fatalf("processed item = %+v", got)
			}
			rec := a.request(t, token, http.MethodGet, "/api/notes/"+got.ResultID.String(), "")
			wantResponse(t, rec, http.StatusOK, "")
			note := decodeResponse[notes.Note](t, rec)
			if note.Title != "Judul" || note.Body != tt.want {
				t.Fatalf("note = %+v, want body %q", note, tt.want)
			}
			if stored := a.stored(t, token, got); !reflect.DeepEqual(stored, got) {
				t.Fatalf("stored = %+v, response = %+v", stored, got)
			}
		})
	}
	wantContents(t, a.list(t, token, nil))
	if a.count(t, "fake_tasks") != 0 {
		t.Fatal("a note request created a task")
	}
}

func TestProcessIntoTask(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	item := a.create(t, token, "telepon bank")

	got := a.process(t, token, item, `{"type":"task","title":"Telepon"}`)
	var title, content string
	var owned bool
	err := a.db.QueryRow(t.Context(), `SELECT title, notes, user_id = (SELECT user_id FROM inbox_items WHERE id = $2)
		FROM fake_tasks WHERE id = $1`, got.ResultID, item.ID).Scan(&title, &content, &owned)
	if err != nil {
		t.Fatal(err)
	}
	if *got.ResultType != "task" || title != "Telepon" || content != "telepon bank" || !owned {
		t.Fatalf("item = %+v, task = %q %q %v", got, title, content, owned)
	}
	if a.count(t, "notes") != 0 {
		t.Fatal("a task request created a note")
	}
}

func TestProcessIntoAchievementAndWish(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	for _, tt := range []struct{ kind, table, extra string }{
		// The inbox opens at 02:00, which still belongs to the day before.
		{TypeAchievement, "achievements", "source = 'manual' AND achieved_on = '2027-01-02' AND area_id IS NULL"},
		{TypeWishlistItem, "wishlist_items", "fulfilled_at IS NULL AND reward_goal_id IS NULL AND url IS NULL AND estimated_price IS NULL"},
	} {
		content := strings.Repeat("😀", maxContentRunes-2) + "\na"
		title := strings.Repeat("猫", maxTitleRunes)
		item := a.create(t, token, content)
		got := a.process(t, token, item, `{"type":"`+tt.kind+`","title":" `+title+` "}`)
		var matches bool
		err := a.db.QueryRow(t.Context(), "SELECT title = $2 AND description = $3 AND "+tt.extra+
			" AND user_id = (SELECT user_id FROM inbox_items WHERE id = $4) FROM "+tt.table+" WHERE id = $1",
			got.ResultID, title, content, item.ID).Scan(&matches)
		if err != nil || !matches || got.ResultType == nil || *got.ResultType != tt.kind {
			t.Fatalf("%s: matches = %v, err = %v, item = %+v", tt.kind, matches, err, got)
		}
		again := `{"type":"` + tt.kind + `","title":"Again"}`
		wantResponse(t, a.request(t, token, http.MethodPost, processPath(item), again), 409, "already_processed")
		if n := a.count(t, tt.table); n != 1 {
			t.Fatalf("%s has %d rows, want 1", tt.table, n)
		}
	}
	// Creating an achievement is an event of its own. Making a wish is not.
	if n := a.count(t, "timeline_events"); n != 1 {
		t.Fatalf("timeline events = %d, want 1", n)
	}
}

func TestProcessValidation(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	item := a.create(t, token, "isi")

	for _, tt := range []struct {
		body, code string
		status     int
	}{
		{`{}`, "invalid_type", 422},
		{`{"title":"a"}`, "invalid_type", 422},
		{`{"type":"wishlist","title":"a"}`, "invalid_type", 422},
		{`{"type":"note"}`, "invalid_title", 422},
		{`{"type":"note","title":"  "}`, "invalid_title", 422},
		{`{"type":"task","title":"a\nb"}`, "invalid_title", 422},
		{`{"type":"task","title":` + encode(t, strings.Repeat("猫", maxTitleRunes+1)) + `}`, "invalid_title", 422},
		{`{"type":"note","title":"a","content":` + encode(t, strings.Repeat("a", maxContentRunes+1)) + `}`, "invalid_content", 422},
		{`{"type":"note","title":"a","content":"\u0000"}`, "invalid_content", 422},
		{`{"type":"note","title":"a","content":null}`, "invalid_json", 400},
		{`{"type":null,"title":"a"}`, "invalid_json", 400},
		{`{"type":"note","title":"a","resultId":"x"}`, "invalid_json", 400},
		{``, "invalid_json", 400},
	} {
		wantResponse(t, a.request(t, token, http.MethodPost, processPath(item), tt.body), tt.status, tt.code)
	}
	if got := a.stored(t, token, item); !reflect.DeepEqual(got, item) {
		t.Fatalf("rejected requests changed the item: %+v", got)
	}
	a.wantNoTargets(t)

	a.process(t, token, item, `{"type":"note","title":`+encode(t, strings.Repeat("猫", maxTitleRunes))+
		`,"content":`+encode(t, strings.Repeat("猫", maxContentRunes))+`}`)
}

func TestFailedProcessChangesNothing(t *testing.T) {
	for name, tt := range map[string]struct {
		arrange func(*testApp) error
		kind    string
		status  int
		code    string
	}{
		"creator refuses the input": {
			arrange: func(a *testApp) error { a.tasks.fail = errFakeRefused; return nil },
			kind:    "task", status: 422, code: "invalid_target",
		},
		"creator fails after writing": {
			arrange: func(a *testApp) error { a.tasks.fail = errors.New("boom"); return nil },
			kind:    "task", status: 500, code: "internal",
		},
		"storing the result fails after creating": {
			arrange: func(a *testApp) error { a.tasks.noID = true; return nil },
			kind:    "task", status: 500, code: "internal",
		},
		"note insert fails": {
			arrange: func(a *testApp) error {
				_, err := a.db.Exec(context.Background(), "ALTER TABLE notes ADD CHECK (title <> 'Judul')")
				return err
			},
			kind: "note", status: 500, code: "internal",
		},
	} {
		t.Run(name, func(t *testing.T) {
			a := newTestApp(t)
			token := a.signIn(t, "one")
			item := a.create(t, token, "isi rahasia")
			if err := tt.arrange(a); err != nil {
				t.Fatal(err)
			}
			body := `{"type":"` + tt.kind + `","title":"Judul"}`
			wantResponse(t, a.request(t, token, http.MethodPost, processPath(item), body), tt.status, tt.code)
			if got := a.stored(t, token, item); !reflect.DeepEqual(got, item) {
				t.Fatalf("failed request changed the item: %+v", got)
			}
			a.wantNoTargets(t)
			if strings.Contains(a.logs.String(), "isi rahasia") {
				t.Fatalf("logs hold the content: %s", a.logs)
			}
		})
	}
}

func TestProcessOnlyOnce(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	item := a.create(t, token, "isi")
	done := a.process(t, token, item, `{"type":"task","title":"Sekali"}`)

	for _, kind := range []string{"task", "note"} {
		body := `{"type":"` + kind + `","title":"Lagi"}`
		wantResponse(t, a.request(t, token, http.MethodPost, processPath(item), body), 409, "already_processed")
	}
	for _, body := range []string{`{"content":"ubah"}`, `{"content":"isi"}`, `{"content":"ubah","archived":true}`} {
		wantResponse(t, a.request(t, token, http.MethodPatch, itemPath(item), body), 409, "already_processed")
	}
	if got := a.stored(t, token, item); !reflect.DeepEqual(got, done) {
		t.Fatalf("item = %+v, want %+v", got, done)
	}

	// It can still be archived, and stays processed and uneditable.
	archived := a.patch(t, token, done, `{"archived":true}`)
	if archived.ArchivedAt == nil || archived.ResultID != done.ResultID {
		t.Fatalf("archived item = %+v", archived)
	}
	wantResponse(t, a.request(t, token, http.MethodPost, processPath(item), `{"type":"task","title":"Lagi"}`), 409, "already_processed")
	wantResponse(t, a.request(t, token, http.MethodPatch, itemPath(item), `{"content":"ubah"}`), 409, "already_processed")
	if tasks, noteCount := a.count(t, "fake_tasks"), a.count(t, "notes"); tasks != 1 || noteCount != 0 {
		t.Fatalf("have %d tasks and %d notes, want one task", tasks, noteCount)
	}
}

func TestArchivedItemCannotBeProcessed(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	item := a.create(t, token, "isi")
	a.patch(t, token, item, `{"archived":true}`)

	for _, kind := range []string{"task", "note"} {
		body := `{"type":"` + kind + `","title":"Judul"}`
		wantResponse(t, a.request(t, token, http.MethodPost, processPath(item), body), 409, "item_archived")
	}
	a.wantNoTargets(t)

	a.patch(t, token, item, `{"archived":false}`)
	a.process(t, token, item, `{"type":"task","title":"Judul"}`)
}

// Both requests must be inside the item's transaction at once, so the test holds
// the row lock until they are queued behind it.
func TestConcurrentProcess(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	item := a.create(t, token, "isi")

	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	tx, err := a.db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(ctx, "SELECT FROM inbox_items WHERE id = $1 FOR UPDATE", item.ID); err != nil {
		t.Fatal(err)
	}
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		go func() {
			responses <- a.request(t, token, http.MethodPost, processPath(item), `{"type":"task","title":"Judul"}`)
		}()
	}
	for waiting := 0; waiting < 2; time.Sleep(5 * time.Millisecond) {
		err := a.db.QueryRow(ctx, `SELECT count(DISTINCT pid) FROM pg_stat_activity JOIN pg_locks USING (pid)
			WHERE wait_event_type = 'Lock' AND relation = 'inbox_items'::regclass`).Scan(&waiting)
		if err != nil {
			t.Fatalf("waiting for both requests to queue: %v", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	first, second := <-responses, <-responses
	if first.Code > second.Code {
		first, second = second, first
	}
	wantResponse(t, first, 200, "")
	wantResponse(t, second, 409, "already_processed")
	if calls, tasks := a.tasks.calls.Load(), a.count(t, "fake_tasks"); calls != 1 || tasks != 1 {
		t.Fatalf("creator ran %d times and left %d tasks, want one", calls, tasks)
	}
}

func TestListByStatus(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	if page := a.list(t, token, nil); len(page.Items) != 0 || page.NextCursor != nil {
		t.Fatalf("empty list = %+v", page)
	}
	a.create(t, token, "pending lama")
	processed := a.create(t, token, "processed")
	archived := a.create(t, token, "archived")
	both := a.create(t, token, "processed then archived")
	a.create(t, token, "pending baru")
	a.process(t, token, processed, `{"type":"task","title":"a"}`)
	a.process(t, token, both, `{"type":"task","title":"b"}`)
	a.patch(t, token, archived, `{"archived":true}`)
	a.patch(t, token, both, `{"archived":true}`)

	for _, status := range []string{"", "pending"} {
		wantContents(t, a.list(t, token, url.Values{"status": {status}}), "pending baru", "pending lama")
	}
	wantContents(t, a.list(t, token, url.Values{"status": {"processed"}}), "processed")
	wantContents(t, a.list(t, token, url.Values{"status": {"archived"}}), "processed then archived", "archived")

	for range defaultLimit {
		a.create(t, token, "banyak")
	}
	page := a.list(t, token, nil)
	if len(page.Items) != defaultLimit || page.NextCursor == nil {
		t.Fatalf("default page has %d items", len(page.Items))
	}
	if page := a.list(t, token, url.Values{"limit": {"100"}}); len(page.Items) != defaultLimit+2 || page.NextCursor != nil {
		t.Fatalf("large page has %d items", len(page.Items))
	}
}

func TestListParameters(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	cursor := func(raw string) string { return base64.RawURLEncoding.EncodeToString([]byte(raw)) }
	for _, tt := range []struct{ query, code string }{
		{"status=done", "invalid_status"},
		{"status=Pending", "invalid_status"},
		{"limit=0", "invalid_limit"},
		{"limit=101", "invalid_limit"},
		{"limit=ten", "invalid_limit"},
		{"cursor=%21%21", "invalid_cursor"},
		{"cursor=" + cursor("nonsense"), "invalid_cursor"},
		{"cursor=" + cursor("2026-01-01T00:00:00Z bad-id"), "invalid_cursor"},
		{"cursor=" + cursor("yesterday "+missingID), "invalid_cursor"},
		{"cursor=" + cursor("292277-01-01T00:00:00Z "+missingID), "invalid_cursor"},
	} {
		wantResponse(t, a.request(t, token, http.MethodGet, inboxPath+"?"+tt.query, ""), 422, tt.code)
	}
	for _, query := range []string{
		"status=&limit=1&cursor=",
		"cursor=" + cursor("0000-01-01T00:00:00+23:00 "+missingID),
		"cursor=" + cursor("9999-12-31T23:59:59.999999999-23:00 "+missingID),
	} {
		wantResponse(t, a.request(t, token, http.MethodGet, inboxPath+"?"+query, ""), 200, "")
	}
}

func TestPaging(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	base := time.Date(2026, 5, 1, 12, 0, 0, 123456000, time.UTC)
	// Offsets in microseconds. Equal ones can only be ordered by id.
	offsets := []int{1, 0, 0, 0, 0, 2, -1}
	items := make([]Item, 0, len(offsets))
	for i, offset := range offsets {
		item := a.create(t, token, "item "+strconv.Itoa(i))
		item.CreatedAt = base.Add(time.Duration(offset) * time.Microsecond)
		if _, err := a.db.Exec(t.Context(), "UPDATE inbox_items SET created_at = $1 WHERE id = $2", item.CreatedAt, item.ID); err != nil {
			t.Fatal(err)
		}
		items = append(items, item)
	}
	slices.SortFunc(items, func(x, y Item) int {
		if order := y.CreatedAt.Compare(x.CreatedAt); order != 0 {
			return order
		}
		return strings.Compare(y.ID.String(), x.ID.String())
	})
	want := contents(Page{Items: items})

	walk := func(status string) {
		t.Helper()
		for limit := 1; limit <= len(items)+1; limit++ {
			params := url.Values{"status": {status}, "limit": {strconv.Itoa(limit)}}
			var got []string
			for pages := 0; ; pages++ {
				page := a.list(t, token, params)
				got = append(got, contents(page)...)
				if page.NextCursor == nil {
					break
				}
				if len(page.Items) != limit || pages > len(items) {
					t.Fatalf("limit %d: page of %d items has a next cursor", limit, len(page.Items))
				}
				params.Set("cursor", *page.NextCursor)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("status %q limit %d: contents = %q, want %q", status, limit, got, want)
			}
		}
	}
	walk("pending")
	for _, item := range items {
		a.process(t, token, item, `{"type":"task","title":"a"}`)
	}
	walk("processed")
	for _, item := range items {
		a.patch(t, token, item, `{"archived":true}`)
	}
	walk("archived")
}

func TestUsersAreSeparate(t *testing.T) {
	a := newTestApp(t)
	owner := a.signIn(t, "one")
	other := a.signIn(t, "two")
	pending := a.create(t, owner, "rahasia pending")
	processed := a.create(t, owner, "rahasia processed")
	archived := a.create(t, owner, "rahasia archived")
	processed = a.process(t, owner, processed, `{"type":"note","title":"Rahasia"}`)
	archived = a.patch(t, owner, archived, `{"archived":true}`)
	a.create(t, other, "punyaku")
	newest := a.create(t, owner, "rahasia terbaru")

	// Another person's item looks the same as a missing one, whatever its state.
	for _, item := range []Item{pending, processed, archived} {
		for _, body := range []string{`{}`, `{"content":"diubah"}`, `{"archived":true}`, `{"archived":false}`} {
			wantResponse(t, a.request(t, other, http.MethodPatch, itemPath(item), body), 404, "not_found")
		}
		for _, kind := range []string{"task", "note"} {
			body := `{"type":"` + kind + `","title":"Curi"}`
			wantResponse(t, a.request(t, other, http.MethodPost, processPath(item), body), 404, "not_found")
		}
		if got := a.stored(t, owner, item); !reflect.DeepEqual(got, item) {
			t.Fatalf("another user changed the item: %+v", got)
		}
	}
	if tasks, noteCount := a.count(t, "fake_tasks"), a.count(t, "notes"); tasks != 0 || noteCount != 1 {
		t.Fatalf("have %d tasks and %d notes, want only the owner's note", tasks, noteCount)
	}
	wantContents(t, a.list(t, other, nil), "punyaku")
	wantContents(t, a.list(t, other, url.Values{"status": {"processed"}}))
	wantContents(t, a.list(t, other, url.Values{"status": {"archived"}}))

	// A cursor taken from another account only moves within the caller's items.
	page := a.list(t, owner, url.Values{"limit": {"1"}})
	wantContents(t, page, newest.Content)
	wantContents(t, a.list(t, other, url.Values{"cursor": {*page.NextCursor}}), "punyaku")
}

func TestInboxRequiresSession(t *testing.T) {
	a := newTestApp(t)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, inboxPath},
		{http.MethodGet, inboxPath + "?status=bad&cursor=bad"},
		{http.MethodPost, inboxPath},
		{http.MethodPatch, inboxPath + "/" + missingID},
		{http.MethodPost, inboxPath + "/" + missingID + "/process"},
	} {
		for _, token := range []string{"", "unknown-token"} {
			body := `{"content":"a","type":"note","title":"a"}`
			wantResponse(t, a.request(t, token, route.method, route.path, body), 401, "unauthenticated")
		}
	}
	if a.count(t, "inbox_items") != 0 {
		t.Fatal("a request without a session stored an item")
	}
}

func TestUnexpectedErrorDoesNotExposeContent(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	_, err := a.db.Exec(t.Context(), "ALTER TABLE inbox_items ADD CHECK (content <> 'private-inbox-marker')")
	if err != nil {
		t.Fatal(err)
	}
	rec := a.request(t, token, http.MethodPost, inboxPath, `{"content":"private-inbox-marker"}`)
	wantResponse(t, rec, 500, "internal")
	if logs := a.logs.String(); !strings.Contains(logs, "23514") || strings.Contains(logs, "private-inbox-marker") {
		t.Fatalf("expected only safe database diagnostics, got: %s", logs)
	}
}
