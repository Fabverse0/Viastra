package wikilink

import (
	"strings"
	"testing"
	"time"
)

func TestReplaceMarkdown(t *testing.T) {
	show := func(l MarkdownLink) (string, bool) {
		if strings.HasPrefix(l.Address, "https:") {
			return "", false
		}
		kind := "link"
		if l.Image {
			kind = "image"
		}
		if l.InTable {
			kind += " in table"
		}
		return "<" + kind + " " + l.Text + " to " + l.Address + ">", true
	}
	for _, tt := range []struct{ name, text, want string }{
		{"link", "see [Go](Go%20a.md) now", "see <link Go to Go%20a.md> now"},
		{"image", "![cat](a/cat.jpg)", "<image cat to a/cat.jpg>"},
		{"empty image", "![](a.png)", "<image  to a.png>"},
		{"parentheses in the address", "[Foo (bar)](Foo%20(bar)%20a.md).", "<link Foo (bar) to Foo%20(bar)%20a.md>."},
		{"angle brackets and a title", `[a](<b c.md> "title")`, "<link a to b c.md>"},
		{"title", `[a](b.md "x")`, "<link a to b.md>"},
		{"image in a link", "[![x](x.png)](y.md)", "<link <image x to x.png> to y.md>"},
		{"brackets in the text", `[a [b] \] c](d.md)`, `<link a [b] \] c to d.md>`},
		{"kept", "[a](https://a.test/x_(y)) [b](c.md)", "[a](https://a.test/x_(y)) <link b to c.md>"},
		{"table", "| [a](b.md) | x |", "| <link in table a to b.md> | x |"},
		{"quoted list", "> - [ ] [a](b.md)", "> - [ ] <link a to b.md>"},
		{"code span", "`[a](b.md)` [c](d.md)", "`[a](b.md)` <link c to d.md>"},
		{"code block", "```\n[a](b.md)\n```\n[c](d.md)", "```\n[a](b.md)\n```\n<link c to d.md>"},
		{"escaped", `\[a](b.md) \![c](d.md)`, `\[a](b.md) \!<link c to d.md>`},
		{"not links", "[a] (b.md) [c](d e) [f](g [[note:x|y]] ](z)", "[a] (b.md) [c](d e) [f](g [[note:x|y]] ](z)"},
	} {
		if got := ReplaceMarkdown(tt.text, show); got != tt.want {
			t.Errorf("%s: %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestReplaceMarkdownStaysFast(t *testing.T) {
	const n = 200 << 10
	for _, text := range []string{
		strings.Repeat("[", n), strings.Repeat("](", n/2), strings.Repeat("[", n/5) + strings.Repeat("](a)", n/5),
		strings.Repeat("[a](", n/4), strings.Repeat("[a](((", n/6), strings.Repeat("`[a](b)", n/7),
	} {
		start := time.Now()
		ReplaceMarkdown(text, func(MarkdownLink) (string, bool) { return "", false })
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("%.10q... took %v", text, took)
		}
	}
}

func TestLines(t *testing.T) {
	var got []string
	for line, code := range Lines("a\n```\nb\n```\nc") {
		if code {
			line = "code " + line
		}
		got = append(got, line)
	}
	if want := "a\n|code ```\n|code b\n|code ```\n|c"; strings.Join(got, "|") != want {
		t.Errorf("Lines = %q, want %q", strings.Join(got, "|"), want)
	}
}
