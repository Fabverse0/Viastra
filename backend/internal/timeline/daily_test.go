package timeline_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

// The latest number of a day counts, and saying the same twice adds nothing.
func TestAppendDays(t *testing.T) {
	a := newApp(t)
	var user, repo, other pgtype.UUID
	if err := a.db.QueryRow(t.Context(), "SELECT id, uuidv7(), uuidv7() FROM users WHERE google_id = 'owner'").Scan(&user, &repo, &other); err != nil {
		t.Fatal(err)
	}
	date := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	noon := instant(t, "2026-05-01T05:00:00.123456789Z")
	commits := func(id pgtype.UUID, title string, at time.Time, n int) timeline.Day {
		return timeline.Day{Type: timeline.CommitsRecorded, EntityID: id, Date: date, At: at, Title: title, Commits: n}
	}
	cleared := timeline.Day{Type: timeline.CommitsCleared, EntityID: repo, Date: date}
	for _, step := range []struct {
		name   string
		day    timeline.Day
		events int
		want   []string
	}{
		{"nothing to clear", cleared, 0, nil},
		{"first", commits(repo, "a", noon, 1), 1, []string{"a"}},
		{"the same", commits(repo, "a", noon, 1), 1, []string{"a"}},
		{"another repository", commits(other, "b", noon.Add(-time.Hour), 1), 2, []string{"a", "b"}},
		{"grown", commits(repo, "a", noon.Add(time.Hour), 2), 3, []string{"a", "b"}},
		{"only the time differs", commits(repo, "a", noon, 2), 4, []string{"a", "b"}},
		{"cleared", cleared, 5, []string{"b"}},
		{"cleared again", cleared, 5, []string{"b"}},
		{"back", commits(repo, "a", noon, 2), 6, []string{"a", "b"}},
	} {
		if err := pgx.BeginFunc(t.Context(), a.db, func(tx pgx.Tx) error {
			return timeline.AppendDays(t.Context(), tx, user, []timeline.Day{step.day})
		}); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if n := a.count(t, "SELECT count(*) FROM timeline_events"); n != step.events {
			t.Errorf("%s: %d events, want %d", step.name, n, step.events)
		}
		var got []string
		for _, item := range a.list(t, a.owner, "").Items {
			got = append(got, item.Title)
		}
		if !slices.Equal(got, step.want) {
			t.Errorf("%s: titles = %q, want %q", step.name, got, step.want)
		}
	}

	// Each kind of event has its own way in.
	for name, appendWrong := range map[string]func(pgx.Tx) error{
		"daily": func(tx pgx.Tx) error {
			return timeline.AppendDays(t.Context(), tx, user, []timeline.Day{{Type: timeline.NoteCreated, EntityID: repo, Date: date}})
		},
		"single": func(tx pgx.Tx) error {
			return timeline.Append(t.Context(), tx, user, timeline.Event{Type: timeline.CommitsRecorded, EntityID: repo})
		},
	} {
		if err := pgx.BeginFunc(t.Context(), a.db, appendWrong); err == nil {
			t.Errorf("%s: a wrong type was accepted", name)
		}
	}
}
