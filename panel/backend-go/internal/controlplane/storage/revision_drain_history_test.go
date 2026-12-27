//go:build !fast

package storage

import (
	"errors"
	"testing"
	"time"
)

func TestCoordinatorDrainAfterHistoryPruning(t *testing.T) {
	if testing.Short() {
		t.Skip("requires SQLite revision history")
	}
	t.Parallel()
	ctx := t.Context()
	store := newTrafficTestStore(t, false)
	now := time.Now().UTC()
	pointer := AgentRevisionPointerRow{AgentID: "edge", DesiredRevision: 731, AppliedRevision: 731, LastKnownGoodRevision: 731, UpdatedAt: now}
	lease := CoordinatorLease{AgentID: "edge", Revision: 731, Attempt: 1, LeaseID: "active-lease"}
	const retired = "generation-35-1234567890abcdef"
	const current = "generation-731-0123456789abcdef"
	for _, entry := range []any{
		&pointer,
		&AgentRevisionRow{AgentID: "edge", Revision: 35, State: AgentRevisionStateApplied, GenerationID: retired, CreatedAt: now.Add(-30 * 24 * time.Hour)},
		&AgentRevisionRow{AgentID: "edge", Revision: 727, State: AgentRevisionStateApplied, CreatedAt: now},
		&AgentRevisionRow{AgentID: "edge", Revision: 731, State: AgentRevisionStateApplied, AppliedAt: &now, AttemptCount: 1, GenerationID: current, DrainState: AgentRevisionDrainStateDrained, CreatedAt: now},
		&AgentRevisionAttemptRow{AgentID: "edge", Revision: 731, Attempt: 1, LeaseID: lease.LeaseID, State: AgentRevisionAttemptStateApplied, StartedAt: now, DeadlineAt: now.Add(time.Minute)},
		&AgentGenerationRow{AgentID: "edge", GenerationID: retired, Revision: 35, State: AgentRevisionDrainStateForced, Forced: true, CreatedAt: now},
		&AgentGenerationRow{AgentID: "edge", GenerationID: current, Revision: 731, State: GenerationStateActive, CreatedAt: now},
		&AgentRevisionRow{AgentID: "other", Revision: 1, State: AgentRevisionStatePending, CreatedAt: now},
	} {
		if err := store.db.Create(entry).Error; err != nil {
			t.Fatal(err)
		}
	}
	report := CoordinatorDrainRequest{AgentID: "edge", Lease: lease, GenerationID: retired, Now: now}
	if _, err := store.CompleteCoordinatorDrain(ctx, report); err != nil {
		t.Fatalf("existing terminal receipt: %v", err)
	}
	if _, err := store.PruneRevisionHistory(ctx, RevisionRetentionPolicy{Now: now}); err != nil {
		t.Fatal(err)
	}
	if _, found, err := store.GetCoordinatorGeneration(ctx, "edge", retired); err != nil || found {
		t.Fatalf("generation must have aged out: found=%v err=%v", found, err)
	}
	for _, forced := range []bool{false, true} {
		report.Forced = forced
		if got, err := store.CompleteCoordinatorDrain(ctx, report); err != nil || !got.OutsideHistory || got.Revision != 731 {
			t.Fatalf("terminal predecessor must remain idempotent after pruning: %+v, %v", got, err)
		}
	}
	for _, id := range []string{
		"generation-727-1123456789abcdef",
		"generation-730-1123456789abcdef",
		"generation-731-1123456789abcdef",
		"generation-732-1123456789abcdef",
		"generation-035-1234567890abcdef",
		"generation-35-not-a-digest",
		"generation-0-1234567890abcdef",
		"generation-35-1234567890abcdef-extra", "unknown",
	} {
		invalid := report
		invalid.GenerationID = id
		if _, err := store.CompleteCoordinatorDrain(ctx, invalid); !errors.Is(err, ErrCoordinatorNotFound) {
			t.Errorf("unknown generation %q must not be acknowledged: %v", id, err)
		}
	}
	for _, change := range []func(*CoordinatorLease){
		func(l *CoordinatorLease) { l.LeaseID = "wrong" },
		func(l *CoordinatorLease) { l.Revision-- },
		func(l *CoordinatorLease) { l.AgentID = "other" },
		func(l *CoordinatorLease) { l.Attempt++ },
		func(l *CoordinatorLease) { l.RetryCycle++ },
	} {
		stale := report
		change(&stale.Lease)
		if _, err := store.CompleteCoordinatorDrain(ctx, stale); !errors.Is(err, ErrCoordinatorLeaseConflict) {
			t.Errorf("stale or mismatched lease must be rejected: %v", err)
		}
	}
	row, found, err := store.GetCoordinatorRevision(ctx, "edge", 731)
	if err != nil || !found || row.GenerationID != current || row.DrainState != AgentRevisionDrainStateDrained || row.State != AgentRevisionStateApplied {
		t.Fatalf("receipt changed current revision: %+v %v", row, err)
	}
	generations, err := store.ListCoordinatorGenerations(ctx, "edge")
	if err != nil || len(generations) != 1 || generations[0].State != GenerationStateActive || generations[0].GenerationID != current {
		t.Fatalf("receipt recreated history or changed active generation: %+v %v", generations, err)
	}
	var events int64
	if err := store.db.Model(&RevisionEventRow{}).Where("agent_id = ?", "edge").Count(&events).Error; err != nil || events != 0 {
		t.Fatalf("unexpected revision events: %d, %v", events, err)
	}

	// A retained predecessor still takes the normal transition and emits
	// precisely one event, including on a replay of the receipt.
	report.GenerationID = "generation-727-aaaaaaaaaaaaaaaa"
	report.Forced = false
	if err := store.db.Create(&AgentGenerationRow{
		AgentID: "edge", GenerationID: report.GenerationID, Revision: 727, State: GenerationStateDraining, CreatedAt: now,
	}).Error; err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := store.CompleteCoordinatorDrain(ctx, report)
		if err != nil || got.OutsideHistory || got.DrainState != AgentRevisionDrainStateDrained {
			t.Fatalf("retained predecessor: %+v, %v", got, err)
		}
	}
	if err := store.db.Model(&RevisionEventRow{}).Where("agent_id = ? AND event_type = ?", "edge", "generation_drained").Count(&events).Error; err != nil || events != 1 {
		t.Fatalf("drain events=%d, err=%v", events, err)
	}
}
