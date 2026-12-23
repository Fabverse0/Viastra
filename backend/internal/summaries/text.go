package summaries

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

// Lengths are counted in UTF-16 code units, as Telegram counts them. An emoji
// is often two or more.
const (
	// The longest message Telegram takes, title and blank line included.
	maxMessageUnits = 4096
	// A notification shows little more than this.
	maxShortUnits       = 180
	maxItemUnits        = 100
	maxAffirmationUnits = 500
	maxListItems        = 5
)

// clean makes what a user wrote one plain line. Line breaks, tabs and control
// characters become single spaces.
func clean(text string) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsControl(r):
			return ' '
		// Direction controls would also reorder the text around them.
		case r == '\ufeff', unicode.Is(unicode.Bidi_Control, r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, "\ufffd"))
	return strings.Join(strings.Fields(text), " ")
}

// truncate shortens text to at most limit units, ending in an ellipsis, without
// splitting a character that takes several code points, such as a flag.
func truncate(text string, limit int) string {
	runes := []rune(text)
	// keep is how many runes fit before the ellipsis.
	units, keep := 0, 0
	for i, r := range runes {
		units += utf16.RuneLen(r)
		if units < limit {
			keep = i + 1
		}
	}
	if units <= limit {
		return text
	}
	for keep > 0 && joined(runes, keep) {
		keep--
	}
	if limit < 1 {
		return ""
	}
	return strings.TrimRight(string(runes[:keep]), " ") + "…"
}

// joined reports whether runes[i] belongs to the character before it. It covers
// what titles really hold: accents and emoji sequences.
func joined(runes []rune, i int) bool {
	const joiner = '\u200d'
	r := runes[i]
	switch {
	case unicode.Is(unicode.M, r), r == joiner, runes[i-1] == joiner:
		return true
	case r >= 0x1f3fb && r <= 0x1f3ff: // Skin tones.
		return true
	case r >= 0xe0020 && r <= 0xe007f: // Tags, which spell some flags.
		return true
	}
	if !regionalIndicator(r) {
		return false
	}
	// Two regional indicators make a flag, so an odd run before i is half of one.
	before := 0
	for before < i && regionalIndicator(runes[i-1-before]) {
		before++
	}
	return before%2 == 1
}

func regionalIndicator(r rune) bool { return r >= 0x1f1e6 && r <= 0x1f1ff }

// compose joins the sections with blank lines and keeps the whole message within
// what a channel takes.
func compose(title string, sections []string, short string) Message {
	room := maxMessageUnits - len(utf16.Encode([]rune(title+"\n\n")))
	return Message{
		Title: title,
		Body:  truncate(strings.Join(sections, "\n\n"), room),
		Short: truncate(short, maxShortUnits),
	}
}

// section is a header over a list. total counts all of them, of which items may
// hold only the first.
func section(locale, header string, items []string, total int64, bullet func(int) string) string {
	lines := []string{header}
	for i, item := range items[:min(len(items), maxListItems)] {
		lines = append(lines, bullet(i)+item)
	}
	if rest := total - int64(len(lines)-1); rest > 0 {
		lines = append(lines, messages.MoreItems.In(locale, rest))
	}
	return strings.Join(lines, "\n")
}

func dot(int) string { return "• " }

func number(i int) string { return strconv.Itoa(i+1) + ". " }

// item is a title from the user as one line of bounded length.
func item(locale, title string) string {
	if title = clean(title); title == "" {
		return messages.Untitled.In(locale)
	}
	return truncate(title, maxItemUnits)
}
