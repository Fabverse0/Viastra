package search_test

import (
	"slices"
	"testing"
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
