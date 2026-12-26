package wakatime

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations"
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
		r.Post("/api/integrations/wakatime/connect", h.connect)
		r.Get("/api/integrations/wakatime/coding-time", h.summarize)
	})
}

func (h *Handler) connect(w http.ResponseWriter, r *http.Request) {
	token, ok := integrations.ReadToken(w, r)
	if !ok {
		return
	}
	connected, err := h.service.connect(r.Context(), auth.CurrentUser(r.Context()), token)
	if err != nil {
		h.writeError(w, r, "connect WakaTime", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, connected)
}

func (h *Handler) summarize(w http.ResponseWriter, r *http.Request) {
	from, okFrom := parseDate(r.URL.Query().Get("from"))
	to, okTo := parseDate(r.URL.Query().Get("to"))
	if !okFrom || !okTo {
		h.writeError(w, r, "summarize coding time", errInvalidRange)
		return
	}
	summary, err := h.service.Summarize(r.Context(), auth.CurrentUser(r.Context()).ID, from, to)
	if err != nil {
		h.writeError(w, r, "summarize coding time", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, summary)
}

func parseDate(raw string) (time.Time, bool) {
	date, err := time.Parse(time.DateOnly, raw)
	return date, err == nil && date.Year() >= 1
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, action string, err error) {
	if code, ok := errors.AsType[wakatimeError](err); ok {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(code))
		return
	}
	if integrations.WriteConnectError(w, r, err) {
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, action, err)
}
