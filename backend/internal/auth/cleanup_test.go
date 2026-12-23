package auth

import (
	"context"
	"testing"
	"time"

	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
)

func TestDeleteExpiredSessions(t *testing.T) {
	db := dbtest.New(t)
	service := NewService(db, []string{allowedEmail})
	token, err := service.SignIn(t.Context(), Identity{GoogleID: "google-1", Email: allowedEmail, Name: "Me"})
	if err != nil {
		t.Fatal(err)
	}
	// More than two batches of expired sessions, and a revoked one that is not over yet.
	_, err = db.Exec(t.Context(), `
		INSERT INTO sessions (user_id, token_hash, expires_at, revoked_at)
		SELECT id, sha256(n::text::bytea), now() - n * INTERVAL '1 minute', CASE WHEN n % 2 = 0 THEN now() END
		FROM users, generate_series(1, $1::integer) n
		UNION ALL
		SELECT id, 'revoked', now() + INTERVAL '1 day', now() FROM users
		UNION ALL
		SELECT id, 'ends soon', now() + INTERVAL '10 minutes', NULL FROM users`, 2*expiredSessionBatch+1)
	if err != nil {
		t.Fatal(err)
	}

	// An expired session that another transaction holds must not make the job wait.
	tx, err := db.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()
	if _, err := tx.Exec(t.Context(), "SELECT FROM sessions WHERE token_hash = sha256('1') FOR UPDATE"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	left := func() (n int) {
		t.Helper()
		if err := db.QueryRow(t.Context(), "SELECT count(*) FROM sessions").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if err := service.DeleteExpiredSessions(ctx); err != nil {
		t.Fatal(err)
	}
	if got := left(); got != 4 {
		t.Errorf("%d sessions left, want the active, the revoked, the ending and the locked one", got)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := service.DeleteExpiredSessions(ctx); err != nil {
		t.Fatal(err)
	}
	if got := left(); got != 3 {
		t.Errorf("%d sessions left, want 3", got)
	}
	if _, _, err := service.Authenticate(t.Context(), token); err != nil {
		t.Errorf("the active session ended: %v", err)
	}
}
