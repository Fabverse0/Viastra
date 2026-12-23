package wikilink

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

const (
	one   = "01900000-0000-7000-8000-0000000000a1"
	two   = "01900000-0000-7000-8000-0000000000a2"
	ticks = "```"
)

// found lists the links of text as type, last two digits of the ID, and label.
func found(text string) []string {
	var links []string
	for link := range All(text) {
		id := link.ID.String()
		links = append(links, strings.TrimSuffix(link.Type+" "+id[len(id)-2:]+" "+link.Label, " "))
	}
	return links
}

func TestAll(t *testing.T) {
	goal, note := "[[goal:"+one+"|Lari]]", "[[note:"+two+"]]"
	for name, tt := range map[string]struct {
		text string
		want []string
	}{
		"none":               {"Tanpa tautan", nil},
		"empty":              {"", nil},
		"with a label":       {"Lanjut " + goal + ".", []string{"goal a1 Lari"}},
		"without a label":    {note, []string{"note a2"}},
		"empty label":        {"[[goal:" + one + "|]]", []string{"goal a1"}},
		"several on a line":  {goal + note + " dan " + goal, []string{"goal a1 Lari", "note a2", "goal a1 Lari"}},
		"upper case ID":      {"[[goal:" + strings.ToUpper(one) + "|A]]", []string{"goal a1 A"}},
		"type of two words":  {"[[vision_item:" + one + "]]", []string{"vision_item a1"}},
		"bar in the label":   {"[[goal:" + one + "|a|b]]", []string{"goal a1 a|b"}},
		"bar of a table":     {"| [[goal:" + one + `\|Lari]] | b |`, []string{"goal a1 Lari"}},
		"embedded":           {"!" + note, []string{"note a2"}},
		"extra brackets":     {"[" + note + "]", []string{"note a2"}},
		"other language":     {"[[goal:" + one + "|走る 🏃]]", []string{"goal a1 走る 🏃"}},
		"Windows line ends":  {goal + "\r\n" + note + "\r\n", []string{"goal a1 Lari", "note a2"}},
		"list, quote, title": {"# " + goal + "\n- " + note + "\n> " + note, []string{"goal a1 Lari", "note a2", "note a2"}},

		"Obsidian link":            {"[[Judul]] [[Judul|teks]] [[folder/Judul#Bagian]] [[Re: judul]]", nil},
		"no type":                  {"[[:" + one + "]] [[" + one + "]]", nil},
		"upper case type":          {"[[Goal:" + one + "]]", nil},
		"long type":                {"[[" + strings.Repeat("a", 33) + ":" + one + "]]", nil},
		"short ID":                 {"[[goal:" + one[1:] + "]]", nil},
		"ID without dashes":        {"[[goal:" + strings.ReplaceAll(one, "-", "") + "]]", nil},
		"ID with another letter":   {"[[goal:" + one[:35] + "g]]", nil},
		"space around the ID":      {"[[goal: " + one + "]] [[goal:" + one + " |a]]", nil},
		"heading":                  {"[[goal:" + one + "#Bagian]]", nil},
		"not closed":               {"[[goal:" + one, nil},
		"closed by one bracket":    {"[[goal:" + one + "] teks", nil},
		"closed on the next line":  {"[[goal:" + one + "|a\nb]]", nil},
		"closed after a return":    {"[[goal:" + one + "|a\rb]]", nil},
		"link inside another":      {"[[goal:" + one + "|a " + note + "]]", []string{"note a2"}},
		"broken before a good one": {"[[goal:" + one + "| " + note, []string{"note a2"}},
		"escaped":                  {`\` + goal + ` \\` + note, []string{"note a2"}},

		"code span":                 {"`" + goal + "` " + note, []string{"note a2"}},
		"long code span":            {"``a ` " + goal + "`` " + note, []string{"note a2"}},
		"code span ending in a \\":  {"`\\` " + goal, []string{"goal a1 Lari"}},
		"lone backtick":             {"` " + goal, []string{"goal a1 Lari"}},
		"backticks of two lengths":  {"`` " + goal + " `", []string{"goal a1 Lari"}},
		"escaped backtick":          {"\\` " + goal + " `", []string{"goal a1 Lari"}},
		"backticks in two items":    {"- ` a\n- " + goal + " `", []string{"goal a1 Lari"}},
		"fence":                     {ticks + "go\n" + goal + "\n" + ticks + "\n" + note, []string{"note a2"}},
		"fence of tildes":           {"~~~\n" + goal + "\n" + ticks + "\n" + goal + "\n~~~\n" + note, []string{"note a2"}},
		"longer fence":              {"````\n" + ticks + "\n" + goal + "\n`````\n" + note, []string{"note a2"}},
		"fence with Windows ends":   {ticks + "\r\n" + goal + "\r\n" + ticks + "\r\n" + note, []string{"note a2"}},
		"fence that stays open":     {note + "\n" + ticks + "\n" + goal, []string{"note a2"}},
		"fence with text after it":  {ticks + "\n" + ticks + " a\n" + goal, nil},
		"fence in a list":           {"1. " + ticks + "\n   " + goal + "\n   " + ticks + "\n2. " + note, []string{"note a2"}},
		"fence in a quote":          {"> " + ticks + "\n> " + goal + "\n> " + ticks + "\n> " + note, []string{"note a2"}},
		"quote ends its fence":      {"> " + ticks + "\n> " + goal + "\n" + note, []string{"note a2"}},
		"quote mark inside a fence": {ticks + "\n> " + ticks + "\n" + goal + "\n" + ticks, nil},
		"fence on one line":         {ticks + " a " + ticks + " " + goal, []string{"goal a1 Lari"}},
		"two backticks":             {"``\n" + goal, []string{"goal a1 Lari"}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := found(tt.text); !slices.Equal(got, tt.want) {
				t.Errorf("All(%q) = %q, want %q", tt.text, got, tt.want)
			}
		})
	}
}

func TestAllStopsEarly(t *testing.T) {
	for link := range All("[[goal:" + one + "]]\n[[goal:" + two + "]]") {
		if link.ID.String() != one {
			t.Fatalf("link = %v", link)
		}
		break
	}
}

// Text made to be slow must still be read in one pass. A quadratic parser takes
// seconds for these, so the limit leaves room for a busy machine.
func TestAllIsLinear(t *testing.T) {
	const size = 200 * 1024
	open := "[[goal:" + one + "|"
	var runs strings.Builder
	for n := 1; runs.Len() < size; n++ {
		runs.WriteString(strings.Repeat("`", n) + " ")
	}
	for name, text := range map[string]string{
		"brackets":           strings.Repeat("[", size),
		"links never closed": strings.Repeat(open, size/len(open)),
		"one long label":     open + strings.Repeat("a", size),
		"links":              strings.Repeat(open+"]]", size/len(open)),
		"backtick runs":      runs.String() + "[[",
		"code spans":         strings.Repeat("`a", size/2) + "[[",
		"quote marks":        strings.Repeat(">", size) + ticks,
		"empty lines":        strings.Repeat("\n", size),
		"fences":             strings.Repeat(ticks+"\n", size/4),
		"backslashes":        strings.Repeat(`\`, size) + "[[",
	} {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			for range 10 {
				for range All(text) {
				}
			}
			if took := time.Since(start); took > 2*time.Second {
				t.Errorf("10 passes took %v", took)
			}
		})
	}
}

func TestMapIDs(t *testing.T) {
	swap := func(id pgtype.UUID) pgtype.UUID {
		if id.String() == one {
			_ = id.Scan(two)
		}
		return id
	}
	text := func(id string) string {
		return "a [[goal:" + id + "|Lari]] [[Judul]] [[task:" + id + "]]\r\n| [[note:" + id + `\|x]] |` + "\n"
	}
	rest := "`[[goal:" + one + "]]` https://example.com/" + one
	if got, want := MapIDs(text(one)+rest, swap), text(two)+rest; got != want {
		t.Errorf("text = %q, want %q", got, want)
	}
	if got := MapIDs(rest, swap); got != rest {
		t.Errorf("text = %q, want %q", got, rest)
	}
}

func TestReplace(t *testing.T) {
	target := func(link Link) (string, string, bool) {
		return "goals/Lari 5 km", "Lari [5] | km", link.Type == "goal"
	}
	goal, note := "[[goal:"+one+"|Lari]]", "[[note:"+two+"|Ide]]"
	for name, tt := range map[string]struct{ text, want string }{
		"nothing to replace": {"a [[Judul]] " + note + "\r\n", "a [[Judul]] " + note + "\r\n"},
		"keeps the label":    {"a " + goal + " b " + note + "\n" + goal, "a [[goals/Lari 5 km|Lari]] b " + note + "\n[[goals/Lari 5 km|Lari]]"},
		"adds the title":     {"[[goal:" + one + "]]", "[[goals/Lari 5 km|Lari (5) - km]]"},
		"empty label":        {"[[goal:" + one + "|]]", "[[goals/Lari 5 km|Lari (5) - km]]"},
		"table":              {"| [[goal:" + one + `\|Lari]] | [[goal:` + one + "]] |", `| [[goals/Lari 5 km\|Lari]] | [[goals/Lari 5 km\|Lari (5) - km]] |`},
		"quoted table":       {"> | [[goal:" + one + "]] |", `> | [[goals/Lari 5 km\|Lari (5) - km]] |`},
		"code":               {"`" + goal + "`\n" + ticks + "\n" + goal, "`" + goal + "`\n" + ticks + "\n" + goal},
	} {
		t.Run(name, func(t *testing.T) {
			if got := Replace(tt.text, target); got != tt.want {
				t.Errorf("Replace(%q) =\n%q\nwant\n%q", tt.text, got, tt.want)
			}
		})
	}
}
