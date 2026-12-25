package live

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5/pgtype"
)

// clientHeader names the page that sends a change, so that it is not told about
// its own change.
const clientHeader = "X-Client-Id"

type unchangedKey struct{}

// Unchanged keeps Announce quiet about a request that only looked at what a write
// would do, such as the preview of an import. It does nothing outside Announce.
func Unchanged(ctx context.Context) {
	if unchanged, ok := ctx.Value(unchangedKey{}).(*bool); ok {
		*unchanged = true
	}
}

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
		returned, unchanged := false, false
		// Deferred, because a handler can still panic after it reported success.
		defer func() {
			status := ww.Status()
			if status == 0 && returned {
				status = http.StatusOK
			}
			if status < 200 || status > 299 || unchanged {
				return
			}
			// Not checked, because it is only compared with the checked IDs of streams.
			h.hub.Publish(h.currentUser(r.Context()), r.Header.Get(clientHeader))
		}()
		next.ServeHTTP(ww, r.WithContext(context.WithValue(r.Context(), unchangedKey{}, &unchanged)))
		returned = true
	})
}

// Changed announces a change that did not come from a signed-in page.
func (h *Handler) Changed(userID pgtype.UUID) { h.hub.Publish(userID, "") }
