package github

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

// After a move to another server the user connects GitHub again, which counts the same
// commits again. They must not appear twice, and what the user chose must still hold.
func TestConnectingAgainAfterARestoreAddsNothing(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.hub.repo(1, "octocat/app", false, "2026-12-26T08:00:00Z")
	a.hub.repo(2, "octocat/secret", true, "2026-12-26T08:00:00Z")
	a.hub.repo(3, "octocat/hidden", false, "2026-12-26T08:00:00Z")
	for _, name := range []string{"octocat/app", "octocat/secret", "octocat/hidden"} {
		a.hub.commits[name] = []time.Time{at(t, "2026-12-26T07:00:00Z"), at(t, "2026-12-25T05:00:00Z")}
	}
	a.connect()
	a.sync()
	a.want(200, "PATCH", reposPath+"/"+a.repoID("octocat/secret"), `{"inTimeline":true,"portfolioCandidate":true}`)
	a.want(200, "PATCH", reposPath+"/"+a.repoID("octocat/hidden"), `{"inTimeline":false}`)
	a.exec("UPDATE integrations SET next_sync_at = $1", a.clock)
	a.sync()
	want := []string{"2026-12-26 octocat/secret 1", "2026-12-26 octocat/app 1", "2026-12-25 octocat/secret 1", "2026-12-25 octocat/app 1"}
	a.wantTimeline("before the move", want...)

	owner := a.user
	a.session, a.user = a.signIn("other")
	a.move(owner, a.user)
	const events = "SELECT count(*) FROM timeline_events WHERE user_id = $1"
	restored := a.count(events, a.user)
	if restored == 0 || restored != a.count(events, owner) {
		t.Fatalf("%d events restored, want %d", restored, a.count(events, owner))
	}
	a.wantTimeline("restored", want...)
	a.connect()
	a.sync()
	a.wantTimeline("connected again", want...)
	if n := a.count(events, a.user); n != restored {
		t.Errorf("%d events after connecting again, want %d", n, restored)
	}
	if n := a.count("SELECT count(*) FROM github_repos WHERE user_id = $1", a.user); n != 3 {
		t.Errorf("%d repositories, want 3", n)
	}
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
