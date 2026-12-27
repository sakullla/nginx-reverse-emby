//go:build !fast && !integration

package storage

import (
	"reflect"
	"testing"
)

func TestDownloadRelayHeartbeatLifecycle(t *testing.T) {
	ctx := t.Context()
	store := newSnapshotServicesTestStore(t)
	agent := AgentRow{ID: "edge", Name: "Edge", DesiredRevision: 9}
	owner := AgentRow{ID: "bridge", Name: "Bridge"}
	for _, row := range []AgentRow{agent, owner} {
		if err := store.SaveAgent(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	listener := RelayListenerRow{
		ID: 4, Name: "accelerator", ListenHost: "0.0.0.0", ListenPort: 9443,
		PublicHost: "bridge.example", PublicPort: 443, TransportMode: "quic", Enabled: true,
	}
	save := func(rows ...RelayListenerRow) {
		t.Helper()
		if err := store.SaveRelayListeners(ctx, owner.ID, rows); err != nil {
			t.Fatal(err)
		}
	}
	load := func(want bool) Snapshot {
		t.Helper()
		result, err := store.LoadAgentHeartbeatSnapshot(ctx, agent.ID, nil)
		if err != nil || (result.DownloadRelay != nil) != want {
			t.Fatalf("heartbeat relay = %+v, want present=%v, err=%v", result.DownloadRelay, want, err)
		}
		if l := result.DownloadRelay; l != nil && (l.ID != 4 || l.AgentID != owner.ID || l.PublicHost != listener.PublicHost || l.TransportMode != "quic") {
			t.Fatalf("wrong route: %+v", l)
		}
		return result.Snapshot
	}
	save(listener)
	direct := load(false)
	agent.DownloadRelayListenerID = listener.ID
	if err := store.SaveAgent(ctx, agent); err != nil {
		t.Fatal(err)
	}
	if relayed := load(true); !reflect.DeepEqual(relayed, direct) {
		t.Fatal("download selection changed the immutable runtime snapshot")
	}
	fenced, err := store.LoadAgentHeartbeatSnapshot(WithEmergencyPKIRelayAvailability(ctx, false), agent.ID, nil)
	if err != nil || fenced.DownloadRelay != nil {
		t.Fatalf("fenced relay = %+v, err=%v", fenced.DownloadRelay, err)
	}
	listener.Enabled = false
	save(listener)
	load(false)
	listener.Enabled = true
	listener.PublicHost = "changed.example"
	save(listener)
	load(true)
	if err := store.SetRelayListenerManagedBy(ctx, listener.ID, 88); err != nil {
		t.Fatal(err)
	}
	load(false)
	save()
	save(listener)
	load(false)
	if err := store.SaveAgent(ctx, agent); err != nil {
		t.Fatal(err)
	}
	load(true)
	if err := store.DeleteAgent(ctx, owner.ID); err != nil {
		t.Fatal(err)
	}
	got, ok, err := store.GetAgent(ctx, agent.ID)
	if err != nil || !ok || got.DownloadRelayListenerID != 0 || got.DesiredRevision != 9 {
		t.Fatalf("deleting the owner left stale routing: id=%d desired=%d err=%v", got.DownloadRelayListenerID, got.DesiredRevision, err)
	}
}

func TestDownloadRelayLegacyAgentsDefaultToDirect(t *testing.T) {
	ctx := t.Context()
	store := newStorageMigrationTestStore(t, "local")
	if err := store.SaveAgent(ctx, AgentRow{ID: "edge", Name: "Keep me", DesiredRevision: 11}); err != nil {
		t.Fatal(err)
	}
	if err := store.db.Exec("ALTER TABLE agents DROP COLUMN download_relay_listener_id").Error; err != nil {
		t.Fatal(err)
	}
	if err := BootstrapSchema(ctx, store.db, SchemaOptionsForDriver("sqlite", true)); err != nil {
		t.Fatal(err)
	}
	row, found, err := store.GetAgent(ctx, "edge")
	if err != nil || !found || row.DownloadRelayListenerID != 0 || row.DesiredRevision != 11 || row.Name != "Keep me" {
		t.Fatalf("migration changed agent: found=%t revision=%d relay=%d err=%v", found, row.DesiredRevision, row.DownloadRelayListenerID, err)
	}
}
