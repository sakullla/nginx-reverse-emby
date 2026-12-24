package generation

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

type busySession struct {
	retentionSession
	TransferActivity
}

func TestTrafficExtendsBothDrainPathsWithinHardLimit(t *testing.T) {
	for _, path := range []string{"replacement", "cutover", "late admission", "idle", "shutdown", "limit", "revoked"} {
		t.Run(path, func(t *testing.T) {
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
			register := func(id string, s *busySession) *SessionHandle {
				h, err := c.RegisterSession("g1", e, id, s)
				if err != nil {
					t.Fatal(err)
				}
				return h
			}
			first := register("first", session)
			session.RecordTransfer()
			if !session.LastTransfer().IsZero() {
				t.Fatal("clock armed before drain")
			}
			if path == "replacement" {
				if err := c.RetireActive(ctx, "g1", timeout); err != nil {
					t.Fatal(err)
				}
			} else {
				var changes []EntityChange
				if path == "revoked" {
					changes = []EntityChange{{Entity: e, Action: EntityDisabled}}
				}
				if err := c.Activate(ctx, Generation{ID: "g2", Revision: 2, Resource: &retentionResource{}}, changes, timeout); err != nil {
					t.Fatal(err)
				}
			}
			if path == "revoked" {
				if session.reason != model.GenerationForceReasonEntityDisabled {
					t.Fatalf("reason=%q", session.reason)
				}
				return
			}
			if path == "late admission" {
				session = &busySession{}
				register("second", session)
				first.Finish()
			}
			clock.Advance(9 * time.Minute)
			if path != "idle" {
				session.RecordTransfer()
			}
			clock.Advance(time.Minute)
			reason := model.GenerationForceReasonTimeout
			if path != "idle" && cleanupState(t, c, "g1") != model.GenerationDrainStateDraining {
				t.Fatal("active session interrupted")
			}
			switch path {
			case "cutover", "late admission":
				clock.Advance(9 * time.Minute)
			case "replacement":
				for range 10 {
					clock.Advance(5 * time.Minute)
					session.RecordTransfer()
				}
				reason = model.GenerationForceReasonDrainLimit
			case "shutdown":
				if err := c.Close(ctx); err != nil {
					t.Fatal(err)
				}
				reason = model.GenerationForceReasonShutdown
			case "limit":
				if err := c.Activate(ctx, Generation{ID: "g3", Revision: 3, Resource: &retentionResource{}}, nil, timeout); err != nil {
					t.Fatal(err)
				}
				reason = model.GenerationForceReasonGenerationLimit
			}
			if session.forceCalls != 1 || session.reason != reason || resource.destroyed != 1 {
				t.Fatalf("forces=%d reason=%q destroyed=%d", session.forceCalls, session.reason, resource.destroyed)
			}
			if len(forced) != 1 || forced[0].Reason != reason || forced[0].ForcedSessions != 1 {
				t.Fatalf("events=%+v", forced)
			}
		})
	}
}

func TestFinishingBusySessionStopsRenewedDeadline(t *testing.T) {
	clock := newCleanupRetryClock(time.Unix(100, 0))
	c := NewDrainController(clock)
	session := &busySession{}
	if err := c.Activate(t.Context(), Generation{ID: "busy", Revision: 1, Resource: &retentionResource{}}, nil, time.Minute); err != nil {
		t.Fatal(err)
	}
	h, err := c.RegisterSession("busy", EntityKey{Module: "relay", ID: "1"}, "s", session)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.RetireActive(t.Context(), "busy", time.Minute); err != nil {
		t.Fatal(err)
	}
	clock.Advance(50 * time.Second)
	session.RecordTransfer()
	clock.Advance(10 * time.Second)
	h.Finish()
	clock.Advance(time.Hour)
	if session.forceCalls != 0 || cleanupState(t, c, "busy") != model.GenerationDrainStateDrained {
		t.Fatal("finished session was forced")
	}
}

func (s *busySession) TryCommitIdleExpiry() bool { return true }

func TestDrainIdleAndActiveSiblings(t *testing.T) {
	clock := newCleanupRetryClock(time.Unix(100, 0))
	c := NewDrainController(clock)
	active, idle := &busySession{}, &busySession{}
	if err := c.Activate(t.Context(), Generation{ID: "one", Revision: 1, Resource: &retentionResource{}}, nil, time.Minute); err != nil {
		t.Fatal(err)
	}
	e := EntityKey{Module: "http", ID: "service"}
	h, err := c.RegisterSession("one", e, "active", active)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = c.RegisterSession("one", e, "idle", idle); err != nil {
		t.Fatal(err)
	}
	if err = c.RetireActive(t.Context(), "one", time.Minute); err != nil {
		t.Fatal(err)
	}
	clock.Advance(55 * time.Second)
	active.RecordTransfer()
	clock.Advance(5 * time.Second)
	status := c.Snapshot().Generations[0]
	if active.forceCalls != 0 || idle.forceCalls != 1 || status.SessionCount != 1 || status.ForcedSessionCount != 1 {
		t.Fatalf("status=%+v", status)
	}
	h.Finish()
}

type protectedStream struct{ retentionSession }

func (s *protectedStream) TryCommitSelectiveForce() bool { return false }

type closeAndFinish struct {
	finish func()
	err    error
}

func (s *closeAndFinish) ForceClose(context.Context, string) error { s.finish(); return s.err }

func TestSelectiveTimeoutReportedBeforeFinalCleanup(t *testing.T) {
	for _, name := range []string{"protected sibling", "ordinary only", "close failed"} {
		t.Run(name, func(t *testing.T) {
			clock := newCleanupRetryClock(time.Unix(100, 0))
			c := NewDrainController(clock)
			events := make(chan observability.Event, 3)
			ctx := observability.WithObserver(t.Context(), observability.ObserverFunc(func(_ context.Context, e observability.Event) { events <- e }))
			if err := c.Activate(ctx, Generation{ID: "old", Revision: 1, Resource: &retentionResource{}}, nil, time.Minute); err != nil {
				t.Fatal(err)
			}
			e := EntityKey{Module: "http", ID: "1"}
			s := &closeAndFinish{}
			want := "forced"
			if name == "close failed" {
				s.err = errors.New("injected failure")
				want = "failed"
			}
			h, err := c.RegisterSession("old", e, "ordinary", s)
			if err != nil {
				t.Fatal(err)
			}
			s.finish = h.Finish
			var other *SessionHandle
			if name == "protected sibling" {
				other, err = c.RegisterSession("old", e, "provider", &protectedStream{})
				if err != nil {
					t.Fatal(err)
				}
			}
			if err := c.Activate(ctx, Generation{ID: "new", Revision: 2, Resource: &retentionResource{}}, nil, -time.Minute); err != nil {
				t.Fatal(err)
			}
			clock.Advance(time.Minute)
			select {
			case event := <-events:
				if event.Outcome != want || event.Reason != "timeout" || event.ForcedSessions != 1 || event.GenerationID != "old" {
					t.Fatalf("force event %+v", event)
				}
			default:
				t.Fatal("missing force event")
			}
			if other != nil {
				if s := c.Snapshot().Generations[0]; s.SessionCount != 1 || s.State != model.GenerationDrainStateDraining {
					t.Fatalf("protected session released %+v", s)
				}
				other.Finish()
			}
			deadline := time.Now().Add(time.Second)
			for time.Now().Before(deadline) {
				status := c.Snapshot().Generations[0]
				if status.CompletedAt.IsZero() {
					time.Sleep(time.Millisecond)
					continue
				}
				report := status.RevisionReport(model.RevisionLease{Revision: 2})
				if !report.Forced || report.Status != "forced" || report.ForceReason != "timeout" || status.ForcedSessionCount != 1 {
					t.Fatalf("lost forced outcome %+v %+v", report, status)
				}
				return
			}
			t.Fatal("cleanup did not finish")
		})
	}
}
