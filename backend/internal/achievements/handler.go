package achievements

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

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
		r.Get("/api/achievements", h.list)
		r.Post("/api/achievements", h.create)
		r.Get("/api/achievements/{id}", h.get)
		r.Patch("/api/achievements/{id}", h.patch)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	params, err := listParams(auth.CurrentUser(r.Context()).ID, r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	page, err := h.service.list(r.Context(), params)
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	if !ok {
		return
	}
	achievement, err := h.service.get(r.Context(), auth.CurrentUser(r.Context()).ID, id)
	h.respond(w, r, http.StatusOK, achievement, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input achievementFields
	if !readBody(w, r, &input) {
		return
	}
	achievement, err := h.service.create(r.Context(), auth.CurrentUser(r.Context()), input)
	h.respond(w, r, http.StatusCreated, achievement, err)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	var input patchInput
	if !ok || !readBody(w, r, &input) {
		return
	}
	achievement, err := h.service.patch(r.Context(), auth.CurrentUser(r.Context()), id, input)
	h.respond(w, r, http.StatusOK, achievement, err)
}

func readRouteID(w http.ResponseWriter, r *http.Request) (pgtype.UUID, bool) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, string(errNotFound))
	}
	return id, ok
}

func readBody(w http.ResponseWriter, r *http.Request, input any) bool {
	if err := httpserver.ReadJSONLimit(w, r, input, maxRequestBytes); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return false
	}
	return true
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, body any, err error) {
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, status, body)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, errNotFound), errors.Is(err, areas.ErrNotFound):
		httpserver.WriteError(w, r, http.StatusNotFound, string(errNotFound))
		return
	case errors.Is(err, areas.ErrArchived):
		httpserver.WriteError(w, r, http.StatusConflict, err.Error())
		return
	}
	if refused, ok := errors.AsType[achievementError](err); ok {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(refused))
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, "achievements request failed", err)
}
