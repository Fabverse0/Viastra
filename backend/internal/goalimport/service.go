// Package goalimport turns a Markdown file into areas, goals and milestones. It
// owns no table: the areas and goals modules do all reading and writing.
package goalimport

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/goals"
)

const (
	statusExisting = "existing"
	statusCreated  = "created"
	statusSkipped  = "skipped"
)

// Result is what an import did, or for a dry run what it would do.
type Result struct {
	DryRun   bool         `json:"dryRun"`
	Areas    []AreaResult `json:"areas"`
	Warnings []Issue      `json:"warnings"`
	Summary  Summary      `json:"summary"`
}

type AreaResult struct {
	Name   string       `json:"name"`
	Status string       `json:"status"`
	Goals  []GoalResult `json:"goals"`
}

type GoalResult struct {
	Title        string            `json:"title"`
	Status       string            `json:"status"`
	ProgressType string            `json:"progressType"`
	Milestones   []MilestoneResult `json:"milestones"`
}

type MilestoneResult struct {
	Title     string  `json:"title"`
	DueDate   *string `json:"dueDate"`
	Celebrate bool    `json:"celebrate"`
}

type Summary struct {
	AreasCreated      int `json:"areasCreated"`
	GoalsCreated      int `json:"goalsCreated"`
	GoalsSkipped      int `json:"goalsSkipped"`
	MilestonesCreated int `json:"milestonesCreated"`
}

// An invalidDocument lists why nothing of a document was imported.
type invalidDocument struct{ problems []Issue }

func (e invalidDocument) Error() string { return "invalid_document" }

const maxProblems = 100

// errDryRun rolls the transaction of a finished dry run back.
var errDryRun = errors.New("dry run")

type Service struct {
	areas *areas.Service
}

func NewService(areaService *areas.Service) *Service {
	return &Service{areas: areaService}
}

// run imports the document in one transaction, so either all of it is stored or
// none of it. A dry run takes the same steps and then rolls them back.
func (s *Service) run(ctx context.Context, userID pgtype.UUID, locale, markdown string, dryRun bool) (Result, error) {
	doc := parse(markdown)
	result := Result{DryRun: dryRun, Areas: []AreaResult{}, Warnings: doc.warnings}
	if result.Warnings == nil {
		result.Warnings = []Issue{}
	}
	problems := doc.problems

	var err error
	// Without goals there is nothing to read or write, not even default areas.
	if len(doc.areas) > 0 {
		// The area lock also makes a second import wait, so it sees the first one.
		err = s.areas.WithLock(ctx, userID, func(tx pgx.Tx) error {
			if err := s.areas.EnsureDefaults(ctx, tx, userID, locale); err != nil {
				return fmt.Errorf("ensure default areas: %w", err)
			}
			for _, area := range doc.areas {
				stored, found, err := s.areas.FindByName(ctx, tx, userID, area.name)
				if err != nil {
					return fmt.Errorf("find area: %w", err)
				}
				status := statusExisting
				switch {
				case found && stored.ArchivedAt != nil:
					problems = append(problems, Issue{Line: area.line, Code: codeAreaArchived})
					continue
				case !found:
					status = statusCreated
					if stored, err = s.areas.CreateInTx(ctx, tx, userID, area.name); err != nil {
						return fmt.Errorf("create area: %w", err)
					}
					result.Summary.AreasCreated++
				}
				// A refused document is only searched for more archived areas.
				if len(problems) > 0 {
					continue
				}
				imported, err := importGoals(ctx, tx, userID, stored.ID, doc.year, area.goals, &result.Summary)
				if err != nil {
					return err
				}
				result.Areas = append(result.Areas, AreaResult{Name: stored.Name, Status: status, Goals: imported})
			}
			switch {
			case len(problems) > 0:
				return invalidDocument{}
			case dryRun:
				return errDryRun
			}
			return nil
		})
	}

	if len(problems) > 0 {
		var refused invalidDocument
		if err != nil && !errors.As(err, &refused) {
			return Result{}, err
		}
		return Result{}, invalidDocument{problems: capped(problems)}
	}
	if err != nil && !errors.Is(err, errDryRun) {
		return Result{}, err
	}
	return result, nil
}

func importGoals(
	ctx context.Context, tx pgx.Tx, userID, areaID pgtype.UUID, year int,
	list []docGoal, summary *Summary,
) ([]GoalResult, error) {
	from := time.Date(year, time.January, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)
	results := make([]GoalResult, 0, len(list))
	var created []goals.NewGoal
	for _, goal := range list {
		newGoal := goals.NewGoal{
			AreaID: areaID, Title: goal.title, Description: goal.description, ProgressType: goal.progressType,
			StartDate: from.Format(time.DateOnly), EndDate: to.Format(time.DateOnly),
			TargetValue: goal.targetValue, Unit: goal.unit,
		}
		result := GoalResult{
			Title: goal.title, Status: statusCreated, ProgressType: goal.progressType,
			Milestones: make([]MilestoneResult, 0, len(goal.milestones)),
		}
		for _, m := range goal.milestones {
			newGoal.Milestones = append(newGoal.Milestones, goals.NewMilestone{Title: m.title, DueDate: m.dueDate, Celebrate: m.celebrate})
			result.Milestones = append(result.Milestones, MilestoneResult{Title: m.title, DueDate: m.dueDate, Celebrate: m.celebrate})
		}

		exists, err := goals.TitleExists(ctx, tx, userID, areaID, goal.title, from, to)
		if err != nil {
			return nil, fmt.Errorf("find goal: %w", err)
		}
		if exists {
			result.Status = statusSkipped
			summary.GoalsSkipped++
		} else {
			created = append(created, newGoal)
			summary.GoalsCreated++
			summary.MilestonesCreated += len(goal.milestones)
		}
		results = append(results, result)
	}
	// The goals API lists the newest first, so the last goal is created first.
	for _, goal := range slices.Backward(created) {
		if _, err := goals.CreateInTx(ctx, tx, userID, goal); err != nil {
			return nil, fmt.Errorf("create goal: %w", err)
		}
	}
	return results, nil
}

// capped orders the problems by line and keeps the first ones.
func capped(problems []Issue) []Issue {
	sortByLine(problems)
	return problems[:min(len(problems), maxProblems)]
}
