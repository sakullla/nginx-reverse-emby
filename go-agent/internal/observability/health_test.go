package observability

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestHealthConsecutiveTransitionsAndExpiry(t *testing.T) {
	for _, isolate := range []bool{false, true} {
		g := &HealthGroup{}
		g.Add("local", 5, 9, "http", 1, model.HealthCheck{IntervalSeconds: 5, TimeoutSeconds: 1, ExpectedStatus: 401, Failures: 2, Recoveries: 2, Isolate: isolate}, nil)
		item := g.targets[healthKey{5, 1}]
		now := time.Now()
		for i, status := range []int{401, 503, 401, 503, 503, 401, 401} {
			item.observe(now, time.Millisecond, status, nil)
			failed := i == 4 || i == 5
			if (item.sample.State == "unhealthy") != failed || g.Isolated(5, 1) != (isolate && failed) || g.Isolated(6, 1) || g.Isolated(5, 0) {
				t.Fatalf("sample %d: %+v", i, item.sample)
			}
		}
		item.observe(now, time.Second, 0, context.DeadlineExceeded)
		item.observe(now.Add(time.Minute), time.Second, 0, context.DeadlineExceeded)
		if item.sample.State != "unknown" || item.sample.Reason != "timeout" || item.sample.Isolated {
			t.Fatal(item.sample)
		}
	}
}

func TestHealthHeartbeatReplaysBoundedSamplesInOrder(t *testing.T) {
	g := &HealthGroup{}
	g.Add("edge", 5, 9, "http", 0, model.HealthCheck{IntervalSeconds: 1, TimeoutSeconds: 1, Failures: 2, Recoveries: 2}, nil)
	target := g.targets[healthKey{5, 0}]
	metrics := &BusinessMetrics{health: map[*HealthGroup]struct{}{g: {}}}
	now := time.Now().UTC()
	for i := 24; i >= 0; i-- {
		code := 200
		if i >= 6 && i <= 9 {
			code = 503
		}
		target.observe(now.Add(-time.Duration(i)*time.Second), time.Millisecond, code, nil)
	}
	for range 2 {
		samples := metrics.Snapshot("edge").Health
		if len(samples) != 16 {
			t.Fatalf("heartbeat sent %d samples, want last 16", len(samples))
		}
		for i, sample := range samples {
			age := len(samples) - i - 1
			if !sample.CheckedAt.Equal(now.Add(-time.Duration(age)*time.Second)) || (sample.State == "unhealthy") != (age >= 5 && age <= 8) {
				t.Fatalf("unexpected sample at age %d: %+v", age, sample)
			}
		}
	}
	if len(metrics.SnapshotHealth("other")) != 0 {
		t.Fatal("another agent's samples exposed")
	}
}

func TestHealthBoundedCancellationAndNoLateSamples(t *testing.T) {
	g := &HealthGroup{}
	var active atomic.Int32
	ready := make(chan struct{}, 100)
	done := make(chan struct{}, 100)
	for i := 0; i < 100; i++ {
		g.Add("health-unit", 7, 5, "tcp", i, model.HealthCheck{IntervalSeconds: 10, TimeoutSeconds: 5, Failures: 1, Recoveries: 1}, func(ctx context.Context) (int, error) {
			active.Add(1)
			ready <- struct{}{}
			<-ctx.Done()
			active.Add(-1)
			done <- struct{}{}
			return 0, ctx.Err()
		})
	}
	g.Start(nil)
	defer g.Stop()
	for i := 0; i < cap(probeSlots); i++ {
		select {
		case <-ready:
		case <-time.After(2 * time.Second):
			t.Fatal("workers never started")
		}
	}
	if active.Load() != int32(cap(probeSlots)) {
		t.Fatal(active.Load())
	}
	g.Stop()
	for i := 0; i < cap(probeSlots); i++ {
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("probe leaked")
		}
	}
	for _, s := range DefaultBusinessMetrics().Snapshot("health-unit").Health {
		if s.ServiceID == 7 {
			t.Fatal("retired group reported", s)
		}
	}
}
