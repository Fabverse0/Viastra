package obsidian

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/integrations"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// requestWorkTime is how long a request sends before the jobs take over.
const requestWorkTime = 20 * time.Second

type Handler struct {
	service *Service
	syncer  *integrations.Syncer
	logger  *slog.Logger
}

func NewHandler(service *Service, syncer *integrations.Syncer, logger *slog.Logger) *Handler {
	return &Handler{service: service, syncer: syncer, logger: logger}
}

func (h *Handler) Register(r chi.Router, requireUser func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(requireUser)
		r.Post("/api/integrations/obsidian/connect", h.connect)
		r.Get("/api/integrations/obsidian/settings", h.settings)
		r.Patch("/api/integrations/obsidian/settings", h.change)
		r.Post("/api/integrations/obsidian/sync", h.sync)
	})
}

func (h *Handler) connect(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Token      string   `json:"token"`
		Repository string   `json:"repository"`
		Folder     string   `json:"folder"`
		Parts      []string `json:"parts"`
	}
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	userID := auth.CurrentUser(r.Context()).ID
	err := h.service.connect(r.Context(), userID, connection{
		token: input.Token, repository: input.Repository, folder: input.Folder, parts: input.Parts,
	})
	if err != nil {
		h.writeError(w, r, "connect Obsidian", err)
		return
	}
	// The connection stands also when the first sync fails. Its status tells why.
	if err := h.syncer.SyncNow(r.Context(), h.service.Source(), userID, requestWorkTime); err != nil {
		if _, limited := errors.AsType[integrations.LimitedError](err); !limited {
			h.logger.ErrorContext(r.Context(), "first sync to Obsidian", "error", err)
		}
	}
	h.writeStatus(w, r)
}

func (h *Handler) sync(w http.ResponseWriter, r *http.Request) {
	userID := auth.CurrentUser(r.Context()).ID
	if _, err := h.service.integrations.Connection(r.Context(), userID, provider); err != nil {
		h.writeError(w, r, "send to Obsidian", err)
		return
	}
	if h.service.busy(userID) {
		httpserver.WriteError(w, r, http.StatusConflict, "sync_in_progress")
		return
	}
	if err := h.syncer.SyncNow(r.Context(), h.service.Source(), userID, requestWorkTime); err != nil {
		h.writeError(w, r, "send to Obsidian", err)
		return
	}
	h.writeStatus(w, r)
}

func (h *Handler) writeStatus(w http.ResponseWriter, r *http.Request) {
	status, err := h.service.integrations.Status(r.Context(), auth.CurrentUser(r.Context()).ID, provider)
	if err != nil {
		h.writeError(w, r, "read the Obsidian connection", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, status)
}

func (h *Handler) settings(w http.ResponseWriter, r *http.Request) {
	settings, err := h.service.settings(r.Context(), auth.CurrentUser(r.Context()).ID)
	if err != nil {
		h.writeError(w, r, "read the Obsidian settings", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, settings)
}

func (h *Handler) change(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Folder request.Field[string]   `json:"folder"`
		Parts  request.Field[[]string] `json:"parts"`
	}
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	var folder *string
	if input.Folder.Set {
		folder = &input.Folder.Value
	}
	var parts *[]string
	if input.Parts.Set {
		parts = &input.Parts.Value
	}
	settings, err := h.service.change(r.Context(), auth.CurrentUser(r.Context()).ID, folder, parts)
	if err != nil {
		h.writeError(w, r, "change the Obsidian settings", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, settings)
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, action string, err error) {
	if code, ok := errors.AsType[inputError](err); ok {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(code))
		return
	}
	if errors.Is(err, integrations.ErrNotConnected) {
		httpserver.WriteError(w, r, http.StatusNotFound, "not_found")
		return
	}
	if integrations.WriteConnectError(w, r, err) {
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, action, err)
}
