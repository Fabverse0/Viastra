package search_test

import (
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/migrations"
)

func TestSearchVectorsMigrationDown(t *testing.T) {
	p := newApp(t).signIn(t, "one")
	p.addAll(t, "Tetap")
	db := stdlib.OpenDBFromPool(p.db)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(t.Context(), 11); err != nil {
		t.Fatal(err)
	}
	var tables []string
	var preserved bool
	err = p.db.QueryRow(t.Context(), `SELECT
		(SELECT array_agg(table_name::text) FROM information_schema.columns
		 WHERE table_schema = current_schema() AND column_name = 'search'),
		to_regclass('notification_settings') IS NOT NULL`).Scan(&tables, &preserved)
	if err != nil || !slices.Equal(tables, []string{"notes"}) || !preserved {
		t.Fatalf("tables with a vector = %q, preserved settings = %t, err = %v", tables, preserved, err)
	}
	// Rows written before the migration get their vector from it.
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	// Migrating down also dropped these tables.
	p.addAchievement(t, "Tetap", "")
	p.addEvent(t, "Tetap", "")
	p.addManifesting(t, "Tetap")
	if got := types(p.find(t, "tetap")); !slices.Equal(got, allTypes) {
		t.Fatalf("types after migrating up again = %q", got)
	}
}
