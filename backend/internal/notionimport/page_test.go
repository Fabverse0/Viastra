package notionimport

import (
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
)

const (
	idA = "152bb52ee2b580179846fd78b2b60ea9"
	idB = "25592a85546546a48b02dfa4fb545e1d"
)

func TestSplitName(t *testing.T) {
	for _, tt := range []struct{ name, title, key string }{
		{"Journal " + idA + ".md", "Journal", idA},
		{idA + ".md", "", idA},
		{"@December 1, 2024 " + idA + ".md", "@December 1, 2024", idA},
		{"Journal.md", "Journal", ""},
		{"Journal " + strings.ToUpper(idA) + ".md", "Journal", idA},
		{"Journal x" + idA + ".md", "Journal x" + idA, ""},
	} {
		if title, key := splitName(tt.name); title != tt.title || key != tt.key {
			t.Errorf("splitName(%q) = %q %q, want %q %q", tt.name, title, key, tt.title, tt.key)
		}
	}
}

func TestParsePage(t *testing.T) {
	habits := &database{name: "Habits", columns: map[string]bool{"Date": true, "Ran today": true, "Notes": true, "Ratio: a": true}}
	long := strings.Repeat("á", 250)
	for _, tt := range []struct {
		name, text string
		db         *database
		title      string
		body       string
		props      []property
	}{
		{"page", "# Journal\n\n# October\n\nText\n", nil, "Journal", "# October\n\nText", nil},
		{"no property outside a database", "# A\n\nDate: today\n", nil, "A", "Date: today", nil},
		{"row", "# Row\n\nDate: December 4, 2024\nRan today: No\n\nText: x\n", habits, "Row", "Text: x",
			[]property{{"Date", "December 4, 2024"}, {"Ran today", "No"}}},
		{"value on more lines", "# Row\n\nNotes: one\ntwo: three\nRan today: Yes", habits, "Row", "",
			[]property{{"Notes", "one\ntwo: three"}, {"Ran today", "Yes"}}},
		{"colon in a name", "# Row\n\nRatio: a: 1:2\nNotes:\n", habits, "Row", "", []property{{"Ratio: a", "1:2"}, {"Notes", ""}}},
		{"text of a row that looks alike", "# Row\n\nWhy: because\nDate: x\n", habits, "Row", "Why: because\nDate: x", nil},
		{"Windows line ends and a byte order mark", "\ufeff# A\r\n\r\nx\r\ny", nil, "A", "x\ny", nil},
		{"without a title", "Text", nil, "From the name", "Text", nil},
		{"empty title", "# \n\nText", nil, "From the name", "Text", nil},
		{"control characters", "# A\x00\tB\u2028C\n\nx\x00y", nil, "A B C", "xy", nil},
		{"long title", "# " + long + "\n\nx", nil, strings.Repeat("á", 199) + "…", "# " + long + "\n\nx", nil},
		{"empty", "# Home views", nil, "Home views", "", nil},
	} {
		p := parsePage(tt.text, "From the name", tt.db)
		if p.title != tt.title || p.body != tt.body || len(p.properties) != len(tt.props) {
			t.Errorf("%s: %q %q %q", tt.name, p.title, p.body, p.properties)
			continue
		}
		for i, want := range tt.props {
			if p.properties[i] != want {
				t.Errorf("%s: property %q, want %q", tt.name, p.properties[i], want)
			}
		}
	}
}

func testConverter(locale string) *converter {
	id := pgtype.UUID{Valid: true}
	_ = id.Scan("01900000-0000-7000-8000-0000000000a1")
	return &converter{locale: locale, dir: "Export/Home " + idA, resolve: func(key string) (pgtype.UUID, bool) { return id, key == idB }}
}

func TestConvert(t *testing.T) {
	const note = "[[note:01900000-0000-7000-8000-0000000000a1"
	for _, tt := range []struct{ name, text, want string }{
		{"page", "[Example sub page](Getting%20Started%20" + idA + "/Example%20sub%20page%20" + idB + ".md)", note + "|Example sub page]]"},
		{"folder without an id", "[Sub](Home/Sub%20" + idB + ".md#part)", note + "|Sub]]"},
		{"brackets and bars", `[a \[b\] | c](x%20` + idB + ".md)", note + "|a (b) - c]]"},
		{"table", "| [a](x%20" + idB + ".md) |", "| " + note + `\|a]] |`},
		{"no text", "[](x%20" + idB + ".md)", note + "]]"},
		{"address of the page at Notion", "[x](https://www.notion.so/me/Title-" + idB + "?pvs=4)", note + "|x]]"},
		{"other page at Notion", "[x](https://www.notion.so/Title-" + idA + ")", "[x](https://www.notion.so/Title-" + idA + ")"},
		{"page that is not in the file", "see [Gone](Gone%20" + idA + ".md).", "see Gone."},
		{"colon and percent in the title", "[Q: 5% x](Q:%205%%20x%20" + idB + ".md)", note + "|Q: 5% x]]"},
		{"address without a type", "[Sub](/Sub-" + idB + "?pvs=4) [Gone](/" + idA + ")", note + "|Sub]] Gone"},
		{"database", "[My tasks](Home/My%20tasks%20" + idA + ".csv)", "My tasks (database Notion)"},
		{"image", "![felis-catus.jpg](Home/felis-catus.jpg)", "(gambar `felis-catus.jpg` tidak ikut diimpor)"},
		{"image without a name", "![](a/%D0%BA%D0%BE%D1%82.png)", "(gambar `кот.png` tidak ikut diimpor)"},
		{"file", "[Laporan.pdf](Home/Lap%60oran.pdf)", "(berkas `Laporan.pdf` tidak ikut diimpor)"},
		{"signed file", "![x](https://prod-files-secure.s3.us-west-2.amazonaws.com/a/b/cat.png?X-Amz-Signature=1)", "(gambar `x` tidak ikut diimpor)"},
		{"image on the web", "![x](https://a.test/x.png)", "![x](https://a.test/x.png)"},
		{"other links", "[a](https://a.test) [b](mailto:a@a.test) [c](#x)", "[a](https://a.test) [b](mailto:a@a.test) [c](#x)"},
		{"callout", "<aside>\n💡 One\n\n[x](x%20" + idB + ".md)\n</aside>\n\nafter", "> 💡 One\n>\n> " + note + "|x]]\n\nafter"},
		{"callout in a list", "- a\n    <aside>\n    b\n    </aside>", "- a\n    > b"},
		{"callout that never ends", "<aside>\na", "<aside>\na"},
		{"toggle", "<details>\n<summary>More</summary>\n\ntext\n</details>", "**More**\n\ntext"},
		{"callout in a callout", "<aside>\na\n<aside>\nb\n</aside>\nc\n</aside>\nd", "> a\n> b\n> c\nd"},
		{"open toggle", "<details open>\n<summary>More</summary>\nx\n</details>", "**More**\nx"},
		{"code", "```html\n<aside>\n![x](x.png)\n</aside>\n```", "```html\n<aside>\n![x](x.png)\n</aside>\n```"},
	} {
		if got := testConverter("id").body(tt.text); got != tt.want {
			t.Errorf("%s:\n%s\nwant\n%s", tt.name, got, tt.want)
		}
	}
	c := testConverter("en")
	if got := c.body("![x](x.png) [Gone](Gone%20" + idA + ".md) [f.pdf](https://file.notion.so/f/f.pdf?signature=1)"); got != "(image `x` was not imported) Gone (file `f.pdf` was not imported)" {
		t.Errorf("English: %s", got)
	}
	if c.broken != 1 || c.signedImages != 0 || c.signedFiles != 1 {
		t.Errorf("counts = %+v", c)
	}
}

func TestConvertValue(t *testing.T) {
	c := testConverter("id")
	const note = "[[note:01900000-0000-7000-8000-0000000000a1"
	for in, want := range map[string]string{
		"Plain (text)": "Plain (text)",
		"Foo (../Projects%20" + idA + "/Foo%20" + idB + ".md)":               note + "|Foo]]",
		"Foo (x) (Foo%20(x)%20" + idB + ".md), Gone (Gone%20" + idA + ".md)": note + "|Foo (x)]], Gone",
		"A, B (B%20" + idB + ".md)":                                          "A, " + note + "|B]]",
		"https://a.test/x.md":                                                "https://a.test/x.md",
	} {
		if got := c.value(in); got != want {
			t.Errorf("value(%q) = %q, want %q", in, got, want)
		}
	}
}

// Text in square and round brackets is only a file when the export has one there.
func TestLooksLikeALink(t *testing.T) {
	c := testConverter("en")
	c.has = func(name string) bool { return name == "Export/Home "+idA+"/a.pdf" }
	got := c.body("handlers[0](event.target) [Site](example.com) [a](a.pdf) ![b](gone.png)")
	if want := "handlers[0](event.target) [Site](example.com) (file `a` was not imported) (image `b` was not imported)"; got != want {
		t.Errorf("%s\nwant\n%s", got, want)
	}
}

// The database indexes the links of what convert writes, so both must agree on them.
func TestConvertedLinksAreRead(t *testing.T) {
	text := testConverter("id").body("| [a | b](x%20" + idB + ".md) |\n\n[c](x%20" + idB + ".md)")
	count := 0
	for range wikilink.All(text) {
		count++
	}
	if count != 2 {
		t.Errorf("%d links in %q", count, text)
	}
}

func TestDates(t *testing.T) {
	now := time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC)
	jakarta, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	at := func(props ...property) string {
		created, updated := dates(props, jakarta, now)
		return created.UTC().Format(time.DateTime) + " " + updated.UTC().Format(time.DateTime)
	}
	for _, tt := range []struct {
		name  string
		props []property
		want  string
	}{
		{"none", nil, "2026-12-26 00:00:00 2026-12-26 00:00:00"},
		{"both", []property{{"Created time", "December 4, 2024 8:45 AM"}, {"Last edited time", "January 2, 2025 9:00 PM"}}, "2024-12-04 01:45:00 2025-01-02 14:00:00"},
		{"only created", []property{{"created", "December 4, 2024"}}, "2024-12-03 17:00:00 2024-12-03 17:00:00"},
		{"in UTC", []property{{"Created time", "December 4, 2024 8:45 AM (UTC)"}}, "2024-12-04 08:45:00 2024-12-04 08:45:00"},
		{"with a zone", []property{{"Created time", "December 4, 2024 8:45 AM (GMT+5:30)"}}, "2024-12-04 03:15:00 2024-12-04 03:15:00"},
		{"year first", []property{{"Created time", "2024/12/04 20:45"}}, "2024-12-04 13:45:00 2024-12-04 13:45:00"},
		{"edited before it was made", []property{{"Created time", "December 4, 2024"}, {"Last edited time", "December 1, 2024"}}, "2024-12-03 17:00:00 2024-12-03 17:00:00"},
		{"future, too old, unclear", []property{{"Created time", "December 4, 2030"}, {"Last edited time", "January 1, 1990"}, {"Created", "04/12/2024"}}, "2026-12-26 00:00:00 2026-12-26 00:00:00"},
		{"another property", []property{{"Full date", "December 4, 2024"}}, "2026-12-26 00:00:00 2026-12-26 00:00:00"},
	} {
		if got := at(tt.props...); got != tt.want {
			t.Errorf("%s: %s, want %s", tt.name, got, tt.want)
		}
	}
}

func TestFrontmatter(t *testing.T) {
	got, ok := frontmatter("k", "Habits", []property{{"Ran", "Yes"}, {"notion_id", "x"}, {"viastra_id", "y"}})
	want := `{"notion_id":"k","notion_database":"Habits","Ran":"Yes","notion_id (Notion)":"x","viastra_id (Notion)":"y"}`
	if !ok || string(got) != want {
		t.Errorf("frontmatter = %s %v, want %s", got, ok, want)
	}
	if _, ok := frontmatter("k", "", []property{{"a", strings.Repeat("x", 16<<10)}}); ok {
		t.Error("accepted more than a note can hold")
	}
}
