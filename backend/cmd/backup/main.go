// Command backup makes, checks and restores encrypted backups of the local database.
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

const usage = `Usage: backup [-project DIR] COMMAND

  create                   back up the database named in DATABASE_URL
  check [FILE]             check a backup, the newest one by default
  restore FILE DATABASE    restore a backup into a new or empty database
`

var errUsage = errors.New("unknown command or wrong number of arguments")

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	// A second Ctrl+C then exits at once.
	context.AfterFunc(ctx, stop)
	err := run(ctx, os.Args[1:], os.Stdout, backup.Compose)
	stop()
	if err != nil {
		fmt.Fprintln(os.Stderr, "backup:", err)
		if errors.Is(err, errUsage) {
			fmt.Fprint(os.Stderr, "\n"+usage)
		}
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, out io.Writer, postgres func(projectDir string) backup.Postgres) error {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	project := flags.String("project", ".", "folder of the project, or a folder inside it")
	if err := flags.Parse(args); err != nil {
		return errUsage
	}
	command, args := flags.Arg(0), flags.Args()
	if len(args) > 0 {
		args = args[1:]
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
	// docker and git have no use for it.
	if err := os.Unsetenv("BACKUP_PASSPHRASE"); err != nil {
		return err
	}
	b := backup.Backup{
		Dir:        settings.Dir,
		Keep:       settings.Keep,
		Passphrase: settings.Passphrase,
		Postgres:   postgres(projectDir),
		RepoDir:    projectDir,
	}

	switch command {
	case "create":
		err = create(ctx, b, settings, out)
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

func create(ctx context.Context, b backup.Backup, settings backup.Settings, out io.Writer) error {
	database, err := settings.Database()
	if err != nil {
		return err
	}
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
