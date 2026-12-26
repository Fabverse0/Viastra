package github

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations"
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
		r.Post("/api/integrations/github/connect", h.connect)
		r.Get("/api/integrations/github/repos", h.list)
		r.Patch("/api/integrations/github/repos/{id}", h.choose)
	})
}

func (h *Handler) connect(w http.ResponseWriter, r *http.Request) {
	token, ok := integrations.ReadToken(w, r)
	if !ok {
		return
	}
	connected, err := h.service.connect(r.Context(), auth.CurrentUser(r.Context()).ID, token)
	if err != nil {
		h.writeError(w, r, "connect GitHub", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, connected)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	repos, err := h.service.list(r.Context(), auth.CurrentUser(r.Context()).ID)
	if err != nil {
		h.writeError(w, r, "list repositories", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string][]Repo{"repos": repos})
}

type chooseInput struct {
	PortfolioCandidate request.Field[bool] `json:"portfolioCandidate"`
	InTimeline         request.Field[bool] `json:"inTimeline"`
}

func (h *Handler) choose(w http.ResponseWriter, r *http.Request) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		h.writeError(w, r, "change repository", errNotFound)
		return
	}
	var input chooseInput
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	var chosen choices
	if input.PortfolioCandidate.Set {
		chosen.portfolioCandidate = &input.PortfolioCandidate.Value
	}
	if input.InTimeline.Set {
		chosen.inTimeline = &input.InTimeline.Value
	}
	repo, err := h.service.choose(r.Context(), auth.CurrentUser(r.Context()).ID, id, chosen)
	if err != nil {
		h.writeError(w, r, "change repository", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, repo)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, action string, err error) {
	if code, ok := errors.AsType[githubError](err); ok {
		status := http.StatusUnprocessableEntity
		if code == errNotFound {
			status = http.StatusNotFound
		}
		httpserver.WriteError(w, r, status, string(code))
		return
	}
	if integrations.WriteConnectError(w, r, err) {
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, action, err)
}
