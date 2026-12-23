package dataimport

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/live"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	importPath     = "/api/import"
	maxUploadBytes = 64 << 20
	// A slow client or a stuck database must not keep the memory, the lock and the
	// user's turn forever.
	uploadTimeout = 10 * time.Minute
	importTimeout = 5 * time.Minute
	// Every import keeps its upload and its rows in memory, whoever sends it.
	maxRunning = 2
)

// Handler accepts the upload.
type Handler struct {
	service *Service
	logger  *slog.Logger
	// running holds the IDs of the users whose import is not finished, so that one user
	// cannot take every slot.
	running sync.Map
	slots   chan struct{}

	uploadTimeout, importTimeout time.Duration
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{
		service: service, logger: logger, slots: make(chan struct{}, maxRunning),
		uploadTimeout: uploadTimeout, importTimeout: importTimeout,
	}
}

// Register adds the route behind requireUser.
func (h *Handler) Register(r chi.Router, requireUser func(http.Handler) http.Handler) {
	r.With(requireUser).Post(importPath, h.upload)
}

type invalidResponse struct {
	Error    string            `json:"error"`
	Problems []archive.Problem `json:"problems"`
	HasMore  bool              `json:"hasMore"`
}

// upload takes the file itself as the body. JSON or a form around it would only make
// it larger.
func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	// Only an explicit false writes anything.
	var dryRun bool
	switch r.URL.Query().Get("dryRun") {
	case "", "true":
		dryRun = true
	case "false":
	default:
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, "invalid_dry_run")
		return
	}
	user := auth.CurrentUser(r.Context())
	if _, busy := h.running.LoadOrStore(user.ID, true); busy {
		httpserver.WriteError(w, r, http.StatusConflict, "import_in_progress")
		return
	}
	defer h.running.Delete(user.ID)
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		httpserver.WriteError(w, r, http.StatusServiceUnavailable, "server_busy")
		return
	}

	// The server lifts the deadline once it has read the body. A writer without
	// deadlines, as in tests, is fine too.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(h.uploadTimeout))
	file := bytes.NewBuffer(make([]byte, 0, min(max(r.ContentLength, 0), maxUploadBytes)+bytes.MinRead))
	_, err := file.ReadFrom(http.MaxBytesReader(w, r.Body, maxUploadBytes))
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		httpserver.WriteError(w, r, http.StatusRequestEntityTooLarge, archive.ErrTooLarge.Error())
		return
	}
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "upload_failed")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.importTimeout)
	defer cancel()
	result, err := h.service.run(ctx, user.ID, file.Bytes(), dryRun)
	if invalid, ok := errors.AsType[invalidFile](err); ok {
		httpserver.WriteJSON(w, r, http.StatusUnprocessableEntity,
			invalidResponse{Error: invalid.Error(), Problems: invalid.problems, HasMore: invalid.hasMore})
		return
	}
	if refused, ok := errors.AsType[archive.ReadError](err); ok {
		status := http.StatusUnprocessableEntity
		switch refused {
		case archive.ErrTooLarge:
			status = http.StatusRequestEntityTooLarge
		case archive.ErrNotEmpty:
			status = http.StatusConflict
		}
		httpserver.WriteError(w, r, status, refused.Error())
		return
	}
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		httpserver.WriteError(w, r, http.StatusServiceUnavailable, "import_timeout")
		return
	}
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "import data", err)
		return
	}
	if dryRun {
		live.Unchanged(r.Context())
	}
	httpserver.WriteJSON(w, r, http.StatusOK, result)
}
