// Package httpserver holds the router, shared middleware and health endpoint.
package httpserver

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// NewRouter returns a router with the shared middleware and health endpoints.
// baseURL is the browser origin allowed to send state-changing requests.
func NewRouter(logger *slog.Logger, db Pinger, baseURL string) (*chi.Mux, error) {
	csrf := http.NewCrossOriginProtection()
	if err := csrf.AddTrustedOrigin(baseURL); err != nil {
		return nil, fmt.Errorf("trust base url: %w", err)
	}

	r := chi.NewRouter()
	// Recovery runs inside request logging, so a panic is still logged as a 500.
	r.Use(requestID)
	r.Use(limitBodyReadTime)
	r.Use(requestLogger(logger))
	r.Use(recoverer(logger))
	r.Use(csrf.Handler)
	r.Use(rejectMalformedQuery)

	// Both ask the database, so they only exist where that costs nothing.
	if db != nil {
		health := healthHandler(logger, db)
		r.Get("/health", health)
		r.Get("/api/health", health)
	}

	return r, nil
}
