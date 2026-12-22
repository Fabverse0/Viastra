package links

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// An item of someone else gives the same answer as one that does not exist.
var errNotFound = errors.New("not_found")

type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) Register(r chi.Router, requireUser func(http.Handler) http.Handler) {
	r.With(requireUser).Get("/api/links/{type}/{id}", h.get)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, errNotFound.Error())
		return
	}
	found, err := h.service.of(r.Context(), auth.CurrentUser(r.Context()).ID, ref{chi.URLParam(r, "type"), id})
	if errors.Is(err, errNotFound) {
		httpserver.WriteError(w, r, http.StatusNotFound, errNotFound.Error())
		return
	}
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "list links", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, found)
}
