package notes

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	notesPath = "/api/notes"
	missingID = "00000000-0000-0000-0000-000000000001"
)

type testApp struct {
	db     *pgxpool.Pool
	auth   *auth.Service
	router http.Handler
	logs   *bytes.Buffer
}

func newTestApp(t *testing.T) *testApp {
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
	authHandler := auth.NewHandler(authService, nil, baseURL, logger)
	authHandler.Register(router)
	NewHandler(NewService(db), logger).Register(router, authHandler.RequireUser)
	return &testApp{db: db, auth: authService, router: router, logs: logs}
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

func (a *testApp) create(t *testing.T, token, title, body string) Note {
	t.Helper()
	rec := a.request(t, token, http.MethodPost, notesPath, encode(t, map[string]string{"title": title, "body": body}))
	wantResponse(t, rec, http.StatusCreated, "")
	return decodeResponse[Note](t, rec)
}

func (a *testApp) get(t *testing.T, token string, note Note) Note {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, notePath(note), "")
	wantResponse(t, rec, http.StatusOK, "")
	return decodeResponse[Note](t, rec)
}

func (a *testApp) patch(t *testing.T, token string, note Note, body string) Note {
	t.Helper()
	rec := a.request(t, token, http.MethodPatch, notePath(note), body)
	wantResponse(t, rec, http.StatusOK, "")
	return decodeResponse[Note](t, rec)
}

func (a *testApp) list(t *testing.T, token string, params url.Values) Page {
	t.Helper()
	rec := a.request(t, token, http.MethodGet, notesPath+"?"+params.Encode(), "")
	wantResponse(t, rec, http.StatusOK, "")
	page := decodeResponse[Page](t, rec)
	if page.Notes == nil {
		t.Fatal("notes is null or missing")
	}
	return page
}

func notePath(note Note) string { return notesPath + "/" + note.ID.String() }

func titles(page Page) []string {
	got := make([]string, 0, len(page.Notes))
	for _, note := range page.Notes {
		got = append(got, note.Title)
	}
	return got
}

func wantTitles(t *testing.T, page Page, want ...string) {
	t.Helper()
	if got := titles(page); !slices.Equal(got, want) {
		t.Fatalf("titles = %q, want %q", got, want)
	}
}

func (a *testApp) setUpdatedAt(t *testing.T, note Note, at time.Time) {
	t.Helper()
	if _, err := a.db.Exec(t.Context(), "UPDATE notes SET updated_at = $1 WHERE id = $2", at, note.ID); err != nil {
		t.Fatal(err)
	}
}

func TestCreateAndGet(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")

	bare := a.create(t, token, "  Judul  ", "")
	if bare.Title != "Judul" || bare.Body != "" || string(bare.Frontmatter) != "{}" || !bare.ID.Valid ||
		bare.CreatedAt.IsZero() || !bare.UpdatedAt.Equal(bare.CreatedAt) || bare.ArchivedAt != nil {
		t.Fatalf("created note = %+v", bare)
	}

	// The body must come back byte for byte.
	body := "\n  # Heading\r\n\t<script>alert(1)</script> & [[link]] 🚀  \n\n"
	rec := a.request(t, token, http.MethodPost, notesPath, `{"title":"Full","body":`+encode(t, body)+
		`,"frontmatter":{"tags":["a","b"],"nested":{"ok":true,"none":null},"big":9007199254740993,"rate":1.50}}`)
	wantResponse(t, rec, http.StatusCreated, "")
	created := decodeResponse[Note](t, rec)
	got := a.get(t, token, created)
	if got.Body != body || created.Body != body {
		t.Fatalf("body = %q, want %q", got.Body, body)
	}
	for _, want := range []string{`"big":9007199254740993`, `"rate":1.50`, `"tags":["a","b"]`, `"nested":{"ok":true,"none":null}`} {
		if !strings.Contains(string(got.Frontmatter), want) {
			t.Fatalf("frontmatter %s is missing %s", got.Frontmatter, want)
		}
	}
	if !reflect.DeepEqual(got, created) {
		t.Fatalf("get = %+v, create = %+v", got, created)
	}
	var raw map[string]any
	if err := json.Unmarshal(a.request(t, token, http.MethodGet, notePath(created), "").Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"id", "title", "body", "frontmatter", "createdAt", "updatedAt", "archivedAt"} {
		if _, ok := raw[key]; !ok {
			t.Fatalf("response is missing %q", key)
		}
	}
	for _, id := range []string{missingID, "bad-id"} {
		wantResponse(t, a.request(t, token, http.MethodGet, notesPath+"/"+id, ""), 404, "not_found")
		wantResponse(t, a.request(t, token, http.MethodPatch, notesPath+"/"+id, `{"title":"x"}`), 404, "not_found")
	}
}

// Invalid values are refused the same way on create and on update.
func TestValidation(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	note := a.create(t, token, "Original", "original body")

	deep := strings.Repeat("[", 9000) + strings.Repeat("]", 9000)
	long := func(n int) string { return `{"k":"` + strings.Repeat("a", n) + `"}` }
	tests := []struct {
		name, field, value, code string
		status                   int
	}{
		{"empty title", "title", `""`, "invalid_title", 422},
		{"blank title", "title", `"   "`, "invalid_title", 422},
		{"long title", "title", encode(t, strings.Repeat("猫", 201)), "invalid_title", 422},
		{"NUL in title", "title", `"a\u0000b"`, "invalid_title", 422},
		{"title type", "title", `1`, "invalid_json", 400},
		{"null title", "title", `null`, "invalid_json", 400},
		{"long body", "body", encode(t, strings.Repeat("a", maxBodyBytes+1)), "invalid_body", 422},
		{"long multibyte body", "body", encode(t, strings.Repeat("猫", maxBodyBytes/3+1)), "invalid_body", 422},
		{"NUL in body", "body", `"a\u0000b"`, "invalid_body", 422},
		{"null body", "body", `null`, "invalid_json", 400},
		{"raw invalid UTF-8", "body", "\"a\xffb\"", "invalid_json", 400},
		{"lone surrogate", "body", `"\ud800"`, "invalid_json", 400},
		{"oversize request", "body", encode(t, strings.Repeat("a", maxRequestBytes)), "invalid_json", 400},
		{"array", "frontmatter", `[]`, "invalid_frontmatter", 422},
		{"string", "frontmatter", `"{}"`, "invalid_frontmatter", 422},
		{"number", "frontmatter", `1`, "invalid_frontmatter", 422},
		{"null frontmatter", "frontmatter", `null`, "invalid_json", 400},
		{"NUL in key", "frontmatter", `{"a\u0000":1}`, "invalid_frontmatter", 422},
		{"NUL in value", "frontmatter", `{"a":"\u0000"}`, "invalid_frontmatter", 422},
		{"NUL deep inside", "frontmatter", `{"a":[{"b":["x\u0000"]}]}`, "invalid_frontmatter", 422},
		{"lone surrogate inside", "frontmatter", `{"a":"\udc00"}`, "invalid_json", 400},
		{"duplicate key", "frontmatter", `{"a":1,"a":2}`, "invalid_json", 400},
		{"too large", "frontmatter", long(maxFrontmatterBytes), "invalid_frontmatter", 422},
		{"huge exponent", "frontmatter", `{"a":1e1000000}`, "invalid_frontmatter", 422},
		{"huge negative exponent", "frontmatter", `{"a":1e-1000000}`, "invalid_frontmatter", 422},
		{"exponent overflow", "frontmatter", `{"a":0e99999999999999999999}`, "invalid_frontmatter", 422},
		{"expands when stored", "frontmatter", `{"a":1e9000,"b":1E+9000}`, "invalid_frontmatter", 422},
		{"nested too deeply", "frontmatter", `{"a":` + deep + `}`, "invalid_frontmatter", 422},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			create := map[string]string{"title": `"Valid"`, tt.field: tt.value}
			parts := make([]string, 0, len(create))
			for key, value := range create {
				parts = append(parts, strconv.Quote(key)+":"+value)
			}
			wantResponse(t, a.request(t, token, http.MethodPost, notesPath, "{"+strings.Join(parts, ",")+"}"), tt.status, tt.code)
			// A valid field sent along with an invalid one must not be saved.
			body := `{"archived":true,` + strconv.Quote(tt.field) + ":" + tt.value + "}"
			wantResponse(t, a.request(t, token, http.MethodPatch, notePath(note), body), tt.status, tt.code)
		})
	}
	for _, body := range []string{``, `[]`, `{"title":`, `{"title":"a","userId":"x"}`, `{"title":"a","archived":true}`, `{"title":"a"}{}`, `{"Title":"a"}`} {
		wantResponse(t, a.request(t, token, http.MethodPost, notesPath, body), 400, "invalid_json")
	}
	wantResponse(t, a.request(t, token, http.MethodPost, notesPath, `{"body":"no title"}`), 422, "invalid_title")
	wantResponse(t, a.request(t, token, http.MethodPatch, notePath(note), `{"archived":null}`), 400, "invalid_json")
	wantResponse(t, a.request(t, token, http.MethodPatch, notePath(note), `{"createdAt":"2020-01-01T00:00:00Z"}`), 400, "invalid_json")

	if got := a.get(t, token, note); !reflect.DeepEqual(got, note) {
		t.Fatalf("rejected requests changed the note: %+v", got)
	}
	wantTitles(t, a.list(t, token, nil), "Original")
}

func TestLimitsAreAccepted(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	a.create(t, token, strings.Repeat("猫", maxTitleRunes), strings.Repeat("猫", maxBodyBytes/3))

	frontmatter := `{"k":"` + strings.Repeat("a", maxFrontmatterBytes-len(`{"k":""}`)) + `"}`
	// Whitespace does not count, because it is not stored.
	spaced := strings.Replace(frontmatter, ":", " :  \n ", 1)
	rec := a.request(t, token, http.MethodPost, notesPath, `{"title":"Frontmatter","frontmatter":`+spaced+`}`)
	wantResponse(t, rec, http.StatusCreated, "")

	for _, value := range []string{
		`{"a":1e16000,"b":1E+3}`,
		`{"a":-1.5e-16000}`,
		`{"a":` + strings.Repeat("[", 8000) + strings.Repeat("]", 8000) + `}`,
	} {
		rec := a.request(t, token, http.MethodPost, notesPath, `{"title":"Edge","frontmatter":`+value+`}`)
		wantResponse(t, rec, http.StatusCreated, "")
	}
}

// PostgreSQL caps a tsvector at 1 MB, so the largest bodies must still fit.
func TestLargeBodiesCanBeIndexed(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	fill := func(word func(string) string) string {
		var body strings.Builder
		for i := 0; ; i++ {
			next := word(strconv.FormatInt(int64(i), 36)) + " "
			if body.Len()+len(next) > maxBodyBytes {
				return body.String() + strings.Repeat("z", maxBodyBytes-body.Len())
			}
			body.WriteString(next)
		}
	}
	// Hyphenated words, addresses and links each produce several lexemes.
	for name, tt := range map[string]struct {
		word func(string) string
		find string
	}{
		"words":      {func(n string) string { return "w" + n }, "w100"},
		"hyphenated": {func(n string) string { return "a" + n + "-b" + n + "-c" + n }, "b100"},
		// A phrase such as "100a-b" would miss: PostgreSQL keeps only 255 positions of "b".
		"suffixed": {func(n string) string { return n + "a-b" }, "100a"},
		"links":    {func(n string) string { return "a" + n + ".io/p" + n }, "a100.io"},
		"emails":   {func(n string) string { return "a" + n + "@b.io" }, "a100@b.io"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			note := a.create(t, token, name, fill(tt.word))
			if len(note.Body) != maxBodyBytes {
				t.Fatalf("body length = %d", len(note.Body))
			}
			a.patch(t, token, note, `{"body":`+encode(t, "new "+fill(tt.word)[4:])+`}`)
			wantTitles(t, a.list(t, token, url.Values{"q": {name + " new " + tt.find}}), name)
		})
	}
}

func TestPatch(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	note := a.create(t, token, "Title", "Body")
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a.setUpdatedAt(t, note, old)
	note.UpdatedAt = old

	unchanged := func(body string) {
		t.Helper()
		if got := a.patch(t, token, note, body); !reflect.DeepEqual(got, note) {
			t.Fatalf("patch %s changed the note: %+v", body, got)
		}
	}
	for _, body := range []string{`{}`, `{"title":"  Title "}`, `{"body":"Body"}`, `{"frontmatter":{ }}`, `{"archived":false}`} {
		unchanged(body)
	}

	version := func() (xmin string) {
		t.Helper()
		if err := a.db.QueryRow(t.Context(), "SELECT xmin::text FROM notes WHERE id = $1", note.ID).Scan(&xmin); err != nil {
			t.Fatal(err)
		}
		return xmin
	}
	before := version()
	unchanged(`{}`)
	if version() != before {
		t.Fatal("an empty patch rewrote the row")
	}

	step := func(body string, apply func(*Note)) {
		t.Helper()
		a.setUpdatedAt(t, note, old)
		got := a.patch(t, token, note, body)
		if !got.UpdatedAt.After(old) {
			t.Fatalf("patch %s did not move updatedAt", body)
		}
		want := note
		apply(&want)
		want.UpdatedAt = got.UpdatedAt
		want.ArchivedAt = got.ArchivedAt
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("patch %s = %+v, want %+v", body, got, want)
		}
		note = got
	}
	step(`{"title":" Renamed "}`, func(n *Note) { n.Title = "Renamed" })
	step(`{"body":""}`, func(n *Note) { n.Body = "" })
	step(`{"frontmatter":{"a":1,"b":2}}`, func(n *Note) { n.Frontmatter = json.RawMessage(`{"a":1,"b":2}`) })
	unchanged(`{"frontmatter":{"b":2,"a":1}}`)
	// The object is replaced, not merged.
	step(`{"frontmatter":{"c":3}}`, func(n *Note) { n.Frontmatter = json.RawMessage(`{"c":3}`) })
	// jsonb treats these numbers as equal but keeps the new spelling.
	step(`{"frontmatter":{"c":3.00}}`, func(n *Note) { n.Frontmatter = json.RawMessage(`{"c":3.00}`) })
	step(`{"frontmatter":{}}`, func(n *Note) { n.Frontmatter = json.RawMessage(`{}`) })

	step(`{"archived":true}`, func(*Note) {})
	if note.ArchivedAt == nil {
		t.Fatal("note was not archived")
	}
	unchanged(`{"archived":true}`)
	wantTitles(t, a.list(t, token, nil))
	wantTitles(t, a.list(t, token, url.Values{"archived": {"true"}}), "Renamed")
	if got := a.get(t, token, note); !reflect.DeepEqual(got, note) {
		t.Fatalf("archived note = %+v", got)
	}
	step(`{"archived":false}`, func(*Note) {})
	if note.ArchivedAt != nil {
		t.Fatal("note was not restored")
	}
}

func TestConcurrentPatch(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	note := a.create(t, token, "Title", "Body")

	// Hold the row lock until both updates wait for it, so neither sees the other's result first.
	tx, err := a.db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(t.Context(), "SELECT FROM notes WHERE id = $1 FOR UPDATE", note.ID); err != nil {
		t.Fatal(err)
	}
	responses := make(chan *httptest.ResponseRecorder, 2)
	for _, body := range []string{`{"title":"New title"}`, `{"body":"New body"}`} {
		go func() { responses <- a.request(t, token, http.MethodPatch, notePath(note), body) }()
	}
	for waiting := 0; waiting < 2; time.Sleep(5 * time.Millisecond) {
		err := a.db.QueryRow(t.Context(), `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%UPDATE notes%'`).Scan(&waiting)
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	wantResponse(t, <-responses, 200, "")
	wantResponse(t, <-responses, 200, "")
	if got := a.get(t, token, note); got.Title != "New title" || got.Body != "New body" {
		t.Fatalf("one update overwrote the other: %+v", got)
	}
}

func TestListSummaries(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	if page := a.list(t, token, nil); len(page.Notes) != 0 || page.NextCursor != nil {
		t.Fatalf("empty list = %+v", page)
	}
	long := a.create(t, token, "Long", strings.Repeat("猫", 500))
	rec := a.request(t, token, http.MethodGet, notesPath, "")
	wantResponse(t, rec, http.StatusOK, "")
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("list can be cached")
	}
	raw := decodeResponse[struct {
		Notes      []map[string]any `json:"notes"`
		NextCursor *string          `json:"nextCursor"`
	}](t, rec)
	keys := []string{}
	for key := range raw.Notes[0] {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	if want := []string{"archivedAt", "excerpt", "id", "title", "updatedAt"}; !slices.Equal(keys, want) {
		t.Fatalf("summary keys = %v, want %v", keys, want)
	}
	if raw.Notes[0]["excerpt"] != strings.Repeat("猫", 200) || raw.Notes[0]["id"] != long.ID.String() || raw.NextCursor != nil {
		t.Fatalf("summary = %v", raw.Notes[0])
	}

	for i := range defaultLimit {
		a.create(t, token, strconv.Itoa(i), "")
	}
	page := a.list(t, token, nil)
	if len(page.Notes) != defaultLimit || page.NextCursor == nil {
		t.Fatalf("default page has %d notes", len(page.Notes))
	}
	if page := a.list(t, token, url.Values{"limit": {"100"}}); len(page.Notes) != defaultLimit+1 || page.NextCursor != nil {
		t.Fatalf("large page has %d notes", len(page.Notes))
	}
}

func TestListParameters(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	cursor := func(raw string) string { return base64.RawURLEncoding.EncodeToString([]byte(raw)) }
	for _, tt := range []struct{ query, code string }{
		{"limit=0", "invalid_limit"},
		{"limit=101", "invalid_limit"},
		{"limit=-1", "invalid_limit"},
		{"limit=ten", "invalid_limit"},
		{"limit=99999999999999999999", "invalid_limit"},
		{"cursor=%21%21", "invalid_cursor"},
		{"cursor=" + cursor("nonsense"), "invalid_cursor"},
		{"cursor=" + cursor("2026-01-01T00:00:00Z bad-id"), "invalid_cursor"},
		{"cursor=" + cursor("yesterday "+missingID), "invalid_cursor"},
		{"cursor=" + cursor("292277-01-01T00:00:00Z "+missingID), "invalid_cursor"},
		{"q=%00", "invalid_query"},
		{"q=a%00b", "invalid_query"},
		{"q=%ff", "invalid_query"},
		{"q=" + strings.Repeat("a", 201), "invalid_query"},
	} {
		wantResponse(t, a.request(t, token, http.MethodGet, notesPath+"?"+tt.query, ""), 422, tt.code)
	}
	for _, query := range []string{
		"q=" + url.QueryEscape(strings.Repeat("猫", 200)),
		"cursor=" + cursor("0000-01-01T00:00:00+23:00 "+missingID),
		"cursor=" + cursor("9999-12-31T23:59:59.999999999-23:00 "+missingID),
		"limit=1&cursor=&q=",
	} {
		wantResponse(t, a.request(t, token, http.MethodGet, notesPath+"?"+query, ""), 200, "")
	}
}

func TestPaging(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	base := time.Date(2026, 5, 1, 12, 0, 0, 123456000, time.UTC)
	// Offsets in microseconds. Equal ones can only be ordered by id.
	offsets := []int{1, 0, 0, 0, 0, 2, -1}
	notes := make([]Note, 0, len(offsets))
	for i, offset := range offsets {
		note := a.create(t, token, "note "+strconv.Itoa(i), "shared")
		at := base.Add(time.Duration(offset) * time.Microsecond)
		a.setUpdatedAt(t, note, at)
		note.UpdatedAt = at
		notes = append(notes, note)
	}
	slices.SortFunc(notes, func(x, y Note) int {
		if order := y.UpdatedAt.Compare(x.UpdatedAt); order != 0 {
			return order
		}
		return strings.Compare(y.ID.String(), x.ID.String())
	})
	want := make([]string, 0, len(notes))
	for _, note := range notes {
		want = append(want, note.Title)
	}

	for _, search := range []string{"", "shared"} {
		for limit := 1; limit <= len(notes)+1; limit++ {
			params := url.Values{"limit": {strconv.Itoa(limit)}, "q": {search}}
			var got []string
			for pages := 0; ; pages++ {
				page := a.list(t, token, params)
				got = append(got, titles(page)...)
				if page.NextCursor == nil {
					break
				}
				if len(page.Notes) != limit || pages > len(notes) {
					t.Fatalf("limit %d: page of %d notes has a next cursor", limit, len(page.Notes))
				}
				params.Set("cursor", *page.NextCursor)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("q %q limit %d: titles = %q, want %q", search, limit, got, want)
			}
		}
	}
}

func TestSearch(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	a.create(t, token, "Belajar Go", "channel dan goroutine")
	a.create(t, token, "Resep", "nasi goreng pedas, belajar masak")
	a.create(t, token, "Meeting", "the quick brown fox")
	old := a.create(t, token, "Lama", "belajar arsip")
	a.patch(t, token, old, `{"archived":true}`)

	for _, tt := range []struct {
		query string
		want  []string
	}{
		{"", []string{"Meeting", "Resep", "Belajar Go"}},
		{"   ", []string{"Meeting", "Resep", "Belajar Go"}},
		{"BELAJAR", []string{"Resep", "Belajar Go"}},
		{"go", []string{"Belajar Go"}},
		{"belajar goroutine", []string{"Belajar Go"}},
		{`"nasi goreng"`, []string{"Resep"}},
		{`"goreng nasi"`, []string{}},
		{"goroutine or fox", []string{"Meeting", "Belajar Go"}},
		{"belajar -masak", []string{"Belajar Go"}},
		{`"nasi goreng`, []string{"Resep"}},
		{`fox & | ! ( ) : * <-> '`, []string{"Meeting"}},
		{`'; DROP TABLE notes; --`, []string{}},
		{"!!!", []string{}},
		{"belaj", []string{}},
	} {
		if got := titles(a.list(t, token, url.Values{"q": {tt.query}})); !slices.Equal(got, tt.want) {
			t.Errorf("q %q: titles = %q, want %q", tt.query, got, tt.want)
		}
	}
	// Stray operators must never be a syntax error.
	for _, query := range []string{`"`, `-`, `or`, `or or`, `- -`, `""`, `&`, `\`, `:*`, strings.Repeat("-", 32), strings.Repeat(`"a `, 66)} {
		a.list(t, token, url.Values{"q": {query}})
	}
	// PostgreSQL cannot parse these, which is the caller's error and not ours.
	for _, query := range []string{strings.Repeat("-", 64), strings.Repeat("- ", 100), strings.Repeat("-!", 100)} {
		rec := a.request(t, token, http.MethodGet, notesPath+"?"+url.Values{"q": {query}}.Encode(), "")
		wantResponse(t, rec, http.StatusUnprocessableEntity, "invalid_query")
	}
	wantTitles(t, a.list(t, token, url.Values{"q": {"belajar"}, "archived": {"true"}}), "Lama")
}

func TestUsersAreSeparate(t *testing.T) {
	a := newTestApp(t)
	owner := a.signIn(t, "one")
	other := a.signIn(t, "two")
	secret := a.create(t, owner, "Secret", "shared words")
	archived := a.create(t, owner, "Old secret", "shared words")
	a.patch(t, owner, archived, `{"archived":true}`)
	mine := a.create(t, other, "Mine", "shared words")
	a.create(t, owner, "Second", "shared words")

	for _, note := range []Note{secret, archived} {
		wantResponse(t, a.request(t, other, http.MethodGet, notePath(note), ""), 404, "not_found")
		for _, body := range []string{`{}`, `{"title":"Changed","body":"","frontmatter":{},"archived":false}`, `{"archived":true}`} {
			wantResponse(t, a.request(t, other, http.MethodPatch, notePath(note), body), 404, "not_found")
		}
	}
	wantTitles(t, a.list(t, other, nil), "Mine")
	wantTitles(t, a.list(t, other, url.Values{"q": {"shared"}}), "Mine")
	wantTitles(t, a.list(t, other, url.Values{"q": {"secret"}}))
	wantTitles(t, a.list(t, other, url.Values{"archived": {"true"}}))
	wantTitles(t, a.list(t, other, url.Values{"archived": {"true"}, "q": {"shared"}}))

	// A cursor taken from another account only moves within the caller's notes.
	page := a.list(t, owner, url.Values{"limit": {"1"}})
	wantTitles(t, page, "Second")
	wantTitles(t, a.list(t, other, url.Values{"cursor": {*page.NextCursor}}), "Mine")

	wantTitles(t, a.list(t, owner, nil), "Second", "Secret")
	if got := a.get(t, owner, secret); !reflect.DeepEqual(got, secret) {
		t.Fatalf("another user changed the note: %+v", got)
	}
	if got := a.get(t, other, mine); got.Title != "Mine" {
		t.Fatalf("own note = %+v", got)
	}
}

func TestNotesRequireSession(t *testing.T) {
	a := newTestApp(t)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, notesPath},
		{http.MethodGet, notesPath + "?q=a&archived=true"},
		{http.MethodGet, notesPath + "?cursor=bad"},
		{http.MethodPost, notesPath},
		{http.MethodGet, notesPath + "/" + missingID},
		{http.MethodPatch, notesPath + "/" + missingID},
	} {
		for _, token := range []string{"", "unknown-token"} {
			wantResponse(t, a.request(t, token, route.method, route.path, "{}"), 401, "unauthenticated")
		}
	}
}

func TestUnexpectedErrorDoesNotExposeContent(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	_, err := a.db.Exec(t.Context(), "ALTER TABLE notes ADD CHECK (title <> 'private-note-marker')")
	if err != nil {
		t.Fatal(err)
	}
	rec := a.request(t, token, http.MethodPost, notesPath, `{"title":"private-note-marker"}`)
	wantResponse(t, rec, 500, "internal")
	if logs := a.logs.String(); !strings.Contains(logs, "23514") || strings.Contains(logs, "private-note-marker") {
		t.Fatalf("expected only safe database diagnostics, got: %s", logs)
	}
}

// Labels are much shorter than the links around them, so the end of what is read of a
// long note can come into view.
func TestExcerptOfManyLinks(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	link := "[[goal:" + missingID + "|x]] "
	// Every way in which the cut after 1000 characters can fall within a link.
	for shift := range len(link) {
		note := a.create(t, token, "Judul", strings.Repeat("a", shift)+strings.Repeat(link, 40))
		for _, params := range []url.Values{nil, {"q": {"x"}}} {
			excerpt := a.list(t, token, params).Notes[0].Excerpt
			rest := strings.Trim(strings.TrimPrefix(excerpt, strings.Repeat("a", shift)), "x [")
			if rest != "" || !strings.Contains(excerpt, "x x x") {
				t.Errorf("excerpt of %s after %d characters = %q", note.ID, shift, excerpt)
			}
		}
	}
	// A short note is shown as it was typed.
	a.create(t, token, "Judul", "lihat [[goal:")
	if got := a.list(t, token, nil).Notes[0].Excerpt; got != "lihat [[goal:" {
		t.Errorf("excerpt = %q", got)
	}
}

func TestExcerptWithoutLinkIDs(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	link := "[[goal:" + missingID + "|lari]] "
	a.create(t, token, "Judul", strings.Repeat(link, 2)+"[[Obsidian]] "+strings.Repeat("a", 300))
	want := "lari lari [[Obsidian]] " + strings.Repeat("a", 200-23)
	for _, params := range []url.Values{nil, {"q": {"lari"}}} {
		page := a.list(t, token, params)
		if len(page.Notes) != 1 || page.Notes[0].Excerpt != want {
			t.Errorf("notes for %v = %+v, want the excerpt %q", params, page.Notes, want)
		}
	}
	// The separators around a label stay in the database.
	note := a.create(t, token, "Judul", "[[goal:"+missingID+"|lari]]pagi [[goal:"+missingID+"]]/subuh")
	for _, params := range []url.Values{nil, {"q": {"pagi"}}} {
		page := a.list(t, token, params)
		i := slices.IndexFunc(page.Notes, func(s Summary) bool { return s.ID == note.ID })
		if i < 0 || page.Notes[i].Excerpt != "laripagi /subuh" {
			t.Errorf("notes for %v = %+v, want the excerpt %q", params, page.Notes, "laripagi /subuh")
		}
	}
	// The type of a link is not a word of the note.
	if page := a.list(t, token, url.Values{"q": {"goal"}}); len(page.Notes) != 0 {
		t.Errorf("notes for the link type = %+v", page.Notes)
	}
}

func TestNoteRejectsStaleEdit(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "one")
	first := a.create(t, token, "Title", "Before")
	a.patch(t, token, first, `{"body":"Other device"}`)
	body := encode(t, map[string]any{"body": "Stale edit", "expectedUpdatedAt": first.UpdatedAt})
	wantResponse(t, a.request(t, token, http.MethodPatch, notePath(first), body), http.StatusConflict, "stale_edit")
	if got := a.get(t, token, first).Body; got != "Other device" {
		t.Fatalf("stored body = %q", got)
	}
}
