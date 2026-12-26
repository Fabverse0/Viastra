package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Fabverse0/viastra/backend/internal/platform/backup"
)

const (
	passphrase = "correct horse battery staple"
	password   = "s3cretpassword"
)

var oldBackups = []string{
	"viastra-20200101T000000Z-AAAAAA.dump.age",
	"viastra-20200102T000000Z-AAAAAA.dump.age",
	"viastra-20200103T000000Z-AAAAAA.dump.age",
}

// project is a repository like Viastra's, with settings in its .env.
func project(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	if out, err := exec.CommandContext(t.Context(), "git", "init", "--quiet", dir).CombinedOutput(); err != nil { //nolint:gosec // A test folder.
		t.Fatalf("git init: %v: %s", err, out)
	}
	write(t, filepath.Join(dir, "docker-compose.yml"), "")
	write(t, filepath.Join(dir, ".gitignore"), "/backups/\n")
	write(t, filepath.Join(dir, ".env"), "BACKUP_PASSPHRASE="+passphrase+"\n"+
		"DATABASE_URL=postgres://viastra:"+password+"@127.0.0.1:5434/viastra\n"+extra)
	// The developer's own settings must not reach the test.
	for _, key := range []string{"BACKUP_PASSPHRASE", "BACKUP_DIR", "BACKUP_KEEP", "DATABASE_URL", "POSTGRES_PORT", "BACKUP_NEON_URL"} {
		t.Setenv(key, "")
	}
	return dir
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { //nolint:gosec // A test path.
		t.Fatal(err)
	}
}

// backupsWith creates the backup folder of the project with these files in it.
func backupsWith(t *testing.T, dir string, names ...string) string {
	t.Helper()
	backups := filepath.Join(dir, "backups")
	if err := os.MkdirAll(backups, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		write(t, filepath.Join(backups, name), "old")
	}
	return backups
}

func count(t *testing.T, dir string) int {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	return len(entries)
}

type program = func(ctx context.Context, stdin io.Reader, stdout io.Writer, name string, args ...string) error

// fake stands in for the laptop's server. There is no remote one.
func fake(p program) servers {
	return servers{laptop: func(string) backup.Postgres { return p }}
}

func working(_ context.Context, stdin io.Reader, stdout io.Writer, name string, args ...string) error {
	switch {
	case name == "pg_dump":
		_, err := io.WriteString(stdout, "dump")
		return err
	case name == "psql":
		_, err := io.WriteString(stdout, "1\n")
		return err
	case args[0] == "--list":
		_, err := io.WriteString(stdout, "1; 0 1 TABLE DATA public goose_db_version viastra\n")
		return err
	}
	_, err := io.Copy(io.Discard, stdin)
	return err
}

func TestCreateThenCheckTheNewest(t *testing.T) {
	dir := project(t, "")
	backups := backupsWith(t, dir, oldBackups...)
	var out bytes.Buffer
	if err := run(t.Context(), []string{"-project", dir, "create"}, &out, fake(working)); err != nil {
		t.Fatalf("create: %v", err)
	}
	created := strings.TrimSpace(out.String()[strings.LastIndex(out.String(), "viastra-"):])
	out.Reset()
	if err := run(t.Context(), []string{"-project", dir, "check"}, &out, fake(working)); err != nil {
		t.Fatalf("check: %v", err)
	}

	if want := "Backup is good: " + filepath.Join(backups, created); strings.TrimSpace(out.String()) != want {
		t.Errorf("output %q, want %q", out.String(), want)
	}
	if strings.Contains(out.String(), passphrase) || strings.Contains(out.String(), password) {
		t.Errorf("output shows a secret:\n%s", out.String())
	}
}

func TestCreateKeepsAsManyAsSet(t *testing.T) {
	dir := project(t, "BACKUP_KEEP=2\n")
	backups := backupsWith(t, dir, oldBackups...)
	if err := run(t.Context(), []string{"-project", dir, "create"}, io.Discard, fake(working)); err != nil {
		t.Fatalf("create: %v", err)
	}
	if got := count(t, backups); got != 2 {
		t.Errorf("%d backups, want 2", got)
	}
}

func TestCreateRefusesAFolderGitWouldCommit(t *testing.T) {
	dir := project(t, "BACKUP_DIR=docs\n")

	err := run(t.Context(), []string{"-project", dir, "create"}, io.Discard, fake(working))
	if err == nil || !strings.Contains(err.Error(), "git does not confirm") {
		t.Errorf("error = %v", err)
	}
}

func TestProgramsDoNotGetThePassphrase(t *testing.T) {
	dir := project(t, "")
	t.Setenv("BACKUP_PASSPHRASE", passphrase)
	inherited := func(ctx context.Context, stdin io.Reader, stdout io.Writer, name string, args ...string) error {
		if os.Getenv("BACKUP_PASSPHRASE") != "" {
			t.Errorf("%s would inherit the passphrase", name)
		}
		return working(ctx, stdin, stdout, name, args...)
	}

	if err := run(t.Context(), []string{"-project", dir, "create"}, io.Discard, fake(inherited)); err != nil {
		t.Fatalf("create: %v", err)
	}
}

// A backup can be good while the old ones were not removed. That must still fail
// the command, or a scheduled task would look successful.
func TestCreateFailsWhenOldBackupsStay(t *testing.T) {
	dir := project(t, "BACKUP_KEEP=2\n")
	backups := backupsWith(t, dir, oldBackups...)
	empty := func(ctx context.Context, stdin io.Reader, stdout io.Writer, name string, args ...string) error {
		if name == "psql" {
			_, err := io.WriteString(stdout, "0\n")
			return err
		}
		return working(ctx, stdin, stdout, name, args...)
	}
	var out bytes.Buffer

	err := run(t.Context(), []string{"-project", dir, "create"}, &out, fake(empty))
	if err == nil || !strings.Contains(err.Error(), "no users") {
		t.Errorf("error = %v", err)
	}
	if !strings.Contains(out.String(), "Backup created and checked") || count(t, backups) != 4 {
		t.Errorf("want a fourth backup, reported: %s", out.String())
	}
}

func TestWarnsAboutBackupsFromTheFuture(t *testing.T) {
	dir := project(t, "")
	future := "viastra-29990101T000000Z-AAAAAA.dump.age"
	backupsWith(t, dir, future)
	for _, command := range []string{"create", "check"} {
		var out bytes.Buffer
		// check picks the future file, which is not a backup at all.
		_ = run(t.Context(), []string{"-project", dir, command}, &out, fake(working))
		if !strings.Contains(out.String(), "Warning") || !strings.Contains(out.String(), future) {
			t.Errorf("%s: no warning in %q", command, out.String())
		}
	}
}

func TestSaysWhenCancelled(t *testing.T) {
	dir := project(t, "")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	interrupted := func(context.Context, io.Reader, io.Writer, string, ...string) error {
		cancel()
		return errors.New("signal: killed")
	}

	err := run(ctx, []string{"-project", dir, "create"}, io.Discard, fake(interrupted))
	if err == nil || !strings.HasPrefix(err.Error(), "cancelled: ") {
		t.Errorf("error = %v", err)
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
		err := run(t.Context(), args, io.Discard, servers{})
		if !errors.Is(err, errUsage) {
			t.Errorf("%q: error = %v, want the usage", args, err)
		}
	}
}

// Made up, and joined so that no scanner takes it for a real one.
var neonURL = "postgresql://neondb_owner:" + "npg_" + "madeUp@ep-made-up.aws.neon.tech/neondb?sslmode=require"

// standIns records every program the laptop's server is asked to run, and how
// often the hosted database is dumped.
func standIns(t *testing.T, calls *[]string, dumps *int) servers {
	t.Helper()
	return servers{
		laptop: func(string) backup.Postgres {
			return func(ctx context.Context, stdin io.Reader, stdout io.Writer, name string, args ...string) error {
				if os.Getenv(backup.NeonURLKey) != "" {
					t.Errorf("%s would inherit the address of Neon", name)
				}
				*calls = append(*calls, name+" "+strings.Join(args, " "))
				noSuchDatabase := name == "psql" && strings.Contains(args[len(args)-1], "pg_database")
				if name == "createdb" || name == "dropdb" || noSuchDatabase {
					return nil
				}
				return working(ctx, stdin, stdout, name, args...)
			}
		},
		neon: func(string, backup.Remote) backup.Dump {
			return func(_ context.Context, stdout io.Writer) error {
				*dumps++
				_, err := io.WriteString(stdout, "dump")
				return err
			}
		},
	}
}

func TestNeonBackupIsItsOwnSource(t *testing.T) {
	dir := project(t, "BACKUP_NEON_URL="+neonURL+"\n")
	var calls []string
	var dumps int
	to := standIns(t, &calls, &dumps)
	var out bytes.Buffer

	// Without a command, -source neon makes a backup.
	if err := run(t.Context(), []string{"-project", dir, "-source", "neon"}, &out, to); err != nil {
		t.Fatalf("create: %v", err)
	}
	if dumps != 1 || !strings.Contains(out.String(), "viastra-neon-") || strings.Contains(out.String(), "neondb") {
		t.Errorf("%d dumps, output %s", dumps, out.String())
	}
	for _, call := range calls {
		if strings.HasPrefix(call, "pg_dump") {
			t.Errorf("the laptop's database was dumped: %s", call)
		}
	}
	out.Reset()
	if err := run(t.Context(), []string{"-project", dir, "-source", "neon", "check"}, &out, to); err != nil ||
		!strings.Contains(out.String(), "viastra-neon-") {
		t.Errorf("check: %v, %s", err, out.String())
	}
	wantNoBackup := run(t.Context(), []string{"-project", dir, "check"}, io.Discard, to)
	if wantNoBackup == nil || !strings.Contains(wantNoBackup.Error(), "there is no backup") {
		t.Errorf("check of the laptop's: %v", wantNoBackup)
	}
}

func TestRestoreNeverWritesToNeon(t *testing.T) {
	// Even with every setting pointed at Neon, by mistake.
	dir := project(t, "BACKUP_NEON_URL="+neonURL+"\n")
	var calls []string
	var dumps int
	to := standIns(t, &calls, &dumps)
	var out bytes.Buffer
	if err := run(t.Context(), []string{"-project", dir, "-source", "neon"}, &out, to); err != nil {
		t.Fatalf("create: %v", err)
	}
	file := strings.TrimSpace(strings.TrimPrefix(out.String(), "Backup created and checked: "))
	t.Setenv("DATABASE_URL", neonURL)
	t.Setenv("BACKUP_NEON_URL", neonURL)
	t.Setenv("PGHOST", "ep-made-up.aws.neon.tech")
	calls, dumps = nil, 0
	to.neon = func(string, backup.Remote) backup.Dump {
		t.Error("restore asked for the Neon database")
		return nil
	}

	if err := run(t.Context(), []string{"-project", dir, "restore", file, "viastra_pulih"}, io.Discard, to); err != nil {
		t.Fatalf("restore: %v", err)
	}
	if len(calls) == 0 || strings.Contains(strings.Join(calls, "\n"), "neon.tech") {
		t.Errorf("calls %v", calls)
	}

	calls = nil
	for _, args := range [][]string{
		{"-source", "neon", "restore", file, "viastra_pulih"},
		{"restore", file, neonURL},
	} {
		if err := run(t.Context(), append([]string{"-project", dir}, args...), io.Discard, to); err == nil {
			t.Errorf("%v was accepted", args[:len(args)-1])
		}
	}
	for _, call := range calls {
		if strings.Contains(call, "neon.tech") {
			t.Errorf("the address reached %s", call)
		}
	}
}
