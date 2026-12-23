package summaries

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

type Handler struct {
	service *Service
	now     func() time.Time
	logger  *slog.Logger
}

func NewHandler(service *Service, now func() time.Time, logger *slog.Logger) *Handler {
	return &Handler{service: service, now: now, logger: logger}
}

// Register adds the previews of what would be sent.
func (h *Handler) Register(r chi.Router, requireUser func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(requireUser)
		r.Get("/api/summaries/morning", h.morning)
		r.Get("/api/summaries/weekly", h.weekly)
	})
}

func (h *Handler) morning(w http.ResponseWriter, r *http.Request) {
	summary, err := h.service.Morning(r.Context(), auth.CurrentUser(r.Context()), h.now())
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "morning summary", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, summary)
}

func (h *Handler) weekly(w http.ResponseWriter, r *http.Request) {
	summary, err := h.service.Weekly(r.Context(), auth.CurrentUser(r.Context()), h.now())
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "weekly summary", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, summary)
}
