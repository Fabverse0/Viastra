package httpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

const baseURL = "http://localhost:5173"

type pingFunc func(ctx context.Context) error

func (f pingFunc) Ping(ctx context.Context) error { return f(ctx) }

func databaseUp(context.Context) error { return nil }

func serve(t *testing.T, ping pingFunc, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	newRouter(t, ping).ServeHTTP(rec, req)
	return rec
}

func newRouter(t *testing.T, ping pingFunc) *chi.Mux {
	t.Helper()
	router, err := NewRouter(slog.New(slog.DiscardHandler), ping, baseURL)
	if err != nil {
		t.Fatalf("NewRouter() error = %v", err)
	}
	return router
}

func TestHealth(t *testing.T) {
	tests := []struct {
		name     string
		ping     pingFunc
		wantCode int
		want     healthResponse
	}{
		{
			name:     "database reachable",
			ping:     databaseUp,
			wantCode: http.StatusOK,
			want:     healthResponse{Status: "ok", Database: "ok"},
		},
		{
			name:     "database unreachable",
			ping:     func(context.Context) error { return errors.New("dial secret-host: refused") },
			wantCode: http.StatusServiceUnavailable,
			want:     healthResponse{Status: "degraded", Database: "unavailable"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serve(t, tt.ping, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil))

			if rec.Code != tt.wantCode {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantCode)
			}
			if strings.Contains(rec.Body.String(), "secret-host") {
				t.Error("response exposes the database error")
			}
			var got healthResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if got != tt.want {
				t.Errorf("body = %+v, want %+v", got, tt.want)
			}
			if rec.Header().Get("X-Request-Id") == "" {
				t.Error("X-Request-Id header is missing")
			}
		})
	}
}

func TestHealthLimitsDatabaseWait(t *testing.T) {
	serve(t, func(ctx context.Context) error {
		if _, ok := ctx.Deadline(); !ok {
			t.Error("ping context has no deadline")
		}
		return nil
	}, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil))
}

// A pinger calls this every few minutes. A database query would keep a sleeping one awake.
func TestLiveAnswersWithoutTheDatabase(t *testing.T) {
	noDatabase := func(context.Context) error {
		t.Error("GET /api/live asked the database")
		return errors.New("down")
	}
	router := newRouter(t, noDatabase)
	router.Get("/api/live", LiveHandler("abc123"))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/live", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got, want := strings.TrimSpace(rec.Body.String()), `{"status":"ok","version":"abc123"}`; got != want {
		t.Errorf("body = %s, want %s", got, want)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}
}

func TestCrossSiteWritesAreRejected(t *testing.T) {
	router := newRouter(t, databaseUp)
	router.Post("/write", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })

	tests := []struct {
		name, header, value string
		want                int
	}{
		{"same origin", "Sec-Fetch-Site", "same-origin", http.StatusNoContent},
		{"frontend origin", "Origin", baseURL, http.StatusNoContent},
		{"cross site", "Sec-Fetch-Site", "cross-site", http.StatusForbidden},
		{"other origin", "Origin", "https://evil.example", http.StatusForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/write", nil)
			req.Header.Set(tt.header, tt.value)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestMalformedQueryIsRejected(t *testing.T) {
	router := newRouter(t, databaseUp)
	for _, path := range []string{"/api/search", "/api/auth/callback"} {
		router.Get(path, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	}

	for target, want := range map[string]int{
		"/api/search":              204,
		"/api/search?q=a%20b&q=":   204,
		"/api/search?q=%zz":        400,
		"/api/search?q=a;limit=1":  400,
		"/api/auth/callback?q=%zz": 204,
		"/health?q=%zz":            200,
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil))
		if rec.Code != want {
			t.Errorf("%s: status = %d, want %d", target, rec.Code, want)
		}
	}
}

func TestPanicBecomesInternalServerError(t *testing.T) {
	router := newRouter(t, databaseUp)
	router.Get("/panic", func(http.ResponseWriter, *http.Request) { panic("secret detail") })

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/panic", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if strings.Contains(rec.Body.String(), "secret detail") {
		t.Error("response exposes the panic value")
	}
}

func TestRequestIDIgnoresClientValue(t *testing.T) {
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil)
	req.Header.Set("X-Request-Id", "from-client")

	got := serve(t, databaseUp, req).Header().Get("X-Request-Id")
	if got == "" || got == "from-client" {
		t.Errorf("X-Request-Id = %q, want a generated value", got)
	}
}

func TestStreamIsNotLoggedAsASlowRequest(t *testing.T) {
	var logged bytes.Buffer
	router, err := NewRouter(slog.New(slog.NewTextHandler(&logged, nil)), pingFunc(databaseUp), baseURL)
	if err != nil {
		t.Fatal(err)
	}
	router.Get("/stream", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
	})
	for path, want := range map[string]string{
		"/stream?client=abc": `msg="event stream closed" method=GET path=/stream status=200 bytes=0 open_ms=`,
		"/health":            `msg="http request" method=GET path=/health status=200 bytes=32 duration_ms=`,
	} {
		logged.Reset()
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		if !strings.Contains(logged.String(), want) {
			t.Errorf("%s logged %s, want %s", path, logged.String(), want)
		}
	}
}
