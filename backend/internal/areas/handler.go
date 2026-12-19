package areas

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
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
		r.Get("/api/areas", h.list)
		r.Post("/api/areas", h.create)
		r.Patch("/api/areas/{id}", h.patch)
		r.Put("/api/areas/order", h.reorder)
	})
}

type listResponse struct {
	Areas []Area `json:"areas"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	user := auth.CurrentUser(r.Context())
	areas, err := h.service.List(r.Context(), user.ID, user.Locale, r.URL.Query().Get("archived") == "true")
	if err != nil {
		h.writeError(w, r, "list areas", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, listResponse{Areas: areas})
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input areaFields
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	area, err := h.service.create(r.Context(), auth.CurrentUser(r.Context()).ID, input)
	if err != nil {
		h.writeError(w, r, "create area", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, area)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(chi.URLParam(r, "id"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, string(ErrNotFound))
		return
	}
	var input patchInput
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	area, err := h.service.patch(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	if err != nil {
		h.writeError(w, r, "update area", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, area)
}

func (h *Handler) reorder(w http.ResponseWriter, r *http.Request) {
	var input struct {
		IDs []field[string] `json:"ids"`
	}
	if err := httpserver.ReadJSON(w, r, &input); err != nil || input.IDs == nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	ids := make([]pgtype.UUID, 0, len(input.IDs))
	for _, raw := range input.IDs {
		id, ok := parseID(raw.value)
		if !ok {
			httpserver.WriteError(w, r, http.StatusConflict, string(errOrderOutdated))
			return
		}
		ids = append(ids, id)
	}
	if err := h.service.Reorder(r.Context(), auth.CurrentUser(r.Context()).ID, ids); err != nil {
		h.writeError(w, r, "reorder areas", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, action string, err error) {
	var expected areaError
	if errors.As(err, &expected) {
		switch expected {
		case errInvalidName, errInvalidColor, errInvalidIcon:
			httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(expected))
			return
		case errNameTaken, errOrderOutdated, errHasOpenGoals:
			httpserver.WriteError(w, r, http.StatusConflict, string(expected))
			return
		case ErrNotFound:
			httpserver.WriteError(w, r, http.StatusNotFound, string(expected))
			return
		}
	}
	// Database messages can contain area names and connection details.
	attrs := []any{"error_type", fmt.Sprintf("%T", err), "request_id", middleware.GetReqID(r.Context())}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		attrs = append(attrs, "sqlstate", pgErr.Code)
	}
	h.logger.ErrorContext(r.Context(), action, attrs...)
	httpserver.WriteError(w, r, http.StatusInternalServerError, "internal")
}
