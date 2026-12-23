package fulltext

import (
	"strings"
	"testing"
)

func TestPrefixLast(t *testing.T) {
	for query, want := range map[string]string{
		"":                                "",
		"'go'":                            "'go':*",
		"'belajar' & 'go'":                "'belajar' & 'go':*",
		"'a' | 'b'":                       "'a' | 'b':*",
		"'a' & !'b'":                      "'a' & !'b':*",
		"'ke' & 'a-b' <-> 'a' <-> 'b'":    "'ke' & 'a-b':* <-> 'a':* <-> 'b':*",
		"'a' <-> 'b' & 'c'":               "'a' <-> 'b' & 'c':*",
		"'a' & !( 'b' <-> 'c' )":          "'a' & !( 'b' <-> 'c' )",
		`'x.id/it''s' <-> 'x.id' & '/\\'`: `'x.id/it''s' <-> 'x.id' & '/\\':*`,
	} {
		if got := prefixLast(query, false); got != want {
			t.Errorf("prefixLast(%s) = %s, want %s", query, got, want)
		}
	}
}

func TestPrefixLastOfPhrase(t *testing.T) {
	if got, want := prefixLast("'a' & 'b' <-> 'c'", true), "'a' & 'b' <-> 'c':*"; got != want {
		t.Errorf("prefixLast = %s, want %s", got, want)
	}
}

func TestSnippet(t *testing.T) {
	long := strings.Repeat("kata ", 100)
	for name, tt := range map[string]struct{ headline, want string }{
		"empty":     {"", ""},
		"one line":  {" satu\n\n\tdua  \x02tiga\x07 ", "satu dua tiga"},
		"less than": {"a \x03 b \x03i>\x02c", "a < b <i>c"},
		// What separates the words around a label leaves no trace.
		"separators":       {"satu \x04 dua\x04tiga \x04\x02empat\x04", "satu duatiga empat"},
		"no match":         {long, strings.TrimSpace(long[:200])},
		"match at the end": {strings.Repeat("é", 300) + " \x02akhir", strings.Repeat("é", 194) + " akhir"},
		"match in between": {strings.Repeat("a", 300) + "\x02b" + strings.Repeat("c", 300), strings.Repeat("a", 50) + "b" + strings.Repeat("c", 149)},
	} {
		if got := Snippet(tt.headline); got != tt.want {
			t.Errorf("%s: snippet = %q, want %q", name, got, tt.want)
		}
	}
}
