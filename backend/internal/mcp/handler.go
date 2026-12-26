package mcp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

// Handler serves the pages on which the user manages the access of AI programs.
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
		r.Get("/api/ai/tokens", h.listTokens)
		r.Post("/api/ai/tokens", h.createToken)
		r.Patch("/api/ai/tokens/{id}", h.patchToken)
		r.Post("/api/ai/tokens/{id}/revoke", h.revokeToken)
		r.Get("/api/ai/proposals", h.listProposals)
		r.Post("/api/ai/proposals/{id}/accept", h.decide("accept ai proposal", h.service.accept))
		r.Post("/api/ai/proposals/{id}/reject", h.decide("reject ai proposal", withoutUser(h.service.reject)))
		r.Post("/api/ai/proposals/{id}/undo", h.decide("undo ai proposal", withoutUser(h.service.undo)))
		r.Get("/api/ai/activity", h.listActivity)
	})
}

func (h *Handler) listTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := h.service.listTokens(r.Context(), auth.CurrentUser(r.Context()).ID)
	if err != nil {
		h.writeError(w, r, "list ai tokens", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string]any{"tokens": tokens})
}

type createdToken struct {
	Token Token `json:"token"`
	// Secret is what the AI program sends. It is never shown again.
	Secret string `json:"secret"`
}

func (h *Handler) createToken(w http.ResponseWriter, r *http.Request) {
	var input createInput
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	wanted, days, err := input.parse()
	if err != nil {
		h.writeError(w, r, "create ai token", err)
		return
	}
	token, secret, err := h.service.createToken(r.Context(), auth.CurrentUser(r.Context()).ID, wanted, days)
	if err != nil {
		h.writeError(w, r, "create ai token", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusCreated, createdToken{Token: token, Secret: secret})
}

func (h *Handler) patchToken(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	var input accessInput
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	token, err := h.service.patchToken(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	if err != nil {
		h.writeError(w, r, "update ai token", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, token)
}

func (h *Handler) revokeToken(w http.ResponseWriter, r *http.Request) {
	id, ok := h.pathID(w, r)
	if !ok {
		return
	}
	if err := h.service.revokeToken(r.Context(), auth.CurrentUser(r.Context()).ID, id); err != nil {
		h.writeError(w, r, "revoke ai token", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listProposals(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	status := query.Get("status")
	if status == "" {
		status = statusPending
	}
	if !slices.Contains([]string{statusPending, statusAccepted, statusRejected, statusUndone}, status) {
		h.writeError(w, r, "list ai proposals", errInvalidStatus)
		return
	}
	page, err := parsePage(query)
	if err != nil {
		h.writeError(w, r, "list ai proposals", err)
		return
	}
	proposals, err := h.service.listProposals(r.Context(), auth.CurrentUser(r.Context()).ID, status, page)
	if err != nil {
		h.writeError(w, r, "list ai proposals", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, proposals)
}

type decision func(ctx context.Context, user auth.User, id pgtype.UUID) (Proposal, error)

func withoutUser(run func(ctx context.Context, userID, id pgtype.UUID) (Proposal, error)) decision {
	return func(ctx context.Context, user auth.User, id pgtype.UUID) (Proposal, error) {
		return run(ctx, user.ID, id)
	}
}

func (h *Handler) decide(action string, run decision) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := h.pathID(w, r)
		if !ok {
			return
		}
		proposal, err := run(r.Context(), auth.CurrentUser(r.Context()), id)
		if err != nil {
			h.writeError(w, r, action, err)
			return
		}
		httpserver.WriteJSON(w, r, http.StatusOK, proposal)
	}
}

func (h *Handler) listActivity(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	page, err := parsePage(query)
	if err != nil {
		h.writeError(w, r, "list ai activity", err)
		return
	}
	var tokenID pgtype.UUID
	if raw := query.Get("tokenId"); raw != "" {
		var ok bool
		if tokenID, ok = request.ParseID(raw); !ok {
			h.writeError(w, r, "list ai activity", errInvalidTokenID)
			return
		}
	}
	activity, err := h.service.listActivity(r.Context(), auth.CurrentUser(r.Context()).ID, tokenID, page)
	if err != nil {
		h.writeError(w, r, "list ai activity", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, activity)
}

func (h *Handler) pathID(w http.ResponseWriter, r *http.Request) (pgtype.UUID, bool) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, string(errNotFound))
	}
	return id, ok
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, action string, err error) {
	refused, ok := errors.AsType[apiError](err)
	if !ok {
		httpserver.WriteInternalError(w, r, h.logger, action, err)
		return
	}
	status := http.StatusUnprocessableEntity
	switch refused {
	case errNotFound:
		status = http.StatusNotFound
	case errTooManyTokens, errTokenInactive, errAlreadyDecided, errNotAccepted, errAreaArchived:
		status = http.StatusConflict
	}
	httpserver.WriteError(w, r, status, string(refused))
}
