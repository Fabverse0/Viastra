package live

import (
	"net/http"
	"regexp"

	"github.com/go-chi/chi/v5/middleware"
)

// clientHeader names the page that sends a change, so that it is not told about
// its own change.
const clientHeader = "X-Client-Id"

var clientIDFormat = regexp.MustCompile(`^[A-Za-z0-9_-]{16,64}$`)

// Announce publishes a change after every request that may have made one and was
// answered with a 2xx status. It has to run where the current user is known.
func (h *Handler) Announce(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			next.ServeHTTP(w, r)
			return
		}
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		returned := false
		// Deferred, because a handler can still panic after it reported success.
		defer func() {
			status := ww.Status()
			if status == 0 && returned {
				status = http.StatusOK
			}
			if status < 200 || status > 299 {
				return
			}
			clientID := r.Header.Get(clientHeader)
			if !clientIDFormat.MatchString(clientID) {
				clientID = ""
			}
			h.hub.Publish(h.currentUser(r.Context()), clientID)
		}()
		next.ServeHTTP(ww, r)
		returned = true
	})
}
