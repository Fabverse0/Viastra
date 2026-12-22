package goals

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
		r.Get("/api/goals", h.list)
		r.Post("/api/goals", h.create)
		r.Get("/api/goals/{id}", h.detail)
		r.Patch("/api/goals/{id}", h.patch)
		r.Get("/api/goals/{id}/entries", h.listEntries)
		r.Post("/api/goals/{id}/entries", h.createEntry)
		r.Patch("/api/goal-entries/{id}", h.patchEntry)
		r.Post("/api/goals/{id}/milestones", h.createMilestone)
		r.Put("/api/goals/{id}/milestones/order", h.reorderMilestones)
		r.Patch("/api/milestones/{id}", h.patchMilestone)
	})
}

type listResponse struct {
	Goals []Goal `json:"goals"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	params, err := listParams(auth.CurrentUser(r.Context()).ID, r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	goals, err := h.service.list(r.Context(), params)
	h.respond(w, r, http.StatusOK, listResponse{Goals: goals}, err)
}

func (h *Handler) detail(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	if !ok {
		return
	}
	detail, err := h.service.detail(r.Context(), auth.CurrentUser(r.Context()).ID, id)
	h.respond(w, r, http.StatusOK, detail, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input goalFields
	if !readBody(w, r, &input) {
		return
	}
	goal, err := h.service.create(r.Context(), auth.CurrentUser(r.Context()).ID, input)
	h.respond(w, r, http.StatusCreated, goal, err)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	var input goalPatch
	if !ok || !readBody(w, r, &input) {
		return
	}
	goal, err := h.service.patch(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	h.respond(w, r, http.StatusOK, goal, err)
}

func (h *Handler) createMilestone(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	var input milestoneFields
	if !ok || !readBody(w, r, &input) {
		return
	}
	milestone, err := h.service.createMilestone(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	h.respond(w, r, http.StatusCreated, milestone, err)
}

func (h *Handler) listEntries(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	if !ok {
		return
	}
	params, err := entryListParams(auth.CurrentUser(r.Context()).ID, id, r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	page, err := h.service.listEntries(r.Context(), params)
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) createEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	var input entryFields
	if !ok || !readBody(w, r, &input) {
		return
	}
	entry, err := h.service.createEntry(r.Context(), auth.CurrentUser(r.Context()), id, input)
	h.respond(w, r, http.StatusCreated, entry, err)
}

func (h *Handler) patchEntry(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	var input entryPatch
	if !ok || !readBody(w, r, &input) {
		return
	}
	entry, err := h.service.patchEntry(r.Context(), auth.CurrentUser(r.Context()), id, input)
	h.respond(w, r, http.StatusOK, entry, err)
}

func (h *Handler) patchMilestone(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	var input milestonePatch
	if !ok || !readBody(w, r, &input) {
		return
	}
	milestone, err := h.service.patchMilestone(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	h.respond(w, r, http.StatusOK, milestone, err)
}

func (h *Handler) reorderMilestones(w http.ResponseWriter, r *http.Request) {
	goalID, ok := readRouteID(w, r)
	if !ok {
		return
	}
	var input struct {
		IDs []request.Field[string] `json:"ids"`
	}
	if !readBody(w, r, &input) {
		return
	}
	if input.IDs == nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	ids := make([]pgtype.UUID, 0, len(input.IDs))
	for _, raw := range input.IDs {
		id, ok := request.ParseID(raw.Value)
		if !ok {
			h.writeError(w, r, errOrderOutdated)
			return
		}
		ids = append(ids, id)
	}
	if err := h.service.reorderMilestones(r.Context(), auth.CurrentUser(r.Context()).ID, goalID, ids); err != nil {
		h.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func readRouteID(w http.ResponseWriter, r *http.Request) (pgtype.UUID, bool) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, string(errNotFound))
	}
	return id, ok
}

func readBody(w http.ResponseWriter, r *http.Request, input any) bool {
	if err := httpserver.ReadJSON(w, r, input); err != nil {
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
	case errors.Is(err, areas.ErrArchived), errors.Is(err, errOrderOutdated), errors.Is(err, errGoalNotLoggable):
		httpserver.WriteError(w, r, http.StatusConflict, err.Error())
		return
	}
	var expected goalError
	if errors.As(err, &expected) {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(expected))
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, "goals request failed", err)
}
