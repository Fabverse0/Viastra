package notionimport

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

type testApp struct {
	db      *pgxpool.Pool
	auth    *auth.Service
	handler *Handler
	router  http.Handler
}

func newTestApp(t *testing.T) *testApp {
	t.Helper()
	// Every file that an import leaves behind is found here.
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TMP", os.Getenv("TMPDIR"))
	t.Setenv("TEMP", os.Getenv("TMPDIR"))
	db := dbtest.New(t)
	logger := slog.New(slog.DiscardHandler)
	const baseURL = "http://localhost:5173"
	router, err := httpserver.NewRouter(logger, db, baseURL)
	if err != nil {
		t.Fatal(err)
	}
	authService := auth.NewService(db, []string{"owner@example.com", "other@example.com"})
	guard := auth.NewHandler(authService, nil, baseURL, logger).RequireUser
	noteService := notes.NewService(db)
	notes.NewHandler(noteService, logger).Register(router, guard)
	links.NewHandler(links.NewService(db, map[string]links.Lookup{links.TypeNote: noteService.LookUp}), logger).Register(router, guard)
	handler := NewHandler(NewService(noteService, time.Now), logger)
	handler.Register(router, guard)
	return &testApp{db: db, auth: authService, handler: handler, router: router}
}

type account struct {
	*testApp
	token string
	id    pgtype.UUID
}

func (a *testApp) signIn(t *testing.T, name string) account {
	t.Helper()
	token, err := a.auth.SignIn(t.Context(), auth.Identity{GoogleID: "google-" + name, Email: name + "@example.com", Name: name})
	if err != nil {
		t.Fatal(err)
	}
	user, _, err := a.auth.Authenticate(t.Context(), token)
	if err != nil {
		t.Fatal(err)
	}
	return account{testApp: a, token: token, id: user.ID}
}

func (a account) send(t *testing.T, method, path string, body io.Reader) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, body)
	req.Header.Set("Cookie", "viastra_session="+a.token)
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func (a account) importFile(t *testing.T, file []byte, dryRun bool) Result {
	t.Helper()
	rec := a.send(t, http.MethodPost, fmt.Sprintf("%s?dryRun=%v", importPath, dryRun), bytes.NewReader(file))
	var result Result
	if err := json.Unmarshal(rec.Body.Bytes(), &result); rec.Code != http.StatusOK || err != nil {
		t.Fatalf("import = %d %s", rec.Code, rec.Body)
	}
	return result
}

type storedNote struct {
	id, body, front  string
	created, updated time.Time
}

func (a account) notes(t *testing.T) map[string]storedNote {
	t.Helper()
	rows, err := a.db.Query(t.Context(), "SELECT title, id::text, body, frontmatter::text, created_at, updated_at FROM notes WHERE user_id = $1", a.id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	stored := map[string]storedNote{}
	for rows.Next() {
		var title string
		var n storedNote
		if err := rows.Scan(&title, &n.id, &n.body, &n.front, &n.created, &n.updated); err != nil {
			t.Fatal(err)
		}
		if _, twice := stored[title]; twice {
			t.Errorf("%q is there twice", title)
		}
		stored[title] = n
	}
	return stored
}

func (a *testApp) wantNoFiles(t *testing.T) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(os.TempDir(), "viastra-notion-*"))
	if err != nil || len(left) > 0 {
		t.Errorf("files left behind: %v %v", left, err)
	}
}

type entry struct{ name, content string }

func zipOf(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, e := range entries {
		// Notion stores the zips inside, and does not mark its names as UTF-8.
		header := &zip.FileHeader{Name: e.name, Method: zip.Deflate, NonUTF8: true}
		if strings.HasSuffix(e.name, ".zip") {
			header.Method = zip.Store
		}
		out, err := w.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(out, e.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

const (
	exportRoot = "Export-d2b14fbf-86de-4508-a1b2-6515ff8d7aab/"
	startID    = "152bb52ee2b580179846fd78b2b60ea9"
	subID      = "25592a85546546a48b02dfa4fb545e1d"
	habitsID   = "152bb52ee2b5804da922efa8c3194444"
	rowOneID   = "152bb52ee2b5811d92b1e629b25d0c0a"
	rowTwoID   = "152bb52ee2b58123bf2fcd7b4133fa68"
	tasksID    = "c86dcb5c74ae4e5399086dd0b8272e87"
	homeID     = "2a889dba369b48709ec62508d5020d93"
)

// realExport has the layout of a real export of August 2025, which docs/adr/0024
// describes: a zip in a zip, IDs in every name, two tables per database that start
// with a byte order mark, and a page without text for a database inside a page.
func realExport(t *testing.T) []byte {
	t.Helper()
	const table = "\ufeffDate,Ran today,Project\r\n\"@December 1, 2024 \",No,\r\n\"@November 19, 2024 \",Yes,Getting Started\r\n"
	inner := zipOf(t,
		entry{exportRoot + "Getting Started " + startID + ".md", "# Getting Started\n\n👋 Welcome!\n\n- [ ]  Add content\n    \n    [Example sub page](Getting%20Started%20" + startID + "/Example%20sub%20page%20" + subID + ".md)\n    \n\n![felis-catus.jpg](Getting%20Started%20" + startID + "/felis-catus.jpg)\n\n[Habit Tracker](Habit%20Tracker%20" + habitsID + ".csv)\n"},
		entry{exportRoot + "Getting Started " + startID + "/felis-catus.jpg", "not really"},
		entry{exportRoot + "Getting Started " + startID + "/Example sub page " + subID + ".md", "# Example sub page\n\n<aside>\n💡 Back to [the start](../Getting%20Started%20" + startID + ".md)\n\n</aside>\n\nDate: this is only text"},
		entry{exportRoot + "Habit Tracker " + habitsID + ".csv", strings.ReplaceAll(table, ",Project", "")},
		entry{exportRoot + "Habit Tracker " + habitsID + "_all.csv", strings.Replace(table, "Project\r", "Project,Created time\r", 1)},
		entry{exportRoot + "Habit Tracker " + habitsID + "/@December 1, 2024 " + rowOneID + ".md", "# @December 1, 2024\n\nCreated time: December 4, 2024 8:45 AM\nRan today: No\n"},
		entry{exportRoot + "Habit Tracker " + habitsID + "/@November 19, 2024 " + rowTwoID + ".md", "# @November 19, 2024\n\nRan today: Yes\nProject: Getting Started (../Getting%20Started%20" + startID + ".md)\n\nIt rained.\n"},
		entry{exportRoot + "Home " + homeID + ".md", "# Home\n\n[My tasks](Home%20" + homeID + "/My%20tasks%20" + tasksID + ".csv)\n"},
		entry{exportRoot + "Home " + homeID + "/My tasks " + tasksID + ".md", "# My tasks"},
		entry{exportRoot + "index.html", "<html></html>"},
	)
	return zipOf(t, entry{"Export-d2b14fbf-86de-4508-a1b2-6515ff8d7aab-Part-1.zip", string(inner)})
}

func TestImport(t *testing.T) {
	app := newTestApp(t)
	owner, other := app.signIn(t, "owner"), app.signIn(t, "other")
	file := realExport(t)

	want := Result{
		DryRun: true, Notes: 5, FromDatabases: 2, Images: 1,
		Titles:  []string{"Getting Started", "Example sub page", "@December 1, 2024", "@November 19, 2024", "Home"},
		LeftOut: []LeftOut{{"My tasks", reasonEmpty}}, LeftOutTotal: 1,
	}
	if got := owner.importFile(t, file, true); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("preview = %+v\nwant %+v", got, want)
	}
	if stored := owner.notes(t); len(stored) != 0 {
		t.Fatalf("the preview stored %d notes", len(stored))
	}
	want.DryRun = false
	if got := owner.importFile(t, file, false); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("import = %+v\nwant %+v", got, want)
	}

	stored := owner.notes(t)
	start, sub, one, two := stored["Getting Started"], stored["Example sub page"], stored["@December 1, 2024"], stored["@November 19, 2024"]
	for name, texts := range map[string][2]string{
		"start": {start.body, "👋 Welcome!\n\n- [ ]  Add content\n    \n    [[note:" + sub.id + "|Example sub page]]\n    \n\n(gambar `felis-catus.jpg` tidak ikut diimpor)\n\nHabit Tracker (database Notion)"},
		"sub":   {sub.body, "> 💡 Back to [[note:" + start.id + "|the start]]\n>\n\nDate: this is only text"},
		"one":   {one.body, ""},
		"two":   {two.body, "It rained."},
		"front": {start.front, `{"notion_id": "` + startID + `"}`},
	} {
		if texts[0] != texts[1] {
			t.Errorf("%s = %q\nwant %q", name, texts[0], texts[1])
		}
	}
	var front map[string]string
	if err := json.Unmarshal([]byte(two.front), &front); err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{
		"notion_id": rowTwoID, "notion_database": "Habit Tracker", "Ran today": "Yes",
		"Project": "[[note:" + start.id + "|Getting Started]]",
	}; fmt.Sprint(front) != fmt.Sprint(want) {
		t.Errorf("properties = %v, want %v", front, want)
	}
	// The account is in Jakarta, seven hours ahead.
	if want := time.Date(2024, 12, 4, 1, 45, 0, 0, time.UTC); !one.created.Equal(want) || !one.updated.Equal(want) {
		t.Errorf("created %v, updated %v, want %v", one.created, one.updated, want)
	}
	if time.Since(start.created) > time.Minute {
		t.Errorf("a page without a date was made %v", start.created)
	}
	if rec := owner.send(t, http.MethodGet, "/api/links/note/"+start.id, nil); !strings.Contains(rec.Body.String(), sub.id) || strings.Count(rec.Body.String(), sub.id) != 2 {
		t.Errorf("links of the start = %s", rec.Body)
	}
	var events int
	if err := app.db.QueryRow(t.Context(), "SELECT count(*) FROM timeline_events").Scan(&events); err != nil || events != 0 {
		t.Errorf("%d events in the timeline, %v", events, err)
	}
	if stored := other.notes(t); len(stored) != 0 {
		t.Errorf("someone else got %d notes", len(stored))
	}
	app.wantNoFiles(t)
}

func TestImportTwice(t *testing.T) {
	app := newTestApp(t)
	owner, other := app.signIn(t, "owner"), app.signIn(t, "other")
	file := realExport(t)
	owner.importFile(t, file, false)
	first := owner.notes(t)

	// What the user has done since then stays.
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := app.db.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec("UPDATE notes SET body = 'mine' WHERE id = $1", first["Home"].id)
	exec("UPDATE notes SET archived_at = now() WHERE id = $1", first["Example sub page"].id)
	exec("DELETE FROM notes WHERE id = $1", first["Getting Started"].id)

	for _, dryRun := range []bool{true, false} {
		if got := owner.importFile(t, file, dryRun); got.Notes != 1 || got.Existing != 4 || !slices.Equal(got.Titles, []string{"Getting Started"}) {
			t.Errorf("again (dry run %v) = %+v", dryRun, got)
		}
	}
	second := owner.notes(t)
	if len(second) != 5 || second["Home"].body != "mine" {
		t.Errorf("notes after the second import = %v", second)
	}
	if want := "[[note:" + first["Example sub page"].id + "|"; !strings.Contains(second["Getting Started"].body, want) {
		t.Errorf("the new note does not link to the old one: %s", second["Getting Started"].body)
	}
	if got := owner.importFile(t, file, false); got.Notes != 0 || got.Existing != 5 {
		t.Errorf("a third time = %+v", got)
	}
	// The notes of one user say nothing about those of another.
	if got := other.importFile(t, file, false); got.Notes != 5 || got.Existing != 0 {
		t.Errorf("import of someone else = %+v", got)
	}
}

func TestImportIsAllOrNothing(t *testing.T) {
	app := newTestApp(t)
	owner := app.signIn(t, "owner")
	if _, err := app.db.Exec(t.Context(), "ALTER TABLE notes ADD CONSTRAINT refuse CHECK (title <> 'Note 450')"); err != nil {
		t.Fatal(err)
	}
	var entries []entry
	for i := range 500 {
		entries = append(entries, entry{fmt.Sprintf("Note %d %032x.md", i, i), fmt.Sprintf("# Note %d\n\ntext", i)})
	}
	rec := owner.send(t, http.MethodPost, importPath+"?dryRun=false", bytes.NewReader(zipOf(t, entries...)))
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("import = %d %s", rec.Code, rec.Body)
	}
	if stored := owner.notes(t); len(stored) != 0 {
		t.Errorf("%d notes were stored", len(stored))
	}
	app.wantNoFiles(t)
}

func TestLayouts(t *testing.T) {
	page := func(name, id, text string) entry { return entry{name + " " + id + ".md", "# " + name + "\n\n" + text} }
	id := func(n int) string { return fmt.Sprintf("%032x", n) }
	for _, tt := range []struct {
		name    string
		entries []entry
		check   func(Result, map[string]storedNote) bool
	}{
		{"folders without IDs", []entry{
			page("Home", id(1), "[Sub](Home/Sub%20"+id(2)+".md)"), {"Home/Sub " + id(2) + ".md", "# Sub\n\nx"},
			{"Books " + id(3) + ".csv", "Name,Pages\nDune,412\n"}, {"Books/Dune " + id(4) + ".md", "# Dune\n\nPages: 412"},
		}, func(r Result, n map[string]storedNote) bool {
			return r.Notes == 3 && r.FromDatabases == 1 && n["Home"].body == "[[note:"+n["Sub"].id+"|Sub]]" && strings.Contains(n["Dune"].front, `"Pages": "412"`)
		}},
		{"no folders at all", []entry{
			{"Books " + id(3) + ".csv", "Name,Pages\nDune,412\n"}, page("Dune", id(4), "Pages: 412\n\nGood."), page("Diary", id(5), "Pages: many"),
		}, func(r Result, n map[string]storedNote) bool {
			return r.FromDatabases == 1 && n["Dune"].body == "Good." && n["Diary"].body == "Pages: many"
		}},
		{"names without IDs", []entry{
			{"A.md", "# A\n\n[B](B%20b.md) [C](C.md)"}, {"B b.md", "# B\n\n[A](A.md)"},
		}, func(r Result, n map[string]storedNote) bool {
			return r.BrokenLinks == 1 && n["A"].body == "[[note:"+n["B"].id+"|B]] C" && n["B"].body == "[[note:"+n["A"].id+"|A]]"
		}},
		{"database without pages", []entry{page("A", id(1), "x"), {"Books " + id(3) + ".csv", "Name\nDune\n"}, {"Empty " + id(4) + ".csv", "Name\n"}},
			func(r Result, _ map[string]storedNote) bool {
				return slices.Equal(r.LeftOut, []LeftOut{{"Books", reasonOnlyTable}})
			}},
		{"what does not fit", []entry{
			page("Long", id(1), strings.Repeat("x", maxBodyBytes+1)), page("Longer", id(2), strings.Repeat("x", 1<<20)),
			page("Fits", id(3), "[Long](Long%20"+id(1)+".md)\n"+strings.Repeat("x", 1000)),
		}, func(r Result, n map[string]storedNote) bool {
			return r.Notes == 1 && r.LeftOutTotal == 2 && r.LeftOut[0].Reason == reasonTooLong && r.LeftOut[1].Reason == reasonTooLong
		}},
		{"broken text and names", []entry{{"caf\xe9 " + id(1) + ".md", "\n\ncaf\xe9\x00 ok"}, {"Zip " + id(2) + "/a.zip", "x"}},
			func(r Result, n map[string]storedNote) bool {
				return r.Repaired == 1 && r.Files == 1 && n["caf\ufffd"].body == "caf\ufffd ok"
			}},
		{"noise of a Mac", []entry{page("A", id(1), "x"), {"__MACOSX/._A " + id(1) + ".md", "x"}, {".DS_Store", "x"}},
			func(r Result, _ map[string]storedNote) bool {
				return r.Notes == 1 && r.LeftOutTotal == 0 && r.Files == 0
			}},
		{"paths out of the export", []entry{
			page("A", id(1), "[x](../../B%20"+id(2)+".md)"), {"../B " + id(2) + ".md", "# B\n\nx"}, {"/C " + id(3) + ".md", "# C\n\nx"}, {`D\E ` + id(4) + ".md", "# E\n\nx"},
		}, func(r Result, n map[string]storedNote) bool {
			return r.Notes == 1 && r.LeftOutTotal == 3 && r.LeftOut[0].Reason == reasonUnsafe && n["A"].body == "x"
		}},
		{"many properties", []entry{
			{"Books " + id(3) + ".csv", "Name,Text\nDune,x\n"}, {"Books " + id(3) + "/Dune " + id(4) + ".md", "# Dune\n\nText: " + strings.Repeat("x", 17<<10) + "\n\nbody"},
		}, func(r Result, n map[string]storedNote) bool {
			return r.Notes == 1 && strings.HasPrefix(n["Dune"].body, "Text: xxx") && strings.HasSuffix(n["Dune"].body, "\n\nbody")
		}},
		{"two parts", []entry{
			{"Export-1-Part-1.zip", string(zipOf(t, entry{"E/A " + id(1) + ".md", "# A\n\n[B](B%20" + id(2) + ".md)"}))},
			{"Export-1-Part-2.zip", string(zipOf(t, entry{"E/B " + id(2) + ".md", "# B\n\nx"}))},
		}, func(r Result, n map[string]storedNote) bool {
			return r.Notes == 2 && n["A"].body == "[[note:"+n["B"].id+"|B]]"
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			owner := newTestApp(t).signIn(t, "owner")
			result := owner.importFile(t, zipOf(t, tt.entries...), false)
			if stored := owner.notes(t); len(stored) != result.Notes || !tt.check(result, stored) {
				t.Errorf("%+v\n%.1500v", result, stored)
			}
		})
	}
}

func TestEntriesThatAreNotPlainFiles(t *testing.T) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for i, change := range []func(*zip.FileHeader){
		func(*zip.FileHeader) {},
		func(h *zip.FileHeader) { h.SetMode(fs.ModeSymlink | 0o777) },
		// A way of packing that nobody knows, as an encrypted entry has.
		func(h *zip.FileHeader) { h.Method = 99 },
		func(h *zip.FileHeader) { h.CRC32++ },
	} {
		const text = "# P\n\ntext"
		header := &zip.FileHeader{
			Name: fmt.Sprintf("P%d %032x.md", i, i), Method: zip.Store, CRC32: crc32.ChecksumIEEE([]byte(text)),
			CompressedSize64: uint64(len(text)), UncompressedSize64: uint64(len(text)),
		}
		change(header)
		out, err := w.CreateRaw(header)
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
	got := newTestApp(t).signIn(t, "owner").importFile(t, b.Bytes(), false)
	if want := []LeftOut{{"P1 00000000000000000000000000000001.md", reasonUnsafe}, {"P2", reasonUnreadable}, {"P3", reasonUnreadable}}; got.Notes != 1 || !slices.Equal(got.LeftOut, want) {
		t.Errorf("result = %+v, want %+v", got, want)
	}
}

func TestRefusedFiles(t *testing.T) {
	app := newTestApp(t)
	owner := app.signIn(t, "owner")
	app.handler.service.limits = limits{upload: 1 << 20, parts: 64 << 10, text: 300 << 10, entries: 50, links: 20}
	page := func(n int, text string) entry { return entry{fmt.Sprintf("P %032x.md", n), "# P\n\n" + text} }
	many := func(n int, text string) (entries []entry) {
		for i := range n {
			entries = append(entries, page(i, text))
		}
		return entries
	}
	valid := zipOf(t, page(1, "x"))
	for _, tt := range []struct {
		name   string
		file   []byte
		status int
		code   string
	}{
		{"nothing", nil, 422, "invalid_file"},
		{"not a zip", []byte("# Page"), 422, "invalid_file"},
		{"half a zip", valid[:len(valid)-10], 422, "invalid_file"},
		{"no pages", zipOf(t, entry{"Page " + startID + ".html", "x"}), 422, "unsupported_format"},
		{"empty zip", zipOf(t), 422, "unsupported_format"},
		{"broken zip inside", zipOf(t, entry{"Export-Part-1.zip", "PK"}), 422, "invalid_file"},
		{"large upload", make([]byte, 1<<20+1), 413, "file_too_large"},
		{"many entries", zipOf(t, many(51, "x")...), 413, "file_too_large"},
		{"many entries inside", zipOf(t, entry{"a.zip", string(zipOf(t, many(30, "x")...))}, entry{"b.zip", string(zipOf(t, many(30, "x")...))}), 413, "file_too_large"},
		{"much text from a small file", zipOf(t, many(10, strings.Repeat("x", 40<<10))...), 413, "file_too_large"},
		{"large zip inside", zipOf(t, entry{"a.zip", strings.Repeat("x", 65<<10)}), 413, "file_too_large"},
		{"many links", zipOf(t, page(1, strings.Repeat("[P]("+strings.ReplaceAll(fmt.Sprintf("P %032x.md", 2), " ", "%20")+") ", 21)), page(2, "x")), 422, "too_many_links"},
	} {
		for _, dryRun := range []string{"", "?dryRun=false"} {
			rec := owner.send(t, http.MethodPost, importPath+dryRun, bytes.NewReader(tt.file))
			if rec.Code != tt.status || !strings.Contains(rec.Body.String(), `"`+tt.code+`"`) {
				t.Errorf("%s%s = %d %s, want %d %s", tt.name, dryRun, rec.Code, rec.Body, tt.status, tt.code)
			}
		}
	}
	if rec := owner.send(t, http.MethodPost, importPath+"?dryRun=no", bytes.NewReader(valid)); rec.Code != 422 || !strings.Contains(rec.Body.String(), "invalid_dry_run") {
		t.Errorf("dryRun=no = %d %s", rec.Code, rec.Body)
	}
	if rec := owner.send(t, http.MethodPost, importPath, io.MultiReader(bytes.NewReader(valid), brokenBody{})); rec.Code != 400 || !strings.Contains(rec.Body.String(), "upload_failed") {
		t.Errorf("broken upload = %d %s", rec.Code, rec.Body)
	}
	if rec := (account{testApp: app, token: "wrong"}).send(t, http.MethodPost, importPath, bytes.NewReader(valid)); rec.Code != http.StatusUnauthorized {
		t.Errorf("without a session = %d", rec.Code)
	}
	app.handler.importTimeout = time.Nanosecond
	if rec := owner.send(t, http.MethodPost, importPath, bytes.NewReader(valid)); rec.Code != 503 || !strings.Contains(rec.Body.String(), "import_timeout") {
		t.Errorf("out of time = %d %s", rec.Code, rec.Body)
	}
	if stored := owner.notes(t); len(stored) != 0 {
		t.Errorf("%d notes were stored", len(stored))
	}
	app.wantNoFiles(t)
}

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestOneImportAtATime(t *testing.T) {
	app := newTestApp(t)
	owner, other := app.signIn(t, "owner"), app.signIn(t, "other")
	file := zipOf(t, entry{"P " + startID + ".md", "# P\n\nx"})
	app.handler.running.Store(owner.id, true)
	if rec := owner.send(t, http.MethodPost, importPath, bytes.NewReader(file)); rec.Code != 409 || !strings.Contains(rec.Body.String(), "import_in_progress") {
		t.Errorf("second import = %d %s", rec.Code, rec.Body)
	}
	other.importFile(t, file, true)
	for range maxRunning {
		app.handler.slots <- struct{}{}
	}
	if rec := other.send(t, http.MethodPost, importPath, bytes.NewReader(file)); rec.Code != 503 || !strings.Contains(rec.Body.String(), "server_busy") {
		t.Errorf("busy server = %d %s", rec.Code, rec.Body)
	}
}

// Two servers do not know about each other's imports, so the database has to.
func TestImportsAtTheSameTime(t *testing.T) {
	app := newTestApp(t)
	owner := app.signIn(t, "owner")
	file := realExport(t)
	results := make(chan int, 2)
	for range 2 {
		handler := NewHandler(app.handler.service, slog.New(slog.DiscardHandler))
		go func() {
			result, err := handler.service.run(t.Context(), auth.User{ID: owner.id, TimeZone: "Asia/Jakarta", Locale: "id"}, bytes.NewReader(file), int64(len(file)), false)
			if err != nil {
				t.Error(err)
			}
			results <- result.Notes
		}()
	}
	if total := <-results + <-results; total != 5 || len(owner.notes(t)) != 5 {
		t.Errorf("two imports made %d notes", total)
	}
}

// TestLargeImport keeps an eye on the memory of a small server.
// A page that is refused must not be linked to.
func TestNoLinkToAPageThatIsTooLong(t *testing.T) {
	app := newTestApp(t)
	owner := app.signIn(t, "owner")
	long := strings.Repeat("x", maxBodyBytes+1)
	file := zipOf(t,
		entry{"Long " + rowOneID + ".md", "# Long\n\n" + long},
		entry{"A " + idA + ".md", "# A\n\n[Long](Long%20" + rowOneID + ".md)"})
	for _, dryRun := range []bool{true, false} {
		if got := owner.importFile(t, file, dryRun); got.Notes != 1 || got.BrokenLinks != 1 || got.LeftOutTotal != 1 {
			t.Errorf("dry run %v = %+v", dryRun, got)
		}
	}
	if got := owner.notes(t)["A"].body; got != "Long" {
		t.Errorf("A = %q", got)
	}
}

func TestPropertiesThatStayInTheText(t *testing.T) {
	app := newTestApp(t)
	owner := app.signIn(t, "owner")
	long := strings.Repeat("x", maxFrontmatterBytes)
	owner.importFile(t, zipOf(t,
		entry{"B " + habitsID + ".csv", "Name,Text,Rel\nDune,x,y\n"},
		entry{"Home " + idA + ".md", "# Home\n\nx"},
		entry{"B " + habitsID + "/Dune " + rowOneID + ".md", "# Dune\n\nRel: Home (../Home%20" + idA + ".md)\nText: " + long + "\n\nbody"}), false)
	stored := owner.notes(t)
	if want := "Rel: [[note:" + stored["Home"].id + "|Home]]\nText: " + long + "\n\nbody"; stored["Dune"].body != want {
		t.Errorf("body = %.120q", stored["Dune"].body)
	}
}

// Beside the table of a database that has its own folder, a page is an ordinary page.
func TestPageWithTheTitleOfARow(t *testing.T) {
	app := newTestApp(t)
	owner := app.signIn(t, "owner")
	got := owner.importFile(t, zipOf(t,
		entry{"Books " + habitsID + ".csv", "Name,Notes\nDune,x\n"},
		entry{"Books " + habitsID + "/Dune " + rowOneID + ".md", "# Dune\n\nNotes: x\n\nrow"},
		entry{"Dune " + rowTwoID + ".md", "# Dune\n\nNotes: a page of its own\n\nmore"}), true)
	if got.Notes != 2 || got.FromDatabases != 1 {
		t.Errorf("%+v", got)
	}
}

func TestTwoPagesWithOneID(t *testing.T) {
	app := newTestApp(t)
	owner := app.signIn(t, "owner")
	got := owner.importFile(t, zipOf(t,
		entry{"A/P " + idA + ".md", "# P\n\nfirst"},
		entry{"B/P " + idA + ".md", "# P\n\nfirst"},
		entry{"C/P " + idA + ".md", "# P\n\nsecond"}), false)
	if got.Notes != 1 || fmt.Sprint(got.LeftOut) != "[{P duplicate}]" || owner.notes(t)["P"].body != "first" {
		t.Errorf("%+v", got)
	}
}

// The router gives every body a short time. An upload of 100 MB takes longer, so the
// handler has to take its own.
func TestSlowUploadOutlivesTheDeadlineOfTheRouter(t *testing.T) {
	app := newTestApp(t)
	owner := app.signIn(t, "owner")
	file := zipOf(t, entry{"P " + startID + ".md", "# P\n\nx"})
	// Only a real connection has a deadline.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).SetReadDeadline(time.Now().Add(300 * time.Millisecond)); err != nil {
			t.Error(err)
		}
		app.router.ServeHTTP(w, r)
	}))
	defer server.Close()
	body, upload := io.Pipe()
	defer func() { _ = upload.Close() }()
	go func() {
		_, _ = upload.Write(file[:len(file)/2])
		time.Sleep(time.Second)
		_, _ = upload.Write(file[len(file)/2:])
		_ = upload.Close()
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+importPath, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", "viastra_session="+owner.token)
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if text, err := io.ReadAll(resp.Body); resp.StatusCode != http.StatusOK || err != nil {
		t.Errorf("slow upload = %d %s %v", resp.StatusCode, text, err)
	}
}

func TestLargeImport(t *testing.T) {
	if testing.Short() {
		t.Skip("writes 10,000 notes")
	}
	app := newTestApp(t)
	owner := app.signIn(t, "owner")
	const pages = 10_000
	entries := make([]entry, 0, pages)
	text := strings.Repeat("Kata demi kata, ditulis pelan. ", 60)
	for i := range pages {
		entries = append(entries, entry{fmt.Sprintf("Page %d %032x.md", i, i+1), fmt.Sprintf("# Page %d\n\n[Next](Page%%20%d%%20%032x.md)\n\n%s", i, i+1, i+2, text)})
	}
	file := zipOf(t, entries...)
	peak := watchMemory(t)
	start := time.Now()
	preview := owner.importFile(t, file, true)
	previewed := time.Since(start)
	result := owner.importFile(t, file, false)
	t.Logf("%d KB: preview %v, import %v, at most %d MB more memory", len(file)>>10, previewed, time.Since(start)-previewed, peak()>>20)
	if preview.Notes != pages || result.Notes != pages || result.BrokenLinks != 1 {
		t.Errorf("result = %+v", result)
	}
	if used := peak(); used > 150<<20 {
		t.Errorf("used %d MB more memory", used>>20)
	}
}

func watchMemory(t *testing.T) (peak func() uint64) {
	t.Helper()
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	before := stats.HeapInuse
	var highest atomic.Uint64
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		for {
			var now runtime.MemStats
			runtime.ReadMemStats(&now)
			if now.HeapInuse > before {
				highest.Store(max(highest.Load(), now.HeapInuse-before))
			}
			select {
			case <-done:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	t.Cleanup(func() { close(done); <-stopped })
	return highest.Load
}
