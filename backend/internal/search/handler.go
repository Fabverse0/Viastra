package search

import (
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	defaultLimit = 30
	maxLimit     = 100
)

// A searchError is a refused request. Its text is the code sent to the client.
type searchError string

func (e searchError) Error() string { return string(e) }

const (
	errInvalidQuery searchError = "invalid_query"
	errInvalidTypes searchError = "invalid_types"
	errInvalidLimit searchError = "invalid_limit"
)

type Handler struct {
	service *Service
	logger  *slog.Logger
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
}

func (h *Handler) Register(r chi.Router, requireUser func(http.Handler) http.Handler) {
	r.With(requireUser).Get("/api/search", h.search)
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	input, err := h.service.parseInput(r.URL.Query())
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	found, err := h.service.search(r.Context(), auth.CurrentUser(r.Context()).ID, input)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, found)
}

type searchInput struct {
	text  string
	types []string
	limit int32
}

// parseInput leaves checking the text to package fulltext.
func (s *Service) parseInput(values url.Values) (searchInput, error) {
	input := searchInput{text: values.Get("q"), limit: defaultLimit}
	if raw := values.Get("types"); raw != "" {
		input.types = strings.Split(raw, ",")
		for _, kind := range input.types {
			if s.sources[kind] == nil {
				return searchInput{}, errInvalidTypes
			}
		}
	} else {
		input.types = slices.Collect(maps.Keys(s.sources))
	}
	// A repeated type must not repeat its results.
	slices.Sort(input.types)
	input.types = slices.Compact(input.types)
	if raw := values.Get("limit"); raw != "" {
		limit, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || limit < 1 || limit > maxLimit {
			return searchInput{}, errInvalidLimit
		}
		input.limit = int32(limit)
	}
	return input, nil
}

func (h *Handler) writeError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, fulltext.ErrInvalidQuery) {
		err = errInvalidQuery
	}
	if refused, ok := errors.AsType[searchError](err); ok {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, string(refused))
		return
	}
	httpserver.WriteInternalError(w, r, h.logger, "search", err)
}
