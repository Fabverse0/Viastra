package backup

import (
	"bytes"
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Joined, so that no scanner takes it for a real one.
var neonPassword = "npg_" + "madeUpPassword"

const neonHost = "ep-made-up-123456.ap-southeast-1.aws.neon.tech"

func neonURL(host, query string) string {
	return "postgresql://neondb_owner:" + neonPassword + "@" + host + "/neondb?" + query
}

func TestNeonTakesTheDirectAddressAndVerifiesTheServer(t *testing.T) {
	r, err := Settings{neonURL: neonURL(neonHost, "sslmode=require&channel_binding=require")}.Neon()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"PGHOST=" + neonHost, "PGPORT=5432", "PGUSER=neondb_owner", "PGPASSWORD=" + neonPassword,
		"PGDATABASE=neondb", "PGSSLMODE=verify-full", "PGSSLROOTCERT=system", "PGCHANNELBINDING=require",
	} {
		if !slices.Contains(r.environment(), want) {
			t.Errorf("environment lacks %s", strings.SplitN(want, "=", 2)[0])
		}
	}
}

func TestNeonAddressNeverReachesACommandLine(t *testing.T) {
	r, err := Settings{neonURL: neonURL(neonHost, "sslmode=require")}.Neon()
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Join(r.dumpArgs("container"), " ")
	for _, secret := range []string{neonPassword, "ep-made-up", "neondb"} {
		if strings.Contains(line, secret) {
			t.Errorf("the command line holds %q: %s", secret, line)
		}
	}
	// Every variable that is set must also be handed to the container.
	for _, variable := range r.environment() {
		name, _, _ := strings.Cut(variable, "=")
		if !strings.Contains(line, "--env "+name+" ") {
			t.Errorf("%s does not reach the container", name)
		}
	}
}

func TestNeonRefusesOtherAddresses(t *testing.T) {
	good := neonURL(neonHost, "sslmode=require")
	pooled := "ep-made-up-123456-pooler.ap-southeast-1.aws.neon.tech"
	cases := map[string]string{
		"":                                 "BACKUP_NEON_URL is required",
		"psql '" + good + "'":              "not a valid URL",
		"mysql://u:p@a.example/db":         "must start with postgresql://",
		neonURL(pooled, "sslmode=require"): "pooled address",
		neonURL(strings.ToUpper(pooled), "sslmode=require"):                             "pooled address",
		neonURL(neonHost, ""):                                                           "needs sslmode=require",
		neonURL(neonHost, "sslmode=disable"):                                            "needs sslmode=require",
		neonURL(neonHost, "sslmode=prefer"):                                             "needs sslmode=require",
		neonURL(neonHost, "sslmode=require&sslmode=disable"):                            "each once",
		neonURL(neonHost, "sslmode=require&options=x"):                                  "each once",
		neonURL(neonHost, "sslmode=require;host=other"):                                 "not a valid URL",
		neonURL(neonHost, "sslmode=require&channel_binding=disable"):                    "channel_binding",
		neonURL("localhost", "sslmode=require"):                                         "full host name",
		neonURL("127.0.0.1:5434", "sslmode=require"):                                    "full host name",
		neonURL("[::1]", "sslmode=require"):                                             "full host name",
		neonURL("postgres", "sslmode=require"):                                          "full host name",
		neonURL("a.example,b-pooler.example", "sslmode=require"):                        "full host name",
		"postgresql://u@" + neonHost + "/neondb?sslmode=require":                        "a user and a password",
		"postgresql://u:" + neonPassword + "@" + neonHost + "?sslmode=require":          "database name",
		"postgresql://u:" + neonPassword + "@" + neonHost + "/a/b?sslmode=require":      "database name",
		"postgresql://u:" + neonPassword + "@" + neonHost + "/host%3Dx?sslmode=require": "database name",
		// A password with a question mark written as it is.
		"postgresql://u:12?" + neonPassword + "@" + neonHost + "/neondb": "each once",
	}
	for _, key := range []string{"host", "hostaddr", "port", "dbname", "database", "user", "password", "service"} {
		cases[good+"&"+key+"=other"] = "must not set " + key
	}
	for value, want := range cases {
		_, err := Settings{neonURL: value}.Neon()
		wantError(t, err, want)
		for _, secret := range []string{neonPassword, "ep-made-up", "neondb_owner"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("error shows %q: %v", secret, err)
			}
		}
	}
}

func TestNeonAddressComesFromDotenvAndOnlyMattersForNeon(t *testing.T) {
	good := "BACKUP_PASSPHRASE=" + testPassphrase + "\n"
	url := neonURL(neonHost, "sslmode=require&channel_binding=require")

	s, err := Load(project(t, good+NeonURLKey+"='"+url+"'\n"), noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := s.Neon(); err != nil || r.host != neonHost {
		t.Errorf("host = %q, %v", r.host, err)
	}

	// A broken line stops a Neon backup, not a laptop one.
	s, err = Load(project(t, good+NeonURLKey+"=\""+url+"\n"), noEnv)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	_, err = s.Neon()
	wantError(t, err, "close the quote")
	if strings.Contains(err.Error(), neonPassword) {
		t.Errorf("error shows the password: %v", err)
	}
}

func TestNeonErrorsHideTheAddress(t *testing.T) {
	r, err := parseRemote(neonURL(neonHost, "sslmode=require"))
	if err != nil {
		t.Fatal(err)
	}
	shown := r.redact(errors.New(`connection to server at "` + neonHost + `" (203.0.113.7), port 5432 failed: ` +
		`connection to server at "` + neonHost + `" (2001:db8::7), port 5432 failed: ` +
		`FATAL: password authentication failed for user "neondb_owner" of database "neondb" ` +
		`on endpoint ep-made-up-123456 with ` + neonPassword)).Error()
	for _, secret := range []string{neonPassword, "ep-made-up", "neondb", "203.0.113.7", "2001:db8::7"} {
		if strings.Contains(shown, secret) {
			t.Errorf("error shows %q: %s", secret, shown)
		}
	}
	if !strings.Contains(shown, "password authentication failed") {
		t.Errorf("the reason is gone: %s", shown)
	}
}

// laptop records what a backup asks of the server on the laptop.
type laptop struct {
	calls []string
	users string
	fail  string
	// left are the databases the server lists.
	left string
}

func (l *laptop) postgres(_ context.Context, stdin io.Reader, stdout io.Writer, program string, args ...string) error {
	l.calls = append(l.calls, program+" "+strings.Join(args, " "))
	if program == l.fail && !(program == "psql" && strings.Contains(args[len(args)-1], "pg_database")) {
		return errors.New(program + " failed")
	}
	switch {
	case program == "psql" && strings.Contains(args[len(args)-1], "pg_database"):
		_, err := io.WriteString(stdout, l.left)
		return err
	case program == "psql":
		_, err := io.WriteString(stdout, l.users+"\n")
		return err
	case program == "pg_restore" && args[0] == "--list":
		_, err := io.WriteString(stdout, listing)
		return err
	case program == "pg_restore":
		_, err := io.Copy(io.Discard, stdin)
		return err
	case program == "createdb" || program == "dropdb":
		return nil
	}
	return errors.New("unexpected program " + program)
}

func remoteDump(_ context.Context, stdout io.Writer) error {
	_, err := stdout.Write(dumpContent)
	return err
}

func neonBackup(dir string, l *laptop) Backup {
	b := testBackup(dir, l.postgres)
	b.Neon, b.Remote = true, remoteDump
	return b
}

func TestNeonBackupIsRestoredOnTheLaptopFirst(t *testing.T) {
	l := &laptop{users: "1"}
	b := neonBackup(t.TempDir(), l)
	path, err := b.Create(t.Context(), "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !strings.HasPrefix(filepath.Base(path), "viastra-neon-") {
		t.Errorf("name = %s", path)
	}

	var created string
	for _, call := range l.calls {
		if name, ok := strings.CutPrefix(call, "createdb --template=template0 "); ok {
			created = name
		}
	}
	if !strings.HasPrefix(created, "viastra_check_") || checkDatabaseName(created) != nil {
		t.Fatalf("throw-away database %q, calls %v", created, l.calls)
	}
	restore := "pg_restore --dbname=" + created + " --single-transaction --no-owner"
	if !slices.Contains(l.calls, restore) || l.calls[len(l.calls)-1] != "dropdb "+created {
		t.Errorf("calls %v", l.calls)
	}
}

func TestNeonBackupDropsOnlyItsOwnOldLeftovers(t *testing.T) {
	old := "viastra_check_20200101t000000z_abcdef"
	recent := "viastra_check_" + strings.ToLower(time.Now().UTC().Format(timeLayout)) + "_abcdef"
	l := &laptop{users: "1", left: strings.Join([]string{
		"viastra", old, recent, "viastra_check_mine", old + "_x", "x" + old,
	}, "\n")}
	if _, err := neonBackup(t.TempDir(), l).Create(t.Context(), ""); err != nil {
		t.Fatalf("create: %v", err)
	}
	var dropped []string
	for _, call := range l.calls {
		if name, ok := strings.CutPrefix(call, "dropdb "); ok {
			dropped = append(dropped, name)
		}
	}
	// The second one is the database of this backup itself.
	if len(dropped) != 2 || dropped[0] != old || dropped[1] == recent {
		t.Errorf("dropped %v", dropped)
	}
}

func TestNeonBackupThatDoesNotRestoreIsNotKept(t *testing.T) {
	for _, program := range []string{"createdb", "pg_restore", "psql", "dropdb"} {
		l := &laptop{users: "1", fail: program}
		b := neonBackup(t.TempDir(), l)
		_, err := b.Create(t.Context(), "")
		wantError(t, err, program+" failed")
		if got := files(t, b.Dir); len(got) != 0 {
			t.Errorf("%s: folder holds %v", program, got)
		}
		// Whatever was created is dropped.
		if program == "psql" && !strings.HasPrefix(l.calls[len(l.calls)-1], "dropdb viastra_check_") {
			t.Errorf("calls %v", l.calls)
		}
	}
}

func TestNeonAndLaptopBackupsDoNotPushEachOtherOut(t *testing.T) {
	var neon []string
	for _, old := range oldBackups {
		neon = append(neon, strings.Replace(old, "viastra-", "viastra-neon-", 1))
	}
	for _, fromNeon := range []bool{false, true} {
		dir := t.TempDir()
		for _, name := range append(slices.Clone(oldBackups), neon...) {
			writeFile(t, filepath.Join(dir, name), "x")
		}
		b := testBackup(dir, fakePostgres)
		kept, removed := neon, oldBackups
		if fromNeon {
			b = neonBackup(dir, &laptop{users: "1"})
			kept, removed = oldBackups, neon
		}
		b.Keep = 2
		database := "viastra"
		if fromNeon {
			database = ""
		}
		path, err := b.Create(t.Context(), database)
		if err != nil {
			t.Fatalf("create: %v", err)
		}
		want := append(slices.Clone(kept), removed[len(removed)-1], filepath.Base(path))
		slices.Sort(want)
		if got := files(t, dir); !slices.Equal(got, want) {
			t.Errorf("neon %v: folder holds %v, want %v", fromNeon, got, want)
		}
		if latest, err := b.Latest(); err != nil || latest != path {
			t.Errorf("neon %v: latest = %q, %v", fromNeon, latest, err)
		}
	}
}

func TestNeonDatabaseWithoutUsersKeepsEveryOldBackup(t *testing.T) {
	b := neonBackup(t.TempDir(), &laptop{users: "0"})
	b.Keep = 2
	old := "viastra-neon-20200101T000000Z-AAAAAA.dump.age"
	writeFile(t, filepath.Join(b.Dir, old), "x")
	writeFile(t, filepath.Join(b.Dir, strings.Replace(old, "0101", "0102", 1)), "x")

	path, err := b.Create(t.Context(), "")
	wantError(t, err, "no users")
	if got := files(t, b.Dir); path == "" || len(got) != 3 {
		t.Errorf("folder holds %v", got)
	}
}

func TestRestoreNeverUsesTheRemoteDatabase(t *testing.T) {
	l := &laptop{users: "1"}
	b := neonBackup(t.TempDir(), l)
	path, err := b.Create(t.Context(), "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	b.Remote = func(context.Context, io.Writer) error {
		t.Error("restore reached the remote database")
		return nil
	}
	if err := b.Restore(t.Context(), path, "viastra_pulih"); err != nil {
		t.Fatalf("restore: %v", err)
	}
}

// The container behind the tests stands in for the hosted server, without TLS.
func (s server) remote(t *testing.T, database string) Remote {
	t.Helper()
	cfg := s.admin.Config()
	return Remote{
		host: "localhost", port: "5432", user: cfg.User, password: cfg.Password, database: database,
		sslMode: "disable", channelBinding: "disable",
	}
}

func TestRealRemoteBackupRestoresOnTheLaptopOnly(t *testing.T) {
	s := realServer(t)
	source := s.seeded(t)
	// Neon's dumps grant to roles of its own, which the laptop does not have.
	if _, err := s.connect(t, source).Exec(t.Context(), "GRANT SELECT ON users TO pg_monitor"); err != nil {
		t.Fatal(err)
	}
	before := s.data(t, source)
	container := testContainer(t)

	b := testBackup(t.TempDir(), s.postgres)
	b.Neon, b.Remote = true, ContainerDump(container, s.remote(t, source))
	path, err := b.Create(t.Context(), "")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	var sql bytes.Buffer
	if err := b.read(t.Context(), path, &sql, "pg_restore", "--file=-"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sql.String(), "GRANT ") {
		t.Error("the dump holds grants")
	}

	// Whatever these say, restore goes to the laptop's server.
	target := s.name(t)
	t.Run("restore", func(t *testing.T) {
		for _, key := range []string{"PGHOST", "PGHOSTADDR", "PGPORT", "PGDATABASE", "PGSERVICE"} {
			t.Setenv(key, "nowhere.invalid")
		}
		t.Setenv(NeonURLKey, neonURL(neonHost, "sslmode=require"))
		if err := b.Restore(t.Context(), path, target); err != nil {
			t.Fatalf("restore: %v", err)
		}
	})
	for table, rows := range before {
		if table != "sequences" && !slices.Equal(s.data(t, target)[table], rows) {
			t.Errorf("table %s differs after the restore", table)
		}
	}

	var left int
	err = s.admin.QueryRow(t.Context(), "SELECT count(*) FROM pg_database WHERE datname LIKE 'viastra\\_check\\_%'").Scan(&left)
	if err != nil || left != 0 {
		t.Errorf("%d throw-away databases left, %v", left, err)
	}
}

func TestRealRemoteFailureHidesTheAddress(t *testing.T) {
	s := realServer(t)
	r := s.remote(t, "neondb")
	r.host, r.password = "ep-made-up-123456.invalid", neonPassword
	b := testBackup(t.TempDir(), s.postgres)
	b.Neon, b.Remote = true, ContainerDump(testContainer(t), r)

	_, err := b.Create(t.Context(), "")
	wantError(t, err, "pg_dump")
	for _, secret := range []string{neonPassword, "ep-made-up", "neondb"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error shows %q: %v", secret, err)
		}
	}
	if got := files(t, b.Dir); len(got) != 0 {
		t.Errorf("folder holds %v", got)
	}
}
