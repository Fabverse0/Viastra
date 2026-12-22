package search_test

import "testing"

// A match shows the label of a link and not its ID.
func TestSnippetsWithoutLinkIDs(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	const id = "0190ABCD-00EF-7ABC-8DEF-0000000000A1"
	const text = "Awal [[goal:" + id + "|lari <5 km>]] | [[task:" + id + `\|sepatu]] [[vision_item:` + id + "]]dan kebugaran [[Judul|teks]] [[goal:salah|x]]"
	const want = "Awal lari <5 km> | sepatu dan kebugaran [[Judul|teks]] [[goal:salah|x]]"
	p.addNote(t, "Catatan", text)
	p.addLog(t, "2027-01-05", text, "")
	p.addReview(t, "weekly", "2027-01-04", text, "")
	for _, word := range []string{"kebugaran", "sepatu"} {
		found := p.find(t, word)
		if len(found.Results) != 3 {
			t.Fatalf("results for %q = %+v", word, found)
		}
		for _, result := range found.Results {
			if result.Snippet != want {
				t.Errorf("snippet of the %s = %q, want %q", result.Type, result.Snippet, want)
			}
		}
	}
}
