package links_test

import (
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
)

// Restore and Save must agree on what the links of a text are.
func TestRestoreIsSaveForManyItems(t *testing.T) {
	p := newApp(t).signIn(t, "owner")
	var user pgtype.UUID
	if err := user.Scan(p.id); err != nil {
		t.Fatal(err)
	}
	newID := func(last byte) pgtype.UUID {
		return pgtype.UUID{Bytes: [16]byte{6: 0x70, 8: 0x80, 15: last}, Valid: true}
	}
	const maxTargets = 200
	var long strings.Builder
	for n := range 250 {
		target := newID(byte(n))
		target.Bytes[14] = 1
		long.WriteString("[[note:" + target.String() + "]] ")
	}
	sources := []links.Source{
		{Type: "note", ID: newID(1), Texts: []string{long.String(), "[[goal:" + newID(9).String() + "]]"}},
		{Type: "daily_log", ID: newID(2), Texts: []string{"[[note:" + newID(1).String() + "]] [[daily_log:" + newID(2).String() + "]]",
			"[[task:" + newID(3).String() + "]] [[note:" + newID(1).String() + "|again]]"}},
		{Type: "review", ID: newID(4), Texts: []string{"none"}},
	}
	stored := func() (rows string) {
		t.Helper()
		if err := p.db.QueryRow(t.Context(), "SELECT string_agg(l::text, E'\n' ORDER BY source_type, source_id, position) FROM links l").Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	write := func(run func(tx pgx.Tx) error) {
		t.Helper()
		if err := pgx.BeginFunc(t.Context(), p.db, run); err != nil {
			t.Fatal(err)
		}
	}
	write(func(tx pgx.Tx) error {
		for _, s := range sources {
			if err := links.Save(t.Context(), tx, user, s.Type, s.ID, s.Texts...); err != nil {
				return err
			}
		}
		return nil
	})
	saved := stored()
	if n := strings.Count(saved, "\n") + 1; n != maxTargets+2 {
		t.Fatalf("saved %d links, want %d", n, maxTargets+2)
	}
	p.exec(t, "DELETE FROM links WHERE user_id = $1", p.id)
	write(func(tx pgx.Tx) error { return links.Restore(t.Context(), tx, user, sources) })
	if got := stored(); got != saved {
		t.Errorf("restored\n%s\nsaved\n%s", got, saved)
	}
}
