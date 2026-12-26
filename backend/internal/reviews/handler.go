package reviews

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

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
		r.Get("/api/reviews", h.list)
		r.Get("/api/reviews/focus", h.focus)
		r.Get("/api/reviews/{kind}/{date}", h.detail)
		r.Patch("/api/reviews/{kind}/{date}", h.detail)
	})
}

func (h *Handler) detail(w http.ResponseWriter, r *http.Request) {
	kind := chi.URLParam(r, "kind")
	date, ok := parseDate(chi.URLParam(r, "date"))
	if !ok || !validKind(kind) {
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found")
		return
	}
	var input patchInput
	if r.Method == http.MethodPatch {
		if err := httpserver.ReadJSONLimit(w, r, &input, maxRequestBytes); err != nil {
			httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
			return
		}
	}
	detail, err := h.service.review(r.Context(), auth.CurrentUser(r.Context()), kind, date, input)
	if err != nil {
		h.writeError(w, r, "read or patch review", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, detail)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	query, err := parseListQuery(r.URL.Query())
	if err != nil {
		h.writeError(w, r, "parse review list query", err)
		return
	}
	page, err := h.service.list(r.Context(), auth.CurrentUser(r.Context()).ID, query)
	if err != nil {
		h.writeError(w, r, "list reviews", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, page)
}

func (h *Handler) focus(w http.ResponseWriter, r *http.Request) {
	focus, err := h.service.focus(r.Context(), auth.CurrentUser(r.Context()))
	if err != nil {
		h.writeError(w, r, "get review focus", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, focus)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, action string, err error) {
	if refused, ok := errors.AsType[reviewError](err); ok {
		status := http.StatusUnprocessableEntity
		if refused == errStaleEdit {
			status = http.StatusConflict
		}
		httpserver.WriteError(w, r, status, string(refused))
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, action, err)
}
