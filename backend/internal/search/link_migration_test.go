package search_test

import (
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/migrations"
)

func TestLinkMarkerMigration(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	db := stdlib.OpenDBFromPool(p.db)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	down := func() {
		t.Helper()
		if _, err := provider.DownTo(t.Context(), 17); err != nil {
			t.Fatal(err)
		}
	}
	up := func() {
		t.Helper()
		if _, err := provider.Up(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	// The vectors are read directly, because the queries of this version need the
	// function that migrating down removes.
	matches := func(word string) (n int) {
		t.Helper()
		err := p.db.QueryRow(t.Context(), `SELECT count(*) FROM (
				SELECT search FROM notes UNION ALL SELECT search FROM daily_logs UNION ALL SELECT search FROM reviews
			) AS vectors WHERE search @@ plainto_tsquery('simple', $1)`, word).Scan(&n)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	check := func(when string, markers int) {
		t.Helper()
		if got := matches("goal"); got != markers {
			t.Errorf("%s: %d vectors hold the type, want %d", when, got, markers)
		}
		if got := matches("lari"); got != 3 {
			t.Errorf("%s: %d vectors hold the label, want 3", when, got)
		}
		// Rewriting a column keeps its index.
		var indexes int
		err := p.db.QueryRow(t.Context(), `SELECT count(*) FROM pg_indexes WHERE schemaname = current_schema()
			AND indexname IN ('notes_search_idx', 'daily_logs_search_idx')`).Scan(&indexes)
		if err != nil || indexes != 2 {
			t.Fatalf("%s: search indexes = %d, err = %v", when, indexes, err)
		}
	}

	// Rows written before the migration get the new vector from it.
	down()
	const text = "[[goal:01900000-0000-7000-8000-0000000000a1|lari]]"
	p.addNote(t, "Catatan", text)
	p.addLog(t, "2027-01-05", text, "")
	p.addReview(t, "weekly", "2027-01-04", text, "")
	check("before", 3)
	up()
	check("after migrating up", 0)
	if found := p.find(t, "lari"); len(found.Results) != 3 || found.Results[0].Snippet != "lari" {
		t.Errorf("results after migrating up = %+v", found.Results)
	}
	down()
	check("after migrating down", 3)
	var removed bool
	err = p.db.QueryRow(t.Context(), "SELECT to_regprocedure('strip_link_markers(text)') IS NULL").Scan(&removed)
	if err != nil || !removed {
		t.Fatalf("function removed = %t, err = %v", removed, err)
	}
	up()
	check("after migrating up again", 0)
}
