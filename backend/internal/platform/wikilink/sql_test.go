package wikilink

import (
	"math/rand/v2"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
)

// Search and previews read links with strip_link_markers, a database function. It
// has to agree with this package on what a link is, except inside code and after a
// backslash. It puts this separator where the markers of a link were.
const separator = "\x04"

func TestStripLinkMarkers(t *testing.T) {
	const id = "01900000-0000-7000-8000-0000000000a1"
	const link = "[[goal:" + id
	long := strings.Repeat("a", maxTypeBytes)
	// "~" stands for the separator.
	cases := []struct{ text, want string }{
		{"a " + link + "|lari]] b", "a ~lari~ b"},
		{"a " + link + "]] b", "a ~ b"},
		{link + "]] b [[task:" + id + "]] c " + link + "]]", "~ b ~ c ~"},
		{"a " + link + "|]] b", "a ~~ b"},
		{link + `\|lari]]`, "~lari~"},
		{link + `\]]`, link + `\]]`},
		{link + "|a|b]]", "~a|b~"},
		{"[[vision_item:0190ABCD-00EF-7ABC-8DEF-0000000000A1|Lari]]", "~Lari~"},
		{"a [[vision_item:0190ABCD-00EF-7ABC-8DEF-0000000000A1]]b", "a ~b"},
		{link + "|satu]]" + link + "]]" + link + "|dua]]", "~satu~~~dua~"},
		{"[" + link + "|x]]]", "[~x~]"},
		{"[[" + link + "|x]]]]", "[[~x~]]"},
		// The first link is never closed, so only the second one is a link.
		{"[[goal:01900000-0000-7000-8000-0000000000b2|x " + link + "|y]]", "[[goal:01900000-0000-7000-8000-0000000000b2|x ~y~"},
		// Replacing the inner link must not turn the rest into another one.
		{link + "[[note:" + id + "|]]]]", link + "~~]]"},
		{"[[" + long + ":" + id + "|x]]", "~x~"},
		{"[[" + long + "a:" + id + "|x]]", "[[~" + long + "a:" + id + "|x]]"},
		{"[[" + long + "a:" + id + "]]", "[[~" + long + "a:" + id + "]]"},
		{link + "|x\ny]]", link + "|x\ny]]"},
		{link + "|x\r\ny]]", link + "|x\r\ny]]"},
		{link + "|x [y]]]", link + "|x [y]]]"},
		{link + "|x", link + "|x"},
		{link + "]", link + "]"},
		{"[[goal:0190|x]]", "[[goal:0190|x]]"},
		{"[[goal:" + id + "0]]", "[[goal:" + id + "0]]"},
		{"[[goal2:" + id + "]]", "[[goal2:" + id + "]]"},
		{"[[Goal:" + id + "]]", "[[Goal:" + id + "]]"},
		{"[[:" + id + "]]", "[[:" + id + "]]"},
		{"[[Judul|teks]]", "[[Judul|teks]]"},
		{"", ""},
	}
	texts := make([]string, len(cases))
	for i, tc := range cases {
		texts[i] = tc.text
	}
	for i, got := range strip(t, texts) {
		if got = strings.ReplaceAll(got, separator, "~"); got != cases[i].want {
			t.Errorf("strip_link_markers(%q) = %q, want %q", texts[i], got, cases[i].want)
		}
	}
}

// Texts made of pieces of links must be read the same way by the database and by
// scan. There is no code and no backslash before a bracket in them.
func TestStripLinkMarkersAgreesWithScan(t *testing.T) {
	const id = "01900000-0000-7000-8000-0000000000a1"
	const upper = "0190ABCD-00EF-7ABC-8DEF-0000000000A1"
	long := strings.Repeat("a", maxTypeBytes)
	pieces := []string{
		"[[", "[[", "[[", "]]", "]]", "]]", "[", "]", "|", "|", `\|`, `\]`, ":", ":",
		"goal", "note", "vision_item", "_", "Goal", "2", long, long + "a",
		id, id, upper, "0190", " ", " ", "\n", "\r\n", "lari", "<", ">", "/", ".", "&", ";",
		"[[goal:" + id + "|", "[[task:" + upper + "]]", "[[note:" + id + "|lari]]", "[[" + long + "a:" + id,
	}
	random := rand.New(rand.NewPCG(1, 2)) //nolint:gosec // The same texts on every run.
	texts := make([]string, 5000)
	for i := range texts {
		var text strings.Builder
		for range 1 + random.IntN(14) {
			text.WriteString(pieces[random.IntN(len(pieces))])
		}
		texts[i] = text.String()
	}

	// A type that is too long for a link gets a separator in front, which keeps the
	// database's pattern from matching it.
	tooLong := regexp.MustCompile(`\[\[([a-z_]{33})`)
	// Where two separators meet, only that there is one matters.
	separators := regexp.MustCompile(separator + "+")
	links := 0
	for i, got := range strip(t, texts) {
		var want strings.Builder
		done := 0
		keep := func(until int) {
			want.WriteString(tooLong.ReplaceAllString(texts[i][done:until], "[["+separator+"$1"))
		}
		scan(texts[i], func(m match) bool {
			links++
			keep(m.start)
			want.WriteString(separator + m.Label + separator)
			done = m.end
			return true
		})
		keep(len(texts[i]))
		expected := separators.ReplaceAllString(want.String(), separator)
		if separators.ReplaceAllString(got, separator) != expected {
			t.Fatalf("strip_link_markers(%q) = %q, scan expects %q", texts[i], got, expected)
		}
	}
	// The texts must hold enough links to tell anything.
	if links < 1000 {
		t.Fatalf("only %d links in the texts", links)
	}
}

func strip(t *testing.T, texts []string) []string {
	t.Helper()
	rows, err := dbtest.New(t).Query(t.Context(),
		"SELECT strip_link_markers(text) FROM unnest($1::text[]) WITH ORDINALITY AS t(text, n) ORDER BY n", texts)
	if err != nil {
		t.Fatal(err)
	}
	stripped, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(stripped) != len(texts) {
		t.Fatalf("stripped %d of %d texts: %v", len(stripped), len(texts), err)
	}
	return stripped
}
