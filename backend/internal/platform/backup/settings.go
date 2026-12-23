package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	composeFile         = "docker-compose.yml"
	minPassphraseLength = 16
	defaultKeep         = 14
)

// Settings are read from the environment and, for keys not set there, from the
// project's .env file, which is where air gets the server's settings.
type Settings struct {
	Dir          string
	Keep         int
	Passphrase   string
	databaseURL  string
	postgresPort string
}

// ProjectDir returns the folder holding docker-compose.yml, at or above start.
func ProjectDir(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, composeFile)); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no %s here or in a folder above, run this inside the project", composeFile)
		}
		dir = parent
	}
}

// Load reads the settings. No error message holds a secret value.
func Load(projectDir string, getenv func(string) string) (Settings, error) {
	file, err := readDotenv(filepath.Join(projectDir, ".env"))
	if err != nil {
		return Settings{}, err
	}
	get := func(key, fallback string) string {
		if value := getenv(key); value != "" {
			return value
		}
		if value := file[key]; value != "" {
			return value
		}
		return fallback
	}

	s := Settings{
		Dir:          get("BACKUP_DIR", "backups"),
		Passphrase:   get("BACKUP_PASSPHRASE", ""),
		databaseURL:  get("DATABASE_URL", ""),
		postgresPort: get("POSTGRES_PORT", "5434"),
	}
	if !filepath.IsAbs(s.Dir) {
		s.Dir = filepath.Join(projectDir, s.Dir)
	}
	switch {
	case s.Passphrase == "":
		return Settings{}, errors.New("BACKUP_PASSPHRASE is required, set it in .env or in the environment")
	case utf8.RuneCountInString(s.Passphrase) < minPassphraseLength:
		return Settings{}, fmt.Errorf("BACKUP_PASSPHRASE must be at least %d characters", minPassphraseLength)
	}
	s.Keep, err = strconv.Atoi(get("BACKUP_KEEP", strconv.Itoa(defaultKeep)))
	if err != nil || s.Keep < 1 {
		return Settings{}, errors.New("BACKUP_KEEP must be a number, at least 1")
	}
	return s, nil
}

// Database is the one the server uses, taken from DATABASE_URL. It must be the
// local compose database, because that is the only one the backup can reach.
func (s Settings) Database() (string, error) {
	if s.databaseURL == "" {
		return "", errors.New("DATABASE_URL is required, it names the database to back up")
	}
	u, err := url.Parse(s.databaseURL)
	if err != nil {
		// The parse error would repeat the URL, password included.
		return "", errors.New("DATABASE_URL is not a valid URL")
	}
	local := u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1"
	if (u.Scheme != "postgres" && u.Scheme != "postgresql") || !local || u.Port() != s.postgresPort {
		return "", fmt.Errorf("DATABASE_URL must point at the compose database, postgres://...@127.0.0.1:%s/name", s.postgresPort)
	}
	name := strings.TrimPrefix(u.Path, "/")
	return name, checkDatabaseName(name)
}

// Redact hides secrets that another program's output might repeat, such as a
// complaint from docker compose about a line in .env.
func (s Settings) Redact(message string) string {
	secrets := []string{s.Passphrase}
	if u, err := url.Parse(s.databaseURL); err == nil {
		password, _ := u.User.Password()
		secrets = append(secrets, password)
	}
	for _, secret := range secrets {
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "[hidden]")
		}
	}
	return message
}

// readDotenv takes each value exactly as written, apart from surrounding quotes,
// so that the passphrase is the one the user sees in the file.
func readDotenv(path string) (map[string]string, error) {
	content, err := os.ReadFile(path) //nolint:gosec // The project's own .env.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read .env: %w", err)
	}
	values := map[string]string{}
	for line := range strings.Lines(strings.TrimPrefix(string(content), "\ufeff")) {
		key, value, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.HasPrefix(key, "#") {
			continue
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && (value[0] == '"' || value[0] == '\'') && value[len(value)-1] == value[0] {
			value = value[1 : len(value)-1]
		}
		values[strings.TrimSpace(key)] = value
	}
	return values, nil
}
