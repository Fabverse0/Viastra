// Package config reads application settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strings"
	"unicode"
)

type Config struct {
	Env      string
	LogLevel slog.Level
	HTTPAddr string
	// BaseURL is the origin users see in the browser. The frontend and the API share it.
	BaseURL            string
	DatabaseURL        string
	GoogleClientID     string
	GoogleClientSecret string
	// AllowedEmails lists, in lower case, the only accounts that may sign in.
	AllowedEmails []string
}

// Load reads the process environment and reports every invalid setting at once.
func Load() (Config, error) {
	var errs []error
	required := func(key string) string {
		value := os.Getenv(key)
		if value == "" {
			errs = append(errs, fmt.Errorf("%s is required", key))
		}
		return value
	}

	cfg := Config{
		Env:                getOr("APP_ENV", "production"),
		HTTPAddr:           getOr("HTTP_ADDR", ":8081"),
		BaseURL:            required("APP_BASE_URL"),
		DatabaseURL:        required("DATABASE_URL"),
		GoogleClientID:     required("GOOGLE_CLIENT_ID"),
		GoogleClientSecret: required("GOOGLE_CLIENT_SECRET"),
	}

	if cfg.Env != "development" && cfg.Env != "production" {
		errs = append(errs, fmt.Errorf("APP_ENV must be development or production, got %q", cfg.Env))
	}
	if err := cfg.LogLevel.UnmarshalText([]byte(getOr("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
	}
	if cfg.BaseURL != "" {
		if err := checkBaseURL(cfg.BaseURL, cfg.Env); err != nil {
			errs = append(errs, fmt.Errorf("APP_BASE_URL: %w", err))
		}
	}

	for email := range strings.SplitSeq(required("ALLOWED_EMAILS"), ",") {
		if email = strings.TrimSpace(email); email == "" {
			continue
		}
		// Sign-in refuses non-ASCII addresses, so such an entry would never work.
		if strings.ContainsFunc(email, func(r rune) bool { return r > unicode.MaxASCII }) {
			errs = append(errs, errors.New("ALLOWED_EMAILS must only contain ASCII characters"))
			continue
		}
		cfg.AllowedEmails = append(cfg.AllowedEmails, strings.ToLower(email))
	}

	return cfg, errors.Join(errs...)
}

func checkBaseURL(value, env string) error {
	u, err := url.Parse(value)
	if err != nil {
		return err
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || value != u.Scheme+"://"+u.Host {
		return errors.New("must look like https://example.com, without a path or trailing slash")
	}
	// Session cookies are only marked Secure over https.
	if env == "production" && u.Scheme != "https" {
		return errors.New("must use https in production")
	}
	return nil
}

func getOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
