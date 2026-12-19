// Package logging builds the structured logger used by the whole application.
package logging

import (
	"io"
	"log/slog"
)

// New returns a readable text logger in development and a JSON logger otherwise.
func New(w io.Writer, env string, level slog.Level) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level}
	if env == "development" {
		return slog.New(slog.NewTextHandler(w, opts))
	}
	return slog.New(slog.NewJSONHandler(w, opts))
}
