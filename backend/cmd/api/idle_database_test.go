package main

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/config"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/token"
)

// The free database has a monthly limit and only sleeps while nobody asks it. A
// stranger who could wake it would take the app offline until the next month.
func TestStrangersDoNotWakeTheDatabase(t *testing.T) {
	const clientSecret = "made up"
	pool := dbtest.New(t)
	router, err := newRouter(t.Context(), config.Config{
		Env: "production", BaseURL: "https://viastra.example",
		AllowedEmails: []string{"owner@example.com"}, GoogleClientSecret: clientSecret,
	}, slog.New(slog.DiscardHandler), pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, path, header, value string) int {
		r := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader("{}"))
		if header != "" {
			r.Header.Set(header, value)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w.Code
	}

	guess := token.NewIssuer("another secret").New()
	for _, call := range []struct {
		method, path, header, value string
		want                        int
	}{
		{"GET", "/health", "", "", http.StatusNotFound},
		{"GET", "/api/health", "", "", http.StatusNotFound},
		{"GET", "/api/live", "", "", http.StatusOK},
		{"GET", "/api/me", "", "", http.StatusUnauthorized},
		{"GET", "/api/me", "Cookie", "__Host-viastra_session=x", http.StatusUnauthorized},
		{"GET", "/api/me", "Cookie", "__Host-viastra_session=" + guess, http.StatusUnauthorized},
		{"GET", "/api/events", "Cookie", "__Host-viastra_session=" + guess, http.StatusUnauthorized},
		{"POST", "/api/auth/logout", "Cookie", "__Host-viastra_session=" + guess, http.StatusNoContent},
		{"POST", "/api/mcp", "Authorization", "Bearer viastra_ai_" + guess, http.StatusUnauthorized},
	} {
		before := pool.Stat().AcquireCount()
		if got := send(call.method, call.path, call.header, call.value); got != call.want {
			t.Errorf("%s %s = %d, want %d", call.method, call.path, got, call.want)
		}
		if used := pool.Stat().AcquireCount() - before; used != 0 {
			t.Errorf("%s %s with %s asked the database %d times", call.method, call.path, call.header, used)
		}
	}

	// The same cookie name with a real session works, so the calls above were refused for
	// the right reason.
	service := auth.NewService(pool, []string{"owner@example.com"})
	service.UseTokens(token.NewIssuer(clientSecret))
	session, err := service.SignIn(t.Context(), auth.Identity{GoogleID: "o", Email: "owner@example.com", Name: "Owner"})
	if err != nil {
		t.Fatal(err)
	}
	if got := send("GET", "/api/me", "Cookie", "__Host-viastra_session="+session); got != http.StatusOK {
		t.Errorf("own session = %d, want 200", got)
	}
}
