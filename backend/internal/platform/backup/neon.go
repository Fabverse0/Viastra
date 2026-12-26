package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
)

// NeonURLKey holds the direct address of the hosted database. It is a secret.
const NeonURLKey = "BACKUP_NEON_URL"

// Remote is a database on another machine. Nothing here can do more than read
// it: its only use is Dump, which runs pg_dump.
type Remote struct {
	host, port, user, password, database string
	sslMode, rootCert, channelBinding    string
}

// Dump writes a custom-format dump of the database to back up.
type Dump func(ctx context.Context, stdout io.Writer) error

var (
	hostName       = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)
	remoteDatabase = regexp.MustCompile(`^[A-Za-z0-9_-]{1,63}$`)
	ipInMessage    = regexp.MustCompile(`\((?:[0-9]+\.[0-9.]+|[0-9a-f]*:[0-9a-f:.]+)\)`)
)

// parseRemote accepts only the direct, encrypted address of a hosted database.
// No error holds any part of the value.
func parseRemote(value string) (Remote, error) {
	refuse := func(format string, args ...any) (Remote, error) {
		return Remote{}, fmt.Errorf(NeonURLKey+" "+format, args...)
	}
	u, err := url.Parse(value)
	if err != nil {
		return refuse("is not a valid URL")
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		return refuse("must start with postgresql://")
	}
	query, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return refuse("is not a valid URL")
	}
	for key, values := range query {
		switch {
		case (key == "sslmode" || key == "channel_binding") && len(values) == 1:
		case slices.Contains([]string{"host", "hostaddr", "port", "dbname", "database", "user", "password", "service"}, key):
			return refuse("must not set %s after the question mark", key)
		default:
			// An unknown name could be a piece of a badly written password.
			return refuse("may only set sslmode and channel_binding after the question mark, each once")
		}
	}

	host := strings.ToLower(u.Hostname())
	if !hostName.MatchString(host) || net.ParseIP(host) != nil {
		return refuse("must name the server by its full host name, not this laptop or an IP address")
	}
	if first, _, _ := strings.Cut(host, "."); strings.HasSuffix(first, "-pooler") {
		return refuse("is a pooled address, use the direct one: turn off connection pooling in Neon, " +
			`or remove "-pooler" from the host name`)
	}
	if mode := query.Get("sslmode"); mode != "require" && mode != "verify-ca" && mode != "verify-full" {
		return refuse("needs sslmode=require (or stricter) after the question mark")
	}
	if binding := query.Get("channel_binding"); query.Has("channel_binding") && binding != "require" && binding != "prefer" {
		return refuse("must not turn channel_binding off")
	}
	password, _ := u.User.Password()
	if u.User.Username() == "" || password == "" {
		return refuse("needs a user and a password")
	}
	database := strings.TrimPrefix(u.Path, "/")
	if !remoteDatabase.MatchString(database) {
		return refuse("needs a database name after the host")
	}
	port := u.Port()
	if port == "" {
		port = "5432"
	}
	// Stricter than what the URL may ask for: sslmode=require alone does not
	// check who answers, and the whole database travels over this connection.
	return Remote{
		host: host, port: port, user: u.User.Username(), password: password, database: database,
		sslMode: "verify-full", rootCert: "system", channelBinding: "require",
	}, nil
}

func (r Remote) environment() []string {
	return []string{
		"PGHOST=" + r.host,
		"PGPORT=" + r.port,
		"PGUSER=" + r.user,
		"PGPASSWORD=" + r.password,
		"PGDATABASE=" + r.database,
		"PGSSLMODE=" + r.sslMode,
		"PGSSLROOTCERT=" + r.rootCert,
		"PGCHANNELBINDING=" + r.channelBinding,
		"PGCONNECT_TIMEOUT=30",
	}
}

// dumpArgs are the arguments for docker. They name the variables without their
// values, so docker copies them from its own environment and no other process
// sees them on a command line.
func (r Remote) dumpArgs(container string) []string {
	args := []string{"exec"}
	for _, variable := range r.environment() {
		name, _, _ := strings.Cut(variable, "=")
		args = append(args, "--env", name)
	}
	// Roles of the hosting provider do not exist on the laptop, so their grants
	// would stop a restore.
	return append(args, container, "sh", "-c", `unset PGHOSTADDR PGSERVICE PGSERVICEFILE; exec pg_dump "$@"`,
		"pg_dump", "--format=custom", "--no-password", "--no-privileges")
}

// dump runs pg_dump in the container against the remote server.
func (r Remote) dump(ctx context.Context, container string, stdout io.Writer) error {
	env := append(os.Environ(), r.environment()...)
	err := runWithEnv(ctx, env, nil, stdout, "pg_dump", "docker", r.dumpArgs(container)...)
	if err != nil {
		return r.redact(err)
	}
	return nil
}

// redact removes the address and the sign-in from what pg_dump reports.
func (r Remote) redact(err error) error {
	message := err.Error()
	endpoint, _, _ := strings.Cut(r.host, ".")
	for _, secret := range []string{r.password, r.host, endpoint, r.user, r.database} {
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "[hidden]")
		}
	}
	return errors.New(ipInMessage.ReplaceAllString(message, "([hidden])"))
}

// ContainerDump dumps remote with the pg_dump inside a running container.
func ContainerDump(id string, remote Remote) Dump {
	return func(ctx context.Context, stdout io.Writer) error {
		return remote.dump(ctx, id, stdout)
	}
}

// ComposeDump dumps remote with the pg_dump of the postgres service in dir.
func ComposeDump(dir string, remote Remote) Dump {
	return func(ctx context.Context, stdout io.Writer) error {
		id, err := composeContainer(ctx, dir)
		if err != nil {
			return err
		}
		return remote.dump(ctx, id, stdout)
	}
}
