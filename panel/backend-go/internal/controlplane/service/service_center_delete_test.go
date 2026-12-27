package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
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

func TestServiceCenterDeletePreviewBindsManagedListener(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "home", "https://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	denied := errors.New("listener outside scope")
	restricted := WithResourceAuthorizer(t.Context(), func(_ context.Context, kind, _ string) error {
		if kind == "relay_listener" {
			return denied
		}
		return nil
	})
	if _, err := h.svc.PreviewAction(restricted, id, "delete", ServicePatch{}); !errors.Is(err, denied) {
		t.Fatal("missing listener authorization", err)
	}
	preview, err := h.svc.PreviewAction(t.Context(), id, "delete", ServicePatch{})
	if err != nil || preview.PlanToken == "" || !preview.Impact.ConnectionImpact || preview.Impact.CertificateAction != "retain" {
		t.Fatal(preview, err)
	}
	h.store.listeners[0].ServiceIdentity = "replacement"
	if _, err := h.svc.Delete(WithServicePlanToken(t.Context(), preview.PlanToken), id); !errors.Is(err, ErrServicePlanConflict) || len(h.relays.deletes) != 0 {
		t.Fatal("changed listener should invalidate deletion", err)
	}
}

func TestServiceCenterDeleteRemovesUnusedManagedListener(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "home", "https://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	listenerID := created.Plan.Listener.ListenerID

	deleted, err := h.svc.Delete(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if deleted.Service.Status != ServiceStatusDeleting || deleted.Operation == nil {
		t.Fatalf("delete view = %s op %#v", deleted.Service.Status, deleted.Operation)
	}
	if !h.committer.last().Delete || strings.Join(sortedTargets(h.committer.last()), ",") != "edge-a,home" {
		t.Fatalf("delete commit = %#v", h.committer.last())
	}
	if agents := h.runtimeAgents(id); len(agents) != 0 {
		t.Fatalf("deleting service still has runtime entries on %v", agents)
	}
	if _, exists := h.listenerRow(listenerID); exists || len(h.relays.deletes) != 1 {
		t.Fatalf("dedicated listener not removed: deletes %v", h.relays.deletes)
	}
	deletion := deleted.Service.Deletion
	if deletion == nil || len(deletion.DeletedListenerIDs) != 1 || deletion.DeletedListenerIDs[0] != listenerID {
		t.Fatalf("deletion = %#v", deletion)
	}
	kinds := retainedKinds(deletion)
	if kinds["certificate"].Reason == "" || kinds["agent"].Reason == "" {
		t.Fatalf("retained resources = %#v", deletion.Retained)
	}
	// The listener removal on the service node is part of the deletion.
	if deletion.RequiredRevision["home"] != h.agents.agents["home"].DesiredRevision {
		t.Fatalf("required revisions = %#v", deletion.RequiredRevision)
	}
	h.applyAll()
	h.reconcile() // deletions finish in the reconciler, not on reads
	if _, err := h.svc.Get(context.Background(), id); !errors.Is(err, ErrServiceNotFound) {
		t.Fatalf("applied deletion still visible: %v", err)
	}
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

func TestServiceCenterDeleteWaitsForOfflineNode(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(portInput("edge-a", "", 2222, "10.0.0.5", 22))
	h.applyAll()
	h.setOffline("edge-a", true)
	deleted, err := h.svc.Delete(context.Background(), created.Service.ID)
	if err != nil {
		t.Fatal(err)
	}
	if deleted.Service.Status != ServiceStatusDeleting || !strings.Contains(deleted.Service.StatusReason, "edge-a") {
		t.Fatalf("offline delete = %s (%s)", deleted.Service.Status, deleted.Service.StatusReason)
	}
	for i := 0; i < 2; i++ {
		if view := h.get(created.Service.ID); view.Status != ServiceStatusDeleting {
			t.Fatalf("deleting service disappeared or changed: %s", view.Status)
		}
	}
	views, err := h.svc.List(context.Background())
	if err != nil || len(views) != 1 || views[0].Status != ServiceStatusDeleting {
		t.Fatalf("list during offline delete = %#v err %v", views, err)
	}
	// Deleting again is a retry, not a second removal revision.
	commits := len(h.committer.commits)
	if again, err := h.svc.Delete(context.Background(), created.Service.ID); err != nil || again.Service.Status != ServiceStatusDeleting || len(h.committer.commits) != commits {
		t.Fatalf("repeated delete = %#v err %v", again.Service.Status, err)
	}
	// Writes to a deleting service are refused.
	if _, err := h.svc.Update(context.Background(), created.Service.ID, portInput("edge-a", "", 2223, "10.0.0.5", 22)); !errors.Is(err, ErrConflict) {
		t.Fatalf("update while deleting = %v", err)
	}
	h.setOffline("edge-a", false)
	h.apply("edge-a")
	h.reconcile() // deletions finish in the reconciler, not on reads
	if _, err := h.svc.Get(context.Background(), created.Service.ID); !errors.Is(err, ErrServiceNotFound) {
		t.Fatalf("deletion did not finish after the node applied it: %v", err)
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

func TestServiceCenterDeleteRefusesBreakingUDPProxyPair(t *testing.T) {
	h := newServiceCenterHarness(t)
	proxy := func(protocol string) ServiceInput {
		return ServiceInput{Kind: storage.ServiceKindPort, EntryAgentID: "edge-a",
			Entry: storage.ServiceEntryPoint{Protocol: protocol, ListenPort: 1080, ListenMode: "proxy"}}
	}
	tcp := h.create(proxy("tcp"))
	h.create(proxy("udp"))
	_, err := h.svc.Delete(context.Background(), tcp.Service.ID)
	if !errors.Is(err, servicespec.ErrConflict) {
		t.Fatalf("delete of the TCP partner = %v", err)
	}
	if serviceIsDeleting(h.stored(tcp.Service.ID)) {
		t.Fatal("refused delete changed the service")
	}
}

func TestServiceCenterDeleteRecordsReusedSharedListener(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.addListener(storage.RelayListenerRow{ID: 9, AgentID: "home", Name: "shared", ListenPort: 9443, PublicPort: 9443, PublicHost: "203.0.113.9"})
	input := portInput("edge-a", "home", 2222, "192.168.1.5", 22)
	input.Routing = storage.ServiceRouting{}
	created := h.create(input)
	if created.Plan.Listener == nil || created.Plan.Listener.Action != ServiceListenerReuseShared {
		t.Fatalf("listener plan = %#v", created.Plan.Listener)
	}
	h.applyAll()
	deleted, err := h.svc.Delete(context.Background(), created.Service.ID)
	if err != nil {
		t.Fatal(err)
	}
	kinds := retainedKinds(deleted.Service.Deletion)
	if listener := kinds["relay_listener"]; listener.ID != "9" || !strings.Contains(listener.Reason, "shared") {
		t.Fatalf("shared listener not recorded: %#v", deleted.Service.Deletion.Retained)
	}
	// A port service has no certificate to keep.
	if _, ok := kinds["certificate"]; ok {
		t.Fatalf("port service lists a certificate: %#v", deleted.Service.Deletion.Retained)
	}
	if kinds["agent"].Reason == "" {
		t.Fatalf("nodes not listed: %#v", deleted.Service.Deletion.Retained)
	}
	if _, exists := h.listenerRow(9); !exists || len(h.relays.deletes) != 0 {
		t.Fatal("shared listener was deleted")
	}
	// The record survives a cleanup retry.
	retried, err := h.svc.Retry(context.Background(), created.Service.ID)
	if err != nil {
		t.Fatal(err)
	}
	if retainedKinds(retried.Service.Deletion)["relay_listener"].ID != "9" {
		t.Fatalf("retry dropped the shared listener record: %#v", retried.Service.Deletion.Retained)
	}

	plain := h.create(webInput("edge-a", "", "http://plain.example.com", "http://10.0.0.8:8096"))
	deleted, err = h.svc.Delete(context.Background(), plain.Service.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := retainedKinds(deleted.Service.Deletion)["certificate"]; ok {
		t.Fatalf("http service lists a certificate: %#v", deleted.Service.Deletion.Retained)
	}
}

func TestServiceCenterBatchDeleteRemovesUDPProxyPair(t *testing.T) {
	h := newServiceCenterHarness(t)
	proxy := func(protocol string) ServiceInput {
		return ServiceInput{Kind: storage.ServiceKindPort, EntryAgentID: "edge-a",
			Entry: storage.ServiceEntryPoint{Protocol: protocol, ListenPort: 1080, ListenMode: "proxy"}}
	}
	tcp := h.create(proxy("tcp"))
	udp := h.create(proxy("udp"))
	result, err := h.svc.Batch(context.Background(), ServiceBatchInput{Action: ServiceBatchDelete, IDs: []int{tcp.Service.ID, udp.Service.ID}})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range result.Items {
		if !item.OK {
			t.Fatalf("batch delete of the pair = %#v", result.Items)
		}
	}
	// Alone, the TCP member is still protected.
	h2 := newServiceCenterHarness(t)
	tcp2 := h2.create(proxy("tcp"))
	h2.create(proxy("udp"))
	alone, err := h2.svc.Batch(context.Background(), ServiceBatchInput{Action: ServiceBatchDelete, IDs: []int{tcp2.Service.ID}})
	if err != nil || alone.Items[0].OK {
		t.Fatalf("batch delete of one pair member = %#v err %v", alone.Items, err)
	}
}

// The UDP member is deleted first whatever the request order; when it fails
// the TCP member is refused, so a failed batch never leaves a UDP proxy
// without its TCP partner.
func TestServiceCenterBatchDeleteOfProxyPairKeepsPairWhenUDPFails(t *testing.T) {
	proxy := func(protocol string) ServiceInput {
		return ServiceInput{Kind: storage.ServiceKindPort, EntryAgentID: "edge-a",
			Entry: storage.ServiceEntryPoint{Protocol: protocol, ListenPort: 1080, ListenMode: "proxy"}}
	}
	h := newServiceCenterHarness(t)
	tcp := h.create(proxy("tcp"))
	udp := h.create(proxy("udp"))
	var order []int
	h.committer.failCommit = func(commit serviceCommit) error {
		request, _ := commit.Request.(map[string]any)
		id, _ := request["service_id"].(int)
		order = append(order, id)
		if id == udp.Service.ID {
			return errors.New("udp delete failed")
		}
		return nil
	}
	result, err := h.svc.Batch(context.Background(), ServiceBatchInput{Action: ServiceBatchDelete, IDs: []int{tcp.Service.ID, udp.Service.ID}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 2 || result.Items[0].ID != tcp.Service.ID || result.Items[1].ID != udp.Service.ID {
		t.Fatalf("items not reported in request order: %#v", result.Items)
	}
	if result.Items[0].OK || result.Items[1].OK {
		t.Fatalf("pair member deleted although the UDP member failed: %#v", result.Items)
	}
	if len(order) != 1 || order[0] != udp.Service.ID {
		t.Fatalf("delete commit order = %v, want the UDP member first and no TCP commit", order)
	}
	if serviceIsDeleting(h.stored(tcp.Service.ID)) || serviceIsDeleting(h.stored(udp.Service.ID)) {
		t.Fatal("a pair member was marked deleting")
	}

	// Once the UDP member can go, the TCP member follows in the same batch.
	h.committer.failCommit = nil
	result, err = h.svc.Batch(context.Background(), ServiceBatchInput{Action: ServiceBatchDelete, IDs: []int{tcp.Service.ID, udp.Service.ID}})
	if err != nil || !result.Items[0].OK || !result.Items[1].OK {
		t.Fatalf("batch delete of the pair = %#v err %v", result.Items, err)
	}
}

// An agent deletion that cascades the service row while the deletion cleans
// up its listeners wins: the end of the cleanup does not write the row back
// in deleting state.
func TestServiceCenterDeleteCleanupDoesNotResurrectCascadedRow(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "home", "https://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	h.relays.onDelete = func(string, int) { delete(h.store.services, id) }

	deleted, err := h.svc.Delete(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if _, found := h.store.services[id]; found {
		t.Fatalf("cascaded service row was written back: %#v", h.store.services[id].State.Deletion)
	}
	if deleted.Service.Status != ServiceStatusDeleted {
		t.Fatalf("delete of a cascaded row = %s (%s)", deleted.Service.Status, deleted.Service.StatusReason)
	}
	if _, err := h.svc.Get(context.Background(), id); !errors.Is(err, ErrServiceNotFound) {
		t.Fatalf("cascaded service = %v", err)
	}
}

// A writer that does not take the service lock (policy rewrite) changes the
// deleting row during the cleanup: its change is kept and the deletion state
// is carried over onto it.
func TestServiceCenterDeleteCleanupKeepsConcurrentChange(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "home", "https://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	listenerID := created.Plan.Listener.ListenerID
	h.relays.onDelete = func(string, int) {
		row := h.store.services[id]
		row.Name = "renamed concurrently"
		row.Revision++
		h.store.services[id] = row
	}

	deleted, err := h.svc.Delete(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	stored, found := h.store.services[id]
	if !found || stored.Name != "renamed concurrently" {
		t.Fatalf("concurrent change lost: found=%v name=%q", found, stored.Name)
	}
	if stored.State.Deletion == nil || len(stored.State.Deletion.DeletedListenerIDs) != 1 || stored.State.Deletion.DeletedListenerIDs[0] != listenerID {
		t.Fatalf("deletion state not carried over: %#v", stored.State.Deletion)
	}
	if deleted.Service.Status != ServiceStatusDeleting {
		t.Fatalf("delete view = %s", deleted.Service.Status)
	}
}

// Observation writes are guarded: a stale expected row writes nothing and
// returns the stored row, or gone when the row was deleted.
func TestServiceCenterObservedStateWriteIsGuarded(t *testing.T) {
	h := newServiceCenterHarness(t)
	created := h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	h.applyAll()
	id := created.Service.ID
	ctx := context.Background()
	facts, err := h.svc.loadFacts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	read := h.store.services[id]
	changed := cloneService(read)
	changed.Name = "changed by another writer"
	changed.Revision++
	h.store.services[id] = changed

	next := cloneService(read)
	next.State.LastError = "observed"
	saved, written, gone, err := h.svc.saveObservedState(ctx, facts, next, read)
	if err != nil || written || gone || saved.Name != "changed by another writer" {
		t.Fatalf("stale observed write = written %v gone %v name %q err %v", written, gone, saved.Name, err)
	}
	if h.store.services[id].State.LastError == "observed" {
		t.Fatal("stale observed write was stored")
	}

	delete(h.store.services, id)
	_, written, gone, err = h.svc.saveObservedState(ctx, facts, next, changed)
	if err != nil || written || !gone {
		t.Fatalf("observed write of a deleted row = written %v gone %v err %v", written, gone, err)
	}
	if _, found := h.store.services[id]; found {
		t.Fatal("deleted row was written back by an observation")
	}
	if _, ok := facts.service(id); ok {
		t.Fatal("deleted row kept in the facts")
	}
}
