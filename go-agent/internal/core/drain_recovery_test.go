//go:build !integration

package core

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestDrainRecoveryRequiresTerminalEvidenceAndCurrentLease(t *testing.T) {
	store, err := NewFilesystem(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	j := model.GenerationJournal{Version: 1, AgentID: "node", Active: &model.GenerationRecord{
		GenerationID: "active", Revision: 711, Phase: model.GenerationPhaseActive, Acknowledged: true,
		Lease: model.RevisionLease{AgentID: "node", LeaseID: "lease-711", Revision: 711},
	}}
	for _, revision := range []int64{143, 144, 147, 149} {
		j.Draining = append(j.Draining, model.GenerationRecord{GenerationID: fmt.Sprintf("old-%d", revision), Revision: revision, Phase: model.GenerationPhaseActive, Acknowledged: true})
	}
	if err := store.SaveGenerationJournal(j); err != nil {
		t.Fatal(err)
	}
	controller := &SyncController{Runtime: NewRuntimeWithGenerationManager(NewManagedGenerationManager(nil, nil, time.Minute))}
	client := &revisionClientStub{}
	if err := controller.reportCompletedGenerationDrains(t.Context(), client, store, &j); err != nil {
		t.Fatal(err)
	}
	if len(j.Draining) != 4 || len(client.reports) != 0 {
		t.Fatal("absence of local owner was interpreted as completion")
	}
	if err := RecordInterruptedDrains(store); err != nil {
		t.Fatal(err)
	}
	j, err = store.LoadGenerationJournal()
	if err != nil {
		t.Fatal(err)
	}
	if j.Active.DrainResult != nil {
		t.Fatal("marked current generation as interrupted")
	}
	// A matching owner must still block a stale cached receipt.
	live := model.GenerationDrainSnapshot{Generations: []model.GenerationDrainStatus{{Revision: 143, State: model.GenerationDrainStateDraining, SessionCount: 1}}}
	if _, completed := completedRuntimeDrain(live, true, j.Draining[0], *j.Active); completed {
		t.Fatal("ignored live sessions")
	}
	client.reportErr = errors.New("lost reply")
	if err := controller.reportCompletedGenerationDrains(t.Context(), client, store, &j); !errors.Is(err, client.reportErr) {
		t.Fatal(err)
	}
	j, err = store.LoadGenerationJournal()
	if err != nil || len(j.Draining) != 4 {
		t.Fatalf("lost unacknowledged records: %+v %v", j, err)
	}
	client.reportErr = nil
	j.Active.Lease.LeaseID = "new-attempt"
	if err := controller.reportCompletedGenerationDrains(t.Context(), client, store, &j); err != nil {
		t.Fatal(err)
	}
	if len(client.reports) != 8 || len(j.Draining) != 0 {
		t.Fatal("replay failed")
	}
	for _, r := range client.reports[4:] {
		if r.LeaseID != "new-attempt" || r.Revision != 711 || !r.Forced || r.ForceReason != "service_restart" || r.GenerationID == "active" {
			t.Fatalf("bad recovery report: %+v", r)
		}
	}
	j, err = store.LoadGenerationJournal()
	if err != nil || len(j.Draining) != 0 {
		t.Fatalf("journal did not converge: %+v %v", j, err)
	}
}

func TestDrainEvidenceSurvivesDroppedAckAndRuntimeHistoryEviction(t *testing.T) {
	store := newRevisionTestStore(nil)
	j := model.GenerationJournal{Version: 1, Active: &model.GenerationRecord{
		GenerationID: "new", Revision: 2, Acknowledged: true, Phase: model.GenerationPhaseActive, Lease: model.RevisionLease{Revision: 2, LeaseID: "lease"},
	}, Draining: []model.GenerationRecord{{GenerationID: "prior", Revision: 1, Phase: model.GenerationPhaseActive}}}
	c := &SyncController{Runtime: NewRuntime()}
	client := &revisionClientStub{reportErr: errors.New("lost reply")}
	if err := c.reportCompletedGenerationDrains(t.Context(), client, store, &j); !errors.Is(err, client.reportErr) {
		t.Fatal(err)
	}
	recovered, err := store.LoadGenerationJournal()
	if err != nil || len(recovered.Draining) != 1 || recovered.Draining[0].DrainResult == nil {
		t.Fatalf("lost durable evidence: %+v %v", recovered, err)
	}
	c.Runtime = NewRuntimeWithGenerationManager(NewManagedGenerationManager(nil, nil, time.Minute))
	client.reportErr = nil
	if err := c.reportCompletedGenerationDrains(t.Context(), client, store, &recovered); err != nil {
		t.Fatal(err)
	}
	if len(recovered.Draining) != 0 || len(client.reports) != 2 || client.reports[1].GenerationID != "prior" || client.reports[1].Forced {
		t.Fatalf("bad replay: %+v", client.reports)
	}
}

func TestRetiredWorkerHandsOffPredecessorOnlyAcrossLostReply(t *testing.T) {
	dir := t.TempDir()
	parent, err := NewFilesystem(dir)
	if err != nil {
		t.Fatal(err)
	}
	child, err := NewFilesystem(dir)
	if err != nil {
		t.Fatal(err)
	}
	record := func(id string, revision int64) model.GenerationRecord {
		return model.GenerationRecord{GenerationID: id, RuntimeGenerationID: "runtime-" + id, RuntimeSnapshotHash: "hash-" + id, Revision: revision, Acknowledged: true, Phase: model.GenerationPhaseActive, Lease: model.RevisionLease{LeaseID: "lease-" + id, Revision: revision, AgentID: "node"}}
	}
	a, b, c := record("a", 1), record("b", 2), record("c", 3)
	j := model.GenerationJournal{Version: 1, AgentID: "node", Active: &b, Draining: []model.GenerationRecord{a}}
	if err := child.SaveGenerationJournal(j); err != nil {
		t.Fatal(err)
	}
	controller := &SyncController{Runtime: NewRuntimeWithGenerationManager(NewManagedGenerationManager(nil, nil, time.Minute))}
	client := &revisionClientStub{}
	snapshot := model.GenerationDrainSnapshot{Generations: []model.GenerationDrainStatus{
		{GenerationID: "runtime-a", Revision: 1, State: model.GenerationDrainStateDraining, SessionCount: 1},
		{GenerationID: "runtime-b", Revision: 2, State: model.GenerationDrainStateDrained, CompletedAt: time.Now()},
	}}
	if err := parent.PublishDrainHandoff(snapshot, "runtime-b"); err != nil {
		t.Fatal(err)
	}
	if err := controller.reportCompletedGenerationDrains(t.Context(), client, child, &j); err != nil || len(client.reports) != 0 {
		t.Fatalf("premature report %v %+v", err, client.reports)
	}
	// Child already moved to C. The old worker cannot close its copy of B
	// on behalf of the new worker, even if B is now a predecessor too.
	j.Active = &c
	j.Draining = append(j.Draining, b)
	if err := child.SaveGenerationJournal(j); err != nil {
		t.Fatal(err)
	}
	snapshot.Generations[0] = model.GenerationDrainStatus{GenerationID: "runtime-a", Revision: 1, State: model.GenerationDrainStateForced, ForceReason: "timeout", ForcedSessionCount: 1, CompletedAt: time.Now()}
	if err := parent.PublishDrainHandoff(snapshot, "runtime-b"); err != nil {
		t.Fatal(err)
	}
	j, err = child.LoadGenerationJournal()
	if err != nil || j.Active.GenerationID != "c" || j.Draining[0].DrainResult != nil {
		t.Fatalf("parent overwrote journal: %+v %v", j, err)
	}
	wrong := a
	wrong.Lease.LeaseID = "other"
	if got, err := child.readDrainHandoff(j.AgentID, wrong); err != nil || got != nil {
		t.Fatalf("accepted other identity: %+v %v", got, err)
	}
	client.reportErr = errors.New("lost response")
	if err := controller.reportCompletedGenerationDrains(t.Context(), client, child, &j); !errors.Is(err, client.reportErr) {
		t.Fatal(err)
	}
	if got, err := child.readDrainHandoff(j.AgentID, a); err != nil || got != nil {
		t.Fatalf("receipt not consumed: %+v %v", got, err)
	}
	j, err = child.LoadGenerationJournal()
	if err != nil || len(j.Draining) != 2 || j.Draining[0].DrainResult == nil || j.Draining[1].DrainResult != nil {
		t.Fatalf("wrong durable result: %+v %v", j, err)
	}
	client.reportErr = nil
	if err := controller.reportCompletedGenerationDrains(t.Context(), client, child, &j); err != nil {
		t.Fatal(err)
	}
	if len(client.reports) != 2 || len(j.Draining) != 1 || j.Draining[0].GenerationID != "b" {
		t.Fatalf("wrong retry: %+v %+v", client.reports, j)
	}
	for _, report := range client.reports {
		if report.GenerationID != "a" || report.LeaseID != "lease-c" || !report.Forced || report.ForceReason != "timeout" {
			t.Fatalf("wrong report: %+v", report)
		}
	}
}
