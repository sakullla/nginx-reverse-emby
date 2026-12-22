package observability

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

// Limit outstanding network work across both HTTP and TCP, including
// generations that are currently draining.
var probeSlots = make(chan struct{}, 16)

type healthKey struct{ service, backend int }
type healthTarget struct {
	agentID           string
	policy            model.HealthCheck
	probe             func(context.Context) (int, error)
	due               time.Time
	running           bool
	failed, succeeded int
	sample            model.HealthObservation
	isolatedUntil     atomic.Int64
}

// A group belongs to one runtime generation. Its target map is immutable
// after preparation. Request dispatch only reads the isolation deadline.
type HealthGroup struct {
	mu      sync.Mutex
	targets map[healthKey]*healthTarget
	cancel  context.CancelFunc
	stopped bool
}

func (g *HealthGroup) Add(agentID string, id int, rev int64, protocol string, index int, policy model.HealthCheck, probe func(context.Context) (int, error)) {
	if g.targets == nil {
		g.targets = make(map[healthKey]*healthTarget)
	}
	g.targets[healthKey{id, index}] = &healthTarget{agentID: agentID, policy: policy, probe: probe, sample: model.HealthObservation{ServiceID: id, Revision: rev, Backend: index, Protocol: protocol, State: "unknown"}}
}

func (g *HealthGroup) Isolated(id, index int) bool {
	if g == nil {
		return false
	}
	t := g.targets[healthKey{id, index}]
	if t == nil {
		return false
	}
	until := t.isolatedUntil.Load()
	return until != 0 && time.Now().UnixNano() < until
}

func (g *HealthGroup) Start(previous *HealthGroup) {
	if previous != nil && previous != g {
		previous.Stop()
	}
	if g == nil || len(g.targets) == 0 {
		return
	}
	m := DefaultBusinessMetrics()
	m.healthMu.Lock()
	defer m.healthMu.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.stopped || g.cancel != nil {
		return
	}
	if previous != nil && previous != g {
		previous.mu.Lock()
		for k, t := range g.targets {
			old := previous.targets[k]
			if old != nil && old.agentID == t.agentID && old.policy == t.policy && t.sample.Revision > 0 && old.sample.Revision == t.sample.Revision {
				t.sample, t.failed, t.succeeded = old.sample, old.failed, old.succeeded
				t.isolatedUntil.Store(old.isolatedUntil.Load())
				t.due = old.due
			}
		}
		previous.mu.Unlock()
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.cancel = cancel
	if m.health == nil {
		m.health = make(map[*HealthGroup]struct{})
	}
	m.health[g] = struct{}{}
	go g.schedule(ctx)
}

func (g *HealthGroup) Stop() {
	if g == nil {
		return
	}
	m := DefaultBusinessMetrics()
	m.healthMu.Lock()
	defer m.healthMu.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.stopped = true
	if g.cancel != nil {
		g.cancel()
	}
	delete(m.health, g)
}

func (g *HealthGroup) schedule(ctx context.Context) {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		now := time.Now()
		g.mu.Lock()
		for _, t := range g.targets {
			if ctx.Err() != nil {
				break
			}
			if t.running || now.Before(t.due) {
				continue
			}
			select {
			case probeSlots <- struct{}{}:
				t.running = true
				t.due = now.Add(time.Duration(t.policy.IntervalSeconds) * time.Second)
				go g.run(ctx, t)
			default:
			}
		}
		g.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (g *HealthGroup) run(parent context.Context, t *healthTarget) {
	defer func() { <-probeSlots }()
	ctx, cancel := context.WithTimeout(parent, time.Duration(t.policy.TimeoutSeconds)*time.Second)
	start := time.Now()
	code, err := t.probe(ctx)
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	cancel()
	now := time.Now()
	g.mu.Lock()
	defer g.mu.Unlock()
	t.running = false
	if g.stopped || parent.Err() != nil {
		return
	}
	t.observe(now, now.Sub(start), code, err)
}

func (t *healthTarget) ttl() time.Duration {
	return time.Duration(2*t.policy.IntervalSeconds+t.policy.TimeoutSeconds) * time.Second
}

func (t *healthTarget) observe(now time.Time, elapsed time.Duration, code int, err error) {
	s := &t.sample
	if !s.CheckedAt.IsZero() && now.Sub(s.CheckedAt) > t.ttl() {
		s.State = "unknown"
		t.failed, t.succeeded = 0, 0
	}
	s.CheckedAt, s.LatencyMs, s.StatusCode, s.Reason = now.UTC(), elapsed.Milliseconds(), code, ""
	before := s.State
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		s.Reason = "timeout"
	case err != nil:
		s.Reason = "network_error"
	case s.Protocol == "http" && ((t.policy.ExpectedStatus != 0 && code != t.policy.ExpectedStatus) || (t.policy.ExpectedStatus == 0 && (code < 200 || code >= 400))):
		s.Reason = "unexpected_status"
	}
	if s.Reason == "" {
		s.LastSuccess = s.CheckedAt
		t.failed = 0
		t.succeeded++
		if before != "unhealthy" || t.succeeded >= t.policy.Recoveries {
			s.State = "healthy"
		}
	} else {
		s.LastFailure = s.CheckedAt
		t.succeeded = 0
		t.failed++
		if t.failed >= t.policy.Failures {
			s.State = "unhealthy"
		}
	}
	if s.State != before {
		s.ChangedAt = s.CheckedAt
	}
	s.Isolated = t.policy.Isolate && s.State == "unhealthy"
	if s.Isolated {
		t.isolatedUntil.Store(now.Add(t.ttl()).UnixNano())
	} else {
		t.isolatedUntil.Store(0)
	}
}

// SnapshotHealth avoids cloning traffic histograms when the embedded monitor
// polls for completed target checks.
func (m *BusinessMetrics) SnapshotHealth(agentID string) []model.HealthObservation {
	m.healthMu.Lock()
	defer m.healthMu.Unlock()
	var out []model.HealthObservation
	now := time.Now()
	for g := range m.health {
		g.mu.Lock()
		for _, t := range g.targets {
			if t.agentID != "" && agentID != "" && t.agentID != agentID {
				continue
			}
			s := t.sample
			if now.Sub(s.CheckedAt) > t.ttl() {
				s.State = "unknown"
				s.Isolated = false
			}
			out = append(out, s)
		}
		g.mu.Unlock()
	}
	return out
}
