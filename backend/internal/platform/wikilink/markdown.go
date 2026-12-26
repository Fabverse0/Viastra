package wikilink

import (
	"iter"
	"strings"
)

// maxPartBytes bounds the text and the address of a Markdown link, so that brackets
// that never close are not read again and again.
const maxPartBytes = 4 << 10

// A MarkdownLink is a link or an image written as [text](address).
type MarkdownLink struct {
	Text, Address string
	Image         bool
	InTable       bool
}

// ReplaceMarkdown rewrites the links and images of a Markdown text for which replace
// returns true. An image inside a link comes first. Code stays as it is.
func ReplaceMarkdown(text string, replace func(MarkdownLink) (string, bool)) string {
	var b strings.Builder
	for line, code := range Lines(text) {
		if code || !strings.Contains(line, "](") {
			b.WriteString(line)
			continue
		}
		b.Write(replaceInLine(line, replace))
	}
	return b.String()
}

// Lines returns the lines of a text with their line breaks, and whether each belongs
// to a code block.
func Lines(text string) iter.Seq2[string, bool] {
	return func(yield func(string, bool) bool) {
		var code fence
		for line := range strings.Lines(text) {
			if !yield(line, code.takes(line)) {
				return
			}
		}
	}
}

// An opening is where a bracket that may start a link stands in the output.
type opening struct {
	start, text int
	image       bool
}

func replaceInLine(line string, replace func(MarkdownLink) (string, bool)) []byte {
	row, _ := cutQuotes(line, len(line))
	inTable := strings.HasPrefix(row, "|")
	last := lastRuns(line)
	out := make([]byte, 0, len(line))
	var opened []opening
	for i := 0; i < len(line); {
		start := i
		switch line[i] {
		case '\\':
			i = min(i+2, len(line))
		case '`':
			n := run(line[i:], '`')
			i += n
			if last[n] >= i {
				i = spanEnd(line, i, n)
			}
		case '[':
			o := opening{start: len(out), text: len(out) + 1}
			if i > 0 && line[i-1] == '!' && (i < 2 || line[i-2] != '\\') {
				o.start, o.image = o.start-1, true
			}
			opened = append(opened, o)
			i++
		case ']':
			i++
			if len(opened) == 0 {
				break
			}
			o := opened[len(opened)-1]
			opened = opened[:len(opened)-1]
			address, length := parseAddress(line[i:])
			if length == 0 || len(out)-o.text > maxPartBytes {
				break
			}
			i += length
			link := MarkdownLink{Text: string(out[o.text:]), Address: address, Image: o.image, InTable: inTable}
			if text, ok := replace(link); ok {
				out, start = append(out[:o.start], text...), i
			}
		default:
			i++
		}
		out = append(out, line[start:i]...)
	}
	return out
}

// parseAddress reads the (address "title") behind the text of a link. The length is 0
// when there is none.
func parseAddress(text string) (address string, length int) {
	text = text[:min(len(text), maxPartBytes)]
	inner, ok := strings.CutPrefix(text, "(")
	if !ok {
		return "", 0
	}
	end, after := 0, 0
	if strings.HasPrefix(inner, "<") {
		if end = strings.IndexAny(inner, ">\r\n"); end < 0 || inner[end] != '>' {
			return "", 0
		}
		address, after = inner[1:end], end+1
	} else {
		depth := 0
		for end < len(inner) && inner[end] > ' ' && (inner[end] != ')' || depth > 0) {
			switch inner[end] {
			case '(':
				depth++
			case ')':
				depth--
			case '\\':
				end = min(end+1, len(inner)-1)
			}
			end++
		}
		address, after = inner[:end], end
	}
	rest := strings.TrimLeft(inner[after:], " \t")
	if len(rest) > 0 && (rest[0] == '"' || rest[0] == '\'') && len(rest) < len(inner[after:]) {
		closing := strings.IndexByte(rest[1:], rest[0])
		if closing < 0 {
			return "", 0
		}
		rest = strings.TrimLeft(rest[closing+2:], " \t")
	}
	if !strings.HasPrefix(rest, ")") {
		return "", 0
	}
	return address, len(text) - len(rest) + 1
}
