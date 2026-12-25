package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
)

const (
	sessionCookie   = "viastra_session"
	pageOwnerHeader = "X-Viastra-User"
	flowCookie      = "viastra_login"
)

// Codes passed to the login page, which translates them.
const (
	loginCancelled  = "cancelled"
	loginExpired    = "expired"
	loginNotAllowed = "not_allowed"
	loginFailed     = "failed"
)

type Handler struct {
	service *Service
	google  *Google
	cookies cookieJar
	logger  *slog.Logger
	// signedIn runs between RequireUser and the route. It may be nil.
	signedIn func(http.Handler) http.Handler
	// guarding is set once a route is behind RequireUser.
	guarding bool
}

func NewHandler(service *Service, google *Google, baseURL string, logger *slog.Logger) *Handler {
	return &Handler{
		service: service,
		google:  google,
		cookies: cookieJar{secure: strings.HasPrefix(baseURL, "https://")},
		logger:  logger,
	}
}

// Register adds the auth routes to the root router.
func (h *Handler) Register(r chi.Router) {
	r.Get("/api/auth/google/login", h.login)
	r.Get(CallbackPath, h.callback)
	r.Post("/api/auth/logout", h.logout)

	r.Group(func(r chi.Router) {
		r.Use(h.RequireUser)
		r.Get("/api/me", h.me)
		r.Patch("/api/me", h.patchMe)
		r.Post("/api/auth/logout-all", h.logoutAll)
	})
}

// UseSignedIn adds middleware to every route behind RequireUser, where the current
// user is known. It panics once a route is registered, because that route would go
// without the middleware.
func (h *Handler) UseSignedIn(middleware func(http.Handler) http.Handler) {
	if h.guarding {
		panic("auth: UseSignedIn called after a route was registered")
	}
	h.signedIn = middleware
}

type userKey struct{}

// RequireUser rejects requests without an active session.
func (h *Handler) RequireUser(next http.Handler) http.Handler {
	h.guarding = true
	if h.signedIn != nil {
		next = h.signedIn(next)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := h.cookies.get(r, sessionCookie)
		if token == "" {
			httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthenticated")
			return
		}
		user, extended, err := h.service.Authenticate(r.Context(), token)
		if errors.Is(err, ErrNoSession) {
			h.cookies.clear(w, sessionCookie)
			httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthenticated")
			return
		}
		if err != nil {
			h.internalError(w, r, "authenticate", err)
			return
		}
		if expected := r.Header.Get(pageOwnerHeader); expected != "" && expected != user.ID.String() {
			w.Header().Set("X-Viastra-Session-Changed", "true")
			httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthenticated")
			return
		}
		if extended {
			h.cookies.set(w, sessionCookie, token, sessionLifetime)
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	})
}

// SessionActive reports whether the session of a request still exists. It is for a
// request that outlives the check in RequireUser. It does not extend the session,
// because by then the cookie cannot be extended with it.
func (h *Handler) SessionActive(r *http.Request) (bool, error) {
	return h.service.sessionActive(r.Context(), h.cookies.get(r, sessionCookie))
}

// CurrentUser returns the signed-in user. It panics outside RequireUser, because
// continuing without a user could expose someone else's data.
func CurrentUser(ctx context.Context) User {
	user, ok := ctx.Value(userKey{}).(User)
	if !ok {
		panic("auth: CurrentUser called on a route without RequireUser")
	}
	return user
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	f := newFlow()
	h.cookies.set(w, flowCookie, f.encode(), flowLifetime)
	redirect(w, r, h.google.authURL(f))
}

func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	f, ok := decodeFlow(h.cookies.get(r, flowCookie))
	h.cookies.clear(w, flowCookie)

	query := r.URL.Query()
	if !ok || subtle.ConstantTimeCompare([]byte(query.Get("state")), []byte(f.state)) != 1 {
		h.loginError(w, r, loginExpired, nil)
		return
	}
	if reason := query.Get("error"); reason != "" {
		if reason == "access_denied" {
			h.loginError(w, r, loginCancelled, nil)
			return
		}
		h.loginError(w, r, loginFailed, errors.New("google returned an error: "+reason))
		return
	}

	identity, err := h.google.exchange(r.Context(), query.Get("code"), f)
	if err != nil {
		h.loginError(w, r, loginFailed, err)
		return
	}
	token, err := h.service.SignIn(r.Context(), identity)
	if errors.Is(err, ErrNotAllowed) {
		h.loginError(w, r, loginNotAllowed, nil)
		return
	}
	if err != nil {
		h.loginError(w, r, loginFailed, err)
		return
	}

	// The new cookie replaces the old one, so nothing else could end that session.
	if old := h.cookies.get(r, sessionCookie); old != "" {
		if err := h.service.SignOut(r.Context(), old); err != nil {
			h.logger.ErrorContext(r.Context(), "revoke replaced session",
				"error", err,
				"request_id", middleware.GetReqID(r.Context()),
			)
		}
	}
	h.cookies.set(w, sessionCookie, token, sessionLifetime)
	redirect(w, r, "/")
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	httpserver.WriteJSON(w, r, http.StatusOK, CurrentUser(r.Context()))
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if token := h.cookies.get(r, sessionCookie); token != "" {
		if expected := r.Header.Get(pageOwnerHeader); expected != "" {
			user, _, err := h.service.Authenticate(r.Context(), token)
			switch {
			case errors.Is(err, ErrNoSession):
				// A session that already ended can still clear its cookie.
			case err != nil:
				h.internalError(w, r, "authenticate before sign out", err)
				return
			case expected != user.ID.String():
				w.Header().Set("X-Viastra-Session-Changed", "true")
				httpserver.WriteError(w, r, http.StatusUnauthorized, "unauthenticated")
				return
			}
		}
		if err := h.service.SignOut(r.Context(), token); err != nil {
			h.internalError(w, r, "sign out", err)
			return
		}
	}
	h.cookies.clear(w, sessionCookie)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) logoutAll(w http.ResponseWriter, r *http.Request) {
	if err := h.service.SignOutEverywhere(r.Context(), CurrentUser(r.Context()).ID); err != nil {
		h.internalError(w, r, "sign out everywhere", err)
		return
	}
	h.cookies.clear(w, sessionCookie)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) loginError(w http.ResponseWriter, r *http.Request, code string, err error) {
	attrs := []any{"code", code, "request_id", middleware.GetReqID(r.Context())}
	if err != nil {
		h.logger.ErrorContext(r.Context(), "google login failed", append(attrs, "error", err)...)
	} else {
		h.logger.InfoContext(r.Context(), "google login not completed", attrs...)
	}
	redirect(w, r, "/login?error="+url.QueryEscape(code))
}

func (h *Handler) internalError(w http.ResponseWriter, r *http.Request, action string, err error) {
	h.logger.ErrorContext(r.Context(), action,
		"error", err,
		"request_id", middleware.GetReqID(r.Context()),
	)
	httpserver.WriteError(w, r, http.StatusInternalServerError, "internal")
}

func redirect(w http.ResponseWriter, r *http.Request, target string) {
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, target, http.StatusSeeOther)
}
