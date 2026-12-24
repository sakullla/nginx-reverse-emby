package storage

import (
	"testing"
	"time"
)

func TestCoordinatorDrainDeadlineIncludesAgentActivityBudget(t *testing.T) {
	applied := time.Unix(100, 0)
	if !CoordinatorDrainDeadline(applied, 0).IsZero() {
		t.Fatal("zero deadline must remain invalid")
	}
	for seconds, d := range map[int]time.Duration{5: 30 * time.Second, 600: time.Hour, 1200: 70 * time.Minute} {
		if got := CoordinatorDrainDeadline(applied, seconds); !got.Equal(applied.Add(d)) {
			t.Fatalf("deadline for %d = %v, want %v", seconds, got, applied.Add(d))
		}
	}
}
