package httpserver

import (
	"bytes"
	"encoding/json"
	jsonv2 "encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"net/http"
)

const maxJSONBody = 64 * 1024

// ReadJSON reads one JSON object with no unknown fields or trailing data.
func ReadJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	return ReadJSONLimit(w, r, dst, maxJSONBody)
}

// ReadJSONLimit is ReadJSON for a route that accepts up to limit bytes.
func ReadJSONLimit(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		return err
	}
	body = bytes.TrimLeft(body, " \t\r\n")
	if len(body) == 0 || body[0] != '{' {
		return errors.New("expected a JSON object")
	}
	return jsonv2.Unmarshal(body, dst, jsonv2.RejectUnknownMembers(true))
}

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
