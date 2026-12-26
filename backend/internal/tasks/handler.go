package tasks

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/goals"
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
		r.Get("/api/tasks", h.list)
		r.Post("/api/tasks", h.create)
		r.Get("/api/tasks/consistency", h.consistency)
		r.Get("/api/tasks/day/{date}", h.day)
		r.Get("/api/tasks/{id}", h.get)
		r.Patch("/api/tasks/{id}", h.patch)
		r.Put("/api/tasks/{id}/occurrences/{date}", h.occurrence)
		r.Patch("/api/tasks/{id}/occurrences/{date}", h.patchOccurrence)
		r.Get("/api/focus", h.focusDays)
		r.Put("/api/focus/{date}", h.focus)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	user := auth.CurrentUser(r.Context())
	params, err := listParams(user.ID, r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	unscheduled, err := unscheduledOnly(r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	page, err := h.service.list(r.Context(), user, params, unscheduled)
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in taskFields
	if err := httpserver.ReadJSONLimit(w, r, &in, maxRequestBytes); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	task, err := h.service.create(r.Context(), auth.CurrentUser(r.Context()), in)
	h.respond(w, r, http.StatusCreated, task, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		h.writeError(w, r, errNotFound)
		return
	}
	task, err := h.service.get(r.Context(), auth.CurrentUser(r.Context()).ID, id)
	h.respond(w, r, http.StatusOK, task, err)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		h.writeError(w, r, errNotFound)
		return
	}
	var in patchInput
	if err := httpserver.ReadJSONLimit(w, r, &in, maxRequestBytes); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	task, err := h.service.patch(r.Context(), auth.CurrentUser(r.Context()), id, in)
	h.respond(w, r, http.StatusOK, task, err)
}

func (h *Handler) day(w http.ResponseWriter, r *http.Request) {
	date, ok := parseDate(chi.URLParam(r, "date"))
	if !ok {
		h.writeError(w, r, errNotFound)
		return
	}
	response, err := h.service.day(r.Context(), auth.CurrentUser(r.Context()), date)
	h.respond(w, r, http.StatusOK, response, err)
}

func (h *Handler) consistency(w http.ResponseWriter, r *http.Request) {
	days, err := consistencyDays(r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	response, err := h.service.consistency(r.Context(), auth.CurrentUser(r.Context()), days)
	h.respond(w, r, http.StatusOK, response, err)
}

func (h *Handler) focusDays(w http.ResponseWriter, r *http.Request) {
	from, to, err := focusRange(r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	response, err := h.service.focusDays(r.Context(), auth.CurrentUser(r.Context()).ID, from, to)
	h.respond(w, r, http.StatusOK, response, err)
}

func (h *Handler) occurrence(w http.ResponseWriter, r *http.Request) {
	id, idOK := request.ParseID(chi.URLParam(r, "id"))
	date, dateOK := parseDate(chi.URLParam(r, "date"))
	if !idOK || !dateOK {
		h.writeError(w, r, errNotFound)
		return
	}
	var in occurrenceInput
	if err := httpserver.ReadJSON(w, r, &in); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	response, err := h.service.setOccurrence(r.Context(), auth.CurrentUser(r.Context()), id, date, in.Status.Value)
	h.respond(w, r, http.StatusOK, response, err)
}

func (h *Handler) patchOccurrence(w http.ResponseWriter, r *http.Request) {
	id, idOK := request.ParseID(chi.URLParam(r, "id"))
	date, dateOK := parseDate(chi.URLParam(r, "date"))
	if !idOK || !dateOK {
		h.writeError(w, r, errNotFound)
		return
	}
	var in occurrencePatch
	if err := httpserver.ReadJSON(w, r, &in); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	response, err := h.service.planOccurrence(r.Context(), auth.CurrentUser(r.Context()), id, date, in)
	h.respond(w, r, http.StatusOK, response, err)
}

func (h *Handler) focus(w http.ResponseWriter, r *http.Request) {
	date, ok := parseDate(chi.URLParam(r, "date"))
	if !ok {
		h.writeError(w, r, errNotFound)
		return
	}
	var in focusInput
	if err := httpserver.ReadJSON(w, r, &in); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	ids, err := in.ids()
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	response, err := h.service.replaceFocus(r.Context(), auth.CurrentUser(r.Context()), date, ids)
	h.respond(w, r, http.StatusOK, response, err)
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
	case errors.Is(err, errNotFound), errors.Is(err, areas.ErrNotFound), errors.Is(err, goals.ErrMilestoneNotFound):
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found")
	case errors.Is(err, areas.ErrArchived), errors.Is(err, goals.ErrMilestoneArchived),
		errors.Is(err, errTaskArchived), errors.Is(err, errOccurrenceExists):
		httpserver.WriteError(w, r, http.StatusConflict, err.Error())
	default:
		if invalid, ok := errors.AsType[ValidationError](err); ok {
			httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(invalid))
			return
		}
		httpserver.WriteInternalError(w, r, h.logger, "tasks request failed", err)
	}
}
