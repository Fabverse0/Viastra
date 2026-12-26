package mcp

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Fabverse0/viastra/backend/internal/mcp/mcpdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
)

// The tools themselves are tested with the real router, in cmd/api/mcp_test.go.

func TestHasHidden(t *testing.T) {
	for text, want := range map[string]bool{
		"":                         false,
		"Ringkasan\n\t- nomor 1 é": false,
		"👩‍💻 ❤️ 中文 العربية ": false,
		"a\r":                        true,
		"a\u0000":                    true,
		"a\u007f":                    true,
		"a\u0085":                    true,
		"a\u00ad":                    true, // Soft hyphen.
		"a\u200b":                    true, // Zero width space.
		"a\u200f":                    true, // Right to left mark.
		"a\u202e":                    true, // Reverses the text after it.
		"a\u2028":                    true, // Line separator.
		"a\u2066":                    true,
		"a\ufeff":                    true,
		"a\u2800":                    true, // Blank braille pattern.
		"a\u3164":                    true, // Hangul filler.
		"a\ue000":                    true, // Private use.
		"a\U000e0061":                true, // Tag character.
		"a\U000e0100":                true, // Variation selector that carries data.
		"<!-- a comment is seen -->": false,
	} {
		if got := hasHidden(text); got != want {
			t.Errorf("hasHidden(%q) = %v, want %v", text, got, want)
		}
	}
}

func TestWellFormed(t *testing.T) {
	s := &Service{}
	good := tokenPrefix + "ABCDEFGHIJKLMNOPQRSTUVW234"
	for token, want := range map[string]bool{
		good: true, "": false, tokenPrefix: false, good + "A": false, good[1:]: false, strings.ToLower(good): false,
		tokenPrefix + "ABCDEFGHIJKLMNOPQRSTUVW018": false, tokenPrefix + strings.Repeat("é", 13): false,
	} {
		if got := s.wellFormed(token); got != want {
			t.Errorf("wellFormed(%q) = %v, want %v", token, got, want)
		}
	}
}

func TestLimiter(t *testing.T) {
	now := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	l := newLimiter(2)
	for i := range 2 {
		if l.full("a", now) {
			t.Errorf("full after %d", i)
		}
		l.add("a", now)
	}
	if !l.full("a", now.Add(limitWindow-1)) || l.full("b", now) {
		t.Error("the count of a is not its own, or ends early")
	}
	if l.full("a", now.Add(limitWindow)) {
		t.Error("full in the next minute")
	}
	for i := range maxCounted + 5 {
		l.add(fmt.Sprint(i), now)
	}
	if len(l.counts) > maxCounted {
		t.Errorf("%d counts are kept, want at most %d", len(l.counts), maxCounted)
	}

}

func TestAddress(t *testing.T) {
	for remote, want := range map[string]string{
		"192.0.2.1:1234": "192.0.2.1", "[::ffff:192.0.2.1]:1": "192.0.2.1",
		"[2001:db8:1:2:3:4:5:6]:1": "2001:db8:1:2::/64", "socket": "socket",
	} {
		r := httptest.NewRequestWithContext(t.Context(), "POST", "/", nil)
		r.RemoteAddr = remote
		r.Header.Set("X-Forwarded-For", "203.0.113.9")
		if got := address(r); got != want {
			t.Errorf("address of %s = %s, want %s", remote, got, want)
		}
	}
}

func TestAddressBehindTrustedProxy(t *testing.T) {
	r := httptest.NewRequestWithContext(t.Context(), "POST", "/", nil)
	r.RemoteAddr = "192.0.2.1:1234"
	r.Header.Add("X-Forwarded-For", "203.0.113.9, 198.51.100.5")
	r.Header.Add("X-Forwarded-For", "192.0.2.2")
	trusted := netip.MustParsePrefix("192.0.2.0/24")
	if got := address(r, trusted); got != "198.51.100.5" {
		t.Fatalf("address = %s, want the first untrusted hop", got)
	}
	r.Header.Add("X-Forwarded-For", "invalid")
	if got := address(r, trusted); got != "192.0.2.1" {
		t.Fatalf("invalid chain gave %s, want the connected peer", got)
	}
}

// The SDK would let a panic end the whole server.
func TestCallSurvivesAPanic(t *testing.T) {
	var logged bytes.Buffer
	e := NewEndpoint(&Service{}, slog.New(slog.NewTextHandler(&logged, nil)))
	seen := &record{tool: "timeline"}
	result, err := e.call(t.Context(), func(context.Context, string, sdk.Request) (sdk.Result, error) { panic("private text") }, "", nil, seen)
	if answer, ok := result.(*sdk.CallToolResult); err != nil || !ok || !answer.IsError || !seen.failed {
		t.Errorf("a panic became %+v, %v", result, err)
	}
	if text := logged.String(); strings.Contains(text, "private") || !strings.Contains(text, "panic in mcp tool") {
		t.Errorf("log = %s", text)
	}
	if len(e.slots) != 0 {
		t.Error("the place of the call is still taken")
	}

	for range callsAtOnce {
		e.slots <- struct{}{}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	seen = &record{}
	if _, err := e.call(ctx, nil, "", nil, seen); err != nil || !seen.failed {
		t.Errorf("a call without a place = %v", err)
	}
}

func TestDeleteOldActivity(t *testing.T) {
	pool := dbtest.New(t)
	exec := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	exec("INSERT INTO users (google_id, email, name) VALUES ('a', 'a@example.com', 'A')")
	exec("INSERT INTO ai_tokens (user_id, name, token_hash, kinds, without_area, may_propose, expires_at) SELECT id, 'T', sha256('a'), '{}', false, false, now() FROM users")
	exec(`INSERT INTO ai_activity (user_id, token_id, tool, kinds, results, outcome, created_at)
		SELECT user_id, id, 'timeline', '{}', 0, 'ok', now() - age * interval '1 day' FROM ai_tokens, (SELECT 91 AS age FROM generate_series(1, 1001) UNION ALL SELECT 89) ages`)
	s := &Service{queries: mcpdb.New(pool)}
	if err := s.DeleteOldActivity(t.Context()); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM ai_activity").Scan(&left); err != nil || left != 1 {
		t.Errorf("%d entries are left, want 1 (%v)", left, err)
	}
}
