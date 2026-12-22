package export

import (
	"encoding/json"
	"path"
	"strings"
	"testing"
)

// hostile holds titles that the API accepts and that would break a file name,
// a YAML value or Markdown if they were used as they are.
var hostile = []string{
	"../../etc/passwd", `..\..\windows\system32`, "/absolute", `C:\temp`, "..", "...", "CON", "con.txt", "nul", "LPT¹",
	"trailing dot.", "?*<>|\"", "same", "SAME", "Same", "caf\u00e9", "cafe\u0301", "stra\u00dfe", "STRASSE",
	"evil\u202etxt.exe", "\u200b", "\ufeffbom", "\u0085next", strings.Repeat("a", 200), strings.Repeat("\u6f22", 200), strings.Repeat("\U0001f600", 200),
	"---", "yes", "null", "1e3", "2027-01-01", "key: value # comment", `"quoted" \ 'single'`, "- item", "[x] done", "{a: b}", "&anchor *alias !tag",
	"%% hidden", "<!-- hidden", "[[link|alias]]", "#tag ^block", "`code", "$x$ ==y== ~~z~~",
}

const hostileText = "---\ntype: fake\n---\n```\nunclosed\r\n# Heading\u2028\u0085\u007f\ufeff </script>"

func TestExportOfHostileText(t *testing.T) {
	a := newTestApp(t)
	token, user := a.signIn(t, "owner")
	frontmatter, err := json.Marshal(map[string]any{
		"title": "mine", "id": 7, "yes": "no", "a: b": "\u2028\u0085\u007f\ufeff---", "": "", "---": []any{"---", map[string]any{"\u0085": nil}},
		"viastra_id": "mine too", strings.Repeat("k", 1100): 1, "multi\nline": "multi\nline",
	})
	if err != nil {
		t.Fatal(err)
	}
	a.exec(t, `INSERT INTO areas (user_id, name, color, icon, position) VALUES ($1, $2, 'blue', 'circle', 1)`, user, "a: [b] # c")
	for _, title := range hostile {
		a.exec(t, `INSERT INTO notes (user_id, title, body, frontmatter) VALUES ($1, $2, $3, $4)`, user, title, hostileText, frontmatter)
		a.exec(t, `INSERT INTO goals (user_id, area_id, title, description, start_date, end_date, progress_type, unit)
			SELECT $1, id, $2, $3, '2027-01-01', '2027-12-31', 'auto', left($2, 50) FROM areas`, user, title, hostileText)
		a.exec(t, `INSERT INTO milestones (user_id, goal_id, title, position) SELECT $1, id, $2, 1 FROM goals WHERE title = $2`, user, title)
		a.exec(t, `INSERT INTO tasks (user_id, title, notes, milestone_id) SELECT $1, $2, $3, id FROM milestones WHERE title = $2`, user, title, hostileText)
		a.exec(t, `INSERT INTO achievements (user_id, source, title, description, achieved_on, evidence)
			VALUES ($1, 'manual', $2, $3, '2026-12-20', jsonb_build_array(jsonb_build_object('label', $2::text, 'url', 'https://example.com')))`, user, title, hostileText)
		a.exec(t, `INSERT INTO vision_items (user_id, title, description, image_url, position) VALUES ($1, $2, $3, 'https://example.com', 1)`, user, title, hostileText)
		a.exec(t, `INSERT INTO wishlist_items (user_id, title, description, url) VALUES ($1, $2, $3, 'https://example.com')`, user, title, hostileText)
	}
	a.exec(t, `INSERT INTO affirmations (user_id, content) VALUES ($1, $2), ($1, 'Second')`, user, hostileText)
	a.exec(t, `INSERT INTO inbox_items (user_id, content) VALUES ($1, $2)`, user, hostileText)
	a.exec(t, `INSERT INTO daily_logs (user_id, log_date, note, gratitude, mood_tags) VALUES ($1, '2026-12-20', $2, 'Thanks', '{"a: #b","---"}')`, user, hostileText)

	d := a.download(t, token)
	for _, table := range []string{"notes", "goals", "achievements", "milestones", "tasks", "visionItems", "wishlistItems"} {
		rows := d.rows(t, table)
		titles := map[any]bool{}
		for _, row := range rows {
			titles[row["title"]] = true
		}
		for _, title := range hostile {
			if !titles[title] {
				t.Errorf("%s lacks the exact title %q", table, title)
			}
		}
	}

	files := map[string]int{}
	seen := map[string]string{}
	for name, text := range d.files {
		if path.Clean(name) != name || strings.HasPrefix(name, "/") || strings.HasPrefix(name, "..") || strings.ContainsAny(name, `\:`) {
			t.Errorf("unsafe path %q", name)
		}
		if other, twice := seen[strings.ToLower(name)]; twice {
			t.Errorf("%q and %q are the same file on Windows", name, other)
		}
		seen[strings.ToLower(name)] = name
		dir := path.Dir(name)
		files[dir]++
		if dir != "markdown/notes" && dir != "markdown/goals" && dir != "markdown/achievements" && dir != "markdown/daily-logs" &&
			dir != "markdown/vision" && dir != "markdown/wishlist" {
			continue
		}
		properties, body := frontmatterOf(t, name, text)
		switch dir {
		case "markdown/notes":
			if body != hostileText {
				t.Errorf("%s: body = %q", name, body)
			}
			// The user's own values win, also over the added ones.
			if properties["title"] != "mine" || properties["viastra_id"] != "mine too" || properties["viastra_title"] == nil {
				t.Errorf("%s: properties = %v", name, properties)
			}
		case "markdown/goals":
			if properties["area"] != "a: [b] # c" || !strings.Contains(body, " </script>\n\n## Milestones\n\n- [ ] ") {
				t.Errorf("%s: properties = %v, body = %q", name, properties, body)
			}
		case "markdown/achievements":
			if !strings.Contains(body, " </script>\n\n## Evidence\n\n- [") {
				t.Errorf("%s: body = %q", name, body)
			}
		case "markdown/vision":
			if !strings.Contains(body, "](<https://example.com>)\n\n> ---\n> type: fake\n") {
				t.Errorf("%s: body = %q", name, body)
			}
		case "markdown/wishlist":
			if !strings.Contains(body, "\nLink: [https://example.com](<https://example.com>)\n\n> ---\n") {
				t.Errorf("%s: body = %q", name, body)
			}
		case "markdown/daily-logs":
			if !strings.Contains(body, "\n## Gratitude\n\n> Thanks\n\n## Note\n\n---\n") {
				t.Errorf("%s: body = %q", name, body)
			}
		}
	}
	for _, dir := range []string{"markdown/notes", "markdown/goals", "markdown/achievements", "markdown/vision", "markdown/wishlist"} {
		if files[dir] != len(hostile) {
			t.Errorf("%s has %d files, want %d", dir, files[dir], len(hostile))
		}
	}
	if text := d.files["markdown/affirmations.md"]; !strings.Contains(text, " </script>\n- ") || !strings.HasSuffix(text, "\n\n  Second\n") {
		t.Errorf("affirmations = %q", text)
	}
	want := `- [ ] \[\[link\|alias\]\] · milestone [[goals/--link-alias--|((link-alias))]]`
	if text := d.files["markdown/tasks/open.md"]; !strings.Contains(text, want) {
		t.Errorf("open tasks lack %q:\n%s", want, text)
	}
}

// Notes accept frontmatter this deep. Indented, it alone would take over 100 MB.
func TestExportOfDeepFrontmatterStaysSmall(t *testing.T) {
	a := newTestApp(t)
	token, user := a.signIn(t, "owner")
	const depth = 8000
	a.exec(t, `INSERT INTO notes (user_id, title, frontmatter) VALUES ($1, 'Deep', $2::text::jsonb)`,
		user, `{"k":`+strings.Repeat("[", depth)+strings.Repeat("]", depth)+"}")
	if size := len(a.download(t, token).json); size > 3*2*depth {
		t.Errorf("data.json has %d bytes", size)
	}
}

// frontmatterOf reads the properties without a YAML parser: every line must be a
// key and one JSON value. JSON is YAML as long as it has no character that YAML
// refuses, which is checked too.
func frontmatterOf(t *testing.T, name, text string) (map[string]any, string) {
	t.Helper()
	block, ok := strings.CutPrefix(text, "---\n")
	block, body, closed := strings.Cut(block, "\n---\n")
	if !ok || !closed {
		t.Fatalf("%s has no frontmatter: %q", name, text)
	}
	if strings.ContainsAny(block, "\u007f\u0085\u2028\u2029\ufeff\r") {
		t.Errorf("%s: frontmatter has characters that YAML refuses: %q", name, block)
	}
	properties := map[string]any{}
	for line := range strings.SplitSeq(strings.ReplaceAll(block, "\n: ", ": "), "\n") {
		line = strings.TrimPrefix(line, "? ")
		key, value, found := strings.Cut(line, ": ")
		if strings.HasPrefix(line, `"`) {
			dec := json.NewDecoder(strings.NewReader(line))
			if err := dec.Decode(&key); err != nil {
				t.Errorf("%s: key of %q: %v", name, line, err)
			}
			value, found = strings.CutPrefix(line[dec.InputOffset():], ": ")
		}
		var decoded any
		if err := json.Unmarshal([]byte(value), &decoded); err != nil || !found {
			t.Errorf("%s: property %q: %v", name, line, err)
		}
		properties[key] = decoded
	}
	return properties, body
}
