//go:build !integration

package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

type downloadHeartbeatStore struct {
	*heartbeatPKIRevisionStore
	route *storage.RelayListener
}

func (s *downloadHeartbeatStore) LoadAgentHeartbeatSnapshot(context.Context, string, storage.AgentHeartbeatSnapshotOverlay) (storage.AgentHeartbeatSnapshot, error) {
	return storage.AgentHeartbeatSnapshot{
		Snapshot: s.snapshot, DownloadRelay: s.route,
		Metadata: storage.AgentSnapshotMetadata{CurrentRevision: 11, LastApplyStatus: "success"},
	}, nil
}

func TestDownloadRelayHeartbeatUsesOwnerIdentityOutsideRevision(t *testing.T) {
	store := &downloadHeartbeatStore{
		heartbeatPKIRevisionStore: &heartbeatPKIRevisionStore{
			row:      storage.AgentRow{ID: "edge", AgentToken: "fixture", CapabilitiesJSON: serviceSnapshotCapabilitiesJSON},
			snapshot: storage.Snapshot{Revision: 11, RelayListeners: []storage.RelayListener{{ID: 3, AgentID: "edge"}}},
		},
		route: &storage.RelayListener{ID: 7, Enabled: true, AgentID: "bridge", PublicHost: "relay.test", ListenPort: 9443},
	}
	svc := NewAgentService(config.Config{}, store)
	ownerDigest := sha256.Sum256([]byte("pki-identity-owner-v1\x00domain\x00" + storage.PKIIdentityKindListener + "\x00bridge\x007"))
	key, cert := hex.EncodeToString(ownerDigest[:]), "cert"
	state := storage.PKICanonicalState{
		Settings: &storage.PKISettingsRow{PKIDomainID: "domain", UpgradeState: storage.PKIUpgradeStateTunnelMTLSOnly},
		Identities: []storage.PKIIdentityRow{{
			ID: "identity", PKIDomainID: "domain", ActiveOwnerKey: &key, Kind: storage.PKIIdentityKindListener,
			AgentID: "bridge", ListenerID: "7", State: storage.PKIIdentityStateActive, CurrentCertificateID: &cert,
		}},
	}
	svc.pki = heartbeatRevisionPKIController{state: state}
	sync := func(capabilities ...string) HeartbeatReply {
		t.Helper()
		reply, err := svc.Heartbeat(t.Context(), HeartbeatRequest{
			AgentID: "edge", LastApplyStatus: "success", CurrentRevision: 11, LastApplyRevision: 11,
			Capabilities: append([]string{storage.ServiceSnapshotCapability}, capabilities...),
		}, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	old := sync()
	if old.DownloadRelay != nil {
		t.Fatal("download route delivered to an older agent")
	}
	before := bytes.Clone(store.payload)
	current := sync(downloadRelayCapability)
	route := current.DownloadRelay
	if route == nil || route.AgentID != "bridge" || route.PKIIdentityID != "identity" || route.PKICertificateID != cert || route.TLSMode != "pki_mtls" {
		t.Fatalf("wrong relay credentials: %+v", route)
	}
	if current.HasUpdate || current.SnapshotDigest != old.SnapshotDigest || !bytes.Equal(before, store.payload) ||
		len(current.RelayListeners) != 1 || current.RelayListeners[0].ID != 3 || store.route.PKIIdentityID != "" {
		t.Fatal("live download route leaked into the runtime revision")
	}
	if !slices.Contains(parseStringArray(store.row.CapabilitiesJSON), downloadRelayCapability) {
		t.Fatal("agent capability dropped")
	}
	state.Identities[0].CurrentCertificateID = nil
	if sync(downloadRelayCapability).DownloadRelay != nil {
		t.Fatal("relay with no active certificate should be omitted")
	}
	svc.pki = unavailableHeartbeatPKIController{}
	if sync(downloadRelayCapability).DownloadRelay != nil {
		t.Fatal("route delivered while PKI is degraded")
	}
}

func TestDownloadRelayAgentUpdate(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite agent settings")
	}
	fixture := newRelayListFixture(t)
	store := fixture.svc.store.(pkiCountingStore).GormStore
	svc := NewAgentService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store)
	denied := errors.New("restricted")
	allow := false
	ctx := WithResourceAuthorizer(t.Context(), func(_ context.Context, kind, id string) error {
		if kind != "relay_listener" || id != "edge-b:5" {
			t.Fatalf("unexpected reference %s/%s", kind, id)
		}
		if !allow {
			return denied
		}
		return nil
	})
	selectID := func(id int) (AgentSummary, error) {
		return svc.Update(ctx, "edge-a", UpdateAgentRequest{DownloadRelayListenerID: &id})
	}
	for _, id := range []int{-1, 1, 2, 3, 4, 999} {
		if _, err := selectID(id); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("accepted invalid listener %d: %v", id, err)
		}
	}
	if _, err := selectID(5); !errors.Is(err, denied) {
		t.Fatalf("missing authorization: %v", err)
	}
	allow = true
	summary, err := selectID(5)
	if err != nil || summary.DownloadRelayListenerID != 5 || summary.DesiredRevision != 0 {
		t.Fatalf("selected=%d revision=%d err=%v", summary.DownloadRelayListenerID, summary.DesiredRevision, err)
	}
	name := "Renamed"
	unchanged, err := svc.Update(ctx, "edge-a", UpdateAgentRequest{Name: &name})
	if err != nil || unchanged.DownloadRelayListenerID != 5 {
		t.Fatalf("lost relay on unrelated edit: %v", err)
	}
	allow = false
	direct, err := selectID(0)
	if err != nil || direct.DownloadRelayListenerID != 0 || direct.DesiredRevision != 0 {
		t.Fatalf("failed to clear relay: %v", err)
	}
}

func TestDownloadRelayBackupRemapsOnlyImportedListeners(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite backup import and export")
	}
	ctx := backupTestContext()
	cfg := newBackupTestConfig(t)
	store := newBackupTestStore(t, cfg)
	svc := newBackupTestService(cfg, store)
	bundle, err := decodeBackupBundle(loadBackupV1Fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	bundle.Agents = append(bundle.Agents, BackupAgent{
		ID: "consumer", Name: "Consumer", AgentToken: "fixture", DownloadRelayListenerID: 10,
	})
	if err := store.SaveRelayListeners(ctx, cfg.LocalAgentID, []storage.RelayListenerRow{{
		ID: 10, Name: "collision", ListenHost: "0.0.0.0", ListenPort: 19222, Enabled: true, PublicHost: "wrong.example",
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.importBundle(ctx, bundle); err != nil {
		t.Fatal(err)
	}
	row, ok, err := store.GetAgent(ctx, "consumer")
	if err != nil || !ok || row.DownloadRelayListenerID == 10 || row.DownloadRelayListenerID <= 0 {
		t.Fatalf("wrong target listener: %d err=%v", row.DownloadRelayListenerID, err)
	}
	listeners, err := store.ListRelayListeners(ctx, "edge-b")
	if err != nil || !slices.ContainsFunc(listeners, func(listener storage.RelayListenerRow) bool {
		return listener.ID == row.DownloadRelayListenerID && listener.Name == "edge-b-main"
	}) {
		t.Fatalf("listener mapping lost: %v", err)
	}
	if backupAgentFromRow(row).DownloadRelayListenerID != row.DownloadRelayListenerID {
		t.Fatal("backup lost the selection")
	}
	partial, _, err := svc.ExportSelective(ctx, BackupExportOptions{Agents: true})
	if err != nil {
		t.Fatal(err)
	}
	agentsOnly, err := decodeBackupBundle(partial)
	if err != nil || len(agentsOnly.Agents) == 0 {
		t.Fatalf("agent-only export: %v", err)
	}
	for _, agent := range agentsOnly.Agents {
		if agent.DownloadRelayListenerID != 0 {
			t.Fatal("partial backup contains a dangling listener reference")
		}
	}
}
