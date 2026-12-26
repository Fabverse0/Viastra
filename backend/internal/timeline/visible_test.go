package timeline

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
)

func TestAmongCursorUsesTheVisibleEventSet(t *testing.T) {
	pool := dbtest.New(t)
	ctx := t.Context()
	var owner pgtype.UUID
	if err := pool.QueryRow(ctx, "INSERT INTO users (google_id,email,name) VALUES ('owner','owner@example.com','Owner') RETURNING id").Scan(&owner); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	at := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	visible := pgtype.UUID{Bytes: [16]byte{15: 1}, Valid: true}
	closed := pgtype.UUID{Bytes: [16]byte{15: 2}, Valid: true}
	reopened := pgtype.UUID{Bytes: [16]byte{15: 3}, Valid: true}
	add := func(event EventType, item pgtype.UUID) pgtype.UUID {
		t.Helper()
		var id pgtype.UUID
		err := tx.QueryRow(ctx, `INSERT INTO timeline_events (user_id, occurred_at, event_type, entity_type, entity_id, payload)
			VALUES ($1,$2,$3,$4,$5,'{}') RETURNING id`, owner, at, event, entityTypeOf(event), item).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	add(TaskCompleted, visible)
	closedMarker := add(TaskCompleted, closed)
	staleMarker := add(TaskCompleted, reopened)
	add(TaskReopened, reopened)
	query := AmongQuery{
		Types: []EventType{TaskCompleted}, EntityIDs: []pgtype.UUID{visible, reopened},
		From: at.Add(-time.Hour), Until: at.Add(time.Hour), Limit: 1,
	}
	list, _, err := ListAmong(ctx, tx, owner, query)
	if err != nil || len(list) != 1 || list[0].EntityID != visible {
		t.Fatalf("list with no cursor = %v, err = %v", list, err)
	}
	for _, marker := range []pgtype.UUID{closedMarker, staleMarker} {
		query.Cursor = encodeCursor(at, pgtype.UUID{Bytes: [16]byte{15: 4}, Valid: true})
		unknown, _, err := ListAmong(ctx, tx, owner, query)
		if err != nil {
			t.Fatal(err)
		}
		query.Cursor = encodeCursor(at, marker)
		got, _, err := ListAmong(ctx, tx, owner, query)
		if err != nil || !slices.EqualFunc(got, unknown, func(a, b SeenEvent) bool { return a.EntityID == b.EntityID }) {
			t.Fatalf("a cursor outside the list changed the events returned: %v, err = %v", got, err)
		}
	}
}
