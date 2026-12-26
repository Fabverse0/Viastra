package export

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
)

// body returns a file without its properties.
func (d download) body(t *testing.T, path string) string {
	t.Helper()
	file, ok := d.files["markdown/"+path+".md"]
	if !ok {
		t.Fatalf("%s is not in %q", path, d.names())
	}
	_, body, _ := strings.Cut(strings.TrimPrefix(file, "---\n"), "\n---\n")
	return body
}

func TestExportResolvesLinks(t *testing.T) {
	a := newTestApp(t)
	token, user := a.signIn(t, "owner")
	_, other := a.signIn(t, "other")
	a.seed(t, user, "1")
	a.seed(t, other, "2")
	id := func(digits string) string { return digits[:1] + "0000000-0000-7000-8000-0000000000" + digits[1:] }
	note := func(id, title, body string) {
		a.exec(t, "INSERT INTO notes (id, user_id, title, body) VALUES ($1, $2, $3, $4)", id, user, title, body)
	}
	add := func(owner pgtype.UUID, text string) {
		a.exec(t, "UPDATE daily_logs SET note = $2, gratitude = $2 WHERE user_id = $1", owner, text)
		a.exec(t, "UPDATE reviews SET content = $2 WHERE user_id = $1 AND kind = 'weekly'", owner, text)
	}

	// Two notes of the same name, and links to notes and logs that are written later.
	note(id("1f3"), "Same", "")
	note(id("1f4"), "Same", "")
	var text, want strings.Builder
	for _, link := range []struct{ kind, id, want string }{
		{"goal", "1b1", "goals/Lari 500 km|Lari 500 km"},
		{"milestone", "1c1", "goals/Lari 500 km|First 100 km"},
		{"goal", "1b2", "goals/archived/Old goal|Old goal"},
		{"task", "1e2", "tasks/recurring|Peregangan"},
		{"note", "1f1", "notes/Ide|Ide"},
		{"note", "1f4", "notes/Same (000000f4)|Same"},
		{"achievement", "152", "achievements/Juara lomba|Juara lomba"},
		{"vision_item", "143", "vision/Rumah -impian-|Rumah (impian)"},
		{"wishlist_item", "145", "wishlist/Jam lari|Jam lari"},
		{"event", "131", "events/once|Rapat (penting)"},
		{"daily_log", "181", "daily-logs/2026-12-20|2026-12-20"},
		{"review", "171", "reviews/2026-W53|2026-W53"},
		{"review", "172", "reviews/2026-12|2026-12"},
	} {
		target, _, _ := strings.Cut(link.want, "|")
		text.WriteString("[[" + link.kind + ":" + id(link.id) + "]] [[" + link.kind + ":" + id(link.id) + "|teks]]\n")
		want.WriteString("[[" + link.want + "]] [[" + target + "|teks]]\n")
	}
	// Without a file of the user's own, a link stays as it was written. So does code.
	same := "[[achievement:" + id("153") + "|withdrawn]] [[goal:" + id("2b1") + "|theirs]] [[Ide]]\n`[[goal:" + id("1b1") + "]]`\n"
	source := text.String() + same
	note(id("1f0"), "First", source)
	add(user, source)

	d := a.download(t, token)
	resolved := want.String() + same
	wantText(t, "note", d.body(t, "notes/First"), resolved)
	quoted := "> " + strings.ReplaceAll(strings.TrimSuffix(resolved, "\n"), "\n", "\n> ") + "\n"
	wantText(t, "daily log", d.body(t, "daily-logs/2026-12-20"),
		"\n# 2026-12-20\n\n## Gratitude\n\n"+quoted+"\n## Note\n\n"+resolved)
	wantText(t, "review", d.body(t, "reviews/2026-W53"), "\n# Weekly review 2026-W53\n\nNext focus: Tidur cukup\n\n"+resolved)

	for table, column := range map[string]string{"notes": "body", "dailyLogs": "note", "reviews": "content"} {
		found := false
		for _, row := range d.rows(t, table) {
			found = found || row[column] == source
		}
		if !found {
			t.Errorf("%s in data.json is not the stored text", table)
		}
	}
}
