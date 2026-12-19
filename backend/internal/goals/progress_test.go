package goals

import "testing"

func TestCalculateProgress(t *testing.T) {
	tests := []struct {
		name         string
		progressType string
		manual       int16
		shares       []int
		want         int
	}{
		{"no milestones", "auto", 80, nil, -1},
		{"none complete", "auto", 80, []int{0, 0}, 0},
		{"round down", "auto", 80, []int{100, 100, 0}, 66},
		{"all complete", "auto", 0, []int{100, 100}, 100},
		{"partial milestone share", "auto", 0, []int{99, 100}, 99},
		{"manual", "manual", 42, []int{100}, 42},
		{"manual zero", "manual", 0, nil, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := calculateProgress(tt.progressType, tt.manual, tt.shares)
			if tt.want == -1 {
				if got != nil {
					t.Fatalf("expected null progress, got %d", *got)
				}
				return
			}
			if got == nil {
				t.Fatal("expected progress, got null")
			}
			if *got != tt.want {
				t.Fatalf("progress = %d, want %d", *got, tt.want)
			}
		})
	}
}
