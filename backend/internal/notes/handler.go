package notes

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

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
		r.Get("/api/notes", h.list)
		r.Post("/api/notes", h.create)
		r.Get("/api/notes/{id}", h.get)
		r.Patch("/api/notes/{id}", h.patch)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	query, err := parseListQuery(r.URL.Query())
	if err != nil {
		h.writeError(w, r, "list notes", err)
		return
	}
	page, err := h.service.list(r.Context(), auth.CurrentUser(r.Context()).ID, query)
	if err != nil {
		h.writeError(w, r, "list notes", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, page)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, string(errNotFound))
		return
	}
	note, err := h.service.get(r.Context(), auth.CurrentUser(r.Context()).ID, id)
	if err != nil {
		h.writeError(w, r, "get note", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, note)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input noteFields
	if err := httpserver.ReadJSONLimit(w, r, &input, maxRequestBytes); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	note, err := h.service.create(r.Context(), auth.CurrentUser(r.Context()).ID, input)
	if err != nil {
		h.writeError(w, r, "create note", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, note)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, string(errNotFound))
		return
	}
	var input patchInput
	if err := httpserver.ReadJSONLimit(w, r, &input, maxRequestBytes); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	note, err := h.service.patch(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	if err != nil {
		h.writeError(w, r, "update note", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, note)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, action string, err error) {
	var expected noteError
	if errors.As(err, &expected) {
		status := http.StatusUnprocessableEntity
		switch expected {
		case errNotFound:
			status = http.StatusNotFound
		case errStaleEdit:
			status = http.StatusConflict
		}
		httpserver.WriteError(w, r, status, string(expected))
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, action, err)
}
