package export

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// notExported lists the tables and columns that an export leaves out. Anything
// else that a migration adds makes TestExportCoversEveryTable fail until a module
// exports it, or until it is listed here with the reason.
var notExported = map[string]bool{
	"goose_db_version":        true, // Which migrations ran. Not about any user.
	"sessions":                true, // Credentials. They are of no use outside this server.
	"github_counts":           true, // How far this server is with asking GitHub. It starts over elsewhere.
	"integrations":            true, // Access to other services, encrypted for this server. Users connect again instead.
	"obsidian_settings":       true, // What the Obsidian connection sends. It is set up again with the connection.
	"push_subscriptions":      true, // Addresses of browsers. They work only with this server's key and one session.
	"notification_deliveries": true, // What was sent when, so that nothing is sent twice. Not written by the user.
	"ai_tokens":               true, // Credentials of AI programs, like sessions. A restored one would open data unasked.
	"ai_token_areas":          true, // What each of these tokens opens.
	"ai_proposals":            true, // Written by an AI program. An accepted one is exported as what it became.
	"ai_activity":             true, // Which token read when. Kept for 90 days, and of no use without the tokens.
	"users.google_id":         true, // Identifies the Google login, which stays with Google.
	// Computed from text that is exported.
	"links":             true,
	"daily_logs.search": true,
	"notes.search":      true,
	"reviews.search":    true,
	"tasks.search":      true,
}

// renamed lists the tables that are not exported under their own name.
var renamed = map[string]string{"users": "profile"}

func TestExportCoversEveryTable(t *testing.T) {
	a := newTestApp(t)
	token, user := a.signIn(t, "owner")
	a.seed(t, user, "1")
	if missing := a.missing(t, a.download(t, token)); len(missing) > 0 {
		t.Errorf("not in the export: %q\nExport them in the module that owns them, or add them to notExported.", missing)
	}

	// The check itself must notice what a migration can add.
	a.exec(t, `CREATE TABLE rewards (id uuid PRIMARY KEY, user_id uuid NOT NULL REFERENCES users (id))`)
	a.exec(t, `CREATE TABLE goal_tags (goal_id uuid NOT NULL, tag text NOT NULL)`)
	a.exec(t, `ALTER TABLE daily_focus ADD COLUMN reason text`)
	a.exec(t, `ALTER TABLE users ADD COLUMN birthday date`)
	// The seeded frontmatter has a key of this name, which is not the column.
	a.exec(t, `ALTER TABLE notes ADD COLUMN tags text`)
	want := []string{"daily_focus.reason", "goal_tags", "notes.tags", "rewards", "users.birthday"}
	d := a.download(t, token)
	if missing := a.missing(t, d); !slices.Equal(missing, want) {
		t.Errorf("missing = %q, want %q", missing, want)
	}
}

// missing returns the tables, and the columns of exported tables, that the
// export has no member for. Every exported table needs a row from seed.
func (a *testApp) missing(t *testing.T, d download) []string {
	t.Helper()
	rows, err := a.db.Query(t.Context(), `
		SELECT c.relname, a.attname
		FROM pg_class c JOIN pg_attribute a ON a.attrelid = c.oid
		WHERE c.relnamespace = current_schema()::regnamespace AND c.relkind IN ('r', 'p')
		  AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY c.relname, a.attname`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var missing []string
	for rows.Next() {
		var table, column string
		if err := rows.Scan(&table, &column); err != nil {
			t.Fatal(err)
		}
		// The owner of every row is the profile, so user_id would only repeat it.
		if notExported[table] || notExported[table+"."+column] || column == "user_id" {
			continue
		}
		name := renamed[table]
		if name == "" {
			name = camelCase(table)
		}
		value, exported := d.data[name]
		switch {
		case !exported:
			if !slices.Contains(missing, table) {
				missing = append(missing, table)
			}
		case !hasKey(t, value, camelCase(column)):
			missing = append(missing, table+"."+column)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return missing
}

// hasKey reports whether an object, or every row of a table that is not empty,
// has the key itself. Keys inside its values do not count.
func hasKey(t *testing.T, value json.RawMessage, key string) bool {
	t.Helper()
	var rows []map[string]json.RawMessage
	if !bytes.HasPrefix(value, []byte("[")) {
		value = slices.Concat([]byte("["), value, []byte("]"))
	}
	if err := json.Unmarshal(value, &rows); err != nil {
		t.Fatal(err)
	}
	return len(rows) > 0 && !slices.ContainsFunc(rows, func(row map[string]json.RawMessage) bool {
		_, ok := row[key]
		return !ok
	})
}

func camelCase(name string) string {
	words := strings.Split(name, "_")
	for i, word := range words[1:] {
		words[i+1] = strings.ToUpper(word[:1]) + word[1:]
	}
	return strings.Join(words, "")
}
