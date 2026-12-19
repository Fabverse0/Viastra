package httpserver

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const frontendOrigin = "http://localhost:5173"

type pingFunc func(ctx context.Context) error

func (f pingFunc) Ping(ctx context.Context) error { return f(ctx) }

func databaseUp(context.Context) error { return nil }

func serve(t *testing.T, ping pingFunc, req *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	NewRouter(slog.New(slog.DiscardHandler), ping, []string{frontendOrigin}).ServeHTTP(rec, req)
	return rec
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

func TestCORSOnlyAllowsFrontend(t *testing.T) {
	for origin, want := range map[string]string{
		frontendOrigin:         frontendOrigin,
		"https://evil.example": "",
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/health", nil)
		req.Header.Set("Origin", origin)

		got := serve(t, databaseUp, req).Header().Get("Access-Control-Allow-Origin")
		if got != want {
			t.Errorf("origin %s: Access-Control-Allow-Origin = %q, want %q", origin, got, want)
		}
	}
}

func TestPanicBecomesInternalServerError(t *testing.T) {
	router := NewRouter(slog.New(slog.DiscardHandler), pingFunc(databaseUp), []string{frontendOrigin})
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
