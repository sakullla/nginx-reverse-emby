//go:build !fast

package storage

import (
	"context"
	"testing"
	"time"
)

// remapServiceCenterEntryOwnership moves the binding and quota keys of a
// reassigned rule to its new ID, unless another service entry still runs
// under the old key or the new key is already owned.
func TestRemapServiceCenterEntryOwnership(t *testing.T) {
	store := newStorageMigrationTestStore(t, "local")
	ctx := context.Background()
	if err := store.EnsureServicesSchema(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveService(ctx, Service{
		ID: 5, Name: "running", Kind: ServiceKindWeb, EntryAgentID: "edge", Enabled: true,
		Entry:     ServiceEntryPoint{FrontendURL: "http://running.example.com"},
		Backends:  []ServiceBackend{{URL: "http://127.0.0.1:8096"}},
		Routing:   ServiceRouting{PathMode: ServicePathDirect},
		UpdatedAt: "2026-12-17T00:00:00Z",
	}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	bindings := []ResourceBindingRow{
		{ID: "moved", ResourceKind: "http_rule", ResourceID: "edge:7", ResourceGroupID: "g1", UpdatedAt: now},
		{ID: "running", ResourceKind: "http_rule", ResourceID: "edge:5", ResourceGroupID: "g1", UpdatedAt: now},
		{ID: "occupied-from", ResourceKind: "l4_rule", ResourceID: "edge:8", ResourceGroupID: "g1", UpdatedAt: now},
		{ID: "occupied-to", ResourceKind: "l4_rule", ResourceID: "edge:42", ResourceGroupID: "g2", UpdatedAt: now},
		{ID: "listener", ResourceKind: "relay_listener", ResourceID: "edge:9", ResourceGroupID: "g1", UpdatedAt: now},
	}
	if err := store.db.Create(&bindings).Error; err != nil {
		t.Fatal(err)
	}
	allocations := []QuotaAllocationRow{
		{ID: "moved", ResourceKind: "http_rule", ResourceID: "edge:7", Metric: "rule_count", SubjectKind: "user", SubjectID: "u", ResourceGroupID: "g1", Amount: 1, CreatedAt: now},
		{ID: "running", ResourceKind: "http_rule", ResourceID: "edge:5", Metric: "rule_count", SubjectKind: "user", SubjectID: "u", ResourceGroupID: "g1", Amount: 1, CreatedAt: now},
		{ID: "occupied-from", ResourceKind: "l4_rule", ResourceID: "edge:8", Metric: "rule_count", SubjectKind: "user", SubjectID: "u", ResourceGroupID: "g1", Amount: 1, CreatedAt: now},
		{ID: "occupied-to", ResourceKind: "l4_rule", ResourceID: "edge:42", Metric: "rule_count", SubjectKind: "user", SubjectID: "u", ResourceGroupID: "g2", Amount: 1, CreatedAt: now},
	}
	if err := store.db.Create(&allocations).Error; err != nil {
		t.Fatal(err)
	}

	err := remapServiceCenterEntryOwnership(store.db, []ServiceMigrationReassigned{
		{SourceKind: "http_rule", SourceAgentID: "edge", SourceID: 7, ServiceID: 40},
		{SourceKind: "http_rule", SourceAgentID: "edge", SourceID: 5, ServiceID: 41},
		{SourceKind: "l4_rule", SourceAgentID: "edge", SourceID: 8, ServiceID: 42},
		{SourceKind: "relay_listener", SourceAgentID: "edge", SourceID: 9, ServiceID: 43},
		{SourceKind: "http_rule", SourceAgentID: "", SourceID: 7, ServiceID: 44},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]string{
		"moved":         "http_rule/edge:40",
		"running":       "http_rule/edge:5",
		"occupied-from": "l4_rule/edge:8",
		"occupied-to":   "l4_rule/edge:42",
		"listener":      "relay_listener/edge:9",
	}
	var gotBindings []ResourceBindingRow
	if err := store.db.Find(&gotBindings).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range gotBindings {
		if got := row.ResourceKind + "/" + row.ResourceID; got != want[row.ID] {
			t.Fatalf("binding %s = %s, want %s", row.ID, got, want[row.ID])
		}
	}
	var gotAllocations []QuotaAllocationRow
	if err := store.db.Find(&gotAllocations).Error; err != nil {
		t.Fatal(err)
	}
	if len(gotAllocations) != len(allocations) {
		t.Fatalf("allocations = %+v", gotAllocations)
	}
	for _, row := range gotAllocations {
		if got := row.ResourceKind + "/" + row.ResourceID; got != want[row.ID] {
			t.Fatalf("allocation %s = %s, want %s", row.ID, got, want[row.ID])
		}
	}

	// Nothing to move is a no-op.
	if err := remapServiceCenterEntryOwnership(store.db, nil); err != nil {
		t.Fatal(err)
	}
}
