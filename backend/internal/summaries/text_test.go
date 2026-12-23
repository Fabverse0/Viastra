package summaries

import (
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/platform/i18n"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

func units(text string) int { return len(utf16.Encode([]rune(text))) }

func TestClean(t *testing.T) {
	tests := map[string]string{
		"  a  b ":                    "a b",
		"a\r\n\r\nb\tc\vd\fe":        "a b c d e",
		"a\x00b\x01c\x1bd\x7fe":      "a b c d e",
		"a\u0085b\u009fc\u2028d":     "a b c d",
		"a\u2029b\u00a0c":            "a b c",
		"\ufeffa\u202eb\u2066c":      "abc",
		"\u200fa\u200eb\u061cc":      "abc",
		"\U0001F468\u200d\U0001F469": "\U0001F468\u200d\U0001F469", // A joiner is part of an emoji.
		"a\xffb":                     "a\ufffdb",
		"\n\t":                       "",
	}
	for input, want := range tests {
		if got := clean(input); got != want {
			t.Errorf("clean(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestTruncate(t *testing.T) {
	const (
		face   = "\U0001F642"                                 // Two units.
		family = "\U0001F468\u200d\U0001F469\u200d\U0001F467" // Eight units.
		thumb  = "\U0001F44D\U0001F3FD"                       // With a skin tone, four units.
		flag   = "\U0001F1EE\U0001F1E9"                       // Two regional indicators, four units.
		heart  = "\u2764\ufe0f"                               // With a variation selector.
		accent = "e\u0301"                                    // A combining accent.
		keycap = "1\ufe0f\u20e3"                              // Three units.
		wales  = "\U0001F3F4\U000E0067\U000E0062\U000E007F"   // A flag spelled with tags.
	)
	tests := []struct {
		text  string
		limit int
		want  string
	}{
		{"abc", 3, "abc"},
		{"abcd", 3, "ab…"},
		{face + face, 4, face + face},
		{face + face, 3, face + "…"},
		{face + face, 2, "…"},
		{"ab cd", 4, "ab…"},
		{"a" + family + "b", 9, "a…"},
		{"a" + thumb + "b", 5, "a…"},
		{"a" + flag + flag, 8, "a" + flag + "…"},
		{flag + flag, 7, flag + "…"},
		{"a" + heart + "bc", 3, "a…"},
		{"a" + accent + "bc", 3, "a…"},
		{"a" + keycap + "bc", 4, "a…"},
		{"a" + wales + "bc", 6, "a…"},
		{"a", 0, ""},
	}
	for _, test := range tests {
		got := truncate(test.text, test.limit)
		if got != test.want || units(got) > test.limit {
			t.Errorf("truncate(%q, %d) = %q (%d units), want %q", test.text, test.limit, got, units(got), test.want)
		}
	}
}

func TestComposeKeepsTheMessageWithinTheLimit(t *testing.T) {
	long := strings.Repeat("\U0001F642", 3000)
	got := compose("Title", []string{long, long}, "short")
	if total := units(got.Title + "\n\n" + got.Body); total > maxMessageUnits || total < maxMessageUnits-2 {
		t.Errorf("message has %d units", total)
	}
	got = compose("Title", []string{"one", "two"}, "short")
	if got != (Message{Title: "Title", Body: "one\n\ntwo", Short: "short"}) {
		t.Errorf("message = %+v", got)
	}
}

// Every text must exist in both languages and take the same arguments.
func TestMessagesAreComplete(t *testing.T) {
	verbs := regexp.MustCompile(`%[a-z%]`)
	table := reflect.ValueOf(messages)
	if table.NumField() < 20 {
		t.Fatalf("only %d messages", table.NumField())
	}
	for i := range table.NumField() {
		name := table.Type().Field(i).Name
		text, ok := reflect.TypeAssert[i18n.Text](table.Field(i))
		if !ok {
			t.Fatalf("%s is not a text", name)
		}
		if text.ID == "" || text.EN == "" {
			t.Errorf("%s lacks a language: %+v", name, text)
		}
		if !slices.Equal(verbs.FindAllString(text.ID, -1), verbs.FindAllString(text.EN, -1)) {
			t.Errorf("%s takes different arguments: %+v", name, text)
		}
		if strings.Contains(text.ID+text.EN, "\u2014") {
			t.Errorf("%s uses an em dash", name)
		}
	}
}

func TestShortAffirmation(t *testing.T) {
	affirmation := &manifesting.Affirmation{Content: " I am\ncalm "}
	long := &manifesting.Affirmation{Content: strings.Repeat("calm ", 60)}
	focus := []tasks.PlanTask{{Title: "Run", Status: "open"}}
	date := time.Date(2027, 1, 4, 0, 0, 0, 0, time.UTC)
	for name, tt := range map[string]struct {
		data MorningData
		want *manifesting.Affirmation
	}{
		"only an affirmation": {MorningData{Affirmation: affirmation}, affirmation},
		"a cut affirmation":   {MorningData{Affirmation: long}, long},
		"tasks as well":       {MorningData{Affirmation: affirmation, Focus: focus}, nil},
		"inbox as well":       {MorningData{Affirmation: affirmation, InboxPending: 2}, nil},
		"none":                {MorningData{}, nil},
	} {
		morning := Morning{Message: morningMessage("id", date, tt.data), Data: tt.data}
		if got := morning.ShortAffirmation(); got != tt.want {
			t.Errorf("%s: %q gives %+v", name, morning.Short, got)
		}
	}
}
