// Package dbtest gives each test its own migrated PostgreSQL schema.
package dbtest

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/migrations"
)

const urlKey = "TEST_DATABASE_URL"

// New returns a pool whose tables are empty and dropped when the test ends.
// Without TEST_DATABASE_URL the test is skipped, except in CI, where it fails.
func New(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := databaseURL()
	if url == "" {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is required in CI", urlKey)
		}
		t.Skipf("%s is not set", urlKey)
	}

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse %s: %v", urlKey, err)
	}
	schema := "test_" + strings.ToLower(rand.Text())
	cfg.ConnConfig.RuntimeParams["search_path"] = schema

	pool, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	t.Cleanup(pool.Close)

	quoted := pgx.Identifier{schema}.Sanitize()
	if _, err := pool.Exec(t.Context(), "CREATE SCHEMA "+quoted); err != nil {
		t.Fatalf("create test schema: %v", err)
	}
	t.Cleanup(func() {
		// t.Context is already cancelled during cleanup.
		if _, err := pool.Exec(context.Background(), "DROP SCHEMA "+quoted+" CASCADE"); err != nil {
			t.Errorf("drop test schema: %v", err)
		}
	})

	db := stdlib.OpenDBFromPool(pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("load migrations: %v", err)
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	return pool
}

// databaseURL falls back to the .env file in a parent directory, because
// go test does not load it.
func databaseURL() string {
	if url := os.Getenv(urlKey); url != "" {
		return url
	}
	dir, err := os.Getwd()
	if err != nil {
		return ""
	}
	for {
		content, err := os.ReadFile(filepath.Join(dir, ".env")) //nolint:gosec // Fixed file name in a parent directory.
		if err == nil {
			for line := range strings.Lines(string(content)) {
				if url, ok := strings.CutPrefix(strings.TrimSpace(line), urlKey+"="); ok {
					return url
				}
			}
			return ""
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}
