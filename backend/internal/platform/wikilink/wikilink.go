// Package wikilink finds links between items in Markdown. A link names a type and
// an ID, as in [[goal:01900000-0000-7000-8000-000000000001|Run 5 km]], so that a
// new title never breaks it. The label is optional. Obsidian's own [[Title]] links
// are left alone.
//
// Like Obsidian it skips code, though not code that is only indented, which looks
// the same as text inside a list. A code span ends with its line. Reading takes one
// pass, whatever the text.
package wikilink

import (
	"iter"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

const (
	maxTypeBytes = 32
	idBytes      = 36
)

// Pattern matches a link in a PostgreSQL regular expression, with the label as its
// first group. It tidies short previews and does not know about code.
const Pattern = `\[\[[a-z_]+:[0-9A-Fa-f]{8}(?:-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}(?:\\?\|([^][\r\n]*))?\]\]`

// A Link is one link as written. Whether its type and ID exist is not known here.
type Link struct {
	Type  string
	ID    pgtype.UUID
	Label string // Empty when there is none.
}

// All returns the links of a text in order, repeated ones included.
func All(text string) iter.Seq[Link] {
	return func(yield func(Link) bool) {
		scan(text, func(m match) bool { return yield(m.Link) })
	}
}

// Replace makes the links for which target returns true into Obsidian links to a
// path. They keep their label, or get the title when they have none.
func Replace(text string, target func(Link) (path, title string, ok bool)) string {
	var b strings.Builder
	done := 0
	scan(text, func(m match) bool {
		path, title, ok := target(m.Link)
		if !ok {
			return true
		}
		bar, label := m.bar, m.Label
		if label == "" {
			label = Label(title)
			// A bare bar would start a new cell in a table.
			if bar = "|"; m.inTable {
				bar = `\|`
			}
		}
		b.WriteString(text[done:m.start] + "[[" + path + bar + label + "]]")
		done = m.end
		return true
	})
	return b.String() + text[done:]
}

// MapIDs gives every link the ID that id returns for its own. Nothing else changes.
func MapIDs(text string, id func(pgtype.UUID) pgtype.UUID) string {
	var b strings.Builder
	done := 0
	scan(text, func(m match) bool {
		start := m.start + len("[[") + len(m.Type) + len(":")
		b.WriteString(text[done:start] + id(m.ID).String())
		done = start + idBytes
		return true
	})
	return b.String() + text[done:]
}

var labelText = strings.NewReplacer("[", "(", "]", ")", "|", "-")

// Label makes a title fit for the label of a link.
func Label(title string) string { return labelText.Replace(title) }

type match struct {
	Link
	start, end int
	bar        string // What stands between the ID and the label.
	inTable    bool
}

func scan(text string, yield func(match) bool) {
	var code fence
	for start := 0; start < len(text); {
		end := len(text)
		if i := strings.IndexByte(text[start:], '\n'); i >= 0 {
			end = start + i + 1
		}
		if line := text[start:end]; !code.takes(line) && !scanLine(line, start, yield) {
			return
		}
		start = end
	}
}

// A fence is the code block that is open, if its length is not zero.
type fence struct {
	mark           byte
	length, quotes int
}

// containers matches what may stand before a fence: quote marks and list items.
var containers = regexp.MustCompile(`^(?:[ \t>]|[-*+][ \t]|[0-9]{1,9}[.)][ \t])*`)

// takes reports whether a line belongs to a code block, which it may open or close.
func (f *fence) takes(line string) bool {
	if f.length > 0 {
		rest, quotes := cutQuotes(line, f.quotes)
		if quotes == f.quotes {
			if n := run(rest, f.mark); n >= f.length && strings.TrimSpace(rest[n:]) == "" {
				f.length = 0
			}
			return true
		}
		// The quote around the code has ended, and the code with it.
		f.length = 0
	}
	if !strings.Contains(line, "```") && !strings.Contains(line, "~~~") {
		return false
	}
	before := containers.FindString(line)
	rest := line[len(before):]
	if rest == "" || rest[0] != '`' && rest[0] != '~' {
		return false
	}
	length := run(rest, rest[0])
	// With another backtick on the line it is a code span.
	if length < 3 || rest[0] == '`' && strings.Contains(rest[length:], "`") {
		return false
	}
	*f = fence{mark: rest[0], length: length, quotes: strings.Count(before, ">")}
	return true
}

// cutQuotes removes up to limit quote marks and the space around them.
func cutQuotes(line string, limit int) (rest string, quotes int) {
	rest = strings.TrimLeft(line, " \t")
	for quotes < limit && strings.HasPrefix(rest, ">") {
		rest = strings.TrimLeft(rest[1:], " \t")
		quotes++
	}
	return rest, quotes
}

// run counts how often mark is repeated at the start of a text.
func run(text string, mark byte) int {
	n := 0
	for n < len(text) && text[n] == mark {
		n++
	}
	return n
}

func scanLine(line string, offset int, yield func(match) bool) bool {
	if !strings.Contains(line, "[[") {
		return true
	}
	row, _ := cutQuotes(line, len(line))
	inTable := strings.HasPrefix(row, "|")
	// Where the last run of backticks of each length starts. It tells whether a code
	// span is ever closed without looking ahead again and again.
	last := map[int]int{}
	for i := 0; i < len(line); i++ {
		if n := run(line[i:], '`'); n > 0 {
			last[n] = i
			i += n
		}
	}
	for i := 0; i < len(line); {
		switch line[i] {
		case '\\':
			i += 2
		case '`':
			n := run(line[i:], '`')
			i += n
			if last[n] >= i {
				i = spanEnd(line, i, n)
			}
		case '[':
			m, ok := parse(line[i:])
			if !ok {
				i++
				continue
			}
			m.start, m.end, m.inTable = offset+i, offset+i+m.end, inTable
			if !yield(m) {
				return false
			}
			i = m.end - offset
		default:
			i++
		}
	}
	return true
}

// spanEnd returns the end of the code span whose text starts at i. A run of exactly
// n backticks closes it.
func spanEnd(line string, i, n int) int {
	for i < len(line) {
		length := run(line[i:], '`')
		i += max(length, 1)
		if length == n {
			break
		}
	}
	return i
}

// parse reads the link at the start of a text. Its end is relative to that start.
func parse(text string) (match, bool) {
	inner, ok := strings.CutPrefix(text, "[[")
	if !ok {
		return match{}, false
	}
	// Stopping at any bracket keeps a link that is never closed from taking in the
	// next one, and from being read again for each of them.
	end := strings.IndexAny(inner, "[]\r\n")
	if end < 0 || !strings.HasPrefix(inner[end:], "]]") {
		return match{}, false
	}
	target, label, labelled := strings.Cut(inner[:end], "|")
	m := match{end: len("[[") + end + len("]]")}
	if labelled {
		m.bar = "|"
		// In a table the bar is escaped.
		if escaped, ok := strings.CutSuffix(target, `\`); ok {
			target, m.bar = escaped, `\|`
		}
	}
	kind, rawID, _ := strings.Cut(target, ":")
	if kind == "" || len(kind) > maxTypeBytes || strings.Trim(kind, "abcdefghijklmnopqrstuvwxyz_") != "" {
		return match{}, false
	}
	id, ok := request.ParseID(rawID)
	m.Link = Link{Type: kind, ID: id, Label: label}
	return m, ok
}
