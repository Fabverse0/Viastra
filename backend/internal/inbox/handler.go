package inbox

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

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
		r.Get("/api/inbox", h.list)
		r.Post("/api/inbox", h.create)
		r.Patch("/api/inbox/{id}", h.patch)
		r.Post("/api/inbox/{id}/process", h.process)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	query, err := parseListQuery(r.URL.Query())
	if err != nil {
		h.writeError(w, r, "list inbox", err)
		return
	}
	page, err := h.service.list(r.Context(), auth.CurrentUser(r.Context()).ID, query)
	if err != nil {
		h.writeError(w, r, "list inbox", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, page)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input createInput
	if err := httpserver.ReadJSONLimit(w, r, &input, maxRequestBytes); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	item, err := h.service.create(r.Context(), auth.CurrentUser(r.Context()).ID, input)
	if err != nil {
		h.writeError(w, r, "create inbox item", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, item)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := itemID(w, r)
	if !ok {
		return
	}
	var input patchInput
	if err := httpserver.ReadJSONLimit(w, r, &input, maxRequestBytes); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	item, err := h.service.patch(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	if err != nil {
		h.writeError(w, r, "update inbox item", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, item)
}

func (h *Handler) process(w http.ResponseWriter, r *http.Request) {
	id, ok := itemID(w, r)
	if !ok {
		return
	}
	var input processInput
	if err := httpserver.ReadJSONLimit(w, r, &input, maxRequestBytes); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	item, err := h.service.process(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	if err != nil {
		h.writeError(w, r, "process inbox item", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, item)
}

// itemID answers 404 itself when the path does not hold an ID.
func itemID(w http.ResponseWriter, r *http.Request) (pgtype.UUID, bool) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, string(errNotFound))
	}
	return id, ok
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, action string, err error) {
	if refused, ok := errors.AsType[inboxError](err); ok {
		status := http.StatusUnprocessableEntity
		switch refused {
		case errNotFound:
			status = http.StatusNotFound
		case errAlreadyProcessed, errArchived:
			status = http.StatusConflict
		}
		httpserver.WriteError(w, r, status, string(refused))
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, action, err)
}
