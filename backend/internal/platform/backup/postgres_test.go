package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/migrations"
)

// These tests run the real pg_dump and pg_restore. They need the server behind
// TEST_DATABASE_URL to be a container that docker can reach, named in
// TEST_POSTGRES_CONTAINER.
type server struct {
	url      string
	admin    *pgx.Conn
	postgres Postgres
}

func realServer(t *testing.T) server {
	t.Helper()
	url, container := os.Getenv("TEST_DATABASE_URL"), os.Getenv("TEST_POSTGRES_CONTAINER")
	if url == "" || container == "" {
		if os.Getenv("CI") != "" {
			t.Fatal("TEST_DATABASE_URL and TEST_POSTGRES_CONTAINER are required in CI")
		}
		t.Skip("TEST_DATABASE_URL and TEST_POSTGRES_CONTAINER are not both set, so there is no real pg_dump to run")
	}
	s := server{url: url, postgres: Container(container)}
	s.admin = s.connect(t, "")
	return s
}

// testContainer is the container that realServer runs the programs in.
func testContainer(t *testing.T) string {
	t.Helper()
	return os.Getenv("TEST_POSTGRES_CONTAINER")
}

// connect opens the named database, or the one in the URL.
func (s server) connect(t *testing.T, database string) *pgx.Conn {
	t.Helper()
	cfg, err := pgx.ParseConfig(s.url)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL is not a valid URL")
	}
	if database != "" {
		cfg.Database = database
	}
	conn, err := pgx.ConnectConfig(t.Context(), cfg)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// name reserves a database name. Whatever gets that name is dropped afterwards.
func (s server) name(t *testing.T) string {
	t.Helper()
	name := "test_backup_" + strings.ToLower(rand.Text())
	t.Cleanup(func() {
		if _, err := s.admin.Exec(context.Background(), "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop test database: %v", err)
		}
	})
	return name
}

func (s server) exists(t *testing.T, database string) bool {
	t.Helper()
	var found bool
	err := s.admin.QueryRow(t.Context(), "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", database).Scan(&found)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

// seeded creates a database with every migration and some data.
func (s server) seeded(t *testing.T) string {
	t.Helper()
	name := s.migrated(t)
	if _, err := s.connect(t, name).Exec(t.Context(), seed); err != nil {
		t.Fatalf("insert test data: %v", err)
	}
	return name
}

// migrated creates a database with every migration and no data.
func (s server) migrated(t *testing.T) string {
	t.Helper()
	name := s.name(t)
	if _, err := s.admin.Exec(t.Context(), "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create test database: %v", err)
	}
	conn := s.connect(t, name)

	db := stdlib.OpenDB(*conn.Config())
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatalf("load migrations: %v", err)
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatalf("run migrations: %v", err)
	}
	return name
}

// data returns every row of every table, and where each sequence stands.
func (s server) data(t *testing.T, database string) map[string][]string {
	t.Helper()
	conn := s.connect(t, database)
	collect := func(sql string) []string {
		rows, err := conn.Query(t.Context(), sql)
		if err != nil {
			t.Fatal(err)
		}
		values, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return values
	}
	tables := collect("SELECT tablename::text FROM pg_tables WHERE schemaname = 'public' ORDER BY 1")
	result := map[string][]string{
		"sequences": collect("SELECT format('%s=%s', sequencename, last_value) FROM pg_sequences ORDER BY 1"),
	}
	for _, table := range tables {
		result[table] = collect("SELECT to_jsonb(t)::text FROM " + pgx.Identifier{table}.Sanitize() + " t ORDER BY 1")
	}
	return result
}

// schema is what pg_dump says about the structure, without its random markers.
func (s server) schema(t *testing.T, database string) string {
	t.Helper()
	var out bytes.Buffer
	if err := s.postgres(t.Context(), nil, &out, "pg_dump", "--schema-only", "--dbname="+database); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for line := range strings.Lines(out.String()) {
		if !strings.HasPrefix(line, `\restrict`) && !strings.HasPrefix(line, `\unrestrict`) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}

func TestRealBackupRestoresEveryRow(t *testing.T) {
	s := realServer(t)
	source := s.seeded(t)
	before := s.data(t, source)
	b := testBackup(t.TempDir(), s.postgres)

	path, err := b.Create(t.Context(), source)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	// Far more than a pipe holds, so that pg_restore --list stops long before
	// the end of its input.
	if info, err := os.Stat(path); err != nil || info.Size() < 1<<20 {
		t.Fatalf("backup is too small to test streaming: %v, %v", info, err)
	}
	if err := b.Check(t.Context(), path); err != nil {
		t.Fatalf("check: %v", err)
	}

	same := func(t *testing.T, database string) {
		t.Helper()
		after := s.data(t, database)
		if got, want := slices.Sorted(maps.Keys(after)), slices.Sorted(maps.Keys(before)); !slices.Equal(got, want) {
			t.Fatalf("tables %v, want %v", got, want)
		}
		for table, rows := range before {
			if !slices.Equal(after[table], rows) {
				t.Errorf("table %s differs after the restore", table)
			}
		}
		if s.schema(t, database) != s.schema(t, source) {
			t.Error("the schema differs after the restore")
		}
	}

	t.Run("into a new database", func(t *testing.T) {
		target := s.name(t)
		if err := b.Restore(t.Context(), path, target); err != nil {
			t.Fatalf("restore: %v", err)
		}
		same(t, target)
		wantError(t, b.Restore(t.Context(), path, target), "already has tables")
		same(t, target)
	})

	t.Run("into an empty database", func(t *testing.T) {
		target := s.name(t)
		if _, err := s.admin.Exec(t.Context(), "CREATE DATABASE "+target); err != nil {
			t.Fatal(err)
		}
		if err := b.Restore(t.Context(), path, target); err != nil {
			t.Fatalf("restore: %v", err)
		}
		same(t, target)
	})

	t.Run("never over data", func(t *testing.T) {
		wantError(t, b.Restore(t.Context(), path, source), "already has tables")
		same(t, source)
	})

	t.Run("a damaged file creates no database", func(t *testing.T) {
		content, err := os.ReadFile(path) //nolint:gosec // A file the test made.
		if err != nil {
			t.Fatal(err)
		}
		damaged := filepath.Join(t.TempDir(), "damaged")
		writeFile(t, damaged, string(content[:len(content)-1]))
		target := s.name(t)

		wantError(t, b.Restore(t.Context(), damaged, target), "damaged or incomplete")
		if s.exists(t, target) {
			t.Error("a database was created")
		}
	})

	t.Run("a restore that breaks halfway leaves nothing", func(t *testing.T) {
		broken := b
		broken.Postgres = func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
			if program == "pg_restore" && strings.HasPrefix(args[0], "--dbname=") {
				dump, err := io.ReadAll(stdin)
				if err != nil {
					return err
				}
				stdin = bytes.NewReader(dump[:len(dump)-len(dump)/10])
			}
			return s.postgres(ctx, stdin, stdout, program, args...)
		}

		target := s.name(t)
		wantError(t, broken.Restore(t.Context(), path, target), "pg_restore")
		if s.exists(t, target) {
			t.Error("the new database was not dropped")
		}

		// A database that was already there stays, and stays empty.
		if _, err := s.admin.Exec(t.Context(), "CREATE DATABASE "+target); err != nil {
			t.Fatal(err)
		}
		wantError(t, broken.Restore(t.Context(), path, target), "pg_restore")
		if rows := s.data(t, target); len(rows) != 1 {
			t.Errorf("%d tables were left behind", len(rows)-1)
		}
	})
}

func TestRealFailuresLeaveNoFile(t *testing.T) {
	s := realServer(t)
	source := s.seeded(t)
	noFiles := func(t *testing.T, b Backup, ctx context.Context, database, want string) {
		t.Helper()
		_, err := b.Create(ctx, database)
		wantError(t, err, want)
		if got := files(t, b.Dir); len(got) != 0 {
			t.Errorf("folder holds %v, want nothing", got)
		}
	}

	t.Run("pg_dump cannot connect", func(t *testing.T) {
		noFiles(t, testBackup(t.TempDir(), s.postgres), t.Context(), s.name(t), "does not exist")
	})

	t.Run("a dump cut short without an error", func(t *testing.T) {
		short := func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
			if program != "pg_dump" {
				return s.postgres(ctx, stdin, stdout, program, args...)
			}
			var dump bytes.Buffer
			if err := s.postgres(ctx, stdin, &dump, program, args...); err != nil {
				return err
			}
			_, err := stdout.Write(dump.Bytes()[:dump.Len()/2])
			return err
		}
		noFiles(t, testBackup(t.TempDir(), short), t.Context(), source, "check new backup")
	})

	t.Run("cancelled during the dump", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		interrupted := func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
			return s.postgres(ctx, stdin, writerFunc(func(p []byte) (int, error) {
				cancel()
				return stdout.Write(p)
			}), program, args...)
		}
		noFiles(t, testBackup(t.TempDir(), interrupted), ctx, source, "create backup")
	})
}

func TestRealNewDatabaseKeepsOldBackups(t *testing.T) {
	s := realServer(t)
	b := testBackup(t.TempDir(), s.postgres)
	b.Keep = 2
	for _, old := range oldBackups {
		writeFile(t, filepath.Join(b.Dir, old), "x")
	}

	path, err := b.Create(t.Context(), s.migrated(t))
	wantError(t, err, "no users")
	if got := files(t, b.Dir); path == "" || len(got) != len(oldBackups)+1 {
		t.Errorf("folder holds %v", got)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestComposeSaysWhenPostgresIsNotRunning(t *testing.T) {
	realServer(t)
	dir := t.TempDir()
	// A project of its own, with nothing started. Asking about it changes nothing.
	writeFile(t, filepath.Join(dir, composeFile),
		"name: backup-test-"+strings.ToLower(rand.Text())+"\nservices:\n  postgres:\n    image: postgres:19.0-alpine3.25\n")

	err := Compose(dir)(t.Context(), nil, io.Discard, "pg_dump")
	wantError(t, err, "not running")
	if errors.Unwrap(err) != nil {
		t.Errorf("unexpected cause: %v", err)
	}
}

func TestComposeNeverRepeatsDotenv(t *testing.T) {
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker is not installed")
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, composeFile),
		"name: backup-test-"+strings.ToLower(rand.Text())+"\nservices:\n  postgres:\n    image: postgres:19.0-alpine3.25\n")
	// Compose quotes such a line in its complaint.
	writeFile(t, filepath.Join(dir, ".env"), "GOOGLE_CLIENT_SECRET='GOCSPX-made-up\n")

	err := Compose(dir)(t.Context(), nil, io.Discard, "pg_dump")
	wantError(t, err, "could not look up")
	if strings.Contains(err.Error(), "GOCSPX") {
		t.Errorf("error shows a line of .env: %v", err)
	}
}

// seed puts at least one row in every table.
const seed = `
INSERT INTO users (id, google_id, email, name, locale)
VALUES ('00000000-0000-7000-8000-000000000001', 'google-1', 'someone@example.com', 'Sari ☆ "Test"', 'en');
INSERT INTO sessions (user_id, token_hash, expires_at)
SELECT id, '\x00ff10'::bytea, now() + interval '1 day' FROM users;
INSERT INTO areas (id, user_id, name, color, icon, position)
SELECT '00000000-0000-7000-8000-000000000002', id, 'Kuliah', 'blue', 'book', 1 FROM users;
INSERT INTO goals (id, user_id, area_id, title, description, start_date, end_date, progress_type, target_value, unit)
SELECT '00000000-0000-7000-8000-000000000003', user_id, id, 'Lari 500 km', E'baris satu\nbaris dua\t\\.', '2027-01-01', '2027-12-31', 'target', 500.25, 'km' FROM areas;
INSERT INTO milestones (id, user_id, goal_id, title, position, celebrate, completed_at)
SELECT '00000000-0000-7000-8000-000000000004', user_id, id, '100 km', 1, true, now() FROM goals;
INSERT INTO goal_progress_entries (user_id, goal_id, value, entry_date)
SELECT user_id, id, 12.5, '2027-01-02' FROM goals;
INSERT INTO daily_logs (user_id, log_date, mood, mood_tags, note, gratitude)
SELECT id, '2027-01-02', 4, ARRAY['capek', 'a,b', 'NULL'], 'catatan', '' FROM users;
INSERT INTO notes (user_id, title, body, frontmatter)
SELECT id, 'Catatan 日本語', repeat('isi panjang ', 1000), '{"tags": ["a", null], "n": 1.50}' FROM users;
INSERT INTO tasks (id, user_id, title, recurrence_rule, recurrence_start)
SELECT '00000000-0000-7000-8000-000000000005', id, 'Olahraga', 'FREQ=DAILY', '2027-01-01' FROM users;
INSERT INTO task_occurrences (task_id, user_id, occurrence_date, status, completed_at)
SELECT id, user_id, '2027-01-02', 'done', now() FROM tasks;
INSERT INTO calendar_events (id, user_id, title, start_date, end_date, start_time, end_time, recurrence_rule)
SELECT '00000000-0000-7000-8000-000000000006', id, 'Kuliah', '2027-01-07', '2027-01-07', '08:00', '09:40', 'FREQ=WEEKLY' FROM users;
INSERT INTO calendar_event_occurrences (event_id, user_id, occurrence_date, cancelled)
SELECT id, user_id, '2027-01-14', true FROM calendar_events;
INSERT INTO daily_focus (user_id, focus_date, position, task_id)
SELECT user_id, '2027-01-02', 1, id FROM tasks;
INSERT INTO inbox_items (user_id, content)
SELECT id, (SELECT string_agg(md5(random()::text), ' ') FROM generate_series(1, 100000)) FROM users;
INSERT INTO timeline_events (user_id, event_type, entity_type, entity_id, payload)
SELECT user_id, 'task.completed', 'task', id, '{"title": "Olahraga"}' FROM tasks;
INSERT INTO reviews (user_id, kind, period_start, content)
SELECT id, 'yearly', '2027-01-01', 'setahun' FROM users;
INSERT INTO notification_settings (user_id, quiet_start, quiet_end, check_in_time, telegram_enabled, web_push_enabled)
SELECT id, '22:00', '06:00', '21:00', false, true FROM users;
INSERT INTO achievements (user_id, source, goal_id, milestone_id, title, achieved_on, evidence)
SELECT user_id, 'auto', goal_id, id, title, '2027-01-02', '[{"label": "x", "url": "https://example.com"}]' FROM milestones;
INSERT INTO affirmations (user_id, content) SELECT id, 'bisa' FROM users;
INSERT INTO vision_items (user_id, title, position) SELECT id, 'rumah', 1 FROM users;
INSERT INTO wishlist_items (user_id, title, estimated_price, reward_goal_id)
SELECT user_id, 'keyboard', 1500000, id FROM goals;
INSERT INTO links (user_id, source_type, source_id, target_type, target_id, position)
SELECT user_id, 'note', id, 'goal', '00000000-0000-7000-8000-000000000003', 1 FROM notes;
INSERT INTO github_repos (user_id, github_id, full_name, url, private, fork) SELECT id, 1, 'a/b', 'https://github.com/a/b', false, false FROM users;
INSERT INTO github_commit_days (repo_id, user_id, day, commits, last_commit_at) SELECT id, user_id, '2027-01-07', 2, '2027-01-07 01:00Z' FROM github_repos;
INSERT INTO github_counts (repo_id, user_id, time_zone) SELECT id, user_id, 'Asia/Jakarta' FROM github_repos;
INSERT INTO coding_days (user_id, day, last_active_at) SELECT id, '2027-01-07', '2027-01-07 01:00Z' FROM users;
INSERT INTO coding_times (coding_day_id, user_id, project, seconds) SELECT id, user_id, 'viastra', 60 FROM coding_days;
`
