package generation

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

// TransferActivity is embedded by protocol sessions. The hot path only reads
// a nil pointer until retirement. Both copy directions can report progress.
type TransferActivity struct {
	clock atomic.Pointer[transferClock]
	last  atomic.Int64
}

type transferClock struct {
	Clock
	start time.Time
}

func (a *TransferActivity) trackTransfers(clock *transferClock) {
	a.clock.Store(clock)
}

func (a *TransferActivity) RecordTransfer() {
	if clock := a.clock.Load(); clock != nil {
		elapsed := clock.Now().Sub(clock.start).Nanoseconds()
		// Multiple copy loops may update the same stream out of order.
		for prev := a.last.Load(); elapsed > prev; prev = a.last.Load() {
			if a.last.CompareAndSwap(prev, elapsed) {
				break
			}
		}
	}
}

func (a *TransferActivity) LastTransfer() time.Time {
	if clock := a.clock.Load(); clock != nil {
		return clock.start.Add(time.Duration(a.last.Load()))
	}
	return time.Time{}
}

type trackedTransfer interface {
	trackTransfers(*transferClock)
	LastTransfer() time.Time
}

func (r *SessionRegistry) startTracking(id string, clock *transferClock) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, sessions := range r.generations[id] {
		for _, rec := range sessions {
			if s, ok := rec.session.(trackedTransfer); ok {
				s.trackTransfers(clock)
			}
		}
	}
}

// Do not force-close an idle parent connection carrying a busy child stream.
// Natural Finish removes individual sessions and the last Finish reclaims
// the generation immediately, even when its deadline was extended.
func (r *SessionRegistry) lastTransfer(id string, since time.Time) time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	last := since
	for _, sessions := range r.generations[id] {
		for _, rec := range sessions {
			if s, ok := rec.session.(trackedTransfer); ok {
				if t := s.LastTransfer(); t.After(last) {
					last = t
				}
			}
		}
	}
	return last
}

// Keep this bound aligned with storage.CoordinatorDrainDeadline. The normal
// 10-minute idle window can extend to one hour, never indefinitely.
func (c *DrainController) startIdleTimer(ctx context.Context, entry *drainEntry, progressive bool) {
	id := entry.generation.ID
	start := entry.status.DrainStartedAt
	timeout := entry.cleanupTimeout
	hard := start.Add(timeout).Add(min(timeout, 10*time.Minute) * 5)
	entry.activity = &transferClock{Clock: c.clock, start: start}
	c.registry.startTracking(id, entry.activity)
	var expire func()
	expire = func() {
		c.mu.Lock()
		if c.closed || c.entries[id] != entry || entry.status.State != model.GenerationDrainStateDraining {
			c.mu.Unlock()
			return
		}
		now := c.clock.Now()
		remaining := min(hard.Sub(now), c.registry.lastTransfer(id, start).Add(timeout).Sub(now))
		if remaining > 0 {
			entry.timer = c.clock.AfterFunc(remaining, expire)
			c.mu.Unlock()
			c.expireIdleSessions(ctx, entry, now.Add(-timeout))
			return
		}
		c.mu.Unlock()
		if !now.Before(hard) {
			_ = c.force(ctx, id, model.GenerationForceReasonDrainLimit)
		} else if progressive {
			_ = c.forceNonProviderSessions(ctx, id, hard)
		} else {
			_ = c.force(ctx, id, model.GenerationForceReasonTimeout)
		}
	}
	entry.timer = c.clock.AfterFunc(timeout, expire)
}

// Only independently closeable streams opt in. A shared relay parent, plugin
// dependency or bond lane can be quiet while still carrying an active flow.
func (c *DrainController) expireIdleSessions(ctx context.Context, entry *drainEntry, cutoff time.Time) {
	id := entry.generation.ID
	count, err := c.registry.force(ctx, id, true, func(rec *sessionRecord) (string, bool) {
		s, ok := rec.session.(interface {
			trackedTransfer
			TryCommitIdleExpiry() bool
		})
		if !ok || s.LastTransfer().After(cutoff) {
			return "", false
		}
		return model.GenerationForceReasonTimeout, s.TryCommitIdleExpiry()
	})
	if count == 0 && err == nil {
		return
	}
	c.mu.Lock()
	entry.status.ForcedSessionCount += count
	if entry.status.ForceReason == "" {
		entry.status.ForceReason = model.GenerationForceReasonTimeout
	}
	c.mu.Unlock()
	outcome := "forced"
	if err != nil {
		outcome = "failed"
	}
	observability.Observe(ctx, observability.Event{
		Name: observability.GenerationDrain, Outcome: outcome, GenerationID: id,
		Revision: entry.generation.Revision, Reason: model.GenerationForceReasonTimeout, ForcedSessions: count,
	})
}
