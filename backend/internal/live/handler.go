package live

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	eventsPath = "/api/events"

	changedEvent = "event: changed\ndata: {}\n\n"
	heartbeat    = ": keep-alive\n\n"

	// Proxies close a silent connection, Cloudflare after 100 seconds.
	heartbeatInterval = 25 * time.Second
	// Changes that follow each other quickly are sent as one.
	minEventGap = time.Second
	// Longer than Neon stays awake, so that an idle page does not keep it running.
	sessionCheckInterval = 30 * time.Minute
	sessionCheckTimeout  = 5 * time.Second
	// WriteTimeout is how long a stuck stream can hold up the shutdown of the server.
	WriteTimeout = 3 * time.Second
)

var clientIDFormat = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// Handler serves the event stream.
type Handler struct {
	stopping      context.Context
	hub           *Hub
	currentUser   func(ctx context.Context) pgtype.UUID
	sessionActive func(r *http.Request) (bool, error)
	logger        *slog.Logger
}

// NewHandler takes a context that ends when the server stops, which also ends the
// streams. http.Server.Shutdown would wait for them forever. sessionActive
// reports whether the session of a request that was let in earlier still exists.
func NewHandler(
	stopping context.Context,
	currentUser func(ctx context.Context) pgtype.UUID,
	sessionActive func(r *http.Request) (bool, error),
	logger *slog.Logger,
) *Handler {
	return &Handler{
		stopping: stopping, hub: newHub(),
		currentUser: currentUser, sessionActive: sessionActive, logger: logger,
	}
}

// Register adds the route behind requireUser.
func (h *Handler) Register(r chi.Router, requireUser func(http.Handler) http.Handler) {
	r.With(requireUser).Get(eventsPath, h.events)
}

func (h *Handler) events(w http.ResponseWriter, r *http.Request) {
	// Another site cannot read the stream, but it could use up the user's streams.
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
		httpserver.WriteError(w, r, http.StatusForbidden, "cross_site_request")
		return
	}
	// In the query, because EventSource cannot send headers.
	query := r.URL.Query()
	userID := h.currentUser(r.Context())
	if expected := query.Get("user"); expected != "" && expected != userID.String() {
		w.Header().Set("X-Viastra-Session-Changed", "true")
		httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthenticated")
		return
	}
	clientID := query.Get("client")
	if clientID != "" && !clientIDFormat.MatchString(clientID) {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_client_id")
		return
	}
	if h.stopping.Err() != nil {
		httpserver.WriteError(w, r, http.StatusServiceUnavailable, "live_unavailable")
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	sub, err := h.hub.subscribe(userID, clientID, cancel)
	if errors.Is(err, errTooManyForUser) {
		httpserver.WriteError(w, r, http.StatusTooManyRequests, "too_many_streams")
		return
	}
	if err != nil {
		h.logger.WarnContext(r.Context(), "refuse event stream", "error", err, "request_id", middleware.GetReqID(r.Context()))
		httpserver.WriteError(w, r, http.StatusServiceUnavailable, "live_unavailable")
		return
	}
	defer h.hub.unsubscribe(sub)

	defer context.AfterFunc(h.stopping, cancel)()

	w.Header().Set("Content-Type", "text/event-stream")
	// no-transform also keeps proxies from compressing, which would hold events back.
	w.Header().Set("Cache-Control", "no-store, no-transform")
	w.Header().Set("X-Accel-Buffering", "no")
	h.stream(w, r.WithContext(ctx), sub)
}

// stream runs until the client leaves, the session ends, the server stops or the hub
// gives its place to a newer stream.
func (h *Handler) stream(w http.ResponseWriter, r *http.Request, sub *subscription) {
	out := http.NewResponseController(w)
	// The end of the response is written after this returns.
	defer func() { _ = out.SetWriteDeadline(time.Now().Add(WriteTimeout)) }()
	// The first event stands for everything the client missed before this moment.
	if send(w, out, changedEvent) != nil {
		return
	}
	checked := time.Now()
	beat := time.NewTicker(heartbeatInterval)
	defer beat.Stop()
	var changed <-chan struct{} // nil, and so never ready, during a gap.
	gapOver := time.After(minEventGap)
	for {
		message := heartbeat
		select {
		case <-r.Context().Done():
			return
		case <-gapOver:
			changed = sub.changed
			continue
		case <-changed:
			message = changedEvent
			changed = nil
			gapOver = time.After(minEventGap)
		case <-beat.C:
		}
		// Checked before every event, so an ended session never learns of a change.
		if message == changedEvent || time.Since(checked) >= sessionCheckInterval {
			if !h.stillSignedIn(r) {
				return
			}
			checked = time.Now()
		}
		if send(w, out, message) != nil {
			return
		}
	}
}

// stillSignedIn ends the stream on any doubt. The client then connects again and
// gets a proper answer.
func (h *Handler) stillSignedIn(r *http.Request) bool {
	ctx, cancel := context.WithTimeout(r.Context(), sessionCheckTimeout)
	defer cancel()
	active, err := h.sessionActive(r.WithContext(ctx))
	if err != nil && r.Context().Err() == nil {
		h.logger.WarnContext(ctx, "check session of event stream",
			"error_type", fmt.Sprintf("%T", err), "request_id", middleware.GetReqID(ctx))
	}
	return err == nil && active
}

// send gives up on a client that does not read, because the server has no write
// timeout of its own.
func send(w io.Writer, out *http.ResponseController, message string) error {
	if err := out.SetWriteDeadline(time.Now().Add(WriteTimeout)); err != nil {
		return err
	}
	if _, err := io.WriteString(w, message); err != nil {
		return err
	}
	if err := out.Flush(); err != nil {
		return err
	}
	// A deadline that passes during the silence would break the stream off.
	return out.SetWriteDeadline(time.Time{})
}
