// Package links tells which items a text links to, and which texts link to an item.
// It owns the links table, an index of the Markdown that other modules store.
package links

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Fabverse0/viastra/backend/internal/links/linksdb"
	"github.com/Fabverse0/viastra/backend/internal/platform/archive"
	"github.com/Fabverse0/viastra/backend/internal/platform/wikilink"
)

// Types, as links and clients write them.
const (
	TypeNote         = "note"
	TypeGoal         = "goal"
	TypeMilestone    = "milestone"
	TypeTask         = "task"
	TypeDailyLog     = "daily_log"
	TypeReview       = "review"
	TypeAchievement  = "achievement"
	TypeVisionItem   = "vision_item"
	TypeWishlistItem = "wishlist_item"
	TypeEvent        = "event"
)

const (
	// Different targets that are kept of one item. It bounds the rows of a long text.
	maxTargets = 200
	maxListed  = 100
)

// Save replaces the links of an item with those in its texts, in the transaction
// that stores them. The caller must have written the item's row in that transaction,
// so that another save of the same item waits. Whether a target exists is not
// checked here, because an error would tell what other users have.
func Save(ctx context.Context, tx pgx.Tx, userID pgtype.UUID, sourceType string, sourceID pgtype.UUID, texts ...string) error {
	q := linksdb.New(tx)
	source := ref{sourceType, sourceID}
	if err := q.DeleteLinks(ctx, linksdb.DeleteLinksParams{UserID: userID, SourceType: sourceType, SourceID: sourceID}); err != nil {
		return err
	}
	params := linksdb.InsertLinksParams{UserID: userID, SourceType: sourceType, SourceID: sourceID}
	for _, target := range targets(source, texts) {
		params.TargetTypes = append(params.TargetTypes, target.kind)
		params.TargetIds = append(params.TargetIds, target.id)
	}
	if len(params.TargetIds) == 0 {
		return nil
	}
	return q.InsertLinks(ctx, params)
}

// A Batch is Save for many new items of an import at once.
type Batch struct{ rows []linksdb.RestoreLinksParams }

// Add takes the links of an item. The error is for a file with too many of them.
func (b *Batch) Add(in *archive.Reader, userID pgtype.UUID, sourceType string, sourceID pgtype.UUID, texts ...string) error {
	found := targets(ref{sourceType, sourceID}, texts)
	if err := in.CountLinks(len(found)); err != nil {
		return err
	}
	if !in.OK() {
		return nil // Nothing of this file will be stored.
	}
	b.add(userID, sourceType, sourceID, found)
	return nil
}

// AddNew takes the links of an item that does not come from an export of Viastra. The
// caller bounds how many texts it adds.
func (b *Batch) AddNew(userID pgtype.UUID, sourceType string, sourceID pgtype.UUID, texts ...string) {
	b.add(userID, sourceType, sourceID, targets(ref{sourceType, sourceID}, texts))
}

func (b *Batch) add(userID pgtype.UUID, sourceType string, sourceID pgtype.UUID, found []ref) {
	for i, target := range found {
		b.rows = append(b.rows, linksdb.RestoreLinksParams{
			UserID: userID, SourceType: sourceType, SourceID: sourceID,
			TargetType: target.kind, TargetID: target.id, Position: int32(i) + 1,
		})
	}
}

// Store writes the links in the transaction that stores the items.
func (b *Batch) Store(ctx context.Context, tx pgx.Tx) error {
	_, err := linksdb.New(tx).RestoreLinks(ctx, b.rows)
	return err
}

// targets returns the different targets of an item's texts, in order.
func targets(source ref, texts []string) []ref {
	var found []ref
	// An item that mentions itself is not a link.
	seen := map[ref]bool{source: true}
	for _, text := range texts {
		for link := range wikilink.All(text) {
			target := ref{link.Type, link.ID}
			if seen[target] {
				continue
			}
			if len(found) == maxTargets {
				return found
			}
			seen[target] = true
			found = append(found, target)
		}
	}
	return found
}

type ref struct {
	kind string
	id   pgtype.UUID
}

// An Item is one end of a link as it is now. A field that its type does not have is
// null.
type Item struct {
	Type  string      `json:"type"`
	ID    pgtype.UUID `json:"id"`
	Title pgtype.Text `json:"title"` // Null for daily logs and reviews.
	// The day of a daily log, or the start of a review's period. Clients open both by date.
	// Also the first day of an event.
	Date     pgtype.Date `json:"date"`
	Kind     pgtype.Text `json:"kind"`   // Reviews only: weekly, monthly or yearly.
	GoalID   pgtype.UUID `json:"goalId"` // Milestones only.
	Archived bool        `json:"archived"`
}

// A Lookup returns those of the given items that the user has, archived ones
// included, in any order. An item that is not there, or belongs to someone else, is
// left out.
type Lookup func(ctx context.Context, userID pgtype.UUID, ids []pgtype.UUID) ([]Item, error)

type list struct {
	Items   []Item `json:"items"`
	HasMore bool   `json:"hasMore"`
}

type itemLinks struct {
	Links     list `json:"links"`     // In the order of the text.
	Backlinks list `json:"backlinks"` // The newest item first.
}

type Service struct {
	queries *linksdb.Queries
	lookups map[string]Lookup
}

// NewService takes the lookup of every type that can be at either end of a link.
func NewService(pool *pgxpool.Pool, lookups map[string]Lookup) *Service {
	return &Service{queries: linksdb.New(pool), lookups: lookups}
}

func (s *Service) of(ctx context.Context, userID pgtype.UUID, item ref) (itemLinks, error) {
	if s.lookups[item.kind] == nil {
		return itemLinks{}, errNotFound
	}
	targets, err := s.queries.ListLinks(ctx, linksdb.ListLinksParams{UserID: userID, SourceType: item.kind, SourceID: item.id})
	if err != nil {
		return itemLinks{}, err
	}
	// One extra row shows whether more exist.
	sources, err := s.queries.ListBacklinks(ctx, linksdb.ListBacklinksParams{
		UserID: userID, TargetType: item.kind, TargetID: item.id, MaxRows: maxListed + 1,
	})
	if err != nil {
		return itemLinks{}, err
	}
	links, backlinks := make([]ref, 0, len(targets)), make([]ref, 0, len(sources))
	ids := map[string][]pgtype.UUID{item.kind: {item.id}}
	for _, row := range targets {
		links = append(links, ref{row.TargetType, row.TargetID})
		ids[row.TargetType] = append(ids[row.TargetType], row.TargetID)
	}
	for _, row := range sources {
		backlinks = append(backlinks, ref{row.SourceType, row.SourceID})
		ids[row.SourceType] = append(ids[row.SourceType], row.SourceID)
	}
	// One query per type, however many links there are.
	found := map[ref]Item{}
	for kind, lookup := range s.lookups {
		if len(ids[kind]) == 0 {
			continue
		}
		items, err := lookup(ctx, userID, ids[kind])
		if err != nil {
			return itemLinks{}, fmt.Errorf("look up %s: %w", kind, err)
		}
		for _, other := range items {
			other.Type = kind
			found[ref{kind, other.ID}] = other
		}
	}
	if _, ok := found[item]; !ok {
		return itemLinks{}, errNotFound
	}
	return itemLinks{Links: listed(links, found), Backlinks: listed(backlinks, found)}, nil
}

// listed leaves out the ends that the user does not have.
func listed(refs []ref, found map[ref]Item) list {
	result := list{Items: []Item{}}
	for _, r := range refs {
		item, ok := found[r]
		if !ok {
			continue
		}
		if len(result.Items) == maxListed {
			result.HasMore = true
			break
		}
		result.Items = append(result.Items, item)
	}
	return result
}
