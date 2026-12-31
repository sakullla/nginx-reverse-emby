package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func retainedKinds(deletion *storage.ServiceDeletion) map[string]storage.ServiceRetainedResource {
	kinds := map[string]storage.ServiceRetainedResource{}
	if deletion == nil {
		return kinds
	}
	for _, item := range deletion.Retained {
		kinds[item.Kind] = item
	}
	return kinds
}

func TestServiceCenterDeleteKeepsSharedListener(t *testing.T) {
	h := newServiceCenterHarness(t)
	first := h.create(webInput("edge-a", "home", "http://one.example.com", "http://10.0.0.8:8096"))
	listenerID := first.Plan.Listener.ListenerID
	// The second service references the listener the first one created.
	second := webInput("edge-b", "", "http://two.example.com", "http://10.0.0.9:8096")
	second.Routing = storage.ServiceRouting{PathMode: storage.ServicePathCustom, RelayLayers: [][]int{{listenerID}}}
	other := h.create(second)
	h.applyAll()

	deleted, err := h.svc.Delete(context.Background(), first.Service.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := h.listenerRow(listenerID); !exists || len(h.relays.deletes) != 0 {
		t.Fatal("listener used by another service was deleted")
	}
	retained := retainedKinds(deleted.Service.Deletion)["relay_listener"]
	if retained.ID != itoa(listenerID) || !strings.Contains(retained.Reason, "#"+itoa(other.Service.ID)) {
		t.Fatalf("retained listener = %#v", retained)
	}
	if row, _ := h.listenerRow(listenerID); row.ManagedByServiceID != nil {
		t.Fatalf("kept listener still owned by the deleted service: %v", *row.ManagedByServiceID)
	}
	h.applyAll()
	h.reconcile() // deletions finish in the reconciler, not on reads
	if view := h.get(other.Service.ID); view.Status != ServiceStatusActive {
		t.Fatalf("remaining service affected: %s (%s)", view.Status, view.StatusReason)
	}
	if _, err := h.svc.Get(context.Background(), first.Service.ID); !errors.Is(err, ErrServiceNotFound) {
		t.Fatalf("deleted service = %v", err)
	}
}

func TestServiceCenterDeleteCleanupFailureCanBeRetried(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "home", "http://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	h.relays.deleteErr = errors.New("relay listener service unavailable")
	deleted, err := h.svc.Delete(context.Background(), created.Service.ID)
	if err != nil {
		t.Fatal(err)
	}
	if retained := retainedKinds(deleted.Service.Deletion)["relay_listener"]; !strings.Contains(retained.Reason, "retry") {
		t.Fatalf("cleanup failure not reported: %#v", deleted.Service.Deletion)
	}
	h.relays.deleteErr = nil
	retried, err := h.svc.Retry(context.Background(), created.Service.ID)
	if err != nil {
		t.Fatal(err)
	}
	if retried.Service.Deletion == nil || len(retried.Service.Deletion.DeletedListenerIDs) != 1 || len(h.store.listeners) != 0 {
		t.Fatalf("retry did not finish cleanup: %#v", retried.Service.Deletion)
	}
	if _, ok := retainedKinds(retried.Service.Deletion)["relay_listener"]; ok {
		t.Fatalf("stale retained listener: %#v", retried.Service.Deletion.Retained)
	}
}
