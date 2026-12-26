package calendar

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
		r.Get("/api/calendar", h.calendar)
		r.Get("/api/calendar/events", h.list)
		r.Post("/api/calendar/events", h.create)
		r.Get("/api/calendar/events/{id}", h.get)
		r.Patch("/api/calendar/events/{id}", h.patch)
		r.Patch("/api/calendar/events/{id}/occurrences/{date}", h.patchOccurrence)
	})
}

func (h *Handler) calendar(w http.ResponseWriter, r *http.Request) {
	from, to, err := calendarRange(r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	response, err := h.service.between(r.Context(), auth.CurrentUser(r.Context()), from, to)
	h.respond(w, r, http.StatusOK, response, err)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	user := auth.CurrentUser(r.Context())
	params, err := listParams(user.ID, r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	page, err := h.service.list(r.Context(), user, params)
	h.respond(w, r, http.StatusOK, page, err)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in eventFields
	if !readJSON(w, r, &in) {
		return
	}
	event, err := h.service.create(r.Context(), auth.CurrentUser(r.Context()), in)
	h.respond(w, r, http.StatusCreated, event, err)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := h.eventID(w, r)
	if !ok {
		return
	}
	event, err := h.service.get(r.Context(), auth.CurrentUser(r.Context()), id)
	h.respond(w, r, http.StatusOK, event, err)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	id, ok := h.eventID(w, r)
	if !ok {
		return
	}
	var in eventPatch
	if !readJSON(w, r, &in) {
		return
	}
	event, err := h.service.patch(r.Context(), auth.CurrentUser(r.Context()), id, in)
	h.respond(w, r, http.StatusOK, event, err)
}

func (h *Handler) patchOccurrence(w http.ResponseWriter, r *http.Request) {
	id, ok := h.eventID(w, r)
	if !ok {
		return
	}
	date, ok := parseDate(chi.URLParam(r, "date"))
	if !ok {
		h.writeError(w, r, errNotFound)
		return
	}
	var in occurrencePatch
	if !readJSON(w, r, &in) {
		return
	}
	event, err := h.service.patchOccurrence(r.Context(), auth.CurrentUser(r.Context()), id, date, in)
	h.respond(w, r, http.StatusOK, event, err)
}

func (h *Handler) eventID(w http.ResponseWriter, r *http.Request) (id pgtype.UUID, ok bool) {
	if id, ok = request.ParseID(chi.URLParam(r, "id")); !ok {
		h.writeError(w, r, errNotFound)
	}
	return id, ok
}

func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := httpserver.ReadJSONLimit(w, r, dst, maxRequestBytes); err != nil {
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
	if errors.Is(err, errNotFound) || errors.Is(err, areas.ErrNotFound) {
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if errors.Is(err, areas.ErrArchived) || errors.Is(err, errArchived) {
		httpserver.WriteError(w, r, http.StatusConflict, err.Error())
		return
	}
	if refused, ok := errors.AsType[calendarError](err); ok {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(refused))
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, "calendar request failed", err)
}
