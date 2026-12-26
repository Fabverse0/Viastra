package gate

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/Fabverse0/viastra/backend/internal/links"
)

func end(kind string, n byte) links.End {
	return links.End{Type: kind, ID: pgtype.UUID{Bytes: [16]byte{15: n}, Valid: true}}
}

func TestCloseTexts(t *testing.T) {
	openGoal, closedGoal := end(links.TypeGoal, 1), end(links.TypeGoal, 2)
	note := func(n byte) links.End { return end(links.TypeNote, 10+n) }
	log, review := end(links.TypeDailyLog, 30), end(links.TypeReview, 31)
	wish := end(links.TypeWishlistItem, 40)
	many := slices.Repeat([]links.End{openGoal}, links.MaxTargets)
	tests := []struct {
		name    string
		targets map[links.End][]links.End
		closed  []links.End
	}{
		{"no links", nil, nil},
		{"open target", map[links.End][]links.End{note(1): {openGoal}}, nil},
		{"closed target", map[links.End][]links.End{note(1): {openGoal, closedGoal}}, []links.End{note(1)}},
		{"every kind of text", map[links.End][]links.End{log: {closedGoal}, review: {closedGoal}}, []links.End{log, review}},
		{"a type without a kind", map[links.End][]links.End{note(1): {wish}}, []links.End{note(1)}},
		{"a type nobody knows", map[links.End][]links.End{note(1): {end("repo", 50)}}, []links.End{note(1)}},
		{"a target that does not exist", map[links.End][]links.End{note(1): {end(links.TypeNote, 99)}}, []links.End{note(1)}},
		{"a chain", map[links.End][]links.End{note(3): {note(2)}, note(2): {note(1)}, note(1): {closedGoal}}, []links.End{note(1), note(2), note(3)}},
		{"a circle that is open", map[links.End][]links.End{note(1): {note(2)}, note(2): {note(1)}}, nil},
		{"a circle with a way out", map[links.End][]links.End{note(1): {note(2)}, note(2): {note(1), wish}}, []links.End{note(1), note(2)}},
		{"more targets than are kept", map[links.End][]links.End{note(1): many}, []links.End{note(1)}},
		{"one less than that", map[links.End][]links.End{note(1): many[1:]}, nil},
		{"a source that is closed anyway", map[links.End][]links.End{note(1): {end(links.TypeNote, 98)}, end(links.TypeNote, 98): {openGoal}}, []links.End{note(1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			visible := map[string]set{links.TypeGoal: {openGoal.ID: true}, links.TypeNote: {}, links.TypeDailyLog: {log.ID: true}, links.TypeReview: {review.ID: true}}
			for n := range byte(4) {
				visible[links.TypeNote][note(n).ID] = true
			}
			want := map[string]set{}
			for kind, ids := range visible {
				want[kind] = maps.Clone(ids)
			}
			for _, closed := range tt.closed {
				delete(want[closed.Type], closed.ID)
			}
			closeTexts(visible, tt.targets)
			if got, want := fmt.Sprint(visible), fmt.Sprint(want); got != want {
				t.Errorf("visible = %v\nwant %v", got, want)
			}
		})
	}
}
