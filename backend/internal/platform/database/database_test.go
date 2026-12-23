package database_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/platform/database"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
)

func TestCloseDoesNotWaitForever(t *testing.T) {
	pool, err := pgxpool.NewWithConfig(t.Context(), dbtest.New(t).Config())
	if err != nil {
		t.Fatal(err)
	}
	conn, err := pool.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if database.Close(pool, time.Millisecond) {
		t.Error("Close() = true while a connection is in use")
	}
	conn.Release()
	if !database.Close(pool, time.Minute) {
		t.Error("Close() = false after the connection came back")
	}
}
