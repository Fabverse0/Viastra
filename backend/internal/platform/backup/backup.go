// Package backup makes, checks and restores encrypted PostgreSQL dumps.
//
// A backup is a pg_dump custom-format archive inside a passphrase-encrypted age
// file, so the age program can open it without Viastra. The database can be the
// one on the laptop or a hosted one; everything else runs on the laptop.
package backup

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"filippo.io/age"
)

const (
	// How costly it is to turn the passphrase into a key, when writing and at
	// most when reading. It is age's own default, so the age program agrees.
	scryptWorkFactor = 18
	timeLayout       = "20060102T150405Z"
	partialSuffix    = ".partial"
	// A backup takes far less than this, so an older partial file was left by a
	// process that died.
	stalePartialAge = 24 * time.Hour
)

var (
	// backupName matches only the files Create makes. Nothing else is ever removed.
	backupName = regexp.MustCompile(`^viastra-(neon-)?\d{8}T\d{6}Z-[A-Z2-7]{6}\.dump\.age$`)
	// checkName matches only the databases tryRestore makes.
	checkName    = regexp.MustCompile(`^viastra_check_(\d{8}t\d{6}z)_[a-z2-7]{6}$`)
	databaseName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
)

// The new backup is fine, but it is no reason to remove one that holds data.
var errNoUsers = errors.New("the database has no users, so no older backup was removed")

// Backup works on one folder of backups.
type Backup struct {
	Dir string
	// Keep is how many backups stay in Dir after a new one is made.
	Keep       int
	Passphrase string
	// Postgres is the server on the laptop. Restore writes to this one only.
	Postgres Postgres
	// Neon works on the backups of the hosted database, which are named, listed
	// and removed apart from the laptop's.
	Neon bool
	// Remote dumps the hosted database. Only Create of a Neon backup needs it.
	Remote Dump
	// RepoDir is this public repository. Git must ignore backups stored inside it.
	RepoDir string
	// workFactor lowers the passphrase cost in tests. Zero keeps age's default.
	workFactor int
}

func (b Backup) prefix() string {
	if b.Neon {
		return "viastra-neon-"
	}
	return "viastra-"
}

// own reports whether name is a backup of the same database as this one's.
func (b Backup) own(name string) bool {
	return backupName.MatchString(name) && strings.HasPrefix(name, "viastra-neon-") == b.Neon
}

// Create writes a new backup, checks it, and only then removes the oldest ones.
// It dumps database on the laptop, or the remote one for Neon, where database is
// empty. A Neon backup must also restore on the laptop before it is kept. It
// returns a path whenever the new backup is good, even if an error says that old
// ones were not removed.
func (b Backup) Create(ctx context.Context, database string) (string, error) {
	if !b.Neon {
		if err := checkDatabaseName(database); err != nil {
			return "", err
		}
	} else if b.Remote == nil || database != "" {
		return "", errors.New("a Neon backup needs the remote database and no local one")
	}
	if err := os.MkdirAll(b.Dir, 0o700); err != nil {
		return "", fmt.Errorf("create backup folder: %w", err)
	}
	name := b.prefix() + time.Now().UTC().Format(timeLayout) + "-" + rand.Text()[:6] + ".dump.age"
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
	// Counted in the trial restore, so the hosted database is only ever dumped.
	var users string
	if b.Neon {
		var err error
		if users, err = b.tryRestore(ctx, partial); err != nil {
			return "", fmt.Errorf("try to restore the new backup on the laptop: %w", err)
		}
	}
	if err := os.Rename(partial, path); err != nil {
		return "", fmt.Errorf("save backup: %w", err)
	}

	// A fresh or wiped database must not push out the backups that still hold data.
	if !b.Neon {
		var err error
		if users, err = b.query(ctx, database, countUsers); err != nil {
			return path, fmt.Errorf("count users, so no older backup was removed: %w", err)
		}
	}
	if users == "0" {
		return path, errNoUsers
	}
	if err := b.prune(name); err != nil {
		return path, fmt.Errorf("remove old backups: %w", err)
	}
	return path, nil
}

const checkPrefix = "viastra_check_"

const countUsers = "SELECT count(*) FROM users"

// tryRestore loads the backup at path into a database made for this alone,
// counts its users, and drops it again.
func (b Backup) tryRestore(ctx context.Context, path string) (users string, err error) {
	if err := b.dropLeftovers(ctx); err != nil {
		return "", err
	}
	database := checkPrefix + strings.ToLower(time.Now().UTC().Format(timeLayout)+"_"+rand.Text()[:6])
	if err := b.Postgres(ctx, nil, io.Discard, "createdb", "--template=template0", database); err != nil {
		return "", err
	}
	defer func() {
		// Even after Ctrl+C.
		err = errors.Join(err, b.Postgres(context.WithoutCancel(ctx), nil, io.Discard, "dropdb", database))
	}()
	if err := b.load(ctx, path, database); err != nil {
		return "", err
	}
	return b.query(ctx, database, countUsers)
}

// dropLeftovers removes the databases of trial restores that were killed. They
// hold readable personal data. Recent ones may belong to a run that is still going.
func (b Backup) dropLeftovers(ctx context.Context) error {
	names, err := b.query(ctx, "postgres", "SELECT datname FROM pg_database WHERE starts_with(datname, '"+checkPrefix+"')")
	if err != nil {
		return err
	}
	for name := range strings.FieldsSeq(names) {
		match := checkName.FindStringSubmatch(name)
		if match == nil {
			continue
		}
		made, err := time.Parse(timeLayout, strings.ToUpper(match[1]))
		if err != nil || time.Since(made) < stalePartialAge {
			continue
		}
		if err := b.Postgres(ctx, nil, io.Discard, "dropdb", name); err != nil {
			return fmt.Errorf("drop what an older trial restore left: %w", err)
		}
	}
	return nil
}

// load puts all of the backup into database in one transaction, so it gets
// everything or nothing.
func (b Backup) load(ctx context.Context, path, database string) error {
	return b.read(ctx, path, io.Discard, "pg_restore", "--dbname="+database, "--single-transaction", "--no-owner")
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
	recipient.SetWorkFactor(cmp.Or(b.workFactor, scryptWorkFactor))
	out := &writeRecorder{w: w}
	encrypted, err := age.Encrypt(out, recipient)
	if err != nil {
		return err
	}
	source := b.Remote
	if !b.Neon {
		source = func(ctx context.Context, stdout io.Writer) error {
			return b.Postgres(ctx, nil, stdout, "pg_dump", "--format=custom", "--dbname="+database)
		}
	}
	if err := source(ctx, encrypted); err != nil {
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
	// A file asking for more could use gigabytes of memory.
	identity.SetMaxWorkFactor(scryptWorkFactor)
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
	// New databases are copied from the templates, and psql and others use postgres.
	if database == "postgres" || database == "template0" || database == "template1" {
		return fmt.Errorf("database %s belongs to PostgreSQL, restore into another name", database)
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

	return b.load(ctx, path, database)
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
		if entry.Type().IsRegular() && b.own(entry.Name()) {
			return filepath.Join(b.Dir, entry.Name()), nil
		}
	}
	return "", fmt.Errorf("there is no backup in %s", b.Dir)
}

// prune removes backups older than the one just made, until Keep are left of
// those and it. Newer ones are never touched: they come from a backup running at
// the same time, or from a clock that ran ahead, and counting them could remove
// every good backup.
func (b Backup) prune(current string) error {
	entries, err := os.ReadDir(b.Dir)
	if err != nil {
		return err
	}
	var older, stale []string
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() {
			continue
		}
		if b.own(name) {
			if name < current {
				older = append(older, name)
			}
			continue
		}
		if base, ok := strings.CutSuffix(name, partialSuffix); ok && b.own(base) {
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

// FutureDated names the backups dated after now, made while the clock was wrong.
func (b Backup) FutureDated() []string {
	now := time.Now().UTC().Format(timeLayout)
	// A folder that cannot be read has nothing to warn about.
	entries, _ := os.ReadDir(b.Dir)
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if b.own(name) && strings.TrimPrefix(name, b.prefix())[:len(now)] > now {
			names = append(names, name)
		}
	}
	return names
}

// checkIgnored refuses a folder inside the repository unless git confirms that
// it ignores the backups there, because the repository is public.
func (b Backup) checkIgnored(ctx context.Context, name string) error {
	if b.RepoDir == "" {
		return nil
	}
	dir, err := filepath.Abs(b.Dir)
	if err != nil {
		return err
	}
	// A folder outside the repository, or on another drive, cannot be committed.
	if inside, err := filepath.Rel(b.RepoDir, dir); err != nil || !filepath.IsLocal(inside) {
		return nil
	}
	for _, file := range []string{name, name + partialSuffix} {
		err := runCommand(ctx, nil, io.Discard, "git check-ignore", "git", "-C", b.RepoDir, "check-ignore", "--quiet", filepath.Join(dir, file))
		if err != nil {
			return fmt.Errorf("%s is in the project and git does not confirm that it ignores backups there, choose another BACKUP_DIR: %w", dir, err)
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
