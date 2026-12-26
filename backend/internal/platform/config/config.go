// Package config reads application settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"unicode"

	"github.com/Fabverse0/viastra/backend/internal/platform/secret"
	"github.com/Fabverse0/viastra/backend/internal/platform/webpush"
)

// A shorter jobs token could be guessed, because nothing limits the attempts.
const minJobsTokenLength = 32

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
	// MCPTrustedProxies may supply X-Forwarded-For to the MCP rate limiter.
	MCPTrustedProxies []netip.Prefix
	// IntegrationKeys is nil when none are set. Tokens then cannot be stored.
	IntegrationKeys *secret.Keyring
	// JobsToken is empty when unset. The jobs endpoint then does not exist.
	JobsToken secret.Text
	// PushKey is nil when unset. No push notification can then be sent.
	PushKey *webpush.Key
	// PushSubject tells push services whom to contact, as a mailto: or https: URL.
	PushSubject string
	// Version is the commit that Railway built, and "unknown" elsewhere.
	Version string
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
		Version:            getOr("RAILWAY_GIT_COMMIT_SHA", "unknown"),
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

	if list := strings.TrimSpace(os.Getenv("MCP_TRUSTED_PROXIES")); list != "" {
		for entry := range strings.SplitSeq(list, ",") {
			prefix, err := netip.ParsePrefix(strings.TrimSpace(entry))
			if err != nil {
				errs = append(errs, errors.New("MCP_TRUSTED_PROXIES must be a comma-separated list of CIDR prefixes"))
				break
			}
			cfg.MCPTrustedProxies = append(cfg.MCPTrustedProxies, prefix.Masked())
		}
	}

	// These are optional. Their errors never quote the value.
	if list := os.Getenv("INTEGRATION_ENCRYPTION_KEYS"); list != "" {
		keys, err := secret.ParseKeys(list)
		if err != nil {
			errs = append(errs, fmt.Errorf("INTEGRATION_ENCRYPTION_KEYS: %w", err))
		}
		cfg.IntegrationKeys = keys
	}
	if token := os.Getenv("JOBS_TOKEN"); token != "" {
		if len(token) < minJobsTokenLength || strings.ContainsFunc(token, notInBearerToken) {
			errs = append(errs, fmt.Errorf("JOBS_TOKEN must be at least %d characters, only letters, digits and -._~+/=", minJobsTokenLength))
		}
		cfg.JobsToken = secret.New(token)
	}
	if encoded := os.Getenv("VAPID_PRIVATE_KEY"); encoded != "" {
		key, err := webpush.ParseKey(encoded)
		if err != nil {
			errs = append(errs, fmt.Errorf("VAPID_PRIVATE_KEY: %w", err))
		}
		cfg.PushKey = key
		cfg.PushSubject = getOr("VAPID_SUBJECT", cfg.BaseURL)
		if !isContact(cfg.PushSubject) {
			errs = append(errs, errors.New("VAPID_SUBJECT must be a mailto: or https: address, and is required while APP_BASE_URL is not https"))
		}
	}

	return cfg, errors.Join(errs...)
}

// notInBearerToken reports characters that an Authorization header cannot carry
// in a token (RFC 6750). Such a token would never match.
func notInBearerToken(r rune) bool {
	return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && !strings.ContainsRune("-._~+/=", r)
}

// isContact reports whether push services accept the value as a contact. Apple
// refuses every message without a proper one.
func isContact(value string) bool {
	if address, ok := strings.CutPrefix(value, "mailto:"); ok {
		parsed, err := mail.ParseAddress(address)
		return err == nil && parsed.Address == address
	}
	u, err := url.Parse(value)
	return err == nil && u.Scheme == "https" && u.Hostname() != ""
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
