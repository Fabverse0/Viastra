package dataimport

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/Fabverse0/viastra/backend/internal/auth"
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
)

// Handler accepts the upload.
type Handler struct {
	service *Service
	logger  *slog.Logger
	// running holds the IDs of the users whose import is not finished. An upload is
	// kept in memory, so one user gets one at a time.
	running sync.Map
}

func NewHandler(service *Service, logger *slog.Logger) *Handler {
	return &Handler{service: service, logger: logger}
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

	// A writer without deadlines, as in tests, is fine too.
	connection := http.NewResponseController(w)
	_ = connection.SetReadDeadline(time.Now().Add(uploadTimeout))
	file, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUploadBytes))
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		httpserver.WriteError(w, r, http.StatusRequestEntityTooLarge, archive.ErrTooLarge.Error())
		return
	}
	if err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "upload_failed")
		return
	}

	// The server keeps reading to notice a client that leaves. A deadline that passes
	// during the import would look like one.
	_ = connection.SetReadDeadline(time.Time{})
	ctx, cancel := context.WithTimeout(r.Context(), importTimeout)
	defer cancel()
	result, err := h.service.run(ctx, user.ID, file, dryRun)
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
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "import data", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, result)
}
