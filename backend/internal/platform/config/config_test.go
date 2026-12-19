package config

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
)

func setEnv(t *testing.T, values map[string]string) {
	t.Helper()
	for _, key := range []string{"APP_ENV", "LOG_LEVEL", "HTTP_ADDR", "FRONTEND_ORIGINS", "DATABASE_URL"} {
		t.Setenv(key, values[key])
	}
}

func TestLoadUsesDefaults(t *testing.T) {
	setEnv(t, map[string]string{
		"DATABASE_URL":     "postgres://localhost/viastra",
		"FRONTEND_ORIGINS": "http://localhost:5173, https://example.com",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Env != "production" || cfg.HTTPAddr != ":8081" || cfg.LogLevel != slog.LevelInfo {
		t.Errorf("unexpected defaults: %+v", cfg)
	}
	want := []string{"http://localhost:5173", "https://example.com"}
	if !slices.Equal(cfg.FrontendOrigins, want) {
		t.Errorf("FrontendOrigins = %v, want %v", cfg.FrontendOrigins, want)
	}
}

func TestLoadReportsEveryProblem(t *testing.T) {
	setEnv(t, map[string]string{"APP_ENV": "staging", "LOG_LEVEL": "loud"})

	_, err := Load()
	if err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
	for _, key := range []string{"APP_ENV", "LOG_LEVEL", "DATABASE_URL", "FRONTEND_ORIGINS"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error does not mention %s: %v", key, err)
		}
	}
}

func TestLoadRejectsWildcardOrigin(t *testing.T) {
	setEnv(t, map[string]string{
		"DATABASE_URL":     "postgres://localhost/viastra",
		"FRONTEND_ORIGINS": "*",
	})

	if _, err := Load(); err == nil {
		t.Fatal("Load() error = nil, want an error")
	}
}
