package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
)

// Postgres runs one PostgreSQL client program that belongs to the server's version.
type Postgres func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error

// Container runs the programs inside a running PostgreSQL container. They reach
// the server over its local socket, which the official image trusts, so no
// database password is ever passed around.
func Container(id string) Postgres {
	// The variables could send a program to another server, so none is kept.
	const script = `unset PGHOST PGHOSTADDR PGSERVICE PGSERVICEFILE; exec "$0" --username="${POSTGRES_USER:-postgres}" "$@"`
	return func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
		docker := append([]string{"exec", "--interactive", id, "sh", "-c", script, program}, args...)
		return runCommand(ctx, stdin, stdout, program, "docker", docker...)
	}
}

// Compose runs the programs in the postgres service of the project in dir.
func Compose(dir string) Postgres {
	return func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
		container, err := composeContainer(ctx, dir)
		if err != nil {
			return err
		}
		return Container(container)(ctx, stdin, stdout, program, args...)
	}
}

// composeContainer finds the running postgres service of the project in dir.
func composeContainer(ctx context.Context, dir string) (string, error) {
	var id bytes.Buffer
	err := runCommand(ctx, nil, &id, "docker compose", "docker",
		"compose", "--file", filepath.Join(dir, composeFile), "ps", "--quiet", "postgres")
	if err != nil {
		// Compose's own message can quote a line of .env, secrets included.
		return "", errors.New("docker compose could not look up the postgres container. " +
			"Is Docker running? `docker compose ps` in the project folder shows why")
	}
	container := strings.TrimSpace(id.String())
	if container == "" {
		return "", errors.New("the postgres container is not running, start it with: docker compose up -d --wait postgres")
	}
	return container, nil
}

func runCommand(ctx context.Context, stdin io.Reader, stdout io.Writer, label, name string, args ...string) error {
	return runWithEnv(ctx, nil, stdin, stdout, label, name, args...)
}

// runWithEnv is runCommand with its own environment, nil for this process's.
func runWithEnv(ctx context.Context, env []string, stdin io.Reader, stdout io.Writer, label, name string, args ...string) error {
	var stderr tail
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // No shell on this side, and database names are validated.
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, &stderr
	if err := cmd.Run(); err != nil {
		if message := strings.TrimSpace(string(stderr)); message != "" {
			return fmt.Errorf("%s: %w: %s", label, err, message)
		}
		return fmt.Errorf("%s: %w", label, err)
	}
	return nil
}

// tail keeps the end of a program's error output, where the reason is.
type tail []byte

func (t *tail) Write(p []byte) (int, error) {
	const limit = 4096
	*t = append(*t, p...)
	if len(*t) > limit {
		*t = (*t)[len(*t)-limit:]
	}
	return len(p), nil
}
