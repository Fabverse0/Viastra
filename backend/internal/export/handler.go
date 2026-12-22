package export

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/day"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	exportPath = "/api/export"
	// A stuck database or client must not keep the snapshot, the temporary files
	// and the user's turn forever.
	buildTimeout = 2 * time.Minute
	sendTimeout  = 10 * time.Minute
)

// Handler serves the download.
type Handler struct {
	service *Service
	now     func() time.Time
	logger  *slog.Logger
	// running holds the IDs of the users whose export is not finished.
	running sync.Map
}

// NewHandler takes the clock that dates an export, normally time.Now.
func NewHandler(service *Service, now func() time.Time, logger *slog.Logger) *Handler {
	return &Handler{service: service, now: now, logger: logger}
}

// Register adds the route behind requireUser.
func (h *Handler) Register(r chi.Router, requireUser func(http.Handler) http.Handler) {
	r.With(requireUser).Get(exportPath, h.download)
}

func (h *Handler) download(w http.ResponseWriter, r *http.Request) {
	// The session cookie comes along when another site links here. Such a site
	// cannot read the answer, but it could start one export after another.
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
		httpserver.WriteError(w, r, http.StatusForbidden, "cross_site_request")
		return
	}
	user := auth.CurrentUser(r.Context())
	if _, busy := h.running.LoadOrStore(user.ID, true); busy {
		httpserver.WriteError(w, r, http.StatusConflict, "export_in_progress")
		return
	}
	defer h.running.Delete(user.ID)

	loc, err := time.LoadLocation(user.TimeZone)
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "load time zone for export", err)
		return
	}
	now := h.now()
	out, err := archive.New(now, loc)
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "start export", err)
		return
	}
	defer func() {
		if err := out.Close(); err != nil {
			h.logger.ErrorContext(r.Context(), "delete temporary export files",
				"error", err, "request_id", middleware.GetReqID(r.Context()))
		}
	}()

	// Nothing is sent before the archive is complete, so a failure is still an error response.
	file, size, err := h.build(r.Context(), user, out)
	if err != nil {
		httpserver.WriteInternalError(w, r, h.logger, "build export", err)
		return
	}

	name := "viastra-export-" + day.Of(now, loc).Format(time.DateOnly) + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	// With the length, a download that breaks off counts as failed in the browser.
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	// The server has no write timeout of its own and clears this one afterwards.
	// A writer without deadlines, as in tests, is fine too.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(sendTimeout))
	if _, err := io.Copy(w, file); err != nil {
		h.logger.WarnContext(r.Context(), "send export", "error_type", fmt.Sprintf("%T", err), "request_id", middleware.GetReqID(r.Context()))
	}
}

func (h *Handler) build(ctx context.Context, user auth.User, out *archive.Archive) (io.Reader, int64, error) {
	ctx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	if err := h.service.fill(ctx, user.ID, out); err != nil {
		return nil, 0, err
	}
	return out.Finish(readme)
}
