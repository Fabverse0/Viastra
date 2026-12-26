package archive

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

var readAt = time.Date(2026, 12, 23, 18, 30, 0, 0, time.UTC)

type zipped struct {
	name    string
	content io.Reader
}

func zipOf(t *testing.T, files ...zipped) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, file := range files {
		entry, err := w.Create(file.name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(entry, file.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestExtract(t *testing.T) {
	const document = `{"format": "x"}`
	data := func(text string) zipped { return zipped{"data.json", strings.NewReader(text)} }
	good := zipOf(t, zipped{"../../evil.txt", strings.NewReader("no")}, data(document), zipped{"README.md", strings.NewReader("hi")})
	for name, upload := range map[string][]byte{
		"zip": good, "bare": []byte(document), "byte order mark": []byte("\ufeff" + document),
	} {
		if got, err := Extract(upload); err != nil || string(got) != document {
			t.Errorf("%s = %q, %v", name, got, err)
		}
	}

	broken := bytes.Replace(zipOf(t, data(strings.Repeat("ab", 500))), []byte("PK\x07\x08"), []byte("PK\x07\x09"), 1)
	manyEntries := append(bytes.Clone(good), bytes.Repeat([]byte("PK\x01\x02"), maxZipEntries)...)
	bomb := zipOf(t, zipped{"data.json", io.LimitReader(zeros{}, maxDataBytes+1)})
	if len(bomb) > 1<<20 {
		t.Fatalf("the bomb has %d bytes, want a small one", len(bomb))
	}
	for _, c := range []struct {
		name   string
		upload []byte
		want   error
	}{
		{"empty", nil, ErrInvalidFile},
		{"text", []byte("hello"), ErrInvalidFile},
		{"list", []byte("[]"), ErrInvalidFile},
		{"cut off", good[:len(good)/2], ErrInvalidFile},
		{"wrong checksum", broken, ErrInvalidFile},
		{"no data", zipOf(t, zipped{"folder/data.json", strings.NewReader(document)}), ErrInvalidFile},
		{"data twice", zipOf(t, data(document), data(document)), ErrInvalidFile},
		{"many entries", manyEntries, ErrTooLarge},
		{"bomb", bomb, ErrTooLarge},
	} {
		if data, err := Extract(c.upload); !errors.Is(err, c.want) {
			t.Errorf("%s = %d bytes, %v, want %v", c.name, len(data), err, c.want)
		}
	}
}

func TestOpenRefusesBrokenDocuments(t *testing.T) {
	document := func(rest string) string { return `{"format": "` + Format + `"` + rest + `}` }
	for _, c := range []struct {
		name, data string
		err        error
		problem    Problem
	}{
		{"other format", `{"format": "viastra-export/v2", "x": []}`, ErrUnsupportedFormat, Problem{}},
		{"longer format", `{"format": "viastra-export/v11"}`, ErrUnsupportedFormat, Problem{}},
		{"no format", `{"goals": []}`, ErrUnsupportedFormat, Problem{}},
		{"format of another type", `{"format": ["viastra-export/v1"]}`, ErrUnsupportedFormat, Problem{}},
		{"cut off", `{"format": "viastra-export/v1", "goals": [{"id": 1}, {"id"`, ErrInvalidData, Problem{Table: "goals", Row: 2, Field: "id", Code: "invalid_json"}},
		{"two documents", document("") + "{}", ErrInvalidData, Problem{Code: "invalid_json"}},
		{"deep", document(`, "notes": [` + strings.Repeat("[", 1_000_000)), ErrInvalidData, Problem{Table: "notes", Row: 1, Field: "0", Code: "invalid_json"}},
		{"table twice", document(`, "goals": [], "goals": []`), ErrInvalidData, Problem{Table: "goals", Code: "duplicate_name"}},
		{"many tables", document(manyMembers(maxMembers)), ErrInvalidData, Problem{Table: "t63", Code: "unknown_table"}},
		{"broken UTF-8", document(", \"goals\": [{\"title\": \"\xff\"}]"), ErrInvalidData, Problem{Table: "goals", Row: 1, Field: "title", Code: "invalid_json"}},
		{"many rows", document(`, "a": [` + strings.Repeat("0,", maxRows) + "0]"), ErrTooLarge, Problem{}},
	} {
		_, problems, err := Open([]byte(c.data), readAt)
		if !errors.Is(err, c.err) {
			t.Errorf("%s: error = %v, want %v", c.name, err, c.err)
		}
		if c.problem != (Problem{}) && !reflect.DeepEqual(problems, []Problem{c.problem}) {
			t.Errorf("%s: problems = %+v, want %+v", c.name, problems, c.problem)
		}
	}
}

func manyMembers(n int) string {
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, `, "t%d": 0`, i)
	}
	return b.String()
}

// A small upload must not need much more memory than the size it unpacks to. Everything
// that remembers the names in these files needs more than ten times as much.
func TestReadNeedsLittleMemory(t *testing.T) {
	const size = 16 << 20
	names := func() string {
		var b strings.Builder
		for i := 0; b.Len() < size; i++ {
			b.WriteString(`,"_` + strconv.FormatInt(int64(i), 36) + `":0`)
		}
		return b.String()
	}()
	for name, document := range map[string]string{
		"in the format":              `{"format":{` + names[1:] + `}}`,
		"in the time":                `{"format":"` + Format + `","exportedAt":{` + names[1:] + `}}`,
		"in no table":                `{"format":"` + Format + `","things":[],"other":{` + names[1:] + `}}`,
		"in a table that is no list": `{"format":"` + Format + `","things":{` + names[1:] + `}}`,
		"many tables":                `{"format":"` + Format + `"` + names + `}`,
		"many columns":               `{"format":"` + Format + `","things":[{"id":"` + testID + `"` + names + `}]}`,
		"in small rows": `{"format":"` + Format + `","things":[` +
			strings.TrimSuffix(strings.Repeat(`{"id":"`+testID+`"`+names[:strings.Index(names[maxRowBytes/2:], ",")+maxRowBytes/2]+`},`, 16), ",") + `]}`,
	} {
		upload := zipOf(t, zipped{"data.json", strings.NewReader(document)})
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		data, err := Extract(upload)
		if err != nil {
			t.Fatal(err)
		}
		in, problems, err := Open(data, readAt)
		if err == nil {
			Read(in, testTable, func(row *testRow) (testRow, error) { return *row, nil })
			problems, _ = in.Finish()
		}
		runtime.ReadMemStats(&after)
		if err == nil && len(problems) == 0 {
			t.Errorf("%s: no problem", name)
		}
		if used := after.TotalAlloc - before.TotalAlloc; used > 3*size {
			t.Errorf("%s: allocated %d MB for %d MB of JSON", name, used>>20, len(document)>>20)
		}
	}
}

type testRow struct {
	ID     pgtype.UUID        `json:"id"`
	UserID pgtype.UUID        `json:"-"`
	Name   string             `json:"name"`
	Count  int16              `json:"count"`
	Price  pgtype.Numeric     `json:"price"`
	Day    pgtype.Date        `json:"day"`
	Clock  pgtype.Time        `json:"clock"`
	At     pgtype.Timestamptz `json:"at"`
	Raw    []byte             `json:"raw"`
	Color  string             `json:"color"`
}

var testTable = Table[testRow]{
	Name: "things", Kind: "thing", Nullable: []string{"price", "clock"}, Added: map[string]string{"color": `"gray"`},
}

const testID = "019b0000-1234-7000-8000-0000000000a1"

// readRows opens a document with one table and reads it.
func readRows(t *testing.T, rows string) (*Reader, []testRow) {
	t.Helper()
	in, problems, err := Open([]byte(`{"format": "`+Format+`", "things": [`+rows+`]}`), readAt)
	if err != nil {
		t.Fatal(err, problems)
	}
	return in, Read(in, testTable, func(row *testRow) (testRow, error) { return *row, nil })
}

func TestReadRow(t *testing.T) {
	in, rows := readRows(t, `{"id": "`+testID+`", "name": "A\u00e9", "count": -3, "price": 12.50, "day": "2026-12-20",
		"clock": "07:05", "at": "2026-12-20T15:04:05.123456Z", "raw": {"b": 1.50, "a": [ ]}}`)
	if !in.OK() || len(rows) != 1 {
		t.Fatalf("problems = %+v", in.problems)
	}
	row := rows[0]
	price, _ := row.Price.MarshalJSON()
	if row.Name != "Aé" || row.Count != -3 || string(price) != "12.50" || row.Day.Time.Format(time.DateOnly) != "2026-12-20" ||
		row.Clock.Microseconds != (7*60+5)*60_000_000 || !row.At.Time.Equal(time.Date(2026, 12, 20, 15, 4, 5, 123456000, time.UTC)) ||
		string(row.Raw) != `{"b": 1.50, "a": [ ]}` {
		t.Errorf("row = %+v", row)
	}
	// The file is older than this column.
	if row.Color != "gray" {
		t.Errorf("color = %q, want the default", row.Color)
	}
}

func TestReadReportsRows(t *testing.T) {
	valid := map[string]string{
		"id": `"` + testID + `"`, "name": `"A"`, "count": "1", "price": "null", "day": `"2026-12-20"`, "clock": "null",
		"at": `"2026-12-20T15:04:05Z"`, "raw": "{}", "color": `"red"`,
	}
	row := func(column, value string) string {
		var parts []string
		for name, old := range valid {
			if name == column {
				old = value
			}
			if old != "" {
				parts = append(parts, `"`+name+`": `+old)
			}
		}
		if _, known := valid[column]; !known {
			parts = append(parts, `"`+column+`": `+value)
		}
		return "{" + strings.Join(parts, ", ") + "}"
	}
	for _, c := range []struct{ column, value, code string }{
		{"name", "", "missing_column"},
		{"name", "null", "null_value"},
		{"day", "null", "null_value"},
		{"name", "5", "invalid_value"},
		{"count", "40000", "invalid_value"},
		{"count", "1.5", "invalid_value"},
		{"owner", `"me"`, "unknown_column"},
		{"id", `"019b0000123470008000000000000001"`, "invalid_value"},
		{"day", `"infinity"`, "invalid_value"},
		{"day", `"2026-02-30"`, "invalid_value"},
		{"day", `"0000-01-01"`, "invalid_value"},
		{"day", `"99999-01-01"`, "invalid_value"},
		{"at", `"infinity"`, "invalid_value"},
		{"at", `"1999-12-31T00:00:00Z"`, "invalid_value"},
		{"at", `"2027-01-01T00:00:00Z"`, "invalid_value"},
		{"clock", `"24:00"`, "invalid_value"},
		{"clock", `"10:00:01"`, "invalid_value"},
		{"price", "1e999999999", "invalid_value"},
		{"price", "-1", "invalid_value"},
		{"price", `"NaN"`, "invalid_value"},
		{"price", strings.Repeat("9", 1000), "invalid_value"},
	} {
		in, _ := readRows(t, row("color", `"red"`)+","+strings.ReplaceAll(row(c.column, c.value), "a1", "a2"))
		id := strings.ReplaceAll(testID, "a1", "a2")
		if c.column == "id" {
			id = ""
		}
		want := []Problem{{Table: "things", Row: 2, ID: id, Field: c.column, Code: c.code}}
		if !reflect.DeepEqual(in.problems, want) {
			t.Errorf("%s %.40s: problems = %+v, want %+v", c.column, c.value, in.problems, want)
		}
	}

	for rows, want := range map[string]Problem{
		strings.TrimSuffix(row("color", `"red"`), "}") + `, "name": "B"}`: {Table: "things", Row: 1, ID: testID, Field: "name", Code: "duplicate_name"},
		row("raw", `{"a": 1, "a": 2}`):                                    {Table: "things", Row: 1, ID: testID, Field: "raw", Code: "duplicate_name"},
		"5":                                                               {Table: "things", Row: 1, Code: "invalid_row"},
		row("color", `"red"`) + "," + row("color", `"red"`):   {Table: "things", Row: 2, ID: testID, Field: "id", Code: "duplicate_id"},
		row("name", `"`+strings.Repeat("a", maxRowBytes)+`"`): {Table: "things", Row: 1, Code: "row_too_large"},
	} {
		if in, _ := readRows(t, rows); !reflect.DeepEqual(in.problems, []Problem{want}) {
			t.Errorf("%.40s: problems = %+v, want %+v", rows, in.problems, want)
		}
	}

	in, _ := readRows(t, strings.TrimSuffix(strings.Repeat("5,", maxProblems+1), ","))
	if problems, more := in.Finish(); len(problems) != maxProblems || !more {
		t.Errorf("problems = %d, more = %v, want %d and more", len(problems), more, maxProblems)
	}
}

func TestCountLinks(t *testing.T) {
	in, _ := readRows(t, "")
	for _, c := range []struct {
		links   int
		refused bool
	}{{maxLinks - 1, false}, {1, false}, {1, true}, {200, false}} {
		if err := in.CountLinks(c.links); (err != nil) != c.refused {
			t.Errorf("%d more links: %v, want refused = %v", c.links, err, c.refused)
		}
	}
}

func TestReadReportsTables(t *testing.T) {
	in, _, err := Open([]byte(`{"format": "`+Format+`", "exportedAt": 1, "things": {}, "rewards": []}`), readAt)
	if err != nil {
		t.Fatal(err)
	}
	check := func(row *testRow) (testRow, error) { return *row, nil }
	Read(in, testTable, check)
	Read(in, Table[testRow]{Name: "old"}, check)
	Read(in, Table[testRow]{Name: "young", Optional: true}, check)
	problems, _ := in.Finish()
	want := []Problem{
		{Table: "things", Code: "invalid_table"}, {Table: "old", Code: "missing_table"}, {Table: "rewards", Code: "unknown_table"},
	}
	if !reflect.DeepEqual(problems, want) {
		t.Errorf("problems = %+v, want %+v", problems, want)
	}
}

func TestNewIDs(t *testing.T) {
	first, _ := readRows(t, "")
	second, _ := readRows(t, "")
	seen := map[string]bool{}
	for i := range 1000 {
		var id pgtype.UUID
		if err := id.Scan(fmt.Sprintf("019b0000-1234-7000-8000-%012x", i)); err != nil {
			t.Fatal(err)
		}
		a, b := first.ID(id), second.ID(id)
		if a == b || a == id || seen[a.String()] {
			t.Fatalf("%s became %s and %s", id, a, b)
		}
		seen[a.String()] = true
		// The time, the version and the variant stay.
		if !bytes.Equal(a.Bytes[:8], id.Bytes[:8]) || a.Bytes[8]&0xc0 != 0x80 {
			t.Fatalf("%s became %s", id, a)
		}
	}
	if first.ID(pgtype.UUID{}).Valid {
		t.Error("null became an ID")
	}
}

func TestReadStopsWithItsContext(t *testing.T) {
	type item struct {
		N int `json:"n"`
	}
	in, _, err := Open([]byte(`{"format":"`+Format+`","items":[{"n":1},{"n":2},{"n":3},{"n":4}]}`), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	in.StopWith(ctx)
	rows := Read(in, Table[item]{Name: "items"}, func(row *item) (int, error) {
		if row.N == 2 {
			cancel()
		}
		return row.N, nil
	})
	if len(rows) != 2 {
		t.Errorf("rows = %v, want none after the context ended", rows)
	}
}
