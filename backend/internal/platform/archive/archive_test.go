package archive

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestFileName(t *testing.T) {
	for title, want := range map[string]string{
		"Lari 500 km":              "Lari 500 km",
		"Belajar C#":               "Belajar C-",
		"../../etc/hosts":          "-..-etc-hosts",
		`a\b:c*d?e"f<g>h|i`:        "a-b-c-d-e-f-g-h-i",
		"..":                       "untitled",
		" . ":                      "untitled",
		"\u200b":                   "untitled",
		".hidden":                  "hidden",
		"The end...":               "The end",
		"two\u00a0\u2003 spaces\t": "two spaces",
		"evil\u202etxt.exe":        "eviltxt.exe",
		"cafe\u0301":               "caf\u00e9",
		"CON":                      "_CON",
		"nul.txt":                  "_nul.txt",
		"Aux .old":                 "_Aux .old",
		"com1":                     "_com1",
		"COM\u00b2":                "_COM\u00b2",
		"conin$":                   "_conin$",
		"COM10":                    "COM10",
		"Console":                  "Console",
		"LPT":                      "LPT",
	} {
		if got := fileName(title); got != want {
			t.Errorf("fileName(%q) = %q, want %q", title, got, want)
		}
	}
	for _, title := range []string{strings.Repeat("a", 200), strings.Repeat("\u6f22", 200), strings.Repeat("x", 119) + ". y", strings.Repeat("\U0001f600", 200)} {
		got := fileName(title)
		if len(got) > maxNameBytes || len(got) < maxNameBytes-4 || !utf8.ValidString(got) || strings.HasSuffix(got, ".") {
			t.Errorf("fileName(%.20q...) = %q with %d bytes", title, got, len(got))
		}
	}
}

func TestPathGivesEveryRowItsOwnFile(t *testing.T) {
	id := pgtype.UUID{Bytes: [16]byte{12: 0xab, 13: 0xcd, 14: 0xef, 15: 0x01}, Valid: true}
	a := &Archive{paths: map[string]bool{}}
	for _, step := range []struct{ folder, title, want string }{
		{"notes", "Idea", "notes/Idea"},
		{"goals", "Idea", "goals/Idea"},
		{"notes", "IDEA", "notes/IDEA (abcdef01)"},
		{"notes", "idea.", "notes/idea (abcdef01 2)"},
		{"notes", "Idea (abcdef01)", "notes/Idea (abcdef01) (abcdef01)"},
		{"notes", "\u00c9t\u00e9", "notes/\u00c9t\u00e9"},
		{"notes", "e\u0301te\u0301", "notes/\u00e9t\u00e9 (abcdef01)"},
	} {
		if got := a.Path(step.folder, step.title, id); got != step.want {
			t.Errorf("Path(%q, %q) = %q, want %q", step.folder, step.title, got, step.want)
		}
	}
}

func TestFrontmatter(t *testing.T) {
	var front Frontmatter
	front.SetAll([]byte(`{"n": 1.50, "on": "a\nb", "tags": ["x", {"y": null}], "a: b": "\u0085", "": true}`))
	front.Set("n", "ignored")
	front.Set("at", pgtype.Timestamptz{Time: time.Date(2026, 1, 2, 3, 4, 5, 6000, time.FixedZone("", 7*3600)), Valid: true})
	empty := ""
	front.SetOptional("empty", &empty)
	front.SetOptional("null", nil)
	got, err := front.Bytes()
	want := "---\n\"n\": 1.50\n\"on\": \"a\\nb\"\ntags: [\"x\",{\"y\":null}]\n\"a: b\": \"\\u0085\"\n\"\": true\nat: \"2026-01-01T20:04:05.000006Z\"\n---\n"
	if err != nil || string(got) != want {
		t.Errorf("got %q, %v\nwant %q", got, err, want)
	}

	front.SetAll([]byte(`{"broken"`))
	if _, err := front.Bytes(); err == nil {
		t.Error("broken JSON gave no error")
	}
}

func TestTextClosesAnOpenCodeBlock(t *testing.T) {
	for markdown, want := range map[string]string{
		"plain\r\ntext\rend\n\n":    "plain\ntext\nend\n",
		"```go\ncode\n```":          "```go\ncode\n```\n",
		"```go\ncode":               "```go\ncode\n```\n",
		"````\n```\ncode":           "````\n```\ncode\n````\n",
		"~~~\n```\ncode":            "~~~\n```\ncode\n~~~\n",
		"```\ncode\n``` not closed": "```\ncode\n``` not closed\n```\n",
		"```inline``` code":         "```inline``` code\n",
		"    ```\nindented":         "    ```\nindented\n",
	} {
		if got := Text(markdown); got != want {
			t.Errorf("Text(%q) = %q, want %q", markdown, got, want)
		}
	}
	if got, want := Indented("a\n\n- b"), "  a\n\n  - b\n"; got != want {
		t.Errorf("Indented = %q, want %q", got, want)
	}
}

func TestPages(t *testing.T) {
	const total = 2*PageSize + 1
	fetch := func(last int) ([]int, error) {
		var page []int
		for n := last + 1; n <= total && len(page) < PageSize; n++ {
			page = append(page, n)
		}
		return page, nil
	}
	want := 1
	for n, err := range Pages(fetch) {
		if err != nil || n != want {
			t.Fatalf("row = %d, %v, want %d", n, err, want)
		}
		want++
	}
	if want != total+1 {
		t.Errorf("read %d rows, want %d", want-1, total)
	}

	broken := errors.New("broken")
	for _, err := range Pages(func(last int) ([]int, error) {
		if last > 0 {
			return nil, broken
		}
		return fetch(last)
	}) {
		if err != nil && !errors.Is(err, broken) {
			t.Errorf("err = %v", err)
		}
		want--
	}
	if want != total+1-PageSize-1 {
		t.Error("the error did not come once, right after the first page")
	}
}

func TestRowNeedsATable(t *testing.T) {
	a, err := New(time.Now(), time.UTC)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = a.Close() }()
	if err := a.Row(1); err == nil {
		t.Error("a row without a table was accepted")
	}
}
