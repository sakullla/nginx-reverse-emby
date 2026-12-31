package generation

import (
	"context"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

type busySession struct {
	retentionSession
	TransferActivity
}

func TestActiveTrafficExtendsDrainOnlyUntilHardLimit(t *testing.T) {
	clock := newCleanupRetryClock(time.Unix(100, 0))
	c := NewDrainController(clock)
	resource := &retentionResource{}
	session := &busySession{}
	e := EntityKey{Module: "http", ID: "1"}
	var forced []observability.Event
	ctx := observability.WithObserver(t.Context(), observability.ObserverFunc(func(_ context.Context, event observability.Event) {
		if event.Outcome == "forced" && event.GenerationID == "g1" {
			forced = append(forced, event)
		}
	}))
	const timeout = 10 * time.Minute
	if err := c.Activate(ctx, Generation{ID: "g1", Revision: 1, Resource: resource}, nil, timeout); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RegisterSession("g1", e, "active", session); err != nil {
		t.Fatal(err)
	}
	session.RecordTransfer()
	if !session.LastTransfer().IsZero() {
		t.Fatal("clock armed before drain")
	}

	if err := c.RetireActive(ctx, "g1", timeout); err != nil {
		t.Fatal(err)
	}
	clock.Advance(9 * time.Minute)
	session.RecordTransfer()
	clock.Advance(time.Minute)
	if cleanupState(t, c, "g1") != model.GenerationDrainStateDraining {
		t.Fatal("active session interrupted at the initial deadline")
	}
	for range 10 {
		clock.Advance(5 * time.Minute)
		session.RecordTransfer()
	}
	reason := model.GenerationForceReasonDrainLimit
	if session.forceCalls != 1 || session.reason != reason || resource.destroyed != 1 {
		t.Fatalf("forces=%d reason=%q destroyed=%d", session.forceCalls, session.reason, resource.destroyed)
	}
	if len(forced) != 1 || forced[0].Reason != reason || forced[0].ForcedSessions != 1 {
		t.Fatalf("events=%+v", forced)
	}
}

func (s *busySession) TryCommitIdleExpiry() bool { return true }
