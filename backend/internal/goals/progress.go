package goals

import "github.com/jackc/pgx/v5/pgtype"

// Each share is a percentage from 0 to 100 for one active milestone.
func calculateProgress(progressType string, manual int16, shares []int) *int {
	if progressType == "manual" {
		progress := int(manual)
		return &progress
	}
	if len(shares) == 0 {
		return nil
	}
	sum := 0
	for _, share := range shares {
		sum += share
	}
	progress := sum / len(shares)
	return &progress
}

// TaskCounts counts the active one-off tasks that contribute to a milestone.
type TaskCounts struct {
	Done  int64
	Total int64
	// LastDoneAt also covers the occurrences of recurring tasks.
	LastDoneAt pgtype.Timestamptz
}

// An activity is what a goal's milestones, tasks and entries say about it.
type activity struct {
	shares []int // One per active milestone.
	// lastProgressAt is the newest moment anything counted here moved forward.
	lastProgressAt pgtype.Timestamptz
}

func (a *activity) progressed(at pgtype.Timestamptz) {
	if at.Valid && (!a.lastProgressAt.Valid || at.Time.After(a.lastProgressAt.Time)) {
		a.lastProgressAt = at
	}
}

func milestoneShare(completed bool, tasks TaskCounts) int {
	if completed {
		return 100
	}
	if tasks.Total == 0 {
		return 0
	}
	return int(100 * tasks.Done / tasks.Total)
}
