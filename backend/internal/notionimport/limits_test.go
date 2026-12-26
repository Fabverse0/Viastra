package notionimport

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// The inputs stay small, so that a mistake shows without filling the memory.
func allocated(work func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	work()
	runtime.ReadMemStats(&after)
	return after.TotalAlloc - before.TotalAlloc
}

func TestSmallPagesStaySmall(t *testing.T) {
	db := &database{name: "D", columns: map[string]bool{"a": true}}
	for name, text := range map[string]string{
		"the same property again and again": "# R\n\n" + strings.Repeat("a:\n", 1000),
		"a value of many lines":             "# R\n\na: x\n" + strings.Repeat("x\n", 16_000),
	} {
		if got := allocated(func() { frontmatter("k", "D", parsePage(text, "R", db).properties) }); got > 20<<20 {
			t.Errorf("%s: %d MB for a page of %d KB", name, got>>20, len(text)>>10)
		}
	}
	text := strings.Repeat(" ", 4000) + "<aside>" + strings.Repeat("\n", 4000) + "</aside>"
	if got := len(convertBlocks(text)); got > 40*len(text) {
		t.Errorf("an indented callout of %d KB became %d KB", len(text)>>10, got>>10)
	}
}

// A line is looked through once, not once for every colon in it.
func TestLineWithManyColons(t *testing.T) {
	// A small map would compare the lengths and never read a name.
	db := &database{name: "D", columns: map[string]bool{}}
	for i := range 20 {
		db.columns[fmt.Sprint("c", i)] = true
	}
	start := time.Now()
	parsePage("# R\n\n"+strings.Repeat(": ", 1<<19), "R", db)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("a line of 1 MB took %v", took)
	}
}

func TestTitlesOfTablesAreBounded(t *testing.T) {
	db := &database{columns: map[string]bool{}, titles: map[string]bool{}}
	room := 100
	db.readTable([]byte("Name\n"+strings.Repeat("x", 1<<20)+"\n"), &room)
	var rows bytes.Buffer
	rows.WriteString("Name\n")
	for i := range 1000 {
		fmt.Fprintln(&rows, i)
	}
	db.readTable(rows.Bytes(), &room)
	if len(db.titles)+len(db.columns) > 100 {
		t.Errorf("%d titles and %d columns are kept", len(db.titles), len(db.columns))
	}
	for title := range db.titles {
		if len([]rune(title)) > maxTitleRunes {
			t.Errorf("a title of %d bytes is kept", len(title))
		}
	}
}

func TestZipsInsideShareOneFile(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	t.Setenv("TMP", os.Getenv("TMPDIR"))
	t.Setenv("TEMP", os.Getenv("TMPDIR"))
	var parts []entry
	for i := range 30 {
		page := zipOf(t, entry{fmt.Sprintf("P%d %032x.md", i, i), "x"})
		parts = append(parts, entry{fmt.Sprintf("%d.zip", i), string(page)})
	}
	file := zipOf(t, parts...)
	src, err := openSource(bytes.NewReader(file), int64(len(file)), defaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	defer src.close()
	if open, _ := filepath.Glob(filepath.Join(os.TempDir(), "viastra-notion-*")); len(open) != 1 {
		t.Errorf("%d temporary files for 30 zips", len(open))
	}
	for i, page := range src.entries {
		content, _, err := src.read(page, 10)
		if err != nil || string(content) != "x" {
			t.Fatalf("page %d = %q %v", i, content, err)
		}
	}
	if len(src.entries) != 30 {
		t.Errorf("%d pages", len(src.entries))
	}
}

// The directory of a stored zip can be read in the zip around it as well.
func TestEntriesInAStoredZipCountOnce(t *testing.T) {
	var pages []entry
	for i := range 30 {
		pages = append(pages, entry{fmt.Sprintf("P %032x.md", i), "x"})
	}
	file := zipOf(t, entry{"Export-Part-1.zip", string(zipOf(t, pages...))})
	limits := defaultLimits
	limits.entries = 50
	src, err := openSource(bytes.NewReader(file), int64(len(file)), limits)
	if err != nil {
		t.Fatalf("31 entries with a limit of 50: %v", err)
	}
	src.close()
}
