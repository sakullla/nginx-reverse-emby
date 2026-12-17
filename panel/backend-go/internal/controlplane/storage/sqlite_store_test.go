//go:build !fast && !integration

package storage

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func newSnapshotServicesTestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	store, err := newStorageTestSQLiteStore(t, t.TempDir(), "local", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.EnsureServicesSchema(context.Background()); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestAgentSnapshotProjectsServicesAsV2Entries(t *testing.T) {
	ctx := context.Background()
	store := newSnapshotServicesTestStore(t)
	if err := store.SaveAgent(ctx, AgentRow{ID: "edge-a", Name: "edge-a", CapabilitiesJSON: `["service_snapshot_v2"]`}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveEgressProfiles(ctx, []EgressProfileRow{{ID: 4, Name: "out", Type: "direct", Enabled: true}}); err != nil {
		t.Fatal(err)
	}
	egress := 4
	web := Service{
		ID: 21, Kind: ServiceKindWeb, Name: "media", EntryAgentID: "edge-a", Enabled: true,
		Entry:    ServiceEntryPoint{FrontendURL: "http://media.example.com"},
		Backends: []ServiceBackend{{URL: "http://10.0.0.2:8096"}},
		Routing:  ServiceRouting{PathMode: ServicePathDirect, RelayObfs: true},
		Options:  ServiceOptions{PassProxyHeaders: true}, EgressProfileID: &egress, Revision: 5,
	}
	port := Service{
		ID: 22, Kind: ServiceKindPort, Name: "ssh", EntryAgentID: "edge-a", Enabled: true,
		Entry:    ServiceEntryPoint{Protocol: "tcp", ListenHost: "0.0.0.0", ListenPort: 2222, ListenMode: "tcp"},
		Backends: []ServiceBackend{{Host: "10.0.0.3", Port: 22}},
		Routing:  ServiceRouting{PathMode: ServicePathDirect}, Revision: 6,
	}
	disabled := port
	disabled.ID, disabled.Name, disabled.Enabled = 23, "off", false
	disabled.Entry.ListenPort = 2223
	if err := store.SaveServices(ctx, []Service{web, port, disabled}); err != nil {
		t.Fatal(err)
	}

	snapshot, err := store.LoadAgentSnapshot(ctx, "edge-a", AgentSnapshotInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Rules) != 1 || snapshot.Rules[0].ID != 21 || snapshot.Rules[0].FrontendURL != "http://media.example.com" ||
		snapshot.Rules[0].EgressProfileID == nil || *snapshot.Rules[0].EgressProfileID != 4 || !snapshot.Rules[0].RelayObfs ||
		!snapshot.Rules[0].PassProxyHeaders {
		t.Fatalf("http projection = %+v", snapshot.Rules)
	}
	if len(snapshot.L4Rules) != 1 || snapshot.L4Rules[0].ID != 22 || snapshot.L4Rules[0].ListenPort != 2222 {
		t.Fatalf("l4 projection = %+v", snapshot.L4Rules)
	}
	if snapshot.Revision < 6 {
		t.Fatalf("snapshot revision %d does not cover service revisions", snapshot.Revision)
	}
	payload, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), `"schema_version":2`) || strings.Contains(string(payload), `"rules":`) {
		t.Fatalf("agent snapshot wire is not v2: %s", payload)
	}

	// Entry policies and plugin consumers resolve entries through the
	// rule-era lookups, which fall back to the compiled services.
	row, found, err := store.GetHTTPRule(ctx, "edge-a", 21)
	if err != nil || !found || row.EntryToken == "" || row.FrontendURL != "http://media.example.com" {
		t.Fatalf("GetHTTPRule(service) = %+v found=%v err=%v", row, found, err)
	}
	l4Row, found, err := store.GetL4Rule(ctx, "edge-a", 22)
	if err != nil || !found || l4Row.EntryToken == "" {
		t.Fatalf("GetL4Rule(service) = %+v found=%v err=%v", l4Row, found, err)
	}
	if _, found, err := store.GetHTTPRule(ctx, "edge-b", 21); err != nil || found {
		t.Fatalf("GetHTTPRule on another agent found=%v err=%v", found, err)
	}
}

func TestAgentSnapshotServiceSupersedesLegacyRuleSlot(t *testing.T) {
	ctx := context.Background()
	store := newSnapshotServicesTestStore(t)
	if err := store.SeedHTTPRuleServices(ctx, "local", []HTTPRuleRow{
		{ID: 31, FrontendURL: "http://legacy.example.com", BackendsJSON: `[{"url":"http://10.0.0.9"}]`, Enabled: true},
		{ID: 32, FrontendURL: "http://unmigrated.example.com", BackendsJSON: `[{"url":"http://10.0.0.8"}]`, Enabled: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveService(ctx, Service{
		ID: 31, Kind: ServiceKindWeb, EntryAgentID: "local", Enabled: true,
		Entry:    ServiceEntryPoint{FrontendURL: "http://service.example.com"},
		Backends: []ServiceBackend{{URL: "http://10.0.0.7"}},
		Routing:  ServiceRouting{PathMode: ServicePathDirect},
	}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := store.LoadLocalSnapshot(ctx, "local")
	if err != nil {
		t.Fatal(err)
	}
	frontends := map[int]string{}
	for _, rule := range snapshot.Rules {
		frontends[rule.ID] = rule.FrontendURL
	}
	if len(snapshot.Rules) != 2 || frontends[31] != "http://service.example.com" || frontends[32] != "http://unmigrated.example.com" {
		t.Fatalf("runtime rules = %+v", snapshot.Rules)
	}
}

func TestSaveRelayListenersPreservesServiceOwnership(t *testing.T) {
	ctx := context.Background()
	store := newSnapshotServicesTestStore(t)
	listeners := []RelayListenerRow{
		{ID: 7, Name: "managed", ListenHost: "0.0.0.0", ListenPort: 7001, Enabled: true},
		{ID: 8, Name: "shared", ListenHost: "0.0.0.0", ListenPort: 7002, Enabled: true},
	}
	if err := store.SaveRelayListeners(ctx, "edge-b", listeners); err != nil {
		t.Fatal(err)
	}
	if err := store.SetRelayListenerManagedBy(ctx, 7, 41); err != nil {
		t.Fatal(err)
	}
	// Rewriting the agent's listeners (for example renaming one) without an
	// explicit owner keeps the service ownership.
	listeners[0].Name = "managed-renamed"
	if err := store.SaveRelayListeners(ctx, "edge-b", listeners); err != nil {
		t.Fatal(err)
	}
	owned, err := store.ListServiceManagedRelayListeners(ctx, 41)
	if err != nil || len(owned) != 1 || owned[0].ID != 7 || owned[0].Name != "managed-renamed" {
		t.Fatalf("owned listeners = %+v err=%v", owned, err)
	}
	// An explicit owner in the rewrite wins.
	other := 42
	listeners[0].ManagedByServiceID = &other
	if err := store.SaveRelayListeners(ctx, "edge-b", listeners); err != nil {
		t.Fatal(err)
	}
	if owned, err := store.ListServiceManagedRelayListeners(ctx, 42); err != nil || len(owned) != 1 {
		t.Fatalf("explicit owner = %+v err=%v", owned, err)
	}
	// A listener dropped from the rewrite loses its row and its ownership.
	if err := store.SaveRelayListeners(ctx, "edge-b", listeners[1:]); err != nil {
		t.Fatal(err)
	}
	if owned, err := store.ListServiceManagedRelayListeners(ctx, 42); err != nil || len(owned) != 0 {
		t.Fatalf("dropped listener still owned = %+v err=%v", owned, err)
	}
}

func TestAgentSnapshotIncludesServiceManagedListenerForEntryAgent(t *testing.T) {
	ctx := context.Background()
	store := newSnapshotServicesTestStore(t)
	for _, agent := range []string{"edge-a", "edge-b"} {
		if err := store.SaveAgent(ctx, AgentRow{ID: agent, Name: agent, CapabilitiesJSON: `["service_snapshot_v2"]`}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.SaveRelayListeners(ctx, "edge-b", []RelayListenerRow{{
		ID: 9, Name: "service-51", ListenHost: "0.0.0.0", ListenPort: 7009, PublicHost: "edge-b.example.com", Enabled: true,
	}}); err != nil {
		t.Fatal(err)
	}
	// The listener is announced to the entry agent before the service path
	// references it (a planned probe), mirroring rule-era access services.
	if err := store.SaveService(ctx, Service{
		ID: 51, Kind: ServiceKindWeb, EntryAgentID: "edge-a", ServiceAgentID: "edge-b", Enabled: true,
		Entry:    ServiceEntryPoint{FrontendURL: "http://app.example.com"},
		Backends: []ServiceBackend{{URL: "http://127.0.0.1:8080"}},
		Routing:  ServiceRouting{PathMode: ServicePathDirect},
		State: ServiceState{Probes: []ServiceProbe{{
			AgentID: "edge-a", Target: "edge-b", Status: "pending", RelayListenerID: 9, HasListener: true, Purpose: "listener",
		}}},
	}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := store.LoadAgentSnapshot(ctx, "edge-a", AgentSnapshotInput{})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.RelayListeners) != 1 || snapshot.RelayListeners[0].ID != 9 {
		t.Fatalf("entry agent relay listeners = %+v", snapshot.RelayListeners)
	}
}
