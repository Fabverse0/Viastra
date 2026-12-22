package request

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFields(t *testing.T) {
	type input struct {
		Name Field[string]    `json:"name"`
		Mood Nullable[string] `json:"mood"`
	}
	decode := func(body string) (in input, err error) {
		err = json.Unmarshal([]byte(body), &in)
		return in, err
	}

	omitted, err := decode(`{}`)
	if err != nil || omitted.Name.Set || omitted.Mood.Set || omitted.Name.Or("old") != "old" {
		t.Fatalf("omitted fields = %+v, %v", omitted, err)
	}
	empty, err := decode(`{"name":"","mood":""}`)
	if err != nil || !empty.Name.Set || empty.Name.Or("old") != "" || !empty.Mood.Set || empty.Mood.Value == nil {
		t.Fatalf("empty fields = %+v, %v", empty, err)
	}
	cleared, err := decode(`{"mood":null}`)
	if err != nil || !cleared.Mood.Set || cleared.Mood.Value != nil {
		t.Fatalf("cleared field = %+v, %v", cleared, err)
	}
	for _, body := range []string{`{"name":null}`, `{"name":1}`, `{"mood":1}`} {
		if _, err := decode(body); err == nil {
			t.Errorf("%s was accepted", body)
		}
	}
}

func TestParseID(t *testing.T) {
	const id = "01a28f7a-4c09-7212-900d-e952cd9aed63"
	if got, ok := ParseID(id); !ok || got.String() != id {
		t.Fatalf("ParseID = %v, %v", got, ok)
	}
	for _, raw := range []string{"", "01a28f7a4c097212900de952cd9aed63", "{" + id + "}", "01a28f7a-4c09-7212-900d-e952cd9aed6z"} {
		if _, ok := ParseID(raw); ok {
			t.Errorf("%q was accepted", raw)
		}
	}
}

func TestSingleLine(t *testing.T) {
	if got, ok := SingleLine("  Lari 🏃 ", 6); !ok || got != "Lari 🏃" {
		t.Fatalf("SingleLine = %q, %v", got, ok)
	}
	for _, text := range []string{"", "  ", "Lari 🏃🏃", "a\nb", "a\x00", "a\t", "a\u2028b", "a\u2029b"} {
		if _, ok := SingleLine(text, 6); ok {
			t.Errorf("%q was accepted", text)
		}
	}
}

func TestWebAddress(t *testing.T) {
	if got, ok := WebAddress(" https://a.id/b?c=<d> "); !ok || got != "https://a.id/b?c=<d>" {
		t.Fatalf("WebAddress = %q, %v", got, ok)
	}
	for _, raw := range []string{
		"", "a.id", "//a.id", "javascript:alert(1)", "data:image/png;base64,AA", "file:///etc/passwd", "https:a.id", "https://:80",
		"https://a.id/b c", "https://a.id\n", "https://user@a.id", "https://user:secret@a.id", "https://a.id/" + strings.Repeat("a", 2000),
	} {
		if _, ok := WebAddress(raw); ok {
			t.Errorf("%.80q was accepted", raw)
		}
	}
}
