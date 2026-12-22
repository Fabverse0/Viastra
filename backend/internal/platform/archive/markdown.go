package archive

import (
	"bytes"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"fmt"
	"regexp"
	"strings"
)

// Frontmatter collects the YAML properties at the top of a Markdown file.
//
// Every value is written as JSON on one line. That is valid YAML for any text,
// because no value can start a new line or be taken for another type.
type Frontmatter struct {
	buf  bytes.Buffer
	keys map[string]bool
	err  error
}

// Set adds a property. The first value of a key stays.
func (f *Frontmatter) Set(key string, value any) {
	encoded, err := jsonv2.Marshal(value, columns)
	if err != nil {
		f.err = err
		return
	}
	if f.keys[key] {
		return
	}
	if f.keys == nil {
		f.keys = map[string]bool{}
	}
	f.keys[key] = true
	name := yamlKey(key)
	// YAML limits a simple key to 1024 characters. A longer one needs a mark.
	if len(name) > 1000 {
		name = "? " + name + "\n"
	}
	f.buf.WriteString(name + ": " + yamlSafe(encoded) + "\n")
}

// SetOptional adds a property unless value is null or an empty text.
func (f *Frontmatter) SetOptional(key string, value *string) {
	if value != nil && *value != "" {
		f.Set(key, *value)
	}
}

// SetAll adds the members of a JSON object in their stored order.
func (f *Frontmatter) SetAll(object []byte) {
	dec := jsontext.NewDecoder(bytes.NewReader(object))
	if _, err := dec.ReadToken(); err != nil {
		f.err = err
		return
	}
	for dec.PeekKind() == '"' {
		key, err := dec.ReadToken()
		if err != nil {
			f.err = err
			return
		}
		name := key.String()
		value, err := dec.ReadValue()
		if err != nil {
			f.err = err
			return
		}
		f.Set(name, value)
	}
}

// Bytes returns the finished block with its fences.
func (f *Frontmatter) Bytes() ([]byte, error) {
	if f.err != nil {
		return nil, fmt.Errorf("write frontmatter: %w", f.err)
	}
	return []byte("---\n" + f.buf.String() + "---\n"), nil
}

var plainKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

func yamlKey(key string) string {
	switch strings.ToLower(key) {
	case "true", "false", "null", "yes", "no", "on", "off", "y", "n":
	default:
		if plainKey.MatchString(key) {
			return key
		}
	}
	quoted, err := jsontext.AppendQuote(nil, key)
	if err != nil {
		return `"` + untitled + `"` // Only invalid UTF-8, which PostgreSQL never returns.
	}
	return yamlSafe(quoted)
}

// yamlSafe escapes the characters that JSON may hold as they are but YAML does
// not accept or takes for a line break. In JSON they only occur inside strings.
func yamlSafe(encoded []byte) string {
	var b strings.Builder
	for _, r := range string(encoded) {
		if (r >= 0x7f && r <= 0x9f) || r == 0x2028 || r == 0x2029 || r == 0xfeff || r == 0xfffe || r == 0xffff {
			fmt.Fprintf(&b, `\u%04x`, r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// The pairs come first: "%%" starts a comment in Obsidian that hides the rest.
var inlineEscapes = strings.NewReplacer(
	"%%", `\%\%`, "==", `\=\=`, "~~", `\~\~`,
	`\`, `\\`, "`", "\\`", "*", `\*`, "_", `\_`, "[", `\[`, "]", `\]`,
	"<", `\<`, "&", `\&`, "#", `\#`, "|", `\|`, "$", `\$`,
)

// Inline escapes a title, so that it reads as written inside generated Markdown.
func Inline(title string) string { return inlineEscapes.Replace(title) }

// linkTarget escapes what would end or change a link target between < and >. An
// address may hold text like "&copy", which Markdown would read as a character.
var linkTarget = strings.NewReplacer("<", "%3C", ">", "%3E", `\`, "%5C", "&", "&amp;")

// WebLink returns a Markdown link to a web address. A "!" before it makes the
// address an image.
func WebLink(label, address string) string {
	return "[" + Inline(label) + "](<" + linkTarget.Replace(address) + ">)"
}

// Text prepares the user's own Markdown for the end of a generated file, and ends
// with a line break. Nothing may follow it, because an open code block or HTML
// comment would take in the rest. Quoted and Indented text can stand anywhere.
func Text(markdown string) string {
	markdown = strings.ReplaceAll(markdown, "\r\n", "\n")
	return strings.TrimRight(strings.ReplaceAll(markdown, "\r", "\n"), " \t\n") + "\n"
}

// Quoted is Text as a block quote. Whatever the user left open ends with it.
func Quoted(markdown string) string {
	var b strings.Builder
	for line := range strings.Lines(Text(markdown)) {
		if line == "\n" {
			b.WriteString(">\n")
			continue
		}
		b.WriteString("> " + line)
	}
	return b.String()
}

// Indented is Text as part of a list item.
func Indented(markdown string) string {
	var b strings.Builder
	for line := range strings.Lines(Text(markdown)) {
		if line != "\n" {
			b.WriteString("  ")
		}
		b.WriteString(line)
	}
	return b.String()
}
