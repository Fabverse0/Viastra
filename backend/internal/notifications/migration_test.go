package notifications

import (
	"errors"
	"net/http"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/Fabverse0/viastra/backend/migrations"
)

func TestSettingsConstraints(t *testing.T) {
	a := newTestApp(t)
	a.request(t, a.signIn(t, "owner"), http.MethodPatch, `{"telegramEnabled":true}`)
	for _, change := range []string{
		"quiet_start = NULL",
		"quiet_end = NULL",
		"quiet_end = quiet_start",
		"quiet_start = '24:00'",
		"quiet_end = '06:00:01'",
		"check_in_time = '24:00'",
		"check_in_time = '21:00:00.5'",
		"morning_summary_time = '24:00'",
		"morning_summary_time = '06:30:30'",
	} {
		_, err := a.db.Exec(t.Context(), "UPDATE notification_settings SET "+change)
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); !ok || pgErr.Code != "23514" {
			t.Errorf("%s: error = %v, want a check violation", change, err)
		}
	}
}

func TestSettingsMigrationDown(t *testing.T) {
	a := newTestApp(t)
	token := a.signIn(t, "owner")
	a.request(t, token, http.MethodPatch, `{"telegramEnabled":true}`)
	db := stdlib.OpenDBFromPool(a.db)
	defer func() { _ = db.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(t.Context(), 10); err != nil {
		t.Fatal(err)
	}
	var removed, preserved bool
	err = a.db.QueryRow(t.Context(),
		"SELECT to_regclass('notification_settings') IS NULL, to_regclass('reviews') IS NOT NULL",
	).Scan(&removed, &preserved)
	if err != nil || !removed || !preserved {
		t.Fatalf("down migration removed settings=%t, preserved reviews=%t, err=%v", removed, preserved, err)
	}
	if _, err := provider.Up(t.Context()); err != nil {
		t.Fatal(err)
	}
	a.want(t, token, http.MethodGet, "", defaultBody)
}
