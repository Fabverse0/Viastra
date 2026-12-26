// Package export lets a user download everything they own. It owns no table:
// each module writes its own data, and this package puts it in one archive.
package export

import (
	"context"
	_ "embed"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/auth"
	"github.com/Fabverse0/viastra/backend/internal/calendar"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/inbox"
	"github.com/Fabverse0/viastra/backend/internal/integrations/github"
	"github.com/Fabverse0/viastra/backend/internal/integrations/wakatime"
	"github.com/Fabverse0/viastra/backend/internal/manifesting"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/notifications"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/reviews"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
	"github.com/Fabverse0/viastra/backend/internal/timeline"
)

// A Source writes everything one module owns for a user. It reads only through
// tx, and only rows of that user.
type Source func(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, out *archive.Archive) error

// Sources lists every module with user data. A new module adds one line, after
// the modules whose rows its Markdown refers to.
func Sources(goalService *goals.Service) []Source {
	return []Source{
		auth.Export,
		notifications.Export,
		areas.Export,
		goalService.Export,
		achievements.Export,
		manifesting.Export,
		tasks.Export,
		calendar.Export,
		// Notes, logs and reviews can link to each other, so all their paths come first.
		notes.Locate,
		dailylog.Locate,
		reviews.Locate,
		notes.Export,
		inbox.Export,
		dailylog.Export,
		reviews.Export,
		github.Export,
		wakatime.Export,
		timeline.Export,
	}
}

//go:embed readme.md
var readme string

// Service fills archives.
type Service struct {
	pool    *pgxpool.Pool
	sources []Source
}

// NewService takes the modules to export, normally from Sources.
func NewService(pool *pgxpool.Pool, sources []Source) *Service {
	return &Service{pool: pool, sources: sources}
}

// MarkdownSources are the modules whose Markdown can leave the server apart from
// an export. The inbox, the timeline and the numbers of other services cannot.
func MarkdownSources(goalService *goals.Service) []Source {
	return []Source{
		areas.Export,
		goalService.Export,
		achievements.Export,
		manifesting.Export,
		tasks.Export,
		calendar.Export,
		notes.Locate,
		dailylog.Locate,
		reviews.Locate,
		notes.Export,
		dailylog.Export,
		reviews.Export,
	}
}

// Markdown writes the chosen Markdown files of a user to target.
func (s *Service) Markdown(
	ctx context.Context, userID pgtype.UUID, loc *time.Location, selection archive.Selection, target archive.Target,
) error {
	return s.fill(ctx, userID, archive.NewMarkdown(loc, target, selection))
}

// fill writes the user's data to out. All modules read the same snapshot, so a
// change made meanwhile is either everywhere in the export or nowhere.
func (s *Service) fill(ctx context.Context, userID pgtype.UUID, out *archive.Archive) error {
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, s.pool, opts, func(tx pgx.Tx) error {
		for _, source := range s.sources {
			if err := source(ctx, tx, userID, out); err != nil {
				return err
			}
		}
		return nil
	})
}
