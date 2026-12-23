package backup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func noEnv(string) string { return "" }

func project(t *testing.T, dotenv string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, composeFile), "")
	writeFile(t, filepath.Join(dir, ".env"), dotenv)
	return dir
}

func TestLoadReadsDotenvAndLetsTheEnvironmentWin(t *testing.T) {
	// As Windows PowerShell 5.1 writes it: a byte order mark and CRLF.
	dir := project(t, "\ufeff# comment\r\nBACKUP_PASSPHRASE=\"a passphrase with # and = in it\"\r\nBACKUP_KEEP=3\r\n"+
		"DATABASE_URL=postgres://viastra:secret@127.0.0.1:5434/viastra?sslmode=disable\r\n")

	s, err := Load(dir, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if s.Passphrase != "a passphrase with # and = in it" || s.Keep != 3 || s.Dir != filepath.Join(dir, "backups") {
		t.Errorf("unexpected settings: keep %d, dir %s", s.Keep, s.Dir)
	}
	if database, err := s.Database(); err != nil || database != "viastra" {
		t.Errorf("database = %q, %v", database, err)
	}

	elsewhere := t.TempDir()
	env := map[string]string{"BACKUP_KEEP": "9", "BACKUP_DIR": elsewhere}
	s, err = Load(dir, func(key string) string { return env[key] })
	if err != nil {
		t.Fatal(err)
	}
	if s.Keep != 9 || s.Dir != elsewhere {
		t.Errorf("keep %d, dir %s, want the environment's", s.Keep, s.Dir)
	}
}

func TestLoadDefaultsWithoutDotenv(t *testing.T) {
	s, err := Load(t.TempDir(), func(key string) string {
		return map[string]string{"BACKUP_PASSPHRASE": testPassphrase}[key]
	})
	if err != nil {
		t.Fatal(err)
	}
	if s.Keep != 14 {
		t.Errorf("keep = %d, want 14", s.Keep)
	}
	_, err = s.Database()
	wantError(t, err, "DATABASE_URL is required")
}

func TestLoadRefusesBadSettings(t *testing.T) {
	const short = "fifteen-chars!!"
	for dotenv, want := range map[string]string{ //nolint:gosec // Made-up passphrases.
		"":                           "BACKUP_PASSPHRASE is required",
		"BACKUP_PASSPHRASE=":         "BACKUP_PASSPHRASE is required",
		"BACKUP_PASSPHRASE=" + short: "at least 16 characters",
		"BACKUP_PASSPHRASE=" + testPassphrase + "\nBACKUP_KEEP=0":    "BACKUP_KEEP",
		"BACKUP_PASSPHRASE=" + testPassphrase + "\nBACKUP_KEEP=many": "BACKUP_KEEP",
	} {
		_, err := Load(project(t, dotenv), noEnv)
		wantError(t, err, want)
		if strings.Contains(err.Error(), short) {
			t.Errorf("error shows the value: %v", err)
		}
	}
}

func TestDatabaseMustBeTheComposeOne(t *testing.T) {
	const password = "s3cretpassword"
	for url, want := range map[string]string{
		"postgres://viastra:" + password + "@db.example.com:5434/viastra": "compose database",
		"postgres://viastra:" + password + "@127.0.0.1:5432/viastra":      "compose database",
		"mysql://viastra:" + password + "@127.0.0.1:5434/viastra":         "compose database",
		"postgres://viastra:" + password + "@127.0.0.1:5434":              "database name",
		"postgres://viastra:" + password + "@127.0.0.1:5434/a/b":          "database name",
		"postgres://viastra:" + password + "%zz@127.0.0.1:5434/viastra":   "not a valid URL",
		"postgres://viastra:" + password + "@[::1:5434/viastra":           "not a valid URL",
	} {
		_, err := Settings{databaseURL: url, postgresPort: "5434"}.Database()
		wantError(t, err, want)
		if strings.Contains(err.Error(), password) {
			t.Errorf("error shows the password: %v", err)
		}
	}
	for _, host := range []string{"localhost", "127.0.0.1", "[::1]"} {
		s := Settings{databaseURL: "postgresql://u@" + host + ":5434/viastra_2", postgresPort: "5434"}
		if database, err := s.Database(); err != nil || database != "viastra_2" {
			t.Errorf("%s: database = %q, %v", host, database, err)
		}
	}
}

func TestRedactHidesBothSecrets(t *testing.T) {
	s := Settings{Passphrase: testPassphrase, databaseURL: "postgres://viastra:hunter2pass@localhost:5434/viastra"} //nolint:gosec // Made up.
	got := s.Redact("line 3: " + testPassphrase + " and hunter2pass")
	if want := "line 3: [hidden] and [hidden]"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := (Settings{}).Redact("unchanged"); got != "unchanged" {
		t.Errorf("got %q", got)
	}
}

func TestProjectDirIsFoundFromBelow(t *testing.T) {
	dir := project(t, "")
	below := filepath.Join(dir, "backend", "cmd")
	if err := os.MkdirAll(below, 0o700); err != nil {
		t.Fatal(err)
	}
	got, err := ProjectDir(below)
	if err != nil || got != dir {
		t.Errorf("ProjectDir = %q, %v, want %q", got, err, dir)
	}
}
