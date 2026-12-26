package token

import (
	"crypto/rand"
	"strings"
	"testing"
)

func TestIssued(t *testing.T) {
	signed, plain := NewIssuer("made up"), NewIssuer("")
	good := signed.New()
	changed := "A" + good[1:]
	if good[0] == 'A' {
		changed = "B" + good[1:]
	}
	tests := map[string]struct {
		issuer Issuer
		text   string
		want   bool
	}{
		"own token":             {signed, good, true},
		"from before a restart": {NewIssuer("made up"), good, true},
		"changed random part":   {signed, changed, false},
		"well-formed guess":     {signed, rand.Text() + rand.Text()[:len(good)-randomLength], false},
		"without a signature":   {signed, rand.Text(), false},
		"cut short":             {signed, good[:len(good)-1], false},
		"too long":              {signed, good + "A", false},
		"lower case":            {signed, strings.ToLower(good), false},
		"other secret":          {NewIssuer("other"), good, false},
		"empty":                 {signed, "", false},
		"unsigned":              {plain, plain.New(), true},
		"unsigned, bad letters": {plain, "ABCDEFGHIJKLMNOPQRSTUVW018", false},
		"unsigned, middle":      {plain, "ABCDEFGHIJKLM-OPQRSTUVW234", false},
		"unsigned, not ASCII":   {plain, strings.Repeat("é", 13), false},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := tt.issuer.Issued(tt.text); got != tt.want {
				t.Errorf("Issued(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}
