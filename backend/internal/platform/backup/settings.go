package backup

import (
	"cmp"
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
	// The hosted database's address, and what is wrong with its line in .env.
	neonURL    string
	neonURLErr error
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
	var bad []error
	get := func(key, fallback string) string {
		if value := getenv(key); value != "" {
			return value
		}
		value, err := dotenvValue(file[key])
		if err != nil {
			bad = append(bad, fmt.Errorf("%s in .env: %w", key, err))
		}
		return cmp.Or(value, fallback)
	}

	s := Settings{
		Dir:          get("BACKUP_DIR", "backups"),
		Passphrase:   get("BACKUP_PASSPHRASE", ""),
		databaseURL:  get("DATABASE_URL", ""),
		postgresPort: get("POSTGRES_PORT", "5434"),
	}
	// Read apart from the others: a bad line here must not stop a laptop backup.
	if s.neonURL = strings.TrimSpace(getenv(NeonURLKey)); s.neonURL == "" {
		s.neonURL, s.neonURLErr = dotenvValue(file[NeonURLKey])
	}
	keep := get("BACKUP_KEEP", strconv.Itoa(defaultKeep))
	if err := errors.Join(bad...); err != nil {
		return Settings{}, err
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
	// With a single one, a bad new backup would replace the only good one.
	s.Keep, err = strconv.Atoi(keep)
	if err != nil || s.Keep < 2 {
		return Settings{}, errors.New("BACKUP_KEEP must be a number, at least 2")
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
	// These would override what was just checked.
	for _, key := range []string{"host", "hostaddr", "port", "dbname", "database", "user", "service"} {
		if u.Query().Has(key) {
			return "", fmt.Errorf("DATABASE_URL must not set %s after the question mark", key)
		}
	}
	name := strings.TrimPrefix(u.Path, "/")
	return name, checkDatabaseName(name)
}

// Neon is the hosted database, taken from BACKUP_NEON_URL.
func (s Settings) Neon() (Remote, error) {
	if s.neonURLErr != nil {
		return Remote{}, fmt.Errorf("%s in .env: %w", NeonURLKey, s.neonURLErr)
	}
	if s.neonURL == "" {
		return Remote{}, errors.New(NeonURLKey + " is required, set it in .env to the direct address of the Neon database")
	}
	return parseRemote(s.neonURL)
}

// readDotenv returns the text after "=" for each key.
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
		values[strings.TrimSpace(key)] = value
	}
	return values, nil
}

// dotenvValue takes a value exactly as written, apart from surrounding quotes, so
// that the passphrase is the one the user sees. It refuses what could be read in
// two ways. No error holds the value.
func dotenvValue(raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value != "" && (value[0] == '"' || value[0] == '\'') {
		if len(value) < 2 || strings.IndexByte(value[1:], value[0]) != len(value)-2 {
			return "", errors.New("close the quote at the end of the line, with nothing after it")
		}
		return value[1 : len(value)-1], nil
	}
	if strings.Contains(raw, " #") || strings.Contains(raw, "\t#") {
		return "", errors.New("remove the comment, or put the value in quotes")
	}
	return value, nil
}
