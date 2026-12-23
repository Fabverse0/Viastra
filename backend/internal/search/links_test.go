package search_test

import (
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/Fabverse0/viastra/backend/internal/search"
)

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

// Only the label of a link is searched, not the type and ID that mark it.
func TestLinkMarkersAreNotSearched(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	const id = "0190ABCD-00EF-7ABC-8DEF-0000000000A1"
	const text = "ingin [[goal:" + id + "|lari pagi]] setelah [[milestone:" + id + "]] subuh\n" +
		"| [[task:" + id + `\|sepatu baru]] |` + "\n" +
		"```\n[[review:" + id + "|catatan lama]]\n```"
	p.addNote(t, "Catatan", text)
	p.addLog(t, "2027-01-05", text, "")
	p.addLog(t, "2027-01-06", "", text)
	p.addReview(t, "weekly", "2027-01-04", text, "")
	p.addReview(t, "weekly", "2027-01-11", "", "[[goal:"+id+"|lari pagi]] [[wishlist_item:"+id+"|sepatu]]")

	count := func(query string, want int) {
		t.Helper()
		if found := p.find(t, query); len(found.Results) != want {
			t.Errorf("%d results for %q, want %d: %+v", len(found.Results), query, want, found.Results)
		}
	}
	// The types, and pieces of the ID in any letter case.
	for _, marker := range []string{"goal", "milestone", "task", "review", "wishlist_item", "0190abcd", "00EF", "0000000000a1", id} {
		count(marker, 0)
	}
	count("lari pagi", 5)
	count("sepatu", 5)
	count("catatan lama", 4)
	// A phrase may cross a link, with or without a label.
	count(`"ingin lari pagi setelah subuh"`, 4)
}

// Text that is not a link stays searchable, and so does a type word in a label.
func TestTextAroundLinksIsSearched(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	const id = "01900000-0000-7000-8000-0000000000a1"
	p.addNote(t, "Label", "[[task:"+id+"|goal tahunan]]")
	p.addNote(t, "Judul biasa", "[[goal tahunan]]")
	p.addNote(t, "ID rusak", "[[goal:0190|x]]")
	p.addNote(t, "Tanpa penutup", "[[goal:"+id+"|x")
	p.addNote(t, "Kurung di label", "[[goal:"+id+"|x [y]]]")
	want := []string{"ID rusak", "Judul biasa", "Kurung di label", "Label", "Tanpa penutup"}
	if got := titles(p.find(t, "goal")); !slices.Equal(slices.Sorted(slices.Values(got)), want) {
		t.Fatalf("results for goal = %q, want %q", got, want)
	}
}

// wantNoControls checks that the separators around a label stay in the database.
func wantNoControls(t *testing.T, found page) {
	t.Helper()
	for _, result := range found.Results {
		if strings.IndexFunc(result.Snippet, unicode.IsControl) >= 0 {
			t.Errorf("snippet holds a control character: %q", result.Snippet)
		}
	}
}

// A label must stay a word when its link is gone. Without a separator, what stands
// around it can turn it into part of a path, a host, a tag or an entity.
func TestLabelsStayWords(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	const id = "01900000-0000-7000-8000-0000000000a1"
	label := func(text string) string { return "[[goal:" + id + "|" + text + "]]" }
	for _, tc := range []struct {
		body, snippet string
		words         []string
	}{
		{label("Lari") + "/" + label("Baca"), "Lari/Baca", []string{"lari", "baca"}},
		{"5km/" + label("Lari"), "5km/Lari", []string{"lari", "5km"}},
		{label("Lari") + "." + label("Baca"), "Lari.Baca", []string{"baca", "lari"}},
		{"<" + label("Lari") + ">", "<Lari>", []string{"lari"}},
		{
			"tidur <" + label("Target") + " lalu olahraga pagi > 30 menit",
			"tidur <Target lalu olahraga pagi > 30 menit",
			[]string{"target", "olahraga"},
		},
		{label("lari") + "pagi", "laripagi", []string{"lari", "pagi"}},
		{"&[[goal:" + id + "]]baca;", "&baca;", []string{"baca"}},
		{"ingin [[goal:" + id + "]] subuh", "ingin subuh", []string{`"ingin subuh"`}},
	} {
		note := p.addNote(t, "Catatan", tc.body)
		for _, word := range tc.words {
			found := p.find(t, word)
			wantNoControls(t, found)
			i := slices.IndexFunc(found.Results, func(r search.Result) bool { return r.ID == note })
			if i < 0 {
				t.Errorf("%q is not found in %q", word, tc.body)
			} else if found.Results[i].Snippet != tc.snippet {
				t.Errorf("snippet of %q = %q, want %q", tc.body, found.Results[i].Snippet, tc.snippet)
			}
		}
		p.exec(t, "DELETE FROM notes WHERE id = $1", note)
	}
}

// The two texts of a log or a review must not run into each other.
func TestBothTextsStayApart(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	p.addLog(t, "2027-01-05", "embun", "rumah")
	p.addReview(t, "weekly", "2027-01-04", "sawah", "gunung")
	for _, word := range []string{"embun", "rumah", "sawah", "gunung"} {
		if found := p.find(t, word); len(found.Results) != 1 {
			t.Errorf("results for %q = %+v", word, found.Results)
		}
	}
}

// A title is plain text and is shown as it was typed, so all of it is searched.
func TestTitlesAreSearchedAsTyped(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	const title = "[[goal:01900000-0000-7000-8000-0000000000a1|rencana]]"
	p.addNote(t, title, "")
	for _, word := range []string{"goal", "rencana", "01900000"} {
		if got := titles(p.find(t, word)); !slices.Equal(got, []string{title}) {
			t.Errorf("results for %q = %q", word, got)
		}
	}
}
