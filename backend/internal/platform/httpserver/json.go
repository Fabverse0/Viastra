package httpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// WriteJSON sends body as JSON. Responses hold personal data, so they are never cached.
func WriteJSON(w http.ResponseWriter, r *http.Request, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.WarnContext(r.Context(), "write json response", "error", err)
	}
}

// WriteError sends a machine-readable error code. The frontend translates it.
func WriteError(w http.ResponseWriter, r *http.Request, status int, code string) {
	WriteJSON(w, r, status, map[string]string{"error": code})
}
