// Package backup makes, checks and restores encrypted PostgreSQL dumps.
//
// A backup is a pg_dump custom-format archive inside a passphrase-encrypted age
// file, so the age program can open it without Viastra.
package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"filippo.io/age"
)

const (
	partialSuffix = ".partial"
	// A backup takes far less than this, so an older partial file was left by a
	// process that died.
	stalePartialAge = 24 * time.Hour
)

var (
	// backupName matches only the files Create makes. Nothing else is ever removed.
	backupName   = regexp.MustCompile(`^viastra-\d{8}T\d{6}Z-[A-Z2-7]{6}\.dump\.age$`)
	databaseName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
)

// Backup works on one folder of backups.
type Backup struct {
	Dir string
	// Keep is how many backups stay in Dir after a new one is made.
	Keep       int
	Passphrase string
	Postgres   Postgres
	// RepoDir is this public repository. Git must ignore backups stored inside it.
	RepoDir string
	// workFactor lowers the passphrase cost in tests. Zero keeps age's default.
	workFactor int
}

// Create writes a new backup of database, checks it, and only then removes the
// oldest ones. It returns a path whenever the new backup is good, even if
// removing old ones failed.
func (b Backup) Create(ctx context.Context, database string) (string, error) {
	if err := checkDatabaseName(database); err != nil {
		return "", err
	}
	if err := os.MkdirAll(b.Dir, 0o700); err != nil {
		return "", fmt.Errorf("create backup folder: %w", err)
	}
	name := "viastra-" + time.Now().UTC().Format("20060102T150405Z") + "-" + rand.Text()[:6] + ".dump.age"
	if err := b.checkIgnored(ctx, name); err != nil {
		return "", err
	}

	// The final name appears only once the file is complete and checked.
	path := filepath.Join(b.Dir, name)
	partial := path + partialSuffix
	defer func() { _ = os.Remove(partial) }()
	if err := b.write(ctx, partial, database); err != nil {
		return "", fmt.Errorf("create backup: %w", err)
	}
	if err := b.Check(ctx, partial); err != nil {
		return "", fmt.Errorf("check new backup: %w", err)
	}
	if err := os.Rename(partial, path); err != nil {
		return "", fmt.Errorf("save backup: %w", err)
	}

	if err := b.prune(name); err != nil {
		return path, fmt.Errorf("remove old backups: %w", err)
	}
	return path, nil
}

// write stores a new dump at path and returns once it is on the disk.
func (b Backup) write(ctx context.Context, path, database string) (err error) {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) //nolint:gosec // Our own name in the user's folder.
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	if err := b.dump(ctx, file, database); err != nil {
		return err
	}
	return file.Sync()
}

// dump streams pg_dump through encryption, so the dump is never on disk in the clear.
func (b Backup) dump(ctx context.Context, w io.Writer, database string) error {
	recipient, err := age.NewScryptRecipient(b.Passphrase)
	if err != nil {
		return err
	}
	if b.workFactor != 0 {
		recipient.SetWorkFactor(b.workFactor)
	}
	out := &writeRecorder{w: w}
	encrypted, err := age.Encrypt(out, recipient)
	if err != nil {
		return err
	}
	if err := b.Postgres(ctx, nil, encrypted, "pg_dump", "--format=custom", "--dbname="+database); err != nil {
		// A full disk also breaks pg_dump's pipe. Report the cause.
		if out.err != nil {
			return out.err
		}
		return err
	}
	// Close writes the last chunk. Without it the file does not decrypt.
	return encrypted.Close()
}

// Check proves that a backup decrypts to its last byte and that pg_restore can
// read all of it.
func (b Backup) Check(ctx context.Context, path string) error {
	var list bytes.Buffer
	if err := b.read(ctx, path, &list, "pg_restore", "--list"); err != nil {
		return err
	}
	// An empty or unrelated database must not push good backups out.
	if !strings.Contains(list.String(), " TABLE DATA public goose_db_version ") {
		return errors.New("this is not a Viastra database: it has no migration table")
	}
	// The list only needs the start of the archive. Turning all of it into SQL
	// also catches a dump that stopped halfway.
	return b.read(ctx, path, io.Discard, "pg_restore", "--file=/dev/null")
}

// read decrypts the backup at path into a PostgreSQL program.
func (b Backup) read(ctx context.Context, path string, stdout io.Writer, program string, args ...string) error {
	identity, err := age.NewScryptIdentity(b.Passphrase)
	if err != nil {
		return err
	}
	file, err := os.Open(path) //nolint:gosec // The user names the backup to read.
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	plain, err := age.Decrypt(file, identity)
	if _, ok := errors.AsType[*age.NoIdentityMatchError](err); ok {
		return errors.New("cannot open the backup: wrong passphrase, or a damaged file header")
	}
	if err != nil {
		return fmt.Errorf("cannot open the backup, it may be damaged: %w", err)
	}

	runErr := b.Postgres(ctx, plain, stdout, program, args...)
	// The program may stop before the end of its input, and only reaching the
	// end proves that the file is whole.
	if _, err := io.Copy(io.Discard, plain); err != nil {
		return fmt.Errorf("the backup is damaged or incomplete: %w", err)
	}
	return runErr
}

// Restore loads a backup into database, which must not exist yet or hold nothing.
// It never replaces data.
func (b Backup) Restore(ctx context.Context, path, database string) (err error) {
	if err := checkDatabaseName(database); err != nil {
		return err
	}
	// A bad file is found before a database is created for it.
	if err := b.Check(ctx, path); err != nil {
		return err
	}

	exists, err := b.query(ctx, "postgres", "SELECT 1 FROM pg_database WHERE datname = '"+database+"'")
	if err != nil {
		return err
	}
	if exists == "" {
		if err := b.Postgres(ctx, nil, io.Discard, "createdb", "--template=template0", database); err != nil {
			return err
		}
		defer func() {
			if err != nil {
				// Only the database made above, and even after Ctrl+C.
				err = errors.Join(err, b.Postgres(context.WithoutCancel(ctx), nil, io.Discard, "dropdb", database))
			}
		}()
	} else {
		relations, err := b.query(ctx, database, "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace"+
			" WHERE n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'")
		if err != nil {
			return err
		}
		if relations != "0" {
			return fmt.Errorf("database %s already has tables, restore into a new name", database)
		}
	}

	// One transaction: the database gets everything or nothing.
	return b.read(ctx, path, io.Discard, "pg_restore", "--dbname="+database, "--single-transaction", "--no-owner")
}

func (b Backup) query(ctx context.Context, database, sql string) (string, error) {
	var out bytes.Buffer
	err := b.Postgres(ctx, nil, &out, "psql", "--no-psqlrc", "--tuples-only", "--no-align",
		"--dbname="+database, "--command="+sql)
	return strings.TrimSpace(out.String()), err
}

// Latest returns the newest backup in the folder.
func (b Backup) Latest() (string, error) {
	entries, err := os.ReadDir(b.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	// ReadDir sorts by name, and the names start with the time.
	for _, entry := range slices.Backward(entries) {
		if entry.Type().IsRegular() && backupName.MatchString(entry.Name()) {
			return filepath.Join(b.Dir, entry.Name()), nil
		}
	}
	return "", fmt.Errorf("there is no backup in %s", b.Dir)
}

// prune removes all but the newest Keep backups. The one just made always stays,
// even if the clock once ran ahead and older files look newer.
func (b Backup) prune(current string) error {
	entries, err := os.ReadDir(b.Dir)
	if err != nil {
		return err
	}
	var older, stale []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || name == current {
			continue
		}
		if backupName.MatchString(name) {
			older = append(older, name)
			continue
		}
		if base, ok := strings.CutSuffix(name, partialSuffix); ok && backupName.MatchString(base) {
			if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > stalePartialAge {
				stale = append(stale, name)
			}
		}
	}

	excess := max(0, len(older)-(b.Keep-1))
	var errs []error
	for _, name := range append(stale, older[:excess]...) {
		// Another backup running at the same time may have removed it already.
		if err := os.Remove(filepath.Join(b.Dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// checkIgnored refuses a folder inside the repository whose backups git would
// pick up, because the repository is public.
func (b Backup) checkIgnored(ctx context.Context, name string) error {
	if b.RepoDir == "" {
		return nil
	}
	dir, err := filepath.Abs(b.Dir)
	if err != nil {
		return err
	}
	for _, file := range []string{name, name + partialSuffix} {
		cmd := exec.CommandContext(ctx, "git", "-C", b.RepoDir, "check-ignore", "--quiet", filepath.Join(dir, file)) //nolint:gosec // Our own file name.
		// Exit status 1 means "not ignored". Any other failure means the folder
		// is outside the repository, or there is no git to commit the file with.
		if exit, ok := errors.AsType[*exec.ExitError](cmd.Run()); ok && exit.ExitCode() == 1 {
			return fmt.Errorf("%s is in the repository but git does not ignore it, choose another BACKUP_DIR", dir)
		}
	}
	return nil
}

func checkDatabaseName(name string) error {
	if !databaseName.MatchString(name) {
		return fmt.Errorf("database name %q must be lower case letters, digits and underscores", name)
	}
	return nil
}

// writeRecorder remembers why writing failed.
type writeRecorder struct {
	w   io.Writer
	err error
}

func (r *writeRecorder) Write(p []byte) (int, error) {
	n, err := r.w.Write(p)
	if err != nil {
		r.err = err
	}
	return n, err
}
