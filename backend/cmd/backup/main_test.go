package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Fabverse0/viastra/backend/internal/platform/backup"
)

const (
	passphrase = "correct horse battery staple"
	password   = "s3cretpassword"
)

func project(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"docker-compose.yml": "",
		".gitignore":         "/backups/\n",
		".env": "BACKUP_PASSPHRASE=" + passphrase + "\n" +
			"DATABASE_URL=postgres://viastra:" + password + "@127.0.0.1:5434/viastra\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// The developer's own settings must not reach the test.
	for _, key := range []string{"BACKUP_PASSPHRASE", "BACKUP_DIR", "BACKUP_KEEP", "DATABASE_URL", "POSTGRES_PORT"} {
		t.Setenv(key, "")
	}
	return dir
}

func fake(program func(ctx context.Context, stdin io.Reader, stdout io.Writer, name string, args ...string) error) func(string) backup.Postgres {
	return func(string) backup.Postgres { return program }
}

func working(_ context.Context, stdin io.Reader, stdout io.Writer, name string, args ...string) error {
	switch {
	case name == "pg_dump":
		_, err := io.WriteString(stdout, "dump")
		return err
	case args[0] == "--list":
		_, err := io.WriteString(stdout, "1; 0 1 TABLE DATA public goose_db_version viastra\n")
		return err
	}
	_, err := io.Copy(io.Discard, stdin)
	return err
}

func TestCreateThenCheckTheNewest(t *testing.T) {
	dir := project(t)
	var out bytes.Buffer
	if err := run(t.Context(), []string{"-project", dir, "create"}, &out, fake(working)); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := run(t.Context(), []string{"-project", dir, "check"}, &out, fake(working)); err != nil {
		t.Fatalf("check: %v", err)
	}

	entries, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil || len(entries) != 1 {
		t.Fatalf("backups folder: %v, %v", entries, err)
	}
	if strings.Count(out.String(), entries[0].Name()) != 2 {
		t.Errorf("output does not name the backup twice:\n%s", out.String())
	}
	if strings.Contains(out.String(), passphrase) || strings.Contains(out.String(), password) {
		t.Errorf("output shows a secret:\n%s", out.String())
	}
}

func TestErrorsHideSecrets(t *testing.T) {
	dir := project(t)
	// As docker compose does when it cannot read a line of .env.
	talkative := func(context.Context, io.Reader, io.Writer, string, ...string) error {
		return errors.New("bad line: " + passphrase + " " + password)
	}
	var out bytes.Buffer
	err := run(t.Context(), []string{"-project", dir, "create"}, &out, fake(talkative))
	if err == nil || !strings.Contains(err.Error(), "bad line: [hidden] [hidden]") {
		t.Fatalf("error = %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("unexpected output: %s", out.String())
	}
}

func TestWrongUsage(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"help"},
		{"create", "extra"},
		{"check", "a", "b"},
		{"restore"},
		{"restore", "file"},
		{"-unknown", "create"},
		{"-h"},
	} {
		err := run(t.Context(), args, io.Discard, nil)
		if !errors.Is(err, errUsage) {
			t.Errorf("%q: error = %v, want the usage", args, err)
		}
	}
}
