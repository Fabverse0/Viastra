// Package search finds text across everything a person has stored. It owns no
// tables: each module searches its own and hands over the results.
package search

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/platform/fulltext"
)

// Result types, as clients see them.
const (
	TypeNote         = "note"
	TypeGoal         = "goal"
	TypeMilestone    = "milestone"
	TypeTask         = "task"
	TypeInboxItem    = "inbox_item"
	TypeDailyLog     = "daily_log"
	TypeReview       = "review"
	TypeAchievement  = "achievement"
	TypeAffirmation  = "affirmation"
	TypeVisionItem   = "vision_item"
	TypeWishlistItem = "wishlist_item"
	TypeEvent        = "event"
)

// A Result is one item that matched. A field that its type does not have is null.
type Result struct {
	Type string      `json:"type"`
	ID   pgtype.UUID `json:"id"`
	// Null for inbox items, daily logs, reviews and affirmations, which have no title.
	Title pgtype.Text `json:"title"`
	// Sources return the output of ts_headline, and the service shortens it.
	Snippet string `json:"snippet"`
	// The day of a daily log or achievement, the start of a review's period, a due date, or
	// the first day of an event.
	Date      pgtype.Date `json:"date"`
	Kind      pgtype.Text `json:"kind"`   // Reviews only: weekly, monthly or yearly.
	GoalID    pgtype.UUID `json:"goalId"` // Milestones only.
	Completed bool        `json:"completed"`

	TitleMatch bool      `json:"-"` // The title alone satisfies the query.
	Rank       float32   `json:"-"`
	UpdatedAt  time.Time `json:"-"`
}

// A Source returns the user's best unarchived matches for a query made by
// package fulltext, at most limit of them, in the order of compare.
type Source func(ctx context.Context, userID pgtype.UUID, query string, limit int32) ([]Result, error)

type page struct {
	Results []Result `json:"results"`
	HasMore bool     `json:"hasMore"`
}

type Service struct {
	pool    *pgxpool.Pool
	sources map[string]Source
}

// NewService takes the source of every result type.
func NewService(pool *pgxpool.Pool, sources map[string]Source) *Service {
	return &Service{pool: pool, sources: sources}
}

func (s *Service) search(ctx context.Context, userID pgtype.UUID, input searchInput) (page, error) {
	found := page{Results: []Result{}}
	query, err := fulltext.ParsePrefix(ctx, s.pool, input.text)
	if err != nil || query == "" {
		return found, err
	}
	for _, kind := range input.types {
		// One extra result shows whether more exist.
		results, err := s.sources[kind](ctx, userID, query, input.limit+1)
		if err != nil {
			return page{}, fmt.Errorf("search %s: %w", kind, err)
		}
		for _, result := range results {
			result.Type = kind
			found.Results = append(found.Results, result)
		}
	}
	slices.SortFunc(found.Results, compare)
	if len(found.Results) > int(input.limit) {
		found.Results, found.HasMore = found.Results[:input.limit], true
	}
	for i := range found.Results {
		found.Results[i].Snippet = fulltext.Snippet(found.Results[i].Snippet)
	}
	return found, nil
}

// compare puts title matches first, then the most relevant, then the most
// recently changed. The ID keeps the order of equal results stable.
func compare(a, b Result) int {
	if a.TitleMatch != b.TitleMatch {
		if a.TitleMatch {
			return -1
		}
		return 1
	}
	return cmp.Or(
		cmp.Compare(b.Rank, a.Rank),
		b.UpdatedAt.Compare(a.UpdatedAt),
		bytes.Compare(b.ID.Bytes[:], a.ID.Bytes[:]),
	)
}
