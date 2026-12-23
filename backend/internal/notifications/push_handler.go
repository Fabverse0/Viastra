package notifications

import (
	"errors"
	"log/slog"
	"math"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
	"github.com/Fabverse0/viastra/backend/internal/platform/webpush"
)

type PushHandler struct {
	push      *Push
	sessionID func(*http.Request) (pgtype.UUID, error)
	logger    *slog.Logger
}

func NewPushHandler(push *Push, sessionID func(*http.Request) (pgtype.UUID, error), logger *slog.Logger) *PushHandler {
	return &PushHandler{push: push, sessionID: sessionID, logger: logger}
}

func (h *PushHandler) Register(r chi.Router, requireUser func(http.Handler) http.Handler) {
	r.Group(func(r chi.Router) {
		r.Use(requireUser)
		r.Get("/api/push", h.get)
		r.Post("/api/push/devices", h.register)
		r.Post("/api/push/devices/{id}/remove", h.remove)
		r.Post("/api/push/test", h.test)
	})
}

type pushStatus struct {
	Available bool `json:"available"`
	// PublicKey is what the browser subscribes with. It is nil when push is not available.
	PublicKey *string  `json:"publicKey"`
	Devices   []Device `json:"devices"`
}

func (h *PushHandler) get(w http.ResponseWriter, r *http.Request) {
	sessionID, err := h.sessionID(r)
	if err != nil {
		h.writeError(w, r, "get push status", err)
		return
	}
	devices, err := h.push.devices(r.Context(), auth.CurrentUser(r.Context()).ID, sessionID)
	if err != nil {
		h.writeError(w, r, "get push status", err)
		return
	}
	status := pushStatus{Available: h.push.client.Available(), Devices: devices}
	if status.Available {
		key := h.push.client.PublicKey()
		status.PublicKey = &key
	}
	httpserver.WriteJSON(w, r, http.StatusOK, status)
}

type registerInput struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (h *PushHandler) register(w http.ResponseWriter, r *http.Request) {
	var input registerInput
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return
	}
	subscription, err := webpush.NewSubscription(input.Endpoint, input.Keys.P256dh, input.Keys.Auth)
	if err != nil {
		h.writeError(w, r, "register device", err)
		return
	}
	sessionID, err := h.sessionID(r)
	if err != nil {
		h.writeError(w, r, "register device", err)
		return
	}
	device, created, err := h.push.register(r.Context(), auth.CurrentUser(r.Context()).ID, sessionID, subscription, r.UserAgent())
	if err != nil {
		h.writeError(w, r, "register device", err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	httpserver.WriteJSON(w, r, status, device)
}

func (h *PushHandler) remove(w http.ResponseWriter, r *http.Request) {
	id, ok := request.ParseID(chi.URLParam(r, "id"))
	if !ok {
		h.writeError(w, r, "remove device", errNotFound)
		return
	}
	if err := h.push.remove(r.Context(), auth.CurrentUser(r.Context()).ID, id); err != nil {
		h.writeError(w, r, "remove device", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *PushHandler) test(w http.ResponseWriter, r *http.Request) {
	results, err := h.push.sendTest(r.Context(), auth.CurrentUser(r.Context()))
	if err != nil {
		h.writeError(w, r, "send test notification", err)
		return
	}
	httpserver.WriteJSON(w, r, http.StatusOK, map[string][]TestResult{"results": results})
}

func (h *PushHandler) writeError(w http.ResponseWriter, r *http.Request, action string, err error) {
	if limited, ok := errors.AsType[tooManyTestsError](err); ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(limited.wait.Seconds()))))
		httpserver.WriteError(w, r, http.StatusTooManyRequests, "too_many_tests")
		return
	}
	for _, known := range []struct {
		err    error
		status int
		code   string
	}{
		{auth.ErrNoSession, http.StatusUnauthorized, "unauthenticated"},
		{errNotFound, http.StatusNotFound, "not_found"},
		{errNoDevices, http.StatusConflict, "no_devices"},
		{errTooManyDevices, http.StatusConflict, "too_many_devices"},
		{webpush.ErrInvalidEndpoint, http.StatusUnprocessableEntity, "invalid_endpoint"},
		{webpush.ErrInvalidKeys, http.StatusUnprocessableEntity, "invalid_keys"},
		{errUnavailable, http.StatusServiceUnavailable, "push_unavailable"},
	} {
		if errors.Is(err, known.err) {
			httpserver.WriteError(w, r, known.status, known.code)
			return
		}
	}
	httpserver.WriteInternalError(w, r, h.logger, action, err)
}
