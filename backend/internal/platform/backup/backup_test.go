package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testPassphrase = "correct horse battery staple"
	listing        = "3; 0 16384 TABLE DATA public goose_db_version viastra\n"
)

// Large enough for several age chunks of 64 KiB.
var dumpContent = append([]byte("PLAINTEXT-MARKER"), bytes.Repeat([]byte("x"), 200<<10)...)

// fakePostgres stands in for the server, so these tests run without Docker.
// Like pg_restore, which need not read to the end, it reads only the start of
// its input.
func fakePostgres(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
	switch program {
	case "pg_dump":
		_, err := stdout.Write(dumpContent)
		return err
	case "pg_restore":
		if _, err := io.ReadFull(stdin, make([]byte, 100)); err != nil {
			return err
		}
		if args[0] == "--list" {
			_, err := io.WriteString(stdout, listing)
			return err
		}
		return nil
	case "psql":
		// The number of users.
		_, err := io.WriteString(stdout, "1\n")
		return err
	}
	return errors.New("unexpected program " + program)
}

func testBackup(dir string, postgres Postgres) Backup {
	return Backup{Dir: dir, Keep: 14, Passphrase: testPassphrase, Postgres: postgres, workFactor: 10}
}

func create(t *testing.T, b Backup) string {
	t.Helper()
	path, err := b.Create(t.Context(), "viastra")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	return path
}

func files(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil { //nolint:gosec // A test path.
		t.Fatal(err)
	}
}

func wantError(t *testing.T, err error, text string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), text) {
		t.Fatalf("error = %v, want one containing %q", err, text)
	}
	if strings.Contains(err.Error(), testPassphrase) {
		t.Fatalf("error shows the passphrase: %v", err)
	}
}

func TestCreateWritesAnEncryptedCheckedFile(t *testing.T) {
	b := testBackup(filepath.Join(t.TempDir(), "new", "folder"), fakePostgres)
	path := create(t, b)

	if !backupName.MatchString(filepath.Base(path)) {
		t.Errorf("unexpected name %s", path)
	}
	if got := files(t, b.Dir); len(got) != 1 {
		t.Errorf("folder holds %v, want only the backup", got)
	}
	content, err := os.ReadFile(path) //nolint:gosec // A file the test made.
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(content, []byte("age-encryption.org/v1\n")) || bytes.Contains(content, []byte("PLAINTEXT-MARKER")) {
		t.Error("the file is not an encrypted age file")
	}
	if err := b.Check(t.Context(), path); err != nil {
		t.Errorf("check: %v", err)
	}
	latest, err := b.Latest()
	if err != nil || latest != path {
		t.Errorf("latest = %q, %v, want %q", latest, err, path)
	}
}

func TestCheckRefusesTheWrongPassphrase(t *testing.T) {
	b := testBackup(t.TempDir(), fakePostgres)
	path := create(t, b)
	b.Passphrase = "another passphrase entirely"

	wantError(t, b.Check(t.Context(), path), "wrong passphrase")
}

func TestCheckRefusesDamagedFiles(t *testing.T) {
	b := testBackup(t.TempDir(), fakePostgres)
	good, err := os.ReadFile(create(t, b))
	if err != nil {
		t.Fatal(err)
	}
	flip := func(at int) []byte {
		bad := slices.Clone(good)
		bad[at] ^= 1
		return bad
	}
	// The last chunk and its tag. Cutting exactly there leaves whole chunks only.
	lastChunk := len(dumpContent)%(64<<10) + 16

	for name, content := range map[string][]byte{
		"empty":                   {},
		"header only":             good[:100],
		"cut in half":             good[:len(good)/2],
		"cut at a chunk boundary": good[:len(good)-lastChunk],
		"last byte missing":       good[:len(good)-1],
		"first byte changed":      flip(0),
		"header byte changed":     flip(40),
		"middle byte changed":     flip(len(good) / 2),
		"last byte changed":       flip(len(good) - 1),
		"byte added":              append(slices.Clone(good), 0),
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "damaged")
			writeFile(t, path, string(content))
			if err := b.Check(t.Context(), path); err == nil {
				t.Fatal("check accepted a damaged file")
			}
		})
	}
}

func TestFailedBackupLeavesNothingAndRemovesNothing(t *testing.T) {
	broken := errors.New("pg_dump broke")
	for name, test := range map[string]struct {
		postgres Postgres
		want     string
	}{
		"pg_dump fails halfway": {
			func(_ context.Context, _ io.Reader, stdout io.Writer, _ string, _ ...string) error {
				_, _ = stdout.Write(dumpContent)
				return broken
			},
			"pg_dump broke",
		},
		"pg_dump writes nothing": {
			func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
				if program == "pg_dump" {
					return nil
				}
				return fakePostgres(ctx, stdin, stdout, program, args...)
			},
			"check new backup",
		},
		"not a Viastra database": {
			func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
				if program == "pg_restore" && args[0] == "--list" {
					return nil
				}
				return fakePostgres(ctx, stdin, stdout, program, args...)
			},
			"not a Viastra database",
		},
		"pg_restore cannot read it": {
			func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
				if program == "pg_restore" && args[0] != "--list" {
					return broken
				}
				return fakePostgres(ctx, stdin, stdout, program, args...)
			},
			"pg_dump broke",
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := testBackup(t.TempDir(), test.postgres)
			b.Keep = 1
			old := "viastra-20200101T000000Z-AAAAAA.dump.age"
			writeFile(t, filepath.Join(b.Dir, old), "old")

			path, err := b.Create(t.Context(), "viastra")
			wantError(t, err, test.want)
			if path != "" {
				t.Errorf("path = %q, want none", path)
			}
			if got := files(t, b.Dir); !slices.Equal(got, []string{old}) {
				t.Errorf("folder holds %v, want only the old backup", got)
			}
		})
	}
}

// fullDisk fails once it has taken some bytes.
type fullDisk struct{ left int }

var errDiskFull = errors.New("no space left on device")

func (d *fullDisk) Write(p []byte) (int, error) {
	if len(p) > d.left {
		return 0, errDiskFull
	}
	d.left -= len(p)
	return len(p), nil
}

func TestDumpReportsAFullDisk(t *testing.T) {
	// The real program only sees its pipe break.
	brokenPipe := func(_ context.Context, _ io.Reader, stdout io.Writer, _ string, _ ...string) error {
		if _, err := stdout.Write(dumpContent); err != nil {
			return errors.New("broken pipe")
		}
		return nil
	}
	for name, room := range map[string]int{"at the header": 0, "during the dump": 70 << 10, "at the last chunk": len(dumpContent)} {
		t.Run(name, func(t *testing.T) {
			err := testBackup(t.TempDir(), brokenPipe).dump(t.Context(), &fullDisk{left: room}, "viastra")
			if !errors.Is(err, errDiskFull) {
				t.Fatalf("error = %v, want %v", err, errDiskFull)
			}
		})
	}
}

func TestCreateReportsAnUnusableFolder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	writeFile(t, file, "")

	_, err := testBackup(file, fakePostgres).Create(t.Context(), "viastra")
	wantError(t, err, "create backup folder")
}

func TestRetentionRemovesOnlyOldBackups(t *testing.T) {
	dir := t.TempDir()
	b := testBackup(dir, fakePostgres)
	b.Keep = 3
	stale := "viastra-20200101T000000Z-STALEA.dump.age.partial"
	untouched := []string{
		// Newer than anything Create makes now, as after a clock that ran ahead.
		"viastra-29990101T000000Z-AAAAAA.dump.age",
		"viastra-29990102T000000Z-AAAAAA.dump.age",
		// The two newest of the older ones.
		"viastra-20200103T000000Z-AAAAAA.dump.age",
		"viastra-20200104T000000Z-AAAAAA.dump.age",
		"viastra-20200101T000000Z-FRESHA.dump.age.partial",
		"viastra.dump.age",
		"viastra-20200101T000000Z-AAAAAA.dump.age.bak",
		"copy of viastra-20200101T000000Z-AAAAAA.dump.age",
		"notes.txt",
		"other.partial",
	}
	removed := []string{
		"viastra-20200101T000000Z-AAAAAA.dump.age",
		"viastra-20200102T000000Z-AAAAAA.dump.age",
		stale,
	}
	for _, name := range append(slices.Clone(untouched), removed...) {
		writeFile(t, filepath.Join(dir, name), "x")
	}
	longAgo := time.Now().Add(-48 * time.Hour)
	for _, name := range []string{stale, "notes.txt", "other.partial"} {
		if err := os.Chtimes(filepath.Join(dir, name), longAgo, longAgo); err != nil {
			t.Fatal(err)
		}
	}
	// A folder with a backup's name is not a backup.
	folder := "viastra-20190101T000000Z-AAAAAA.dump.age"
	if err := os.Mkdir(filepath.Join(dir, folder), 0o700); err != nil {
		t.Fatal(err)
	}

	path := create(t, b)

	want := append([]string{folder, filepath.Base(path)}, untouched...)
	slices.Sort(want)
	if got := files(t, dir); !slices.Equal(got, want) {
		t.Errorf("folder holds\n%v\nwant\n%v", got, want)
	}
}

func TestTwoBackupsAtOnce(t *testing.T) {
	var started sync.WaitGroup
	started.Add(2)
	// Both dumps are in flight at the same moment.
	together := func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
		if program == "pg_dump" {
			started.Done()
			started.Wait()
		}
		return fakePostgres(ctx, stdin, stdout, program, args...)
	}
	b := testBackup(t.TempDir(), together)

	var done sync.WaitGroup
	paths := make([]string, 2)
	for i := range paths {
		done.Go(func() {
			path, err := b.Create(t.Context(), "viastra")
			if err != nil {
				t.Errorf("create: %v", err)
			}
			paths[i] = path
		})
	}
	done.Wait()

	if paths[0] == paths[1] {
		t.Fatalf("both backups are %s", paths[0])
	}
	for _, path := range paths {
		if err := b.Check(t.Context(), path); err != nil {
			t.Errorf("check %s: %v", path, err)
		}
	}
	if got := files(t, b.Dir); len(got) != 2 {
		t.Errorf("folder holds %v, want two backups", got)
	}
}

func TestCreateRefusesAFolderGitWouldCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	if out, err := exec.CommandContext(t.Context(), "git", "init", "--quiet", repo).CombinedOutput(); err != nil { //nolint:gosec // A test folder.
		t.Fatalf("git init: %v: %s", err, out)
	}
	writeFile(t, filepath.Join(repo, ".gitignore"), "/backups/\n")
	in := func(dir string) Backup {
		b := testBackup(dir, fakePostgres)
		b.RepoDir = repo
		return b
	}

	for _, dir := range []string{repo, filepath.Join(repo, "docs")} {
		_, err := in(dir).Create(t.Context(), "viastra")
		wantError(t, err, "git does not confirm")
	}
	if got := files(t, filepath.Join(repo, "docs")); len(got) != 0 {
		t.Errorf("folder holds %v, want nothing", got)
	}
	create(t, in(filepath.Join(repo, "backups")))
	// Outside the repository nothing can be committed by mistake.
	create(t, in(t.TempDir()))

	// Git cannot say that it ignores anything here.
	plain := t.TempDir()
	b := testBackup(filepath.Join(plain, "backups"), fakePostgres)
	b.RepoDir = plain
	_, err := b.Create(t.Context(), "viastra")
	wantError(t, err, "git does not confirm")

	t.Setenv("PATH", "")
	_, err = in(filepath.Join(repo, "backups")).Create(t.Context(), "viastra")
	wantError(t, err, "git does not confirm")
	create(t, in(t.TempDir()))
}

func TestNamesThatAreNotDatabasesAreRefused(t *testing.T) {
	never := func(context.Context, io.Reader, io.Writer, string, ...string) error {
		t.Error("a program ran")
		return nil
	}
	b := testBackup(t.TempDir(), never)
	for _, name := range []string{"", "Viastra", "a b", "a'b", "a;drop", "host=example.com", "postgres://x/y", "-x", strings.Repeat("a", 64)} {
		if _, err := b.Create(t.Context(), name); err == nil {
			t.Errorf("create accepted %q", name)
		}
		if err := b.Restore(t.Context(), "file", name); err == nil {
			t.Errorf("restore accepted %q", name)
		}
	}
}

func TestLatestWithoutBackups(t *testing.T) {
	for _, dir := range []string{t.TempDir(), filepath.Join(t.TempDir(), rand.Text())} {
		_, err := testBackup(dir, fakePostgres).Latest()
		wantError(t, err, "there is no backup")
	}
}

// Every process prunes once its own backup is in place. In whatever order they
// get there, they must not remove each other's until too few are left.
func TestBackupsRunningTogetherNeverRemoveEachOther(t *testing.T) {
	names := []string{
		"viastra-20261223T000000Z-AAAAAA.dump.age",
		"viastra-20261223T000000Z-BBBBBB.dump.age",
		"viastra-20261223T000001Z-AAAAAA.dump.age",
	}
	for _, keep := range []int{1, 2} {
		for _, order := range [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
			b := testBackup(t.TempDir(), nil)
			b.Keep = keep
			for _, name := range names {
				writeFile(t, filepath.Join(b.Dir, name), "x")
			}
			for _, process := range order {
				if err := b.prune(names[process]); err != nil {
					t.Fatal(err)
				}
			}
			if got, want := files(t, b.Dir), names[len(names)-keep:]; !slices.Equal(got, want) {
				t.Errorf("keep %d, order %v: folder holds %v, want %v", keep, order, got, want)
			}
		}
	}
}

// newServer answers like a server that has none of the databases asked about.
func newServer(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
	switch program {
	case "psql", "createdb", "dropdb":
		return nil
	}
	return fakePostgres(ctx, stdin, stdout, program, args...)
}

func TestRestoreChecksTheFileBeforeTouchingTheServer(t *testing.T) {
	b := testBackup(t.TempDir(), fakePostgres)
	good, err := os.ReadFile(create(t, b))
	if err != nil {
		t.Fatal(err)
	}
	damaged := filepath.Join(t.TempDir(), "damaged")
	writeFile(t, damaged, string(good[:len(good)-1]))
	b.Postgres = func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
		if program != "pg_restore" {
			t.Errorf("%s ran for a damaged file", program)
		}
		return newServer(ctx, stdin, stdout, program, args...)
	}

	wantError(t, b.Restore(t.Context(), damaged, "target"), "damaged or incomplete")
}

func TestRestoreDropsItsDatabaseAfterCtrlC(t *testing.T) {
	b := testBackup(t.TempDir(), fakePostgres)
	path := create(t, b)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	dropped := false
	b.Postgres = func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
		switch {
		case program == "pg_restore" && strings.HasPrefix(args[0], "--dbname="):
			cancel()
			return ctx.Err()
		case program == "dropdb":
			// A cancelled context would stop the real program from starting.
			dropped = ctx.Err() == nil
		}
		return newServer(ctx, stdin, stdout, program, args...)
	}

	err := b.Restore(ctx, path, "target")
	if !errors.Is(err, context.Canceled) || !dropped {
		t.Errorf("error = %v, dropped = %t", err, dropped)
	}
}

func TestRestoreRefusesTheDatabasesOfPostgreSQL(t *testing.T) {
	never := func(context.Context, io.Reader, io.Writer, string, ...string) error {
		t.Error("a program ran")
		return nil
	}
	for _, name := range []string{"postgres", "template0", "template1"} {
		wantError(t, testBackup(t.TempDir(), never).Restore(t.Context(), "file", name), "belongs to PostgreSQL")
	}
}

func TestCheckRefusesAFileThatAsksForTooMuchWork(t *testing.T) {
	b := testBackup(t.TempDir(), fakePostgres)
	path := create(t, b)
	content, err := os.ReadFile(path) //nolint:gosec // A file the test made.
	if err != nil {
		t.Fatal(err)
	}
	// The cost is written at the end of the header's second line.
	expensive := bytes.Replace(content, []byte(" 10\n"), []byte(" 19\n"), 1)
	writeFile(t, path, string(expensive))

	wantError(t, b.Check(t.Context(), path), "work factor too large")
}

func TestLatestIsTheNewestBackup(t *testing.T) {
	b := testBackup(t.TempDir(), fakePostgres)
	newest := "viastra-20200103T000000Z-AAAAAA.dump.age"
	for _, name := range []string{
		"viastra-20200102T000000Z-ZZZZZZ.dump.age", newest, "viastra-20200101T000000Z-AAAAAA.dump.age",
		"viastra-20200104T000000Z-AAAAAA.dump.age.partial", "zzz.txt",
	} {
		writeFile(t, filepath.Join(b.Dir, name), "x")
	}

	latest, err := b.Latest()
	if err != nil || filepath.Base(latest) != newest {
		t.Errorf("latest = %q, %v, want %s", latest, err, newest)
	}
}

func TestFutureDatedBackupsAreNamed(t *testing.T) {
	b := testBackup(t.TempDir(), fakePostgres)
	future := "viastra-29990101T000000Z-AAAAAA.dump.age"
	writeFile(t, filepath.Join(b.Dir, future), "x")
	create(t, b)

	if got := b.FutureDated(); !slices.Equal(got, []string{future}) {
		t.Errorf("future dated = %v, want %s", got, future)
	}
}

var oldBackups = []string{
	"viastra-20200101T000000Z-AAAAAA.dump.age",
	"viastra-20200102T000000Z-AAAAAA.dump.age",
	"viastra-20200103T000000Z-AAAAAA.dump.age",
}

func TestADatabaseWithoutUsersKeepsEveryOldBackup(t *testing.T) {
	for name, test := range map[string]struct {
		count string
		fails error
		want  string
	}{
		"no users":          {count: "0\n", want: "no users"},
		"users not counted": {fails: errors.New("no such table"), want: "no such table"},
	} {
		t.Run(name, func(t *testing.T) {
			b := testBackup(t.TempDir(), func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
				if program == "psql" {
					_, _ = io.WriteString(stdout, test.count)
					return test.fails
				}
				return fakePostgres(ctx, stdin, stdout, program, args...)
			})
			b.Keep = 2
			for _, old := range oldBackups {
				writeFile(t, filepath.Join(b.Dir, old), "x")
			}

			path, err := b.Create(t.Context(), "viastra")
			wantError(t, err, test.want)
			want := append(slices.Clone(oldBackups), filepath.Base(path))
			if got := files(t, b.Dir); !slices.Equal(got, want) {
				t.Errorf("folder holds %v, want %v", got, want)
			}
		})
	}
}

func TestCreateReportsWhatItCouldNotRemove(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can remove anything")
	}
	b := testBackup(t.TempDir(), nil)
	b.Keep = 2
	for _, old := range oldBackups {
		writeFile(t, filepath.Join(b.Dir, old), "x")
	}
	b.Postgres = func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
		// The new backup has its name by now. Windows cannot remove an open file,
		// other systems cannot remove from a read-only folder.
		if program == "psql" {
			stuck, err := os.Open(filepath.Join(b.Dir, oldBackups[0]))
			if err != nil {
				return err
			}
			t.Cleanup(func() { _ = stuck.Close() })
			if err := os.Chmod(b.Dir, 0o500); err != nil { //nolint:gosec // A test folder.
				return err
			}
			t.Cleanup(func() { _ = os.Chmod(b.Dir, 0o700) }) //nolint:gosec // A test folder.
		}
		return fakePostgres(ctx, stdin, stdout, program, args...)
	}

	path, err := b.Create(t.Context(), "viastra")
	wantError(t, err, "remove old backups")
	if path == "" {
		t.Error("the new backup was not reported")
	}
}
