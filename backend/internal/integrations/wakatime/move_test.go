package wakatime

import (
	"errors"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

// After a move to another server the user connects WakaTime again, which brings the same
// last days. They must not appear twice, and older ones must stay.
func TestConnectingAgainAfterARestoreAddsNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.code("viastra", "2026-12-21 10:00:00", "2026-12-21 11:00:00")
	a.code("viastra", "2026-12-25 10:00:00", "2026-12-25 12:00:30")
	a.code("thesis", "2026-12-26 14:00:00", "2026-12-26 14:45:00")
	a.connect()
	a.syncAfter(0)
	want := []string{"2026-12-26 45 thesis", "2026-12-25 120 viastra", "2026-12-21 60 viastra"}
	a.wantTimeline("before the move", want...)

	owner := a.userID()
	a.session = a.signIn("other")
	a.move(owner, a.userID())
	a.wantTimeline("restored", want...)
	events := a.count("SELECT count(*) FROM timeline_events")
	// The first day is too old to be asked for by now.
	a.clock = a.clock.Add(24 * time.Hour)
	a.connect()
	a.syncAfter(0)
	a.wantTimeline("connected again", want...)
	if n := a.count("SELECT count(*) FROM timeline_events"); n != events {
		t.Errorf("%d events after connecting again, want %d", n, events)
	}
}

func (a *app) userID() pgtype.UUID {
	a.t.Helper()
	user, _, err := a.auth.Authenticate(a.t.Context(), a.session)
	if err != nil {
		a.t.Fatal(err)
	}
	return user.ID
}

// move restores what one user has of this module and in the timeline for another one.
func (a *app) move(from, to pgtype.UUID) {
	a.t.Helper()
	err := pgx.BeginFunc(a.t.Context(), a.db, func(tx pgx.Tx) error {
		out, err := archive.New(a.clock, time.UTC)
		if err != nil {
			return err
		}
		defer func() { _ = out.Close() }()
		if err := errors.Join(Export(a.t.Context(), tx, from, out), timeline.Export(a.t.Context(), tx, from, out)); err != nil {
			return err
		}
		file, _, err := out.Finish("")
		if err != nil {
			return err
		}
		zipped, err := io.ReadAll(file)
		if err != nil {
			return err
		}
		data, err := archive.Extract(zipped)
		if err != nil {
			return err
		}
		// The database gives rows the real time.
		in, _, err := archive.Open(data, time.Now())
		if err != nil {
			return err
		}
		writes := []archive.Write{Import(to, in), timeline.Import(to, in)}
		if problems, _ := in.Finish(); len(problems) > 0 {
			return fmt.Errorf("problems: %+v", problems)
		}
		return errors.Join(writes[0](a.t.Context(), tx), writes[1](a.t.Context(), tx))
	})
	if err != nil {
		a.t.Fatal(err)
	}
}
