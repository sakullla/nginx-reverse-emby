//go:build !fast && !integration

package storage

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
)

func newServicesTestStore(t *testing.T) *SQLiteStore {
	t.Helper()
	store, err := newStorageTestSQLiteStore(t, t.TempDir(), "local", false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}

func TestServicesStoreRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := newServicesTestStore(t)

	// Until the services table is migrated (B2 adds it to BootstrapSchema)
	// reads are empty instead of failing.
	if services, err := store.ListServices(ctx); err != nil || len(services) != 0 {
		t.Fatalf("pre-schema list = %+v err=%v", services, err)
	}
	if err := store.EnsureServicesSchema(ctx); err != nil {
		t.Fatal(err)
	}
	if !store.db.Migrator().HasColumn(&ServiceRow{}, "state") || !store.db.Migrator().HasColumn(&RelayListenerRow{}, "managed_by_service_id") {
		t.Fatalf("services schema columns are missing")
	}

	egress := 3
	accessLog := false
	web := Service{
		ID: 12, Kind: ServiceKindWeb, Name: "Media", EntryAgentID: "edge-a", ServiceAgentID: "edge-b", Enabled: false,
		Tags:     []string{"media"},
		Entry:    ServiceEntryPoint{FrontendURL: "https://media.example.com", RedirectHTTPToHTTPS: true, RedirectHTTPStatus: 308},
		Backends: []ServiceBackend{{URL: "http://10.0.0.2:8096"}},
		Routing:  ServiceRouting{PathMode: ServicePathRelay, ManagedListenerID: 7, RelayListenPort: 7443, RelayPublicHost: "b.example.net"},
		Options: ServiceOptions{
			ProxyRedirect: true, PassProxyHeaders: true, Timeouts: &HTTPTimeouts{DialMs: 100},
			LegacyUnmapped: map[string]json.RawMessage{"backend_url": json.RawMessage(`"http://old"`)},
		},
		PolicyRef:        &PolicyRef{ID: "waf", Overlay: json.RawMessage(`{"a":1}`)},
		EgressProfileID:  &egress,
		AccessLogEnabled: &accessLog,
		EntryToken:       "token-12",
		Revision:         5,
		State: ServiceState{
			PathSummary: "edge-a → edge-b",
			Probes:      []ServiceProbe{{AgentID: "edge-b", Target: "http://10.0.0.2:8096", Mode: "http", Status: "reachable"}},
			ClientCheck: &ServiceClientCheck{Confirmed: true},
			Cutover: &ServiceCutover{Mode: ServiceCutoverParallel, Previous: &ServiceCutoverEntry{
				EntryID: 11, EntryToken: "token-11", Config: Service{Kind: ServiceKindWeb, EntryAgentID: "edge-c"},
			}},
		},
		CreatedAt: "2026-12-17T00:00:00Z", UpdatedAt: "2026-12-17T00:00:01Z",
	}
	port := Service{
		ID: 13, Kind: ServiceKindPort, Name: "SSH", EntryAgentID: "edge-a", Enabled: true,
		Entry:    ServiceEntryPoint{Protocol: "tcp", ListenHost: "0.0.0.0", ListenPort: 2222, ListenMode: "proxy", ProxyEntryAuth: &L4ProxyEntryAuth{Enabled: true, Username: "u", Password: "p"}},
		Backends: []ServiceBackend{},
		Options:  ServiceOptions{Tuning: &L4Tuning{ProxyProtocol: L4ProxyProtocolTuning{Decode: true}}},
	}
	if err := store.SaveServices(ctx, []Service{port, web}); err != nil {
		t.Fatal(err)
	}

	listed, err := store.ListServices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].ID != 12 || listed[1].ID != 13 {
		t.Fatalf("listed = %+v", listed)
	}
	if listed[0].ConfigVersion == "" {
		t.Fatal("stored service lacks a version")
	}
	web.ConfigVersion = listed[0].ConfigVersion
	if !reflect.DeepEqual(listed[0], web) {
		t.Fatalf("web round trip\n got %+v\nwant %+v", listed[0], web)
	}
	if listed[1].EntryToken == "" || listed[1].Entry.ProxyEntryAuth.Password != "p" || listed[1].Options.Tuning == nil || len(listed[1].Tags) != 0 {
		t.Fatalf("port round trip = %+v", listed[1])
	}
	generatedToken := listed[1].EntryToken

	// An update without a token keeps the stored token.
	port.Name = "SSH renamed"
	if err := store.SaveService(ctx, port); err != nil {
		t.Fatal(err)
	}
	got, found, err := store.GetService(ctx, 13)
	if err != nil || !found || got.Name != "SSH renamed" || got.EntryToken != generatedToken {
		t.Fatalf("get after update = %+v found=%v err=%v", got, found, err)
	}

	forAgent, err := store.ListServicesForAgent(ctx, "edge-c")
	if err != nil || len(forAgent) != 1 || forAgent[0].ID != 12 {
		t.Fatalf("services for previous cutover agent = %+v err=%v", forAgent, err)
	}

	if err := store.SaveServices(ctx, []Service{port, port}); err == nil {
		t.Fatalf("duplicate IDs in one save must fail")
	}
	if err := store.SaveService(ctx, Service{Kind: ServiceKindWeb}); err == nil {
		t.Fatalf("service without ID must fail")
	}

	if err := store.DeleteService(ctx, 13); err != nil {
		t.Fatal(err)
	}
	if _, found, err := store.GetService(ctx, 13); err != nil || found {
		t.Fatalf("deleted service found=%v err=%v", found, err)
	}
}

func TestRelayListenerServiceOwnership(t *testing.T) {
	ctx := context.Background()
	store := newServicesTestStore(t)
	if err := store.EnsureServicesSchema(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveRelayListeners(ctx, "edge-b", []RelayListenerRow{
		{ID: 7, AgentID: "edge-b", Name: "service-12", ListenPort: 7443, Enabled: true},
		{ID: 8, AgentID: "edge-b", Name: "shared", ListenPort: 7444, Enabled: true},
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.SetRelayListenerManagedBy(ctx, 7, 12); err != nil {
		t.Fatal(err)
	}
	owned, err := store.ListServiceManagedRelayListeners(ctx, 12)
	if err != nil || len(owned) != 1 || owned[0].ID != 7 || owned[0].ManagedByServiceID == nil || *owned[0].ManagedByServiceID != 12 {
		t.Fatalf("owned = %+v err=%v", owned, err)
	}
	rows, err := store.ListRelayListeners(ctx, "edge-b")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.ID == 8 && row.ManagedByServiceID != nil {
			t.Fatalf("shared listener must stay unmanaged: %+v", row)
		}
	}
	if err := store.SetRelayListenerManagedBy(ctx, 7, 0); err != nil {
		t.Fatal(err)
	}
	if owned, err := store.ListServiceManagedRelayListeners(ctx, 12); err != nil || len(owned) != 0 {
		t.Fatalf("released = %+v err=%v", owned, err)
	}
}
