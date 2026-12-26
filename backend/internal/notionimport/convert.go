package notionimport

import (
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/platform/i18n"
	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
)

// Text that takes the place of what a note cannot hold.
var (
	imageText    = i18n.Text{ID: "(gambar `%s` tidak ikut diimpor)", EN: "(image `%s` was not imported)"}
	fileText     = i18n.Text{ID: "(berkas `%s` tidak ikut diimpor)", EN: "(file `%s` was not imported)"}
	databaseText = i18n.Text{ID: "%s (database Notion)", EN: "%s (Notion database)"}
)

// A callout in a list is indented a few levels. More would be copied to each of its lines.
const maxQuoteIndent = 32

var imageTypes = []string{".apng", ".avif", ".bmp", ".gif", ".heic", ".ico", ".jpeg", ".jpg", ".png", ".svg", ".tif", ".tiff", ".webp"}

func isImage(name string) bool {
	return slices.Contains(imageTypes, strings.ToLower(path.Ext(name)))
}

// A converter turns the text of one page into the text of a note.
type converter struct {
	locale string
	dir    string // The folder of the page, which relative addresses start from.
	// resolve returns the note of a page, by the key of the page.
	resolve func(key string) (pgtype.UUID, bool)
	// keyAt returns the key of a page without an ID in its name, by its path.
	keyAt func(name string) string
	// has tells whether the export has a file at a path. Nil stands for all of them.
	has func(name string) bool

	broken int // Links to pages that are not there.
	// Files that Notion keeps itself, which are not in the export either.
	signedImages, signedFiles int
}

func (c *converter) body(text string) string {
	return wikilink.ReplaceMarkdown(convertBlocks(text), func(l wikilink.MarkdownLink) (string, bool) {
		return c.link(l.Text, l.Address, l.Image, l.InTable)
	})
}

// convertBlocks turns the HTML that Notion writes for callouts and toggles into
// Markdown.
func convertBlocks(text string) string {
	if !strings.Contains(text, "<aside>") && !strings.Contains(text, "<details") {
		return text
	}
	type line struct {
		text, trimmed string
		code          bool
	}
	var lines []line
	for text, code := range wikilink.Lines(text) {
		text = strings.TrimSuffix(text, "\n")
		lines = append(lines, line{text, strings.TrimSpace(text), code})
	}
	// The lines that open and close a callout. A tag without its partner stays.
	callout := make([]bool, len(lines))
	var open []int
	for i, l := range lines {
		switch {
		case l.code:
		case l.trimmed == "<aside>":
			open = append(open, i)
		case l.trimmed == "</aside>" && len(open) > 0:
			callout[open[len(open)-1]], callout[i] = true, true
			open = open[:len(open)-1]
		}
	}
	var out []string
	// A callout inside another one is part of the same quote.
	depth, indent, quote := 0, "", ""
	for i, l := range lines {
		text := l.text
		if !l.code {
			switch {
			case callout[i] && l.trimmed == "<aside>":
				if depth == 0 {
					indent = text[:strings.Index(text, "<")]
					quote = indent[:min(len(indent), maxQuoteIndent)] + ">"
				}
				depth++
				continue
			case callout[i]:
				depth--
				continue
			case l.trimmed == "<details>" || l.trimmed == "<details open>" || l.trimmed == "</details>":
				continue
			case strings.HasPrefix(l.trimmed, "<summary>") && strings.HasSuffix(l.trimmed, "</summary>"):
				before := text[:strings.Index(text, "<")]
				inner := strings.TrimSuffix(strings.TrimPrefix(l.trimmed, "<summary>"), "</summary>")
				if text = before; inner != "" {
					text += "**" + inner + "**"
				}
			}
		}
		if depth > 0 {
			inner := strings.TrimPrefix(text, indent)
			if strings.TrimSpace(inner) == "" {
				text = quote
			} else {
				text = quote + " " + inner
			}
		}
		out = append(out, text)
	}
	return strings.Trim(strings.Join(out, "\n"), "\n")
}

// exportedFile matches the address of a page or a table inside the export.
var exportedFile = regexp.MustCompile(`(?i)[0-9a-f]{32}(?:_all)?\.(?:md|csv)(?:#.*)?$`)

var escapes = regexp.MustCompile(`\\([[:punct:]])`)

func (c *converter) link(text, address string, image, inTable bool) (string, bool) {
	target, err := url.Parse(address)
	if err != nil || exportedFile.MatchString(address) && !strings.Contains(address, "://") {
		// The title in it can have a colon, or a % that is not part of a code.
		file, _, _ := strings.Cut(address, "#")
		target = &url.URL{Path: decode(file)}
	}
	switch {
	case target.Scheme == "http" || target.Scheme == "https":
		if isSigned(target) {
			return c.missing(text, target.Path, image, inTable, true), true
		}
		if isNotion(target.Hostname()) {
			_, key := splitID(path.Base(target.Path))
			return c.note(text, key, inTable)
		}
		return "", false
	case target.Scheme != "" || target.Host != "" || target.Path == "":
		return "", false
	}
	name := path.Base(target.Path)
	switch strings.ToLower(path.Ext(name)) {
	case ".md":
		_, key := splitName(name)
		if key == "" && c.keyAt != nil {
			key = c.keyAt(path.Join(c.dir, target.Path))
		}
		if link, ok := c.note(text, key, inTable); ok {
			return link, true
		}
		c.broken++
		return text, true
	case ".csv":
		return databaseText.In(c.locale, text), true
	case "":
		_, key := splitID(name)
		if key == "" {
			return "", false
		}
		if link, ok := c.note(text, key, inTable); ok {
			return link, true
		}
		c.broken++
		return text, true
	}
	// Ordinary text can look like a link, as in handlers[0](event.target).
	if !image && c.has != nil && !c.has(path.Join(c.dir, target.Path)) {
		return "", false
	}
	return c.missing(text, target.Path, image, inTable, false), true
}

// decode reads the codes such as %20 in an address, and keeps a % that is not part of one.
func decode(address string) string {
	return percentCode.ReplaceAllStringFunc(address, func(code string) string {
		value, err := strconv.ParseUint(code[1:], 16, 8)
		if err != nil {
			return code
		}
		return string([]byte{byte(value)})
	})
}

var percentCode = regexp.MustCompile(`%[0-9a-fA-F]{2}`)

func (c *converter) note(text, key string, inTable bool) (string, bool) {
	if key == "" {
		return "", false
	}
	id, ok := c.resolve(key)
	if !ok {
		return "", false
	}
	label := cleanLine(wikilink.Label(escapes.ReplaceAllString(text, "$1")))
	if label == "" {
		return "[[" + links.TypeNote + ":" + id.String() + "]]", true
	}
	bar := "|"
	if inTable {
		// A bare bar would start a new cell.
		bar = `\|`
	}
	return "[[" + links.TypeNote + ":" + id.String() + bar + label + "]]", true
}

// missing describes a file that was where the link is.
func (c *converter) missing(text, name string, image, inTable, signed bool) string {
	image = image || isImage(name)
	if signed && image {
		c.signedImages++
	} else if signed {
		c.signedFiles++
	}
	if text = cleanLine(text); text == "" {
		text = cleanLine(path.Base(name))
	}
	text = shorten(strings.ReplaceAll(text, "`", ""))
	if inTable {
		text = strings.ReplaceAll(text, "|", "-")
	}
	if image {
		return imageText.In(c.locale, text)
	}
	return fileText.In(c.locale, text)
}

const maxNameRunes = 120

func shorten(name string) string {
	if runes := []rune(name); len(runes) > maxNameRunes {
		return string(runes[:maxNameRunes-1]) + "…"
	}
	return name
}

func isNotion(host string) bool {
	return host == "notion.so" || host == "notion.com" || strings.HasSuffix(host, ".notion.so") ||
		strings.HasSuffix(host, ".notion.com") || strings.HasSuffix(host, ".notion.site")
}

// isSigned reports whether an address leads to a file that Notion keeps. It works for
// about an hour, and anyone who has it can open the file, so it does not belong in a note.
func isSigned(address *url.URL) bool {
	host, query := address.Hostname(), address.Query()
	if host == "file.notion.so" || host == "file.notion.com" {
		return true
	}
	return strings.HasSuffix(host, ".amazonaws.com") &&
		(strings.Contains(host, "notion") || strings.HasPrefix(host, "prod-files-secure") || strings.HasPrefix(address.Path, "/secure.notion-static.com/")) &&
		(query.Has("X-Amz-Signature") || query.Has("Signature"))
}

// relation matches the page behind its title in a value, as in "Title (Folder/Title%20ID.md)".
var relation = regexp.MustCompile(`(?:^|, )([^\n]*?) \((\S*?[0-9a-fA-F]{32}\.md)\)`)

// value converts the links to pages in the value of a property.
func (c *converter) value(text string) string {
	if !strings.Contains(text, ".md)") {
		return text
	}
	return relation.ReplaceAllStringFunc(text, func(match string) string {
		before, rest := "", match
		if after, ok := strings.CutPrefix(match, ", "); ok {
			before, rest = ", ", after
		}
		parts := relation.FindStringSubmatch(rest)
		if parts == nil {
			return match
		}
		title := parts[1]
		// What comes before the last comma is another value.
		if i := strings.LastIndex(title, ", "); i >= 0 {
			before, title = before+title[:i+2], title[i+2:]
		}
		if link, ok := c.link(title, parts[2], false, false); ok {
			return before + link
		}
		return match
	})
}
