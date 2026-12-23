package jobs

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

type Handler struct {
	stopping context.Context
	runner   *Runner
	token    secret.Text
}

// NewHandler takes a context that ends when the server stops, which also stops
// the jobs. A caller that stops waiting does not.
func NewHandler(stopping context.Context, runner *Runner, token secret.Text) *Handler {
	return &Handler{stopping: stopping, runner: runner, token: token}
}

// Register adds the endpoint for the scheduler. Without a token there is none,
// and the path answers like any unknown one.
func (h *Handler) Register(r chi.Router) {
	if h.token.IsEmpty() {
		return
	}
	r.Post("/api/internal/jobs/run", h.run)
}

func (h *Handler) run(w http.ResponseWriter, r *http.Request) {
	if !h.authorized(r) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	defer cancel()
	defer context.AfterFunc(h.stopping, cancel)()

	results := h.runner.Run(ctx)
	httpserver.WriteJSON(w, r, statusCode(results), map[string]any{"jobs": results})
}

// statusCode is all that schedulers look at to decide whether to warn someone.
func statusCode(results []Result) int {
	if slices.ContainsFunc(results, func(result Result) bool {
		return result.Status != statusOK && result.Status != statusSkipped
	}) {
		return http.StatusInternalServerError
	}
	return http.StatusOK
}

func (h *Handler) authorized(r *http.Request) bool {
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	// Hashes have one length, so the comparison does not reveal that of the token.
	got, want := sha256.Sum256([]byte(token)), sha256.Sum256([]byte(h.token.Reveal()))
	return strings.EqualFold(scheme, "Bearer") && subtle.ConstantTimeCompare(got[:], want[:]) == 1
}
