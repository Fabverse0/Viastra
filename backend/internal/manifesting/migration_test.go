package manifesting_test

import (
	"testing"

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/migrations"
)

func TestMigrationDownAndUp(t *testing.T) {
	a := newApp(t)
	p := a.signIn(t, "owner")
	goal := p.addGoal(t, "Goal")
	p.affirm(t, "A")
	p.envision(t, `{"title":"House"}`)
	wish := p.wish(t, `{"title":"Watch","rewardGoalId":"`+goal+`"}`)
	p.setGoal(t, goal, `{"status":"completed"}`)
	p.editWish(t, wish, `{"fulfilled":true}`)
	if _, err := a.db.Exec(t.Context(), `INSERT INTO inbox_items (user_id, content, result_type, result_id, processed_at)
		SELECT id, kind, kind, uuidv7(), now() FROM users, unnest(ARRAY['note', 'achievement', 'wishlist_item']) AS kind`); err != nil {
		t.Fatal(err)
	}
	db := stdlib.OpenDBFromPool(a.db)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(t.Context(), 14); err != nil {
		t.Fatal(err)
	}
	if n := a.count(t, `SELECT count(*) FROM pg_tables WHERE schemaname = current_schema()
		AND tablename IN ('affirmations', 'vision_items', 'wishlist_items', 'goals')`); n != 1 {
		t.Fatalf("%d of the tables are left, want only goals", n)
	}
	// What the older version cannot show waits in the inbox again.
	if n := a.count(t, "SELECT count(*) FROM inbox_items WHERE processed_at IS NULL AND result_id IS NULL AND content <> 'note'"); n != 2 {
		t.Fatalf("pending inbox items = %d, want 2", n)
	}
	if n := a.count(t, "SELECT count(*) FROM inbox_items WHERE result_type = 'note'"); n != 1 {
		t.Fatalf("sorted inbox items = %d, want 1", n)
	}
	// The timeline is append-only, so its events stay.
	if n := a.count(t, "SELECT count(*) FROM timeline_events WHERE event_type = 'wishlist.fulfilled'"); n != 1 {
		t.Fatalf("events = %d, want 1", n)
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.wantWishes(t, "")
	p.wish(t, `{"title":"Again","rewardGoalId":"`+goal+`"}`)
	p.wantWishes(t, "", "Again")
}
