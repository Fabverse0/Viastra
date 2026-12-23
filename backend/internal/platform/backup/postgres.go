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
	const script = `exec "$0" --username="${POSTGRES_USER:-postgres}" "$@"`
	return func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
		docker := append([]string{"exec", "--interactive", id, "sh", "-c", script, program}, args...)
		return runCommand(ctx, stdin, stdout, program, "docker", docker...)
	}
}

// Compose runs the programs in the postgres service of the project in dir.
func Compose(dir string) Postgres {
	return func(ctx context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
		var id bytes.Buffer
		err := runCommand(ctx, nil, &id, "docker compose", "docker",
			"compose", "--file", filepath.Join(dir, composeFile), "ps", "--quiet", "postgres")
		if err != nil {
			// Compose's own message can quote a line of .env, secrets included.
			return errors.New("docker compose could not look up the postgres container. " +
				"Is Docker running? `docker compose ps` in the project folder shows why")
		}
		container := strings.TrimSpace(id.String())
		if container == "" {
			return errors.New("the postgres container is not running, start it with: docker compose up -d --wait postgres")
		}
		return Container(container)(ctx, stdin, stdout, program, args...)
	}
}

func runCommand(ctx context.Context, stdin io.Reader, stdout io.Writer, label, name string, args ...string) error {
	var stderr tail
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // No shell on this side, and database names are validated.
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
