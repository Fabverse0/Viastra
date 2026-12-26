package notionimport

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	// The limits of a note, which package notes checks once more.
	maxTitleRunes       = 200
	maxBodyBytes        = 200 << 10
	maxFrontmatterBytes = 16 << 10
	// The longest name of a property that is looked for.
	maxNameBytes = 256
)

// notionID matches the ID of a page at the end of a file name or an address.
var notionID = regexp.MustCompile(`(?i)(?:^|[ -])([0-9a-f]{32})$`)

// splitName takes a file name apart into a title, which Notion cuts when it is long,
// and the ID of the page. The ID is empty when the name has none.
func splitName(name string) (title, id string) {
	return splitID(strings.TrimSuffix(name, path.Ext(name)))
}

func splitID(stem string) (title, id string) {
	at := notionID.FindStringSubmatchIndex(stem)
	if at == nil {
		return cleanLine(stem), ""
	}
	return cleanLine(stem[:at[0]]), strings.ToLower(stem[at[2]:at[3]])
}

// cleanLine makes a text fit for one line, as a title has to be.
func cleanLine(text string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			return ' '
		}
		return r
	}, strings.ReplaceAll(text, "\x00", "")))
}

// clipTitle cuts a title to what a note can hold.
func clipTitle(title string) string {
	if utf8.RuneCountInString(title) <= maxTitleRunes {
		return title
	}
	return string([]rune(title)[:maxTitleRunes-1]) + "…"
}

// A database is known by its CSV files, which name its columns. Each of its rows is a
// page as well.
type database struct {
	name    string
	columns map[string]bool
	titles  map[string]bool // The first column.
	pages   int
	// Its rows are in a folder, so a page beside its table is not one of them.
	hasFolder bool
}

type property struct{ name, value string }

// A page is one Markdown file of the export.
type page struct {
	title      string
	properties []property
	body       string
}

// parsePage reads a page. Only the row of a database has properties, because without
// the names of the columns they look the same as ordinary text.
func parsePage(text, name string, db *database) page {
	text = strings.TrimPrefix(text, "\ufeff")
	text = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\x00", "").Replace(text)
	text = strings.TrimLeft(text, "\n")
	p := page{title: name}
	first, rest, _ := strings.Cut(text, "\n")
	if heading, ok := strings.CutPrefix(first+" ", "# "); ok {
		text = rest
		if title := cleanLine(heading); title != "" {
			p.title = title
		}
	}
	text = strings.Trim(text, "\n")
	if db != nil {
		p.properties, text = cutProperties(text, db.columns)
	}
	if clipped := clipTitle(p.title); clipped != p.title {
		text = strings.TrimRight("# "+p.title+"\n\n"+text, "\n")
		p.title = clipped
	}
	p.body = text
	return p
}

// cutProperties reads the "name: value" lines at the start of a row, up to the first
// empty line. A line without the name of a column belongs to the value above it.
func cutProperties(text string, columns map[string]bool) (props []property, rest string) {
	block, rest, _ := strings.Cut(text, "\n\n")
	// The lines of the last value are joined once, however many there are.
	var lines []string
	join := func() {
		if len(props) > 0 {
			props[len(props)-1].value = strings.Join(lines, "\n")
		}
	}
	for line := range strings.SplitSeq(block, "\n") {
		if name, value, ok := cutProperty(line, columns); ok {
			join()
			props, lines = append(props, property{name: name}), append(lines[:0], value)
		} else if len(props) > 0 {
			lines = append(lines, line)
		} else {
			return nil, text
		}
	}
	join()
	return props, strings.TrimLeft(rest, "\n")
}

// written makes the lines of properties again, for a note that cannot hold them apart.
func written(props []property) string {
	lines := make([]string, len(props))
	for i, p := range props {
		lines[i] = strings.TrimSuffix(p.name+": "+p.value, " ")
	}
	return strings.Join(lines, "\n")
}

func cutProperty(line string, columns map[string]bool) (name, value string, ok bool) {
	// A name can contain a colon itself, so the longest one counts.
	for i := range min(len(line), maxNameBytes+1) {
		if line[i] != ':' || i+1 < len(line) && line[i+1] != ' ' || !columns[line[:i]] {
			continue
		}
		name, value, ok = line[:i], strings.TrimSpace(line[i+1:]), true
	}
	return name, value, ok
}

// Names that start with these belong to Viastra.
const (
	idProperty       = "notion_id"
	databaseProperty = "notion_database"
	exportPrefix     = "viastra_"
)

// frontmatter returns the properties as JSON. It is false when a note cannot hold them.
func frontmatter(key, databaseName string, props []property) ([]byte, bool) {
	var b bytes.Buffer
	write := func(name, value string) {
		if b.Len() == 0 {
			b.WriteByte('{')
		} else {
			b.WriteByte(',')
		}
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(name) // Text always encodes.
		b.Truncate(b.Len() - 1)
		b.WriteByte(':')
		_ = enc.Encode(value)
		b.Truncate(b.Len() - 1)
	}
	write(idProperty, key)
	if databaseName != "" {
		write(databaseProperty, databaseName)
	}
	seen := map[string]bool{idProperty: true, databaseProperty: true}
	for _, p := range props {
		// Also bounds the work, when one name comes again and again.
		if b.Len() > maxFrontmatterBytes {
			return nil, false
		}
		name := p.name
		for seen[name] || name == p.name && strings.HasPrefix(name, exportPrefix) {
			name += " (Notion)"
		}
		seen[name] = true
		write(name, p.value)
	}
	b.WriteByte('}')
	return b.Bytes(), b.Len() <= maxFrontmatterBytes
}

var (
	createdNames = []string{"created time", "created", "created at", "date created"}
	updatedNames = []string{"last edited time", "last edited", "last edited at", "updated", "updated at"}
	dateLayouts  = []string{
		"January 2, 2006 3:04 PM", "January 2, 2006 15:04", "January 2, 2006",
		"2006/01/02 3:04 PM", "2006/01/02 15:04", "2006/01/02",
		"2006-01-02 15:04", "2006-01-02T15:04", "2006-01-02",
	}
	zoneSuffix = regexp.MustCompile(`^(.*) \((?:UTC|GMT)(?:([+-]\d{1,2})(?::?(\d{2}))?)?\)$`)
	// A restore refuses anything older.
	oldest = time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
)

// dates returns when a page was made and last edited. Notion only tells it in a
// property. Without one it is now.
func dates(props []property, zone *time.Location, now time.Time) (created, updated time.Time) {
	created, hasCreated := findDate(props, createdNames, zone, now)
	updated, hasUpdated := findDate(props, updatedNames, zone, now)
	switch {
	case !hasCreated && !hasUpdated:
		return now, now
	case !hasCreated:
		created = updated
	case !hasUpdated || updated.Before(created):
		updated = created
	}
	return created, updated
}

func findDate(props []property, names []string, zone *time.Location, now time.Time) (time.Time, bool) {
	for _, name := range names {
		for _, p := range props {
			if !strings.EqualFold(p.name, name) {
				continue
			}
			if at, ok := parseDate(p.value, zone); ok && !at.Before(oldest) && !at.After(now) {
				return at, true
			}
		}
	}
	return time.Time{}, false
}

// parseDate leaves out dates such as 04/12/2024, which can be two different days.
func parseDate(text string, zone *time.Location) (time.Time, bool) {
	if m := zoneSuffix.FindStringSubmatch(text); m != nil {
		hours, _ := strconv.Atoi(m[2])
		minutes, _ := strconv.Atoi(m[3])
		if strings.HasPrefix(m[2], "-") {
			minutes = -minutes
		}
		text, zone = m[1], time.FixedZone("", (hours*60+minutes)*60)
	}
	for _, layout := range dateLayouts {
		if at, err := time.ParseInLocation(layout, text, zone); err == nil {
			return at, true
		}
	}
	return time.Time{}, false
}
