package goalimport

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/live"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

const (
	maxDocumentBytes = 200 << 10
	// Fits the longest document even when JSON writes every byte as \uXXXX.
	maxRequestBytes = 6*maxDocumentBytes + 1<<10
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
		r.Post("/api/goals/import", h.importGoals)
	})
}

type importInput struct {
	Markdown request.Field[string] `json:"markdown"`
	DryRun   request.Field[bool]   `json:"dryRun"`
}

type invalidResponse struct {
	Error    string  `json:"error"`
	Problems []Issue `json:"problems"`
}

func (h *Handler) importGoals(w http.ResponseWriter, r *http.Request) {
	var input importInput
	if err := httpserver.ReadJSONLimit(w, r, &input, maxRequestBytes); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	if len(input.Markdown.Value) > maxDocumentBytes {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, "document_too_large")
		return
	}
	user := auth.CurrentUser(r.Context())
	// Only an explicit false writes anything.
	result, err := h.service.run(r.Context(), user.ID, user.Locale, input.Markdown.Value, input.DryRun.Or(true))
	if refused, ok := errors.AsType[invalidDocument](err); ok {
		httpserver.WriteJSON(w, r, http.StatusUnprocessableEntity,
			invalidResponse{Error: refused.Error(), Problems: refused.problems})
		return
	}
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "import goals", err)
		return
	}
	if result.DryRun {
		live.Unchanged(r.Context())
	}
	httpserver.WriteJSON(w, r, http.StatusOK, result)
}
