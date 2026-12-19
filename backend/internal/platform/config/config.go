// Package config reads application settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

type Config struct {
	Env             string
	LogLevel        slog.Level
	HTTPAddr        string
	FrontendOrigins []string
	DatabaseURL     string
}

// Load reads the process environment and reports every invalid setting at once.
func Load() (Config, error) {
	cfg := Config{
		Env:         getOr("APP_ENV", "production"),
		HTTPAddr:    getOr("HTTP_ADDR", ":8081"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
	}

	var errs []error
	if cfg.Env != "development" && cfg.Env != "production" {
		errs = append(errs, fmt.Errorf("APP_ENV must be development or production, got %q", cfg.Env))
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(getOr("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}
	if cfg.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	for origin := range strings.SplitSeq(os.Getenv("FRONTEND_ORIGINS"), ",") {
		if origin = strings.TrimSpace(origin); origin != "" {
			cfg.FrontendOrigins = append(cfg.FrontendOrigins, origin)
		}
	}
	// The CORS library allows every origin when the list is empty.
	if len(cfg.FrontendOrigins) == 0 {
		errs = append(errs, errors.New("FRONTEND_ORIGINS is required"))
	}
	for _, origin := range cfg.FrontendOrigins {
		if strings.Contains(origin, "*") {
			errs = append(errs, errors.New("FRONTEND_ORIGINS must not contain wildcards"))
			break
		}
	}

	return cfg, errors.Join(errs...)
}

func getOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
