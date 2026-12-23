package reviews

import (
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/migrations"
)

func TestReviewMigrationDown(t *testing.T) {
	a := newTestApp(t)
	for _, tc := range []struct{ kind, date string }{
		{"weekly", "2026-12-22"}, {"monthly", "2026-12-02"}, {"yearly", "2026-01-02"}, {"daily", "2026-01-01"},
	} {
		_, err := a.pool.Exec(t.Context(), "INSERT INTO reviews (user_id, kind, period_start) VALUES ($1, $2, $3)",
			a.user, tc.kind, mustTime(t, "2006-01-02", tc.date))
		pgErr, ok := errors.AsType[*pgconn.PgError](err)
		if !ok || pgErr.Code != "23514" {
			t.Fatalf("constraint error for %s/%s = %v", tc.kind, tc.date, err)
		}
	}
	a.detail(t, http.MethodPatch, currentWeek, `{"completed":true}`)
	db := stdlib.OpenDBFromPool(a.pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(t.Context(), 9); err != nil {
		t.Fatal(err)
	}
	var removed, preserved bool
	err = a.pool.QueryRow(t.Context(),
		"SELECT to_regclass('reviews') IS NULL, to_regclass('goal_progress_entries') IS NOT NULL",
	).Scan(&removed, &preserved)
	if err != nil || !removed || !preserved {
		t.Fatalf("down migration removed reviews=%t, preserved goal entries=%t, err=%v", removed, preserved, err)
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := a.detail(t, http.MethodGet, currentWeek, ""); got.UpdatedAt != nil {
		t.Fatalf("migrating up restored removed reviews: %+v", got)
	}
}

func TestYearlyReviewMigrationDownKeepsReviews(t *testing.T) {
	a := newTestApp(t)
	a.detail(t, http.MethodPatch, year2026, `{"content":"Keep me"}`)
	db := stdlib.OpenDBFromPool(a.pool)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	_, err = provider.DownTo(t.Context(), 13)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != "23514" {
		t.Fatalf("down migration with a yearly review: error = %v, want a check violation", err)
	}
	// The migrations above the failed one did go down, and a review needs their tables.
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := a.detail(t, http.MethodGet, year2026, ""); got.Content != "Keep me" {
		t.Fatalf("review after the failed down migration = %+v", got.Review)
	}
	a.exec(t, "DELETE FROM reviews")
	if _, err := provider.DownTo(t.Context(), 13); err != nil {
		t.Fatal(err)
	}
}
