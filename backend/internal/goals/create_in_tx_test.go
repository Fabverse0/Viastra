package goals

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/platform/database/dbtest"
	"github.com/Fabverse0/viastra/backend/internal/platform/request"
)

func TestImportRules(t *testing.T) {
	if title, ok := CleanTitle("  Run  "); !ok || title != "Run" {
		t.Errorf("title = %q, %v", title, ok)
	}
	if _, ok := CleanTitle(strings.Repeat("a", 201)); ok {
		t.Error("accepted a long title")
	}
	if !ValidDescription(strings.Repeat("é", 10000)) || ValidDescription(strings.Repeat("a", 10001)) || ValidDescription("\x00") {
		t.Error("description rule differs from the API")
	}
	if !ValidDate("2027-02-28") || ValidDate("2027-02-29") || ValidDate("2027-2-1") {
		t.Error("date rule differs from the API")
	}
}

func TestCreateInTx(t *testing.T) {
	pool := dbtest.New(t)
	var userID, otherID, areaID = "00000000-0000-0000-0000-00000000000a", "00000000-0000-0000-0000-00000000000b", ""
	for i, id := range []string{userID, otherID} {
		_, err := pool.Exec(t.Context(), "INSERT INTO users (id, google_id, email, name) VALUES ($1, $2, $2, $2)",
			id, []string{"one", "two"}[i])
		if err != nil {
			t.Fatal(err)
		}
	}
	err := pool.QueryRow(t.Context(), `INSERT INTO areas (user_id, name, color, icon, position)
		VALUES ($1, 'Health', 'blue', 'circle', 1) RETURNING id`, userID).Scan(&areaID)
	if err != nil {
		t.Fatal(err)
	}
	var user, other, area = mustID(t, userID), mustID(t, otherID), mustID(t, areaID)
	from := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC)
	due := "2027-03-01"
	goal := NewGoal{
		AreaID: area, Title: "  Run  ", Description: "Far", StartDate: "2027-01-01", EndDate: "2027-12-31",
		ProgressType: "manual", Milestones: []NewMilestone{{Title: "First", DueDate: &due, Celebrate: true}, {Title: "Second"}},
	}

	lock := areas.NewService(pool, HasOpenGoals)
	err = lock.WithLock(t.Context(), user, func(tx pgx.Tx) error {
		ctx := t.Context()
		id, err := CreateInTx(ctx, tx, user, goal)
		if err != nil {
			return err
		}
		var title, milestones string
		err = tx.QueryRow(ctx, `SELECT g.title, string_agg(m.position || ':' || m.title, ',' ORDER BY m.position)
			FROM goals g JOIN milestones m ON m.goal_id = g.id WHERE g.id = $1 GROUP BY g.id`, id).Scan(&title, &milestones)
		if err != nil || title != "Run" || milestones != "1:First,2:Second" {
			t.Errorf("title = %q, milestones = %q, %v", title, milestones, err)
		}
		for _, tt := range []struct {
			name     string
			from, to time.Time
			title    string
			want     bool
		}{
			{"other case", from, to, "RUN", true},
			{"other title", from, to, "Walk", false},
			{"other year", from.AddDate(1, 0, 0), to.AddDate(1, 0, 0), "Run", false},
		} {
			got, err := TitleExists(ctx, tx, user, area, tt.title, tt.from, tt.to)
			if err != nil || got != tt.want {
				t.Errorf("%s: exists = %v, %v", tt.name, got, err)
			}
		}
		if got, err := TitleExists(ctx, tx, other, area, "Run", from, to); err != nil || got {
			t.Errorf("another user sees the goal: %v, %v", got, err)
		}

		bad := goal
		bad.EndDate = "2026-01-01"
		if _, err := CreateInTx(ctx, tx, user, bad); !errors.Is(err, errInvalidRange) {
			t.Errorf("reversed dates: %v", err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	// The database refuses a goal in another user's area.
	err = lock.WithLock(t.Context(), other, func(tx pgx.Tx) error {
		_, err := CreateInTx(t.Context(), tx, other, goal)
		return err
	})
	if err == nil {
		t.Error("created a goal in another user's area")
	}
}

func mustID(t *testing.T, raw string) pgtype.UUID {
	t.Helper()
	id, ok := request.ParseID(raw)
	if !ok {
		t.Fatalf("invalid id %q", raw)
	}
	return id
}
