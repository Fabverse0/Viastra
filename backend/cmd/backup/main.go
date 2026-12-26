// Command backup makes, checks and restores encrypted database backups.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/Fabverse0/viastra/backend/internal/platform/backup"
)

const usage = `Usage: backup [-project DIR] [-source laptop|neon] COMMAND

  create                   back up the database named in DATABASE_URL, or with
                           -source neon the one in BACKUP_NEON_URL
  check [FILE]             check a backup, the newest one of the source by default
  restore FILE DATABASE    restore a backup into a new or empty database on the laptop

With -source neon, create is the default command.
`

var errUsage = errors.New("unknown command or wrong number of arguments")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// A second Ctrl+C then exits at once.
	context.AfterFunc(ctx, stop)
	err := run(ctx, os.Args[1:], os.Stdout, servers{laptop: backup.Compose, neon: backup.ComposeDump})
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "backup:", err)
		if errors.Is(err, errUsage) {
			fmt.Fprint(os.Stderr, "\n"+usage)
		}
		os.Exit(1)
	}
}

// servers reaches the two databases, so that tests can stand in for them.
type servers struct {
	laptop func(projectDir string) backup.Postgres
	neon   func(projectDir string, remote backup.Remote) backup.Dump
}

func run(ctx context.Context, args []string, out io.Writer, to servers) error {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	project := flags.String("project", ".", "folder of the project, or a folder inside it")
	source := flags.String("source", "laptop", "laptop or neon")
	if err := flags.Parse(args); err != nil {
		return errUsage
	}
	command, args := flags.Arg(0), flags.Args()
	if len(args) > 0 {
		args = args[1:]
	}
	neon := *source == "neon"
	if !neon && *source != "laptop" {
		return errUsage
	}
	if neon && command == "" {
		command = "create"
	}
	if neon && command == "restore" {
		return errors.New("restore only writes to the laptop, run it without -source")
	}
	valid := command == "create" && len(args) == 0 ||
		command == "check" && len(args) <= 1 ||
		command == "restore" && len(args) == 2
	if !valid {
		return errUsage
	}

	projectDir, err := backup.ProjectDir(*project)
	if err != nil {
		return err
	}
	settings, err := backup.Load(projectDir, os.Getenv)
	if err != nil {
		return err
	}
	// docker and git have no use for them.
	for _, key := range []string{"BACKUP_PASSPHRASE", backup.NeonURLKey} {
		if err := os.Unsetenv(key); err != nil {
			return err
		}
	}
	b := backup.Backup{
		Dir:        settings.Dir,
		Keep:       settings.Keep,
		Passphrase: settings.Passphrase,
		Postgres:   to.laptop(projectDir),
		Neon:       neon,
		RepoDir:    projectDir,
	}

	switch command {
	case "create":
		var database string
		if neon {
			var remote backup.Remote
			if remote, err = settings.Neon(); err != nil {
				return err
			}
			b.Remote = to.neon(projectDir, remote)
		} else if database, err = settings.Database(); err != nil {
			return err
		}
		err = create(ctx, b, database, out)
	case "check":
		err = check(ctx, b, args, out)
	case "restore":
		if err = b.Restore(ctx, args[0], args[1]); err == nil {
			_, _ = fmt.Fprintf(out, "Restored into database %s. The app still uses the old one.\n"+
				"README.md explains how to switch.\n", args[1])
		}
	}
	if err != nil && ctx.Err() != nil {
		return fmt.Errorf("cancelled: %w", err)
	}
	return err
}

func create(ctx context.Context, b backup.Backup, database string, out io.Writer) error {
	path, err := b.Create(ctx, database)
	if path != "" {
		_, _ = fmt.Fprintln(out, "Backup created and checked:", path)
		warnFutureDated(b, out)
	}
	return err
}

func warnFutureDated(b backup.Backup, out io.Writer) {
	if names := b.FutureDated(); len(names) > 0 {
		_, _ = fmt.Fprintf(out, "Warning: backups dated in the future, from a wrong clock: %s\n"+
			"They count as the newest, so check without a file name picks one, and they are\n"+
			"not removed. Rename or delete them.\n", strings.Join(names, ", "))
	}
}

func check(ctx context.Context, b backup.Backup, args []string, out io.Writer) error {
	var path string
	if len(args) == 1 {
		path = args[0]
	} else {
		latest, err := b.Latest()
		if err != nil {
			return err
		}
		path = latest
		warnFutureDated(b, out)
	}
	if err := b.Check(ctx, path); err != nil {
		return err
	}
	_, _ = fmt.Fprintln(out, "Backup is good:", path)
	return nil
}
