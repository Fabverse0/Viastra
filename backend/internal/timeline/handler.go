package timeline

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) Register(r chi.Router, requireUser func(http.Handler) http.Handler, currentUser func(context.Context) (pgtype.UUID, string)) {
	r.With(requireUser).Get("/api/timeline", func(w http.ResponseWriter, r *http.Request) {
		userID, timeZone := currentUser(r.Context())
		h.list(w, r, userID, timeZone)
	})
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request, userID pgtype.UUID, timeZone string) {
	query, err := parseListQuery(r.URL.Query())
	if err != nil {
		if refused, ok := errors.AsType[timelineError](err); ok {
			httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(refused))
			return
		}
		httpserver.WriteInternalError(w, r, h.logger, "list timeline", err)
		return
	}
	page, err := h.service.list(r.Context(), userID, timeZone, query)
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "list timeline", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, page)
}
