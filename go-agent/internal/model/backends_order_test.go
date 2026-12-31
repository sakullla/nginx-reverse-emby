//go:build !integration

package model

import (
	"slices"
	"testing"
	"time"
)

func TestAdaptiveOrderUsesTransferRateOnlyWhenAllowed(t *testing.T) {
	now := time.Date(2026, 4, 18, 12, 0, 0, 0, time.UTC)
	cache := NewCache(BackendCacheConfig{Now: func() time.Time { return now }, RandomIntn: func(n int) int { return n - 1 }})
	const scope = "edge-tcp"
	candidates := []Candidate{{Address: "low-latency"}, {Address: "high-bandwidth"}}
	for range 3 {
		cache.ObserveBackendSuccess(BackendObservationKey(scope, "high-bandwidth"), 45*time.Millisecond, 120*time.Millisecond, 2*1024*1024)
		cache.ObserveBackendSuccess(BackendObservationKey(scope, "low-latency"), 10*time.Millisecond, 350*time.Millisecond, 512*1024)
	}

	bulk := cache.Order(scope, StrategyAdaptive, candidates)
	if got := addresses(bulk); !slices.Equal(got, []string{"high-bandwidth", "low-latency"}) {
		t.Fatalf("adaptive order = %v", got)
	}
	interactive := cache.OrderLatencyOnly(scope, StrategyAdaptive, candidates)
	if got := addresses(interactive); !slices.Equal(got, []string{"low-latency", "high-bandwidth"}) {
		t.Fatalf("latency-only order = %v", got)
	}
	bulk[0].Address = "changed"
	interactive[0].Address = "changed"
	if got := addresses(candidates); !slices.Equal(got, []string{"low-latency", "high-bandwidth"}) {
		t.Fatalf("ordering mutated the caller's candidates: %v", got)
	}
}
