package wikilink_test

import (
	"strings"
	"testing"

	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
)

// Search and previews read links with strip_link_markers, a database function. It
// has to agree with this package on what a link is, except inside code.
func TestStripLinkMarkers(t *testing.T) {
	db := dbtest.New(t)
	const id = "01900000-0000-7000-8000-0000000000a1"
	const link = "[[goal:" + id
	for _, tc := range []struct{ text, want string }{
		{"a " + link + "|lari]] b", "a lari b"},
		{"a " + link + "]] b", "a  b"},
		{"a " + link + "|]] b", "a  b"},
		{link + `\|lari]]`, "lari"},
		{link + `\]]`, link + `\]]`},
		{link + "|a|b]]", "a|b"},
		{"[[vision_item:0190ABCD-00EF-7ABC-8DEF-0000000000A1|Lari]]", "Lari"},
		{"a [[vision_item:0190ABCD-00EF-7ABC-8DEF-0000000000A1]]b", "a b"},
		{link + "|satu]]" + link + "]]" + link + "|dua]]", "satudua"},
		{"[" + link + "|x]]]", "[x]"},
		{"[[" + link + "|x]]]]", "[[x]]"},
		// The first link is never closed, so only the second one is a link.
		{"[[goal:01900000-0000-7000-8000-0000000000b2|x " + link + "|y]]", "[[goal:01900000-0000-7000-8000-0000000000b2|x y"},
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
	} {
		var got string
		if err := db.QueryRow(t.Context(), "SELECT strip_link_markers($1)", tc.text).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != tc.want {
			t.Errorf("strip_link_markers(%q) = %q, want %q", tc.text, got, tc.want)
		}
		links := 0
		for found := range wikilink.All(tc.text) {
			links++
			if strings.Contains(got, found.ID.String()) {
				t.Errorf("strip_link_markers(%q) kept the ID of a link: %q", tc.text, got)
			}
		}
		if links == 0 && got != tc.text {
			t.Errorf("strip_link_markers(%q) changed a text without links to %q", tc.text, got)
		}
		if links > 0 && got == tc.text {
			t.Errorf("strip_link_markers(%q) left %d links", tc.text, links)
		}
	}
}
