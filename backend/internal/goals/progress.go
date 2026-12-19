package goals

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

func milestoneShare(completed bool) int {
	if completed {
		return 100
	}
	return 0
}
