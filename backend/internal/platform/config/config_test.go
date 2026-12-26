package config

import (
	"encoding/base64"
	"fmt"
	"log/slog"
	"net/netip"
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
		"VAPID_PRIVATE_KEY":           "",
		"VAPID_SUBJECT":               "",
		"MCP_TRUSTED_PROXIES":         "",
		"RAILWAY_GIT_COMMIT_SHA":           "",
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

// The deploy workflow waits until the server reports the commit it asked for.
func TestLoadReadsTheVersion(t *testing.T) {
	for commit, want := range map[string]string{"": "unknown", "0a1b2c3d": "0a1b2c3d"} {
		setEnv(t, map[string]string{"RAILWAY_GIT_COMMIT_SHA": commit})
		cfg, err := Load()
		if err != nil || cfg.Version != want {
			t.Errorf("Version with commit %q = %q, err = %v, want %q", commit, cfg.Version, err, want)
		}
	}
}

func TestLoadMCPTrustedProxies(t *testing.T) {
	setEnv(t, nil)
	cfg, err := Load()
	if err != nil || len(cfg.MCPTrustedProxies) != 0 {
		t.Fatalf("trusted proxies by default = %v, err = %v", cfg.MCPTrustedProxies, err)
	}
	t.Setenv("MCP_TRUSTED_PROXIES", "192.0.2.9/24, 2001:db8::/64")
	cfg, err = Load()
	want := []netip.Prefix{netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("2001:db8::/64")}
	if err != nil || !slices.Equal(cfg.MCPTrustedProxies, want) {
		t.Fatalf("trusted proxies = %v, err = %v", cfg.MCPTrustedProxies, err)
	}
	t.Setenv("MCP_TRUSTED_PROXIES", "invalid")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "MCP_TRUSTED_PROXIES") {
		t.Fatalf("invalid proxy configuration error = %v", err)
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
	if err != nil || cfg.IntegrationKeys != nil || !cfg.JobsToken.IsEmpty() || cfg.PushKey != nil {
		t.Errorf("Load() = %+v, %v, want no keys and no token", cfg, err)
	}
}

func TestLoadReadsOptionalSecrets(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	token := strings.Repeat("aZ9+/=-", 5)
	setEnv(t, map[string]string{"INTEGRATION_ENCRYPTION_KEYS": key, "JOBS_TOKEN": token, "VAPID_PRIVATE_KEY": key})
	cfg, err := Load()
	if err != nil || cfg.IntegrationKeys == nil || cfg.JobsToken.Reveal() != token || cfg.PushKey == nil {
		t.Fatalf("Load() = %+v, %v", cfg, err)
	}
	for _, output := range []string{fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg)} {
		if strings.Contains(output, key) || strings.Contains(output, token) || strings.Contains(output, "48, 49, 50") {
			t.Errorf("printing the config shows a secret: %s", output)
		}
	}
}

func TestLoadRefusesBadOptionalSecrets(t *testing.T) {
	for key, values := range map[string][]string{
		"INTEGRATION_ENCRYPTION_KEYS": {" ", "my-secret-passphrase", base64.StdEncoding.EncodeToString([]byte("my-short-key"))},
		"VAPID_PRIVATE_KEY": {" ", "my-secret-passphrase", base64.StdEncoding.EncodeToString([]byte("my-short-key")),
			base64.StdEncoding.EncodeToString(make([]byte, 32))},
		"JOBS_TOKEN": {"my-short-token", strings.Repeat("a", 31), "my secret token with spaces in it, long enough"},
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

func TestLoadChecksThePushSubject(t *testing.T) {
	const local = "http://localhost:5173"
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))
	for _, tt := range []struct {
		subject, baseURL, want string // An empty want is an error.
	}{
		{"", "https://viastra.example", "https://viastra.example"},
		{"mailto:me@example.com", "https://viastra.example", "mailto:me@example.com"},
		{"https://example.com/contact", local, "https://example.com/contact"},
		{"", local, ""},
		{"me@example.com", local, ""},
		{"mailto:", local, ""},
		{"mailto:Me <me@example.com>", local, ""},
		{"http://example.com", local, ""},
		{"https://", local, ""},
	} {
		env := map[string]string{"APP_ENV": "development", "APP_BASE_URL": tt.baseURL, "VAPID_SUBJECT": tt.subject, "VAPID_PRIVATE_KEY": key}
		setEnv(t, env)
		cfg, err := Load()
		if tt.want != "" && (err != nil || cfg.PushSubject != tt.want) {
			t.Errorf("%q at %s = %q, %v", tt.subject, tt.baseURL, cfg.PushSubject, err)
		}
		if tt.want == "" && (err == nil || !strings.Contains(err.Error(), "VAPID_SUBJECT")) {
			t.Errorf("%q at %s: error = %v", tt.subject, tt.baseURL, err)
		}
		// Without a key nobody is told how to reach the server, so nothing is checked.
		env["VAPID_PRIVATE_KEY"] = ""
		setEnv(t, env)
		if _, err := Load(); err != nil {
			t.Errorf("%q without a key: %v", tt.subject, err)
		}
	}
}
