package manifesting

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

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
		r.Get("/api/affirmations", h.listAffirmations)
		r.Post("/api/affirmations", h.createAffirmation)
		r.Get("/api/affirmations/today", h.todaysAffirmation)
		r.Get("/api/affirmations/{id}", h.getAffirmation)
		r.Patch("/api/affirmations/{id}", h.patchAffirmation)

		r.Get("/api/vision-items", h.listVisionItems)
		r.Post("/api/vision-items", h.createVisionItem)
		r.Put("/api/vision-items/order", h.reorderVisionItems)
		r.Get("/api/vision-items/{id}", h.getVisionItem)
		r.Patch("/api/vision-items/{id}", h.patchVisionItem)

		r.Get("/api/wishlist", h.listWishlist)
		r.Post("/api/wishlist", h.createWishlistItem)
		r.Get("/api/wishlist/{id}", h.getWishlistItem)
		r.Patch("/api/wishlist/{id}", h.patchWishlistItem)
		r.Post("/api/wishlist/{id}/promote", h.promote)
	})
}

func (h *Handler) listAffirmations(w http.ResponseWriter, r *http.Request) {
	archived, err := boolFilter(r.URL.Query(), "archived", errInvalidArchived)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	affirmations, err := h.service.listAffirmations(r.Context(), auth.CurrentUser(r.Context()).ID, archived.Bool)
	h.respond(w, r, http.StatusOK, map[string]any{"affirmations": affirmations}, err)
}

func (h *Handler) todaysAffirmation(w http.ResponseWriter, r *http.Request) {
	daily, err := h.service.todaysAffirmation(r.Context(), auth.CurrentUser(r.Context()))
	h.respond(w, r, http.StatusOK, daily, err)
}

func (h *Handler) getAffirmation(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	if !ok {
		return
	}
	affirmation, err := h.service.getAffirmation(r.Context(), auth.CurrentUser(r.Context()).ID, id)
	h.respond(w, r, http.StatusOK, affirmation, err)
}

func (h *Handler) createAffirmation(w http.ResponseWriter, r *http.Request) {
	var input affirmationInput
	if !readBody(w, r, &input) {
		return
	}
	affirmation, err := h.service.createAffirmation(r.Context(), auth.CurrentUser(r.Context()).ID, input)
	h.respond(w, r, http.StatusCreated, affirmation, err)
}

func (h *Handler) patchAffirmation(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	var input affirmationPatch
	if !ok || !readBody(w, r, &input) {
		return
	}
	affirmation, err := h.service.patchAffirmation(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	h.respond(w, r, http.StatusOK, affirmation, err)
}

func (h *Handler) listVisionItems(w http.ResponseWriter, r *http.Request) {
	params, err := visionListParams(auth.CurrentUser(r.Context()).ID, r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	items, err := h.service.listVisionItems(r.Context(), params)
	h.respond(w, r, http.StatusOK, map[string]any{"items": items}, err)
}

func (h *Handler) getVisionItem(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	if !ok {
		return
	}
	item, err := h.service.getVisionItem(r.Context(), auth.CurrentUser(r.Context()).ID, id)
	h.respond(w, r, http.StatusOK, item, err)
}

func (h *Handler) createVisionItem(w http.ResponseWriter, r *http.Request) {
	var input visionFields
	if !readBody(w, r, &input) {
		return
	}
	item, err := h.service.createVisionItem(r.Context(), auth.CurrentUser(r.Context()).ID, input)
	h.respond(w, r, http.StatusCreated, item, err)
}

func (h *Handler) patchVisionItem(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	var input visionPatch
	if !ok || !readBody(w, r, &input) {
		return
	}
	item, err := h.service.patchVisionItem(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	h.respond(w, r, http.StatusOK, item, err)
}

func (h *Handler) reorderVisionItems(w http.ResponseWriter, r *http.Request) {
	var input struct {
		IDs []request.Field[string] `json:"ids"`
	}
	if !readBody(w, r, &input) {
		return
	}
	if input.IDs == nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	ids := make([]pgtype.UUID, 0, len(input.IDs))
	for _, raw := range input.IDs {
		id, ok := request.ParseID(raw.Value)
		if !ok {
			h.writeError(w, r, errOrderOutdated)
			return
		}
		ids = append(ids, id)
	}
	if err := h.service.reorderVisionItems(r.Context(), auth.CurrentUser(r.Context()).ID, ids); err != nil {
		h.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) listWishlist(w http.ResponseWriter, r *http.Request) {
	params, err := wishlistListParams(auth.CurrentUser(r.Context()).ID, r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	items, err := h.service.listWishlist(r.Context(), params)
	h.respond(w, r, http.StatusOK, map[string]any{"items": items}, err)
}

func (h *Handler) getWishlistItem(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	if !ok {
		return
	}
	item, err := h.service.getWishlistItem(r.Context(), auth.CurrentUser(r.Context()).ID, id)
	h.respond(w, r, http.StatusOK, item, err)
}

func (h *Handler) createWishlistItem(w http.ResponseWriter, r *http.Request) {
	var input wishlistFields
	if !readBody(w, r, &input) {
		return
	}
	item, err := h.service.createWishlistItem(r.Context(), auth.CurrentUser(r.Context()).ID, input)
	h.respond(w, r, http.StatusCreated, item, err)
}

func (h *Handler) patchWishlistItem(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	var input wishlistPatch
	if !ok || !readBody(w, r, &input) {
		return
	}
	item, err := h.service.patchWishlistItem(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	h.respond(w, r, http.StatusOK, item, err)
}

func (h *Handler) promote(w http.ResponseWriter, r *http.Request) {
	id, ok := readRouteID(w, r)
	var input promoteInput
	if !ok || !readBody(w, r, &input) {
		return
	}
	item, err := h.service.promote(r.Context(), auth.CurrentUser(r.Context()).ID, id, input)
	h.respond(w, r, http.StatusOK, item, err)
}

func readRouteID(w http.ResponseWriter, r *http.Request) (pgtype.UUID, bool) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		httpserver.WriteError(w, r, http.StatusNotFound, string(errNotFound))
	}
	return id, ok
}

func readBody(w http.ResponseWriter, r *http.Request, input any) bool {
	if err := httpserver.ReadJSONLimit(w, r, input, maxRequestBytes); err != nil {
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
	switch {
	case errors.Is(err, areas.ErrNotFound):
		err = errNotFound
	case errors.Is(err, areas.ErrArchived):
		httpserver.WriteError(w, r, http.StatusConflict, err.Error())
		return
	}
	if refused, ok := errors.AsType[manifestingError](err); ok {
		status := http.StatusUnprocessableEntity
		switch refused {
		case errNotFound:
			status = http.StatusNotFound
		case errOrderOutdated, errGoalArchived, errGoalCancelled, errRewardLocked, errAlreadyPromoted, errFulfilled, errArchived:
			status = http.StatusConflict
		}
		httpserver.WriteError(w, r, status, string(refused))
		return
	}
	// A promotion follows the rules of the goals API, with the same codes.
	if refused, ok := errors.AsType[goals.ValidationError](err); ok {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(refused))
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, "manifesting request failed", err)
}
