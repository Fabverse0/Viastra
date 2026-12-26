// Package gate is the only way for the MCP server to read what a user stored. It holds
// the read functions of the other modules and hands out a View, which is bound to what
// one token may see. See ADR 0022.
package gate

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/achievements"
	"github.com/Fabverse0/viastra/backend/internal/areas"
	"github.com/Fabverse0/viastra/backend/internal/dailylog"
	"github.com/Fabverse0/viastra/backend/internal/goals"
	"github.com/Fabverse0/viastra/backend/internal/links"
	"github.com/Fabverse0/viastra/backend/internal/notes"
	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
	"github.com/Fabverse0/viastra/backend/internal/reviews"
	"github.com/Fabverse0/viastra/backend/internal/tasks"
)

// The kinds of data that a token can open. Anything else that Viastra stores has no
// kind and stays closed.
const (
	Goals        = "goals" // With their milestones.
	Tasks        = "tasks"
	Notes        = "notes"
	Timeline     = "timeline"
	DailyLog     = "daily_log" // The note and the gratitude of a day.
	Mood         = "mood"
	Reviews      = "reviews"
	Achievements = "achievements"
)

var kinds = []string{Goals, Tasks, Notes, Timeline, DailyLog, Mood, Reviews, Achievements}

// Kinds returns every kind.
func Kinds() []string { return slices.Clone(kinds) }

// A Grant is what a token may see.
type Grant struct {
	UserID pgtype.UUID
	// TimeZone decides when a day of the user starts.
	TimeZone string
	Kinds    []string
	AreaIDs  []pgtype.UUID
	// WithoutArea opens tasks and achievements that belong to no area.
	WithoutArea bool
}

// Opens reports whether the grant has the kind.
func (g Grant) Opens(kind string) bool { return slices.Contains(g.Kinds, kind) }

// Gate reads for the MCP server.
type Gate struct {
	pool  *pgxpool.Pool
	goals *goals.Service
}

// New takes the service that computes progress. The other modules offer functions.
func New(pool *pgxpool.Pool, goalService *goals.Service) *Gate {
	return &Gate{pool: pool, goals: goalService}
}

type set = map[pgtype.UUID]bool

// A View reads as one token, from one snapshot. It never tells that it left something out.
type View struct {
	tx    pgx.Tx
	goals *goals.Service
	grant Grant
	loc   *time.Location
	// areas holds the names of the open areas.
	areas map[pgtype.UUID]string
	// visible lists what is open, by the type that links use. A type that is missing is closed.
	visible map[string]set
	// moodLogs lists the logs whose mood is open, whatever is in their text.
	moodLogs set
	titles   map[links.End]string
}

// Look calls read with a view of the data as it is now. The view is of no use afterwards.
func (g *Gate) Look(ctx context.Context, grant Grant, read func(*View) error) error {
	loc, err := time.LoadLocation(grant.TimeZone)
	if err != nil {
		return fmt.Errorf("load time zone: %w", err)
	}
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return pgx.BeginTxFunc(ctx, g.pool, opts, func(tx pgx.Tx) error {
		view := &View{tx: tx, goals: g.goals, grant: grant, loc: loc}
		if err := view.see(ctx); err != nil {
			return fmt.Errorf("decide what is visible: %w", err)
		}
		return read(view)
	})
}

// see fills the lists that every read is limited to.
func (v *View) see(ctx context.Context) error {
	user := v.grant.UserID
	names, err := areas.NamesInTx(ctx, v.tx, user)
	if err != nil {
		return err
	}
	v.areas = make(map[pgtype.UUID]string)
	for _, id := range v.grant.AreaIDs {
		if name, ok := names[id]; ok {
			v.areas[id] = name
		}
	}
	goalAreas, milestoneAreas, err := goals.Places(ctx, v.tx, user)
	if err != nil {
		return err
	}
	taskPlaces, err := tasks.Places(ctx, v.tx, user)
	if err != nil {
		return err
	}
	achievementPlaces, err := achievements.Places(ctx, v.tx, user)
	if err != nil {
		return err
	}
	noteTexts, err := notes.TextFields(ctx, v.tx, user)
	if err != nil {
		return err
	}
	logTexts, err := dailylog.TextFields(ctx, v.tx, user)
	if err != nil {
		return err
	}
	reviewTexts, err := reviews.TextFields(ctx, v.tx, user)
	if err != nil {
		return err
	}
	targets := make(map[links.End][]links.End)

	v.visible = map[string]set{
		links.TypeGoal: {}, links.TypeMilestone: {}, links.TypeTask: {}, links.TypeAchievement: {},
		links.TypeNote: {}, links.TypeDailyLog: {}, links.TypeReview: {},
	}
	v.moodLogs = set{}
	v.titles = make(map[links.End]string)
	open := func(kind, linkType string, id pgtype.UUID, inOpenArea bool, texts ...string) {
		if inOpenArea && v.grant.Opens(kind) {
			v.visible[linkType][id] = true
			source := links.End{Type: linkType, ID: id}
			ends := referenceTargets(source, texts)
			if len(ends) > 0 {
				targets[source] = ends
			}
		}
	}
	openTitled := func(kind, linkType string, id pgtype.UUID, inOpenArea bool, title string, more ...string) {
		open(kind, linkType, id, inOpenArea, append([]string{title}, more...)...)
		if v.visible[linkType][id] {
			v.titles[links.End{Type: linkType, ID: id}] = title
		}
	}
	for id, item := range goalAreas {
		openTitled(Goals, links.TypeGoal, id, v.areaOpen(item.AreaID), item.Title, item.Unit)
	}
	for id, item := range milestoneAreas {
		openTitled(Goals, links.TypeMilestone, id, v.areaOpen(item.AreaID), item.Title)
	}
	for _, task := range taskPlaces {
		area := task.AreaID
		inOpenArea := false
		if task.MilestoneID.Valid {
			// Never as a task without an area, even if the milestone were missing.
			area = milestoneAreas[task.MilestoneID].AreaID
			inOpenArea = area.Valid && v.areaOpen(area)
		} else {
			inOpenArea = v.areaOpen(area)
		}
		openTitled(Tasks, links.TypeTask, task.ID, inOpenArea, task.Title)
	}
	for _, achievement := range achievementPlaces {
		// The title of an automatic achievement is that of its goal or milestone.
		fromOpenGoal := !achievement.GoalID.Valid || v.visible[links.TypeGoal][achievement.GoalID]
		openTitled(Achievements, links.TypeAchievement, achievement.ID, fromOpenGoal && v.areaOpen(achievement.AreaID), achievement.Title)
		if achievement.GoalID.Valid && v.visible[links.TypeAchievement][achievement.ID] {
			source := links.End{Type: links.TypeAchievement, ID: achievement.ID}
			targets[source] = append(targets[source], links.End{Type: links.TypeGoal, ID: achievement.GoalID})
		}
	}
	for id, fields := range noteTexts {
		openTitled(Notes, links.TypeNote, id, true, fields.Title, fields.Body)
	}
	for id, fields := range logTexts {
		open(DailyLog, links.TypeDailyLog, id, true, fields...)
		if v.grant.Opens(Mood) {
			v.moodLogs[id] = true
		}
	}
	for id, fields := range reviewTexts {
		open(Reviews, links.TypeReview, id, true, fields...)
	}
	closeTexts(v.visible, targets)
	for id, name := range v.areas {
		v.areas[id] = v.openText(name)
	}
	return nil
}

// areaOpen treats null as no area.
func (v *View) areaOpen(id pgtype.UUID) bool {
	if !id.Valid {
		return v.grant.WithoutArea
	}
	_, ok := v.areas[id]
	return ok
}

func (v *View) ids(linkType string) []pgtype.UUID {
	return slices.Collect(maps.Keys(v.visible[linkType]))
}

// An Area is an open area.
type Area struct {
	ID   pgtype.UUID `json:"id"`
	Name string      `json:"name"`
}

// Areas returns the open areas by name.
func (v *View) Areas() []Area {
	open := make([]Area, 0, len(v.areas))
	for id, name := range v.areas {
		open = append(open, Area{ID: id, Name: name})
	}
	slices.SortFunc(open, func(a, b Area) int { return strings.Compare(a.Name+a.ID.String(), b.Name+b.ID.String()) })
	return open
}

func referenceTargets(source links.End, fields []string) []links.End {
	seen := map[links.End]bool{source: true}
	var ends []links.End
	for _, field := range fields {
		if !strings.Contains(field, "[[") {
			continue
		}
		for link := range wikilink.All(field) {
			end := links.End{Type: link.Type, ID: link.ID}
			if seen[end] {
				continue
			}
			seen[end] = true
			ends = append(ends, end)
			if len(ends) == links.MaxTargets {
				return ends
			}
		}
	}
	return ends
}

func (v *View) openText(text string) string {
	for link := range wikilink.All(text) {
		if !v.visible[link.Type][link.ID] {
			return ""
		}
	}
	return text
}
