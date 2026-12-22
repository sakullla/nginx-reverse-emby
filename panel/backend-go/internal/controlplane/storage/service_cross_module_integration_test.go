//go:build !fast && !integration

// Cross-module references after the service center migration (R15), full
// tier: plugin policy bindings, resource ownership, storage readers, traffic
// cascade and node deletion all key on services.
package storage_test

import (
	"context"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy/legacytest"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Plugin policy attachments and per-entry overrides made before the
// migration keep applying: the entry keeps its ID, node, kind and token, the
// override row is untouched, and the ownership binding keeps resolving.
func TestServiceCenterMigrationKeepsPluginPolicyBindings(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	data := seedLegacyDataset(t, store)
	db := storage.RawDBForTest(store)
	var rule storage.HTTPRuleRow
	for _, row := range data.HTTPRules {
		if row.ID == legacytest.HTTPSFull {
			rule = row
		}
	}
	override := storage.PluginPolicyEntryModeRow{
		InstanceID: "waf-instance", NodeID: rule.AgentID, Kind: "http", EntryID: strconv.Itoa(rule.ID),
		EntryToken: rule.EntryToken, Mode: "observe", OverlayJSON: `{"mode":"deny"}`,
	}
	if err := db.Create(&override).Error; err != nil {
		t.Fatal(err)
	}
	binding := storage.ResourceBindingRow{ID: "res-b5-http", ResourceKind: "http_rule", ResourceID: rule.AgentID + ":" + strconv.Itoa(rule.ID),
		ResourceGroupID: "team-a", ParentResourceKind: "agent", ParentResourceID: rule.AgentID, UpdatedAt: time.Now().UTC()}
	if err := db.Create(&binding).Error; err != nil {
		t.Fatal(err)
	}

	if _, err := store.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(root, "backups"))); err != nil {
		t.Fatal(err)
	}

	entries, err := store.ListHTTPRules(ctx, rule.AgentID)
	if err != nil {
		t.Fatal(err)
	}
	var entry storage.HTTPRuleRow
	for _, row := range entries {
		if row.ID == rule.ID {
			entry = row
		}
	}
	if entry.ID != rule.ID || entry.EntryToken != rule.EntryToken {
		t.Fatalf("migrated entry identity = id %d token %q, want %d %q", entry.ID, entry.EntryToken, rule.ID, rule.EntryToken)
	}
	assertSameJSON(t, "policy_ref", storage.SnapshotHTTPRules([]storage.HTTPRuleRow{rule})[0].PolicyRef, storage.SnapshotHTTPRules([]storage.HTTPRuleRow{entry})[0].PolicyRef)
	var stored storage.PluginPolicyEntryModeRow
	if err := db.Where("instance_id = ? AND node_id = ? AND kind = ? AND entry_id = ?", override.InstanceID, override.NodeID, override.Kind, override.EntryID).First(&stored).Error; err != nil {
		t.Fatalf("policy override lost: %v", err)
	}
	if stored.EntryToken != entry.EntryToken || stored.OverlayJSON != override.OverlayJSON || stored.Mode != override.Mode {
		t.Fatalf("policy override = %+v, entry token %q", stored, entry.EntryToken)
	}
	if exists, err := store.ResourceExists(ctx, "http_rule", binding.ResourceID); err != nil || !exists {
		t.Fatalf("service entry resource exists=%v err=%v", exists, err)
	}
	if group, err := store.ResolveResourceGroupID(ctx, "http_rule", binding.ResourceID); err != nil || group != "team-a" {
		t.Fatalf("service entry ownership group = %q err=%v", group, err)
	}
}

// After the marker the services table is the only source: rule-era rows
// that survive (an interrupted drop, an old build writing) are not live
// entries for storage readers, and the resource catalog names entries by
// their service.
func TestStorageReadersIgnoreLegacyRowsAfterMarker(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	store := newMigrationStore(t, root)
	seedLegacyDataset(t, store)
	if _, err := store.MigrateServiceCenter(ctx, migrationOptions(filepath.Join(root, "backups"))); err != nil {
		t.Fatal(err)
	}
	db := storage.RawDBForTest(store)
	if err := db.AutoMigrate(&storage.HTTPRuleRow{}); err != nil {
		t.Fatal(err)
	}
	stale := storage.HTTPRuleRow{ID: 900, AgentID: legacytest.AgentEdgeA, EntryToken: "token-900", FrontendURL: "http://stale.example.com", Enabled: true,
		BackendsJSON: `[{"url":"http://10.0.0.9:80"}]`}
	if err := db.Create(&stale).Error; err != nil {
		t.Fatal(err)
	}
	if exists, err := store.ResourceExists(ctx, "http_rule", legacytest.AgentEdgeA+":900"); err != nil || exists {
		t.Fatalf("stale legacy row is a live entry exists=%v err=%v", exists, err)
	}
	items, err := store.ListResourceCatalog(ctx, "http_rule", "")
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for _, item := range items {
		names[item.ID] = item.Name
	}
	if _, listed := names[legacytest.AgentEdgeA+":900"]; listed {
		t.Fatalf("catalog lists the stale legacy row: %v", names)
	}
	if name := names[legacytest.AgentEdgeA+":"+strconv.Itoa(legacytest.HTTPAccessRelay)]; name != "Jellyfin" {
		t.Fatalf("catalog name of the merged access service entry = %q, want the service name", name)
	}
}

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
