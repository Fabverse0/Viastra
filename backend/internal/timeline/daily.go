package timeline

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/timeline/timelinedb"
)

const (
	CommitsRecorded EventType = "commits.recorded"
	CommitsCleared  EventType = "commits.cleared"
	CodingRecorded  EventType = "coding.recorded"
	CodingCleared   EventType = "coding.cleared"

	// EntityRepo and EntityCodingDay are what these events are about, and what an
	// import calls the rows.
	EntityRepo      = "github_repo"
	EntityCodingDay = "coding_day"

	sourceApp      = "app"
	sourceGitHub   = "github"
	sourceWakaTime = "wakatime"

	// MaxProjects is how many projects a coding event names.
	MaxProjects = 3
)

// A Day is what is now known about one day of an entity. The numbers of a day can
// still change, so every change is a new event and the latest one counts.
type Day struct {
	Type     EventType
	EntityID pgtype.UUID
	Date     time.Time
	// At is when the last activity of the day ended. It is not used by a cleared event.
	At time.Time

	Title   string // The repository, for CommitsRecorded.
	Commits int
	// Coding time in seconds and the projects with the most of it, for CodingRecorded.
	Seconds  int
	Projects []string
}

// AppendDays records days in the same transaction as the numbers themselves. A day
// about which the latest event already says the same adds nothing.
func AppendDays(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, days []Day) error {
	if len(days) == 0 {
		return nil
	}
	params := make([]timelinedb.AppendDailyParams, 0, len(days))
	for _, day := range days {
		row := timelinedb.AppendDailyParams{
			UserID: userID, EventType: string(day.Type), Source: sourceOf(day.Type), EntityType: entityTypeOf(day.Type),
			EntityID: day.EntityID, EntityDate: pgtype.Date{Time: day.Date, Valid: true},
			OccurredAt: pgtype.Timestamptz{Time: day.At.Truncate(time.Microsecond), Valid: true},
		}
		var payload any
		switch day.Type {
		case CommitsRecorded:
			payload = map[string]any{"title": day.Title, "commits": day.Commits}
		case CodingRecorded:
			payload = map[string]any{"seconds": day.Seconds, "projects": day.Projects}
		case CommitsCleared, CodingCleared:
			payload, row.OccurredAt.Valid = struct{}{}, false
		default:
			return errors.New("invalid type of a daily timeline event")
		}
		var err error
		if row.Payload, err = json.Marshal(payload); err != nil {
			return fmt.Errorf("encode timeline payload: %w", err)
		}
		params = append(params, row)
	}
	var failed error
	timelinedb.New(tx).AppendDaily(ctx, params).Exec(func(_ int, err error) {
		if err != nil && failed == nil {
			failed = err
		}
	})
	return failed
}

func sourceOf(event EventType) string {
	switch event {
	case CommitsRecorded, CommitsCleared:
		return sourceGitHub
	case CodingRecorded, CodingCleared:
		return sourceWakaTime
	default:
		return sourceApp
	}
}
