package dailylog

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgconn"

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
		r.Get("/api/daily-logs", h.list)
		r.Get("/api/daily-logs/today", h.today)
		r.Get("/api/daily-logs/{date}", h.get)
		r.Patch("/api/daily-logs/{date}", h.patch)
	})
}

type listResponse struct {
	DailyLogs []Log `json:"dailyLogs"`
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	from, fromOK := parseDate(r.URL.Query().Get("from"))
	to, toOK := parseDate(r.URL.Query().Get("to"))
	if !fromOK || !toOK {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(errInvalidRange))
		return
	}
	logs, err := h.service.List(r.Context(), auth.CurrentUser(r.Context()).ID, from, to)
	if err != nil {
		h.writeError(w, r, "list daily logs", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, listResponse{DailyLogs: logs})
}

func (h *Handler) today(w http.ResponseWriter, r *http.Request) {
	log, err := h.service.Today(r.Context(), auth.CurrentUser(r.Context()))
	if err != nil {
		h.writeError(w, r, "get today's log", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, log)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	date, ok := parseDate(chi.URLParam(r, "date"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found")
		return
	}
	log, err := h.service.Get(r.Context(), auth.CurrentUser(r.Context()), date)
	if err != nil {
		h.writeError(w, r, "get daily log", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, log)
}

func (h *Handler) patch(w http.ResponseWriter, r *http.Request) {
	date, ok := parseDate(chi.URLParam(r, "date"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found")
		return
	}
	var input patchInput
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	log, err := h.service.patch(r.Context(), auth.CurrentUser(r.Context()), date, input)
	if err != nil {
		h.writeError(w, r, "update daily log", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, log)
}

func parseDate(raw string) (time.Time, bool) {
	date, err := time.Parse(time.DateOnly, raw)
	return date, err == nil
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, action string, err error) {
	if refused, ok := errors.AsType[logError](err); ok {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(refused))
		return
	}
	// Database messages can contain what the user wrote and connection details.
	attrs := []any{"error_type", fmt.Sprintf("%T", err), "request_id", middleware.GetReqID(r.Context())}
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		attrs = append(attrs, "sqlstate", pgErr.Code)
	}
	h.logger.ErrorContext(r.Context(), action, attrs...)
	httpserver.WriteError(w, r, http.StatusInternalServerError, "internal")
}
