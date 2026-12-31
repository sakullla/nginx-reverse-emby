package generation

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestTerminalForceDeadlineAutomaticallyCleansUpAfterOwnerFinishes(t *testing.T) {
	controller := NewDrainController(nil)
	resource := &retentionResource{}
	if err := controller.Activate(t.Context(), Generation{
		ID: "generation-1", Revision: 1, Resource: resource,
	}, nil, time.Minute); err != nil {
		t.Fatal(err)
	}
	entity := EntityKey{Module: "http", ID: "1"}
	session := &blockingRetentionSession{started: make(chan struct{}), release: make(chan struct{})}
	if _, err := controller.RegisterSession("generation-1", entity, "session-1", session); err != nil {
		t.Fatal(err)
	}
	if err := controller.Activate(t.Context(), Generation{
		ID: "generation-2", Revision: 2, Resource: &retentionResource{},
	}, nil, time.Minute); err != nil {
		t.Fatal(err)
	}

	ownerDone := make(chan error, 1)
	go func() {
		_, err := controller.Registry().ForceEntities(
			context.Background(),
			"generation-1",
			map[EntityKey]string{entity: model.GenerationForceReasonEntityDeleted},
		)
		ownerDone <- err
	}()
	select {
	case <-session.started:
	case <-time.After(time.Second):
		t.Fatal("existing force owner did not start")
	}

	forceCtx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	err := controller.force(forceCtx, "generation-1", model.GenerationForceReasonGenerationLimit)
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("terminal force error = %v, want deadline exceeded", err)
	}
	if state := cleanupState(t, controller, "generation-1"); state != model.GenerationDrainStateCleanupFailed {
		t.Fatalf("state after terminal force deadline = %q, want cleanup_failed", state)
	}

	close(session.release)
	if err := <-ownerDone; err != nil {
		t.Fatalf("existing force owner error = %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		for _, status := range controller.Snapshot().Generations {
			if status.GenerationID == "generation-1" && status.State == model.GenerationDrainStateForced && !status.CompletedAt.IsZero() {
				if resource.destroyed != 1 {
					t.Fatalf("resource destroy count = %d, want 1", resource.destroyed)
				}
				return
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("generation did not automatically retire after owner completion: %+v", controller.Snapshot())
}

type retentionResource struct {
	destroyed int
}

type retentionSession struct {
	forceCalls int
	reason     string
	contextErr error
}

type blockingRetentionSession struct {
	started chan struct{}
	release chan struct{}
}

func (s *blockingRetentionSession) ForceClose(context.Context, string) error {
	close(s.started)
	<-s.release
	return nil
}

func (s *retentionSession) ForceClose(ctx context.Context, reason string) error {
	s.forceCalls++
	s.reason = reason
	s.contextErr = ctx.Err()
	return nil
}

func (r *retentionResource) Destroy(context.Context) error {
	r.destroyed++
	return nil
}

type cleanupRetryClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*cleanupRetryTimer
}

type cleanupRetryTimer struct {
	clock   *cleanupRetryClock
	due     time.Time
	fn      func()
	stopped bool
}

func newCleanupRetryClock(now time.Time) *cleanupRetryClock { return &cleanupRetryClock{now: now} }

func (c *cleanupRetryClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *cleanupRetryClock) AfterFunc(delay time.Duration, fn func()) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	timer := &cleanupRetryTimer{clock: c, due: c.now.Add(delay), fn: fn}
	c.timers = append(c.timers, timer)
	return timer
}

func (c *cleanupRetryClock) Advance(delay time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(delay)
	var ready []func()
	for _, timer := range c.timers {
		if !timer.stopped && !timer.due.After(c.now) {
			timer.stopped = true
			ready = append(ready, timer.fn)
		}
	}
	c.mu.Unlock()
	for _, fn := range ready {
		fn()
	}
}

func (t *cleanupRetryTimer) Stop() bool {
	t.clock.mu.Lock()
	defer t.clock.mu.Unlock()
	if t.stopped {
		return false
	}
	t.stopped = true
	return true
}

func cleanupState(t *testing.T, controller *DrainController, id string) string {
	t.Helper()
	for _, status := range controller.Snapshot().Generations {
		if status.GenerationID == id {
			return status.State
		}
	}
	t.Fatalf("generation %s not found", id)
	return ""
}
