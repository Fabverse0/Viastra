// Package dataimport puts a data export back into an account. It is the reverse of
// package export and owns no table either: each module checks and writes its own rows.
package dataimport

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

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

// A Target reads the tables of one module from the file and reports their problems to
// in. It does not use the database, so nothing is locked yet. What it returns writes
// the rows.
type Target func(userID pgtype.UUID, in *archive.Reader) archive.Write

// Targets lists every module with exported tables. A module comes after those whose
// rows it refers to. auth is first, because writing it locks the user.
func Targets() []Target {
	return []Target{
		auth.Import,
		notifications.Import,
		areas.Import,
		goals.Import,
		achievements.Import,
		manifesting.Import,
		tasks.Import,
		calendar.Import,
		notes.Import,
		inbox.Import,
		dailylog.Import,
		reviews.Import,
		github.Import,
		wakatime.Import,
		timeline.Import,
	}
}

// Result tells what an import wrote, or would write.
type Result struct {
	DryRun bool `json:"dryRun"`
	// Counts holds the rows per table, under the names of data.json.
	Counts map[string]int `json:"counts"`
}

// invalidFile is a file with problems.
type invalidFile struct {
	problems []archive.Problem
	hasMore  bool
}

func (invalidFile) Error() string { return archive.ErrInvalidData.Error() }

var errDryRun = errors.New("dry run")

// Service imports exports.
type Service struct {
	areas   *areas.Service
	targets []Target
	now     func() time.Time
}

// NewService takes the modules to fill, normally from Targets.
func NewService(areaService *areas.Service, targets []Target, now func() time.Time) *Service {
	return &Service{areas: areaService, targets: targets, now: now}
}

// run writes the whole file or nothing. A dry run takes the same steps and then
// rolls them back, so its answer holds for the real import.
//
// The locks make every other write of the user wait, with a database connection each.
// So the whole file is checked before they are taken.
func (s *Service) run(ctx context.Context, userID pgtype.UUID, upload []byte, dryRun bool) (Result, error) {
	data, err := archive.Extract(upload)
	if err != nil {
		return Result{}, err
	}
	in, problems, err := archive.Open(data, s.now())
	if len(problems) > 0 {
		return Result{}, invalidFile{problems: problems}
	}
	if err != nil {
		return Result{}, err
	}
	in.StopWith(ctx)
	writes := make([]archive.Write, 0, len(s.targets))
	for _, target := range s.targets {
		writes = append(writes, target(userID, in))
		// Rows that were left out would look like mistakes in the file.
		if err := ctx.Err(); err != nil {
			return Result{}, err
		}
	}
	if problems, hasMore := in.Finish(); len(problems) > 0 {
		return Result{}, invalidFile{problems: problems, hasMore: hasMore}
	}
	err = s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
		for _, write := range writes {
			if err := write(ctx, tx); err != nil {
				return refusedByDatabase(err)
			}
			// Only the database knows some rules, such as the time zones.
			if !in.OK() {
				problems, hasMore := in.Finish()
				return invalidFile{problems: problems, hasMore: hasMore}
			}
		}
		if dryRun {
			return errDryRun
		}
		return nil
	})
	if err != nil && !errors.Is(err, errDryRun) {
		return Result{}, err
	}
	return Result{DryRun: dryRun, Counts: in.Counts()}, nil
}

// refusedByDatabase turns a value that only the database refuses into a problem with
// the file: data errors, broken constraints and exceeded limits. The message stays
// out, because it can quote the value.
func refusedByDatabase(err error) error {
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok || !strings.HasPrefix(pgErr.Code, "22") && !strings.HasPrefix(pgErr.Code, "23") && !strings.HasPrefix(pgErr.Code, "54") {
		return err
	}
	return invalidFile{problems: []archive.Problem{{Code: "refused_by_database"}}}
}
