package config

import (
	"encoding/base64"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
)

func setEnv(t *testing.T, overrides map[string]string) {
	t.Helper()
	values := map[string]string{
		"APP_ENV":              "",
		"LOG_LEVEL":            "",
		"HTTP_ADDR":            "",
		"APP_BASE_URL":         "https://viastra.example",
		"DATABASE_URL":         "postgres://localhost/viastra",
		"GOOGLE_CLIENT_ID":     "client-id",
		"GOOGLE_CLIENT_SECRET": "client-secret",
		"ALLOWED_EMAILS":       "me@example.com",

		"INTEGRATION_ENCRYPTION_KEYS": "",
		"JOBS_TOKEN":                  "",
	}
	for key, value := range values {
		if override, ok := overrides[key]; ok {
			value = override
		}
		t.Setenv(key, value)
	}
}

func TestLoadUsesDefaults(t *testing.T) {
	setEnv(t, map[string]string{"ALLOWED_EMAILS": " Me@Example.com, you@example.com ,"})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Env != "production" || cfg.HTTPAddr != ":8081" || cfg.LogLevel != slog.LevelInfo {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
	want := []string{"me@example.com", "you@example.com"}
	if !slices.Equal(cfg.AllowedEmails, want) {
		t.Errorf("AllowedEmails = %v, want %v", cfg.AllowedEmails, want)
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	keys := []string{
		"APP_BASE_URL", "DATABASE_URL", "GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET", "ALLOWED_EMAILS",
	}
	overrides := map[string]string{"APP_ENV": "staging", "LOG_LEVEL": "loud"}
	for _, key := range keys {
		overrides[key] = ""
	}
	setEnv(t, overrides)

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
	for _, key := range append(keys, "APP_ENV", "LOG_LEVEL") {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error does not mention %s: %v", key, err)
		}
	}
}

func TestLoadRejectsNonASCIIEmail(t *testing.T) {
	setEnv(t, map[string]string{"ALLOWED_EMAILS": "m\u0130ke@example.com"})

	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "ALLOWED_EMAILS") {
		t.Errorf("Load() error = %v, want one about ALLOWED_EMAILS", err)
	}
}

func TestLoadChecksBaseURL(t *testing.T) {
	tests := []struct {
		env, url string
		valid    bool
	}{
		{"production", "https://viastra.example", true},
		{"production", "http://viastra.example", false},
		{"development", "http://localhost:5173", true},
		{"development", "http://localhost:5173/", false},
		{"development", "http://localhost:5173/app", false},
		{"development", "localhost:5173", false},
	}
	for _, tt := range tests {
		setEnv(t, map[string]string{"APP_ENV": tt.env, "APP_BASE_URL": tt.url})
		if _, err := Load(); (err == nil) != tt.valid {
			t.Errorf("%s in %s: error = %v, want valid = %t", tt.url, tt.env, err, tt.valid)
		}
	}
}

func TestLoadWithoutOptionalSecrets(t *testing.T) {
	setEnv(t, nil)
	cfg, err := Load()
	if err != nil || cfg.IntegrationKeys != nil || !cfg.JobsToken.IsEmpty() {
		t.Errorf("Load() = %+v, %v, want no keys and no token", cfg, err)
	}
}

func TestLoadReadsOptionalSecrets(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	token := strings.Repeat("aZ9+/=-", 5)
	setEnv(t, map[string]string{"INTEGRATION_ENCRYPTION_KEYS": key, "JOBS_TOKEN": token})
	cfg, err := Load()
	if err != nil || cfg.IntegrationKeys == nil || cfg.JobsToken.Reveal() != token {
		t.Fatalf("Load() = %+v, %v", cfg, err)
	}
	for _, output := range []string{fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg)} {
		if strings.Contains(output, key) || strings.Contains(output, token) {
			t.Errorf("printing the config shows a secret: %s", output)
		}
	}
}

func TestLoadRefusesBadOptionalSecrets(t *testing.T) {
	for key, values := range map[string][]string{
		"INTEGRATION_ENCRYPTION_KEYS": {" ", "my-secret-passphrase", base64.StdEncoding.EncodeToString([]byte("my-short-key"))},
		"JOBS_TOKEN":                  {"my-short-token", strings.Repeat("a", 31), "my secret token with spaces in it, long enough"},
	} {
		for _, value := range values {
			setEnv(t, map[string]string{key: value})
			_, err := Load()
			if err == nil || !strings.Contains(err.Error(), key) {
				t.Errorf("%s=%q: error = %v", key, value, err)
			} else if trimmed := strings.TrimSpace(value); trimmed != "" && strings.Contains(err.Error(), trimmed) {
				t.Errorf("the error quotes the value: %v", err)
			}
		}
	}
}
