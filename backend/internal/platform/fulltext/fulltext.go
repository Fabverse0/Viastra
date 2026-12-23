// Package fulltext holds the parts of PostgreSQL full-text search that modules
// share: parsing what a person typed, and shortening the text around a match.
package fulltext

import (
	"context"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const (
	maxQueryRunes   = 200
	maxSnippetRunes = 200
	matchStart      = "\x02"
	// ts_headline drops what looks like an HTML tag, such as the end of List<int>.
	// Queries therefore give it this character for "<", and Snippet turns it back.
	lessThan = '\x03'
	// The database function strip_link_markers puts this around the label of a
	// link, to keep it a word of its own.
	labelBreak = "\x04"
)

// HeadlineOptions makes ts_headline return the input that Snippet expects.
const HeadlineOptions = `MinWords=12, MaxWords=24, StartSel="` + matchStart + `", StopSel=""`

// ErrInvalidQuery is returned for text that cannot be searched for.
var ErrInvalidQuery = errors.New("invalid search text")

type database interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Parse turns typed text into the text form of a tsquery. All words must match,
// quotes make a phrase, OR and a leading minus work as in web search engines,
// and other punctuation is ignored. Text without any words gives an empty query.
func Parse(ctx context.Context, db database, text string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" || !utf8.ValidString(text) || strings.ContainsRune(text, 0) || utf8.RuneCountInString(text) > maxQueryRunes {
		return "", ErrInvalidQuery
	}
	var query string
	err := db.QueryRow(ctx, "SELECT websearch_to_tsquery('simple', $1)::text", text).Scan(&query)
	// A long run of negations, such as 64 dashes, overflows the query parser.
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "54000" {
		return "", ErrInvalidQuery
	}
	return query, err
}

// ParsePrefix is Parse for results that appear while typing: the last word also
// matches longer words, unless it is in a closed quotation.
func ParsePrefix(ctx context.Context, db database, text string) (string, error) {
	query, err := Parse(ctx, db, text)
	if err != nil {
		return "", err
	}
	wordEnd := strings.LastIndexFunc(text, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) + 1
	quoted := strings.Count(text[:wordEnd], `"`)%2 == 1
	if quoted && strings.Contains(text[wordEnd:], `"`) {
		return query, nil
	}
	return prefixLast(query, quoted), nil
}

// prefixLast marks the last word as a prefix. Outside a phrase that is each of
// its parts, because PostgreSQL splits jalan-ja into 'jalan-ja' <-> 'jalan' <->
// 'ja'. The words of a phrase look the same, but only the last one may be longer.
// Lexemes hold no spaces, so an operator between spaces is never part of one.
func prefixLast(query string, phrase bool) string {
	// Anything but a lexeme at the end is an empty query or a negated phrase.
	if !strings.HasSuffix(query, "'") {
		return query
	}
	if phrase {
		return query + ":*"
	}
	last := max(strings.LastIndex(query, " & "), strings.LastIndex(query, " | ")) + 1
	return query[:last] + strings.ReplaceAll(query[last:], "' <-> '", "':* <-> '") + ":*"
}

// Snippet turns the result of ts_headline into one short line of plain text
// that includes the first match.
func Snippet(headline string) string {
	// Gone before the spaces are joined, so that it leaves no double space.
	line := []rune(strings.Join(strings.Fields(strings.ReplaceAll(headline, labelBreak, "")), " "))
	text := make([]rune, 0, len(line))
	match := -1
	for _, r := range line {
		if string(r) == matchStart && match < 0 {
			match = len(text)
		}
		if r == lessThan {
			r = '<'
		}
		if !unicode.IsControl(r) {
			text = append(text, r)
		}
	}
	if len(text) <= maxSnippetRunes {
		return string(text)
	}
	// Words can be very long, so the match may be far from the start.
	start := max(0, min(match-maxSnippetRunes/4, len(text)-maxSnippetRunes))
	return strings.TrimSpace(string(text[start : start+maxSnippetRunes]))
}
