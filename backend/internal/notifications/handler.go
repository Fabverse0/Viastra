package notifications

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const settingsPath = "/api/settings/notifications"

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
		r.Get(settingsPath, h.get)
		r.Patch(settingsPath, h.patch)
	})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	settings, err := h.service.Get(r.Context(), auth.CurrentUser(r.Context()).ID)
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "get notification settings", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, settings)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	var input patchInput
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	settings, err := h.service.patch(r.Context(), auth.CurrentUser(r.Context()).ID, input)
	if refused, ok := errors.AsType[settingsError](err); ok {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(refused))
		return
	}
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "update notification settings", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, settings)
}
