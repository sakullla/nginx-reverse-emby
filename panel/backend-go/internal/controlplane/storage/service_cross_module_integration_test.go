//go:build !fast && !integration

// Cross-module references after the service center migration (R15), full
// tier: plugin policy bindings, resource ownership, storage readers, traffic
// cascade and node deletion all key on services.
package storage_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Deleting a node finishes cutovers on the surviving side, deletes the
// services entered only on the node together with their traffic history,
// and leaves other services alone.
func TestDeleteAgentFinishesCutoversAndCascadesServiceTraffic(t *testing.T) {
	ctx := context.Background()
	store := newMigrationStore(t, t.TempDir())
	for _, id := range []string{"edge-old", "edge-new"} {
		if err := store.SaveAgent(ctx, storage.AgentRow{ID: id, Name: id, AgentToken: id + "-token"}); err != nil {
			t.Fatal(err)
		}
	}
	web := func(id int, agentID, frontend string) storage.Service {
		return storage.Service{ID: id, Name: "svc-" + strconv.Itoa(id), Kind: storage.ServiceKindWeb, EntryAgentID: agentID, Enabled: true,
			Entry: storage.ServiceEntryPoint{FrontendURL: frontend}, Backends: []storage.ServiceBackend{{URL: "http://10.0.0.1:80"}},
			Routing: storage.ServiceRouting{PathMode: storage.ServicePathDirect}, UpdatedAt: "2026-12-17T00:00:00Z"}
	}
	// 1: moving away from edge-old (previous entry on edge-old).
	movedAway := web(1, "edge-new", "http://away.example.com")
	previous := web(0, "edge-old", "http://away.example.com")
	movedAway.State.Cutover = &storage.ServiceCutover{Mode: "parallel", Previous: &storage.ServiceCutoverEntry{EntryToken: "prev-1", Revision: 3, Config: previous}}
	// 2: moving onto edge-old (new entry on edge-old, previous on edge-new).
	movedOnto := web(2, "edge-old", "http://onto.example.com")
	movedOnto.Backends = []storage.ServiceBackend{{URL: "http://10.0.0.2:80"}}
	restoredConfig := web(0, "edge-new", "http://onto.example.com")
	movedOnto.State.Cutover = &storage.ServiceCutover{Mode: "replace", Previous: &storage.ServiceCutoverEntry{EntryToken: "prev-2", Revision: 5, Config: restoredConfig}}
	// 3: only on edge-old; 4: unrelated.
	only := web(3, "edge-old", "http://only.example.com")
	other := web(4, "edge-new", "http://other.example.com")
	if err := store.SaveServices(ctx, []storage.Service{movedAway, movedOnto, only, other}); err != nil {
		t.Fatal(err)
	}
	removed, _, err := store.GetService(ctx, only.ID)
	if err != nil {
		t.Fatal(err)
	}
	bucket := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	for _, delta := range []storage.TrafficDelta{
		{AgentID: "edge-new", ScopeType: storage.ServiceTrafficScopeType, ScopeID: "3", BucketStart: bucket, RXBytes: 10}, // history from an earlier entry node
		{AgentID: "edge-new", ScopeType: storage.ServiceTrafficScopeType, ScopeID: "4", BucketStart: bucket, RXBytes: 20},
	} {
		if err := store.IncrementTrafficBuckets(ctx, delta); err != nil {
			t.Fatal(err)
		}
	}

	if _, _, err := store.DeleteAgentWithAssociations(ctx, "edge-old"); err != nil {
		t.Fatal(err)
	}

	services, err := store.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	byID := map[int]storage.Service{}
	for _, service := range services {
		byID[service.ID] = service
	}
	if service, ok := byID[1]; !ok || service.State.Cutover != nil || service.EntryAgentID != "edge-new" {
		t.Fatalf("cutover away from the deleted node = %+v (present %v)", service, ok)
	}
	if service, ok := byID[2]; !ok || service.State.Cutover != nil || service.EntryAgentID != "edge-new" || service.Backends[0].URL != "http://10.0.0.1:80" || service.Revision != 5 {
		t.Fatalf("cutover onto the deleted node = %+v (present %v), want the previous entry restored", service, ok)
	}
	if _, ok := byID[3]; ok {
		t.Fatal("service entered only on the deleted node survived")
	}
	if _, ok := byID[4]; !ok {
		t.Fatal("unrelated service was deleted")
	}
	if history, err := store.ServiceHistory(ctx, removed); err != nil || len(history) != 0 {
		t.Fatalf("removed service history retained: %v %+v", err, history)
	}
	for id, want := range map[int]int{1: 2, 2: 2, 4: 1} {
		if err := store.CheckServiceRecovery(ctx, byID[id]); err != nil {
			t.Fatalf("service %d lost recovery data: %v", id, err)
		}
		if history, err := store.ServiceHistory(ctx, byID[id]); err != nil || len(history) != want {
			t.Fatalf("unexpected service %d history: %v %+v", id, err, history)
		}
	}
	rows, err := store.ListTrafficBreakdown(ctx, storage.TrafficTrendQuery{AgentID: "edge-new", ScopeType: storage.ServiceTrafficScopeType, Granularity: "hour",
		From: bucket.Add(-time.Hour), To: bucket.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	scopes := map[string]uint64{}
	for _, row := range rows {
		scopes[row.ScopeID] += row.RXBytes
	}
	if scopes["3"] != 0 || scopes["4"] != 20 {
		t.Fatalf("service traffic after node deletion = %v, want only service 4", scopes)
	}
}
