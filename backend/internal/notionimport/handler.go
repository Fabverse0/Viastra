package notionimport

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/live"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	importPath = "/api/import/notion"
	// A slow client or a stuck database must not keep the disk and the user's turn
	// forever.
	uploadTimeout = 10 * time.Minute
	importTimeout = 5 * time.Minute
	// Every import keeps its file on disk, whoever sends it.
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

// upload takes the file itself as the body, like the import of an own export.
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

	file, err := os.CreateTemp("", "viastra-notion-*")
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "import notion", err)
		return
	}
	defer func() {
		_ = file.Close()
		_ = os.Remove(file.Name())
	}()
	// The server lifts the deadline once it has read the body. A writer without
	// deadlines, as in tests, is fine too.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(h.uploadTimeout))
	body := &readErrors{from: http.MaxBytesReader(w, r.Body, h.service.limits.upload)}
	size, err := io.Copy(file, body)
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		httpserver.WriteError(w, r, http.StatusRequestEntityTooLarge, errTooLarge.Error())
		return
	}
	if err != nil && body.failed {
		httpserver.WriteError(w, r, http.StatusBadRequest, "upload_failed")
		return
	}
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "import notion", err)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.importTimeout)
	defer cancel()
	result, err := h.service.run(ctx, user, file, size, dryRun)
	if refused, ok := errors.AsType[fileError](err); ok {
		status := http.StatusUnprocessableEntity
		if refused == errTooLarge {
			status = http.StatusRequestEntityTooLarge
		}
		httpserver.WriteError(w, r, status, refused.Error())
		return
	}
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		httpserver.WriteError(w, r, http.StatusServiceUnavailable, "import_timeout")
		return
	}
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "import notion", err)
		return
	}
	if dryRun {
		live.Unchanged(r.Context())
	}
	httpserver.WriteJSON(w, r, http.StatusOK, result)
}

// readErrors tells a broken upload from a full disk.
type readErrors struct {
	from   io.Reader
	failed bool
}

func (r *readErrors) Read(p []byte) (int, error) {
	n, err := r.from.Read(p)
	r.failed = err != nil && !errors.Is(err, io.EOF)
	return n, err
}
