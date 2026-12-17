package service

import (
	"context"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// The background reconciler retires the old entry of a replace cutover and
// finishes deletions without any panel read (no Get/List from a user).
func TestServiceReconcilerAdvancesCutoverAndDeletionUnattended(t *testing.T) {
	h := newServiceCenterHarness(t)
	reconciler := NewServiceReconciler(h.svc, time.Hour, t.Logf)
	created := h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID

	h.moveEntry(id, "edge-b", "")
	h.apply("edge-b")
	commits := len(h.committer.commits)
	reconciler.RunOnce(context.Background())
	if len(h.committer.commits) != commits+1 || h.committer.last().Kind != "service.cutover.retire" {
		t.Fatalf("reconciler did not retire the old entry: %d new commits", len(h.committer.commits)-commits)
	}
	if cutover := h.stored(id).State.Cutover; cutover == nil || cutover.Phase != storage.ServiceCutoverPhaseRetiring {
		t.Fatalf("cutover after retirement = %#v", cutover)
	}
	h.apply("edge-a")
	reconciler.RunOnce(context.Background())
	if cutover := h.stored(id).State.Cutover; cutover != nil {
		t.Fatalf("cutover not finished by the reconciler: %#v", cutover)
	}

	h.setOffline("edge-b", true)
	if _, err := h.svc.Delete(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if !serviceIsDeleting(h.stored(id)) {
		t.Fatal("offline delete finished early")
	}
	h.setOffline("edge-b", false)
	h.apply("edge-b")
	reconciler.RunOnce(context.Background())
	if _, exists := h.store.services[id]; exists {
		t.Fatal("reconciler did not finish the deletion once the node applied it")
	}
}

// Start runs passes on its own interval until Close.
func TestServiceReconcilerLoopRunsUntilClosed(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	h.moveEntry(id, "edge-b", "")
	h.apply("edge-b")

	reconciler := NewServiceReconciler(h.svc, 5*time.Millisecond, t.Logf)
	reconciler.Start()
	reconciler.Start() // idempotent
	time.Sleep(100 * time.Millisecond)
	if err := reconciler.Close(); err != nil {
		t.Fatal(err)
	}
	// Close waited for the loop; the store is quiescent now.
	if cutover := h.stored(id).State.Cutover; cutover == nil || cutover.Phase != storage.ServiceCutoverPhaseRetiring {
		t.Fatalf("background loop did not retire the old entry: %#v", cutover)
	}
	if err := reconciler.Close(); err != nil {
		t.Fatal(err)
	}
}
