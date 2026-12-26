package integrations

import (
	"errors"
	"log/slog"
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

// providerName matches the check in the database. It also keeps bytes out of
// queries that PostgreSQL refuses as text.
var providerName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) Register(r chi.Router, requireUser func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(requireUser)
		r.Get("/api/integrations", h.list)
		r.Post("/api/integrations/{provider}/disconnect", h.disconnect)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	items, err := h.service.list(r.Context(), auth.CurrentUser(r.Context()).ID)
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "list integrations", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]any{"integrations": items, "available": h.service.CanStore()})
}

func (h *Handler) disconnect(w http.ResponseWriter, r *http.Request) {
	provider := chi.URLParam(r, "provider")
	err := ErrNotConnected
	if providerName.MatchString(provider) {
		err = h.service.Disconnect(r.Context(), auth.CurrentUser(r.Context()).ID, provider)
	}
	if errors.Is(err, ErrNotConnected) {
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "disconnect integration", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
