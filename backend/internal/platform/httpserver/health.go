package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

const healthTimeout = 2 * time.Second

// Pinger is the only database capability the health check needs.
type Pinger interface {
	Ping(ctx context.Context) error
}

type healthResponse struct {
	Status   string `json:"status"`
	Database string `json:"database"`
}

func healthHandler(logger *slog.Logger, db Pinger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()

		code := http.StatusOK
		body := healthResponse{Status: "ok", Database: "ok"}
		if err := db.Ping(ctx); err != nil {
			// The cause goes to the log only, because this endpoint is public.
			logger.WarnContext(r.Context(), "health check: database unreachable",
				"error", err,
				"request_id", middleware.GetReqID(r.Context()),
			)
			code = http.StatusServiceUnavailable
			body = healthResponse{Status: "degraded", Database: "unavailable"}
		}

		WriteJSON(w, r, code, body)
	}
}
