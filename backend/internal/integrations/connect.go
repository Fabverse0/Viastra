package integrations

import (
	"errors"
	"net/http"

	"github.com/Fabverse0/viastra/backend/internal/integrations/outbound"
	"github.com/Fabverse0/viastra/backend/internal/platform/httpserver"
	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
)

// ReadToken reads the body of a request to connect a service. When it returns false,
// the request is already answered.
func ReadToken(w http.ResponseWriter, r *http.Request) (string, bool) {
	var input struct {
		Token string `json:"token"`
	}
	if err := httpserver.ReadJSON(w, r, &input); err != nil {
		httpserver.WriteError(w, r, http.StatusBadRequest, "invalid_json")
		return "", false
	}
	return input.Token, true
}

// WriteConnectError answers what can go wrong while a service checks a token. It
// reports false for an error that it does not know.
func WriteConnectError(w http.ResponseWriter, r *http.Request, err error) bool {
	if refused, ok := errors.AsType[RefusedError](err); ok {
		httpserver.WriteError(w, r, http.StatusUnprocessableEntity, refused.Reason)
		return true
	}
	if _, limited := errors.AsType[LimitedError](err); limited || errors.Is(err, outbound.ErrTemporary) {
		httpserver.WriteError(w, r, http.StatusServiceUnavailable, "service_unavailable")
		return true
	}
	if errors.Is(err, secret.ErrNoKey) {
		httpserver.WriteError(w, r, http.StatusServiceUnavailable, "integrations_unavailable")
		return true
	}
	return false
}
