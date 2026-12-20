package service

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestAgentControlFencesOnlyCompatibilityConnections(t *testing.T) {
	control := &AgentControlTLS{}
	compat, compatPeer := net.Pipe()
	defer compat.Close()
	defer compatPeer.Close()
	strict, strictPeer := net.Pipe()
	defer strict.Close()
	defer strictPeer.Close()

	compatibility := &agentControlTLSConnection{}
	compatibility.proof.Store(&AgentControlHandshake{})
	verified := &agentControlTLSConnection{}
	verified.proof.Store(&AgentControlHandshake{StrictChain: true, Strict: true})
	control.connections.Store(compat, compatibility)
	control.connections.Store(strict, verified)

	control.FenceCompatibility()
	_ = compatPeer.SetReadDeadline(time.Now().Add(time.Second))
	_ = strictPeer.SetReadDeadline(time.Now().Add(time.Second))
	var read [1]byte
	if _, err := compatPeer.Read(read[:]); !errors.Is(err, io.EOF) {
		t.Fatalf("compatibility connection after strict commit: %v", err)
	}
	written := make(chan error, 1)
	go func() {
		_, err := strict.Write([]byte{'s'})
		written <- err
	}()
	if _, err := strictPeer.Read(read[:]); err != nil || read[0] != 's' {
		t.Fatalf("strict connection was interrupted: data=%q error=%v", read, err)
	}
	if err := <-written; err != nil {
		t.Fatal(err)
	}
}

func TestAgentControlMigrationOffersNewEpochBeforeStrict(t *testing.T) {
	const operation = "transport-id"
	current := int64(4)
	report := AgentControlMigrationReport{Adopted: true, OperationID: controlMigrationOperationID(operation, 3), PKIEpoch: current}
	id := controlMigrationOperationID(operation, current)
	if phase := controlMigrationNoticePhase(report, id, current, true); phase != pkicrypto.ControlMigrationOffer {
		t.Fatalf("a snapshot acknowledgement advanced adoption without a new offer: %s", phase)
	}
	report.OperationID = id
	if phase := controlMigrationNoticePhase(report, id, current, true); phase != pkicrypto.ControlMigrationStrict {
		t.Fatalf("durable adoption in current epoch did not advance: %s", phase)
	}
}

func TestAgentControlMigrationRequiresEachProjectedRPC(t *testing.T) {
	now := time.Now()
	artifact := storage.CoordinatorRuntimeSnapshot{
		Revision: storage.AgentRevisionRow{RuntimeGenerationID: "runtime"},
		Snapshot: storage.Snapshot{PluginGenerations: []storage.PluginGeneration{{
			ID: "provider", InstanceID: "plugin", PackageDigest: "package",
		}}},
	}
	artifact.Snapshot.PluginGenerations[0].Runtime.Kind = "rpc-service"
	manifest := migrationManifest{plugins: map[string]map[string]migrationRPCInstance{
		"agent": projectedMigrationRPC(artifact),
	}}
	report := AgentControlMigrationReport{Generation: "runtime", SecurityRevision: 7,
		Relay: json.RawMessage("[]"), Channel: json.RawMessage("[]"), RPC: json.RawMessage("[]"),
	}
	check := func() []ControlMigrationBlocker {
		return migrationLinkBlockers(manifest, "agent", report, migrationCertificates{}, storage.PKIAuthorityRow{}, now, nil, nil)
	}
	if blockers := check(); len(blockers) != 1 || blockers[0].Code != "rpc_attempt_pending" {
		t.Fatalf("empty roster implied all plugins were ready: %+v", blockers)
	}
	proof := ControlMigrationRPCProof{InstanceID: "plugin", Generation: "runtime", RuntimeGeneration: "runtime",
		ActiveAttemptID: "attempt", PackageDigest: "package", Transport: "unix", SecurityRevision: 7,
		ObservedAt: now, ExpiresAt: now.Add(time.Minute),
	}
	report.RPC, _ = json.Marshal([]ControlMigrationRPCProof{proof})
	if blockers := check(); len(blockers) != 0 {
		t.Fatalf("a current Unix RPC attempt was not ready: %+v", blockers)
	}
	for _, change := range []func(*ControlMigrationRPCProof){
		func(p *ControlMigrationRPCProof) { p.Generation = "provider" },
		func(p *ControlMigrationRPCProof) { p.Generation = "stale" },
		func(p *ControlMigrationRPCProof) { p.PackageDigest = "other" },
	} {
		invalid := proof
		change(&invalid)
		report.RPC, _ = json.Marshal([]ControlMigrationRPCProof{invalid})
		if blockers := check(); len(blockers) != 1 || blockers[0].Code != "rpc_handshake_pending" {
			t.Fatalf("mismatched RPC instance accepted: %+v", blockers)
		}
	}
	report.Generation = "stale"
	stale := proof
	stale.RuntimeGeneration = report.Generation
	report.RPC, _ = json.Marshal([]ControlMigrationRPCProof{stale})
	if blockers := check(); len(blockers) != 1 || blockers[0].Code != "rpc_handshake_pending" {
		t.Fatalf("proof from another runtime accepted: %+v", blockers)
	}
	report.Generation = proof.RuntimeGeneration
	report.RPC, _ = json.Marshal([]ControlMigrationRPCProof{proof, proof})
	if blockers := check(); len(blockers) != 1 || blockers[0].Code != "rpc_handshake_pending" {
		t.Fatalf("duplicate readiness was accepted: %+v", blockers)
	}
}

func TestAgentControlMigrationWaitsForLegacyRelayActivationAndHandshake(t *testing.T) {
	now := time.Now().UTC()
	migration := &ControlMigration{}
	pki := storage.PKICanonicalState{Settings: &storage.PKISettingsRow{UpgradeState: PKIUpgradeStateMigrationRequired}}
	authority := storage.PKIAuthorityRow{}
	state := storage.PKITransportMigrationState{}
	listener := storage.RelayListener{ID: 12, AgentID: "relay-owner", Enabled: true, TLSMode: "pin_only", TransportMode: "tls_tcp"}
	buildManifest := func() migrationManifest {
		manifest := migrationManifest{edges: make(map[string]map[migrationRelayEdge]storage.RelayListener)}
		manifest.addRelayEdges("source", [][]int{{listener.ID}}, map[int]storage.RelayListener{listener.ID: listener})
		return manifest
	}
	check := func(manifest migrationManifest, strictRoot bool) []ControlMigrationBlocker {
		return migration.agentBlockers(manifest, pki, authority, state, AgentControlMigrationReport{}, nil, now, strictRoot)
	}

	manifest := buildManifest()
	if blockers := check(manifest, false); len(blockers) != 0 {
		t.Fatalf("old Relay activation blocked initial CA rotation: %+v", blockers)
	}
	if blockers := check(manifest, true); len(blockers) != 2 ||
		blockers[0].Code != "relay_pki_activation_pending" ||
		blockers[1].Code != "relay_pki_activation_pending" || blockers[1].Resource != "12" {
		t.Fatalf("old PKI activation or active legacy listener was skipped: %+v", blockers)
	}

	pki.Settings.UpgradeState = storage.PKIUpgradeStateTunnelMTLSOnly
	if blockers := check(manifest, true); len(blockers) != 1 || blockers[0].Resource != "12" {
		t.Fatalf("canonical PKI activation bypassed the legacy applied listener: %+v", blockers)
	}

	listener.TLSMode = "pki_mtls"
	report := AgentControlMigrationReport{Relay: json.RawMessage("[]"), Channel: json.RawMessage("[]"), RPC: json.RawMessage("[]")}
	if blockers := migrationLinkBlockers(buildManifest(), "source", report, migrationCertificates{}, authority, now, nil, nil); len(blockers) != 1 || blockers[0].Code != "relay_handshake_pending" {
		t.Fatalf("switched listener bypassed current handshake verification: %+v", blockers)
	}
}

type committedControlMigrationStore struct {
	agentControlStore
	state storage.PKITransportMigrationState
}

func (s committedControlMigrationStore) LoadPKITransportMigration(context.Context) (storage.PKITransportMigrationState, error) {
	return s.state, nil
}

func TestAgentControlHandshakeReadsDurableStrictMode(t *testing.T) {
	now := time.Now()
	control := NewAgentControlTLS(pkicrypto.TransportCompat, "panel", committedControlMigrationStore{
		state: storage.PKITransportMigrationState{StrictCommittedAt: &now},
	}, nil)
	compat := AgentControlHandshake{At: now, ValidUntil: now.Add(time.Minute), StrictChain: true}
	err := control.CheckServerHandshake(t.Context(), compat, now)
	if !errors.Is(err, ErrAgentUnauthorized) || control.transportMode() != pkicrypto.TransportCompat {
		t.Fatalf("compatibility handshake was not fenced at the durable commit: %v", err)
	}
}

func TestAgentControlMigrationFencesAtCommitBeforeMarkerRetry(t *testing.T) {
	parent := t.TempDir()
	dataDir := filepath.Join(parent, "data")
	policy, err := pkicrypto.NewTransportPolicy(dataDir, pkicrypto.TransportCompat, false)
	if err != nil {
		t.Fatal(err)
	}
	// Make the configured directory unavailable to the marker writer.
	if err := os.WriteFile(dataDir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	count, host, local := 0, 0, 0
	migration := NewControlMigration(ControlMigrationOptions{
		Policy: policy, FenceControl: func() { count++ },
		ActivateHost:  func(context.Context) error { host++; return nil },
		ActivateLocal: func(context.Context) error { local++; return nil },
	}, storage.PKITransportMigrationState{})
	blockers, err := migration.convergeCommittedPolicy(t.Context())
	if err == nil || len(blockers) != 1 || blockers[0].Code != "strict_marker_retry" {
		t.Fatalf("marker write failure not reported: %v, %+v", err, blockers)
	}
	if host != 1 || local != 1 {
		t.Fatalf("marker write interrupted runtime transition: host=%d embedded=%d", host, local)
	}
	if policy.Mode() != pkicrypto.TransportStrict || count != 1 || !errors.Is(migration.LegacyContext().Err(), context.Canceled) {
		t.Fatal("an already committed strict policy left compatibility sessions running")
	}
	if err := os.Remove(dataDir); err != nil {
		t.Fatal(err)
	}
	if err := migration.applyCommittedPolicy(); err != nil {
		t.Fatal(err)
	}
	if floor, err := pkicrypto.ReadTransportFloor(dataDir); err != nil || floor != pkicrypto.TransportStrict || count != 1 {
		t.Fatalf("retry changed effective state or did not write marker: floor=%v err=%v fences=%d", floor, err, count)
	}
}

func TestAgentControlMigrationStartupUsesDatabaseFloorBeforeMarker(t *testing.T) {
	// A directory at the marker path represents a persisted local state
	// problem. The database can still authorize an already committed floor.
	dataDir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dataDir, ".strict-control-transport"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := pkicrypto.NewTransportPolicy(dataDir, pkicrypto.TransportCompat, true); err == nil {
		t.Fatal("expected the marker-based startup to reject this local state")
	}
	policy, err := pkicrypto.NewCommittedStrictTransportPolicy(dataDir)
	if err != nil || policy.Mode() != pkicrypto.TransportStrict {
		t.Fatalf("could not restore the committed floor: %v", err)
	}
	if err := policy.PromoteCommittedStrict(); err == nil || policy.Mode() != pkicrypto.TransportStrict {
		t.Fatalf("malformed local marker changed the restored floor: %v", err)
	}
}

func TestAgentControlMigrationAllowsChannelRenewalHandoverWithoutFlap(t *testing.T) {
	now := time.Now().UTC()
	const (
		domainID  = "pki-domain-1"
		sessionID = "channel/entry-a/exit-b"
	)
	authority := storage.PKIAuthorityRow{
		ID: "ca-2", PKIDomainID: domainID, Generation: 2,
	}
	entryCertID, exitCertID := "cert-entry", "cert-exit"
	pki := storage.PKICanonicalState{
		Settings: &storage.PKISettingsRow{
			PKIDomainID: domainID, PKIEpoch: 1, SecurityRevision: 5,
			UpgradeState: storage.PKIUpgradeStateTunnelMTLSOnly,
		},
		Identities: []storage.PKIIdentityRow{
			{ID: "id-entry", AgentID: "entry-a", Kind: storage.PKIIdentityKindAgent, State: storage.PKIIdentityStateActive, CurrentCertificateID: &entryCertID},
			{ID: "id-exit", AgentID: "exit-b", Kind: storage.PKIIdentityKindAgent, State: storage.PKIIdentityStateActive, CurrentCertificateID: &exitCertID},
		},
		Certificates: []storage.PKICertificateRow{
			{ID: entryCertID, AuthorityID: authority.ID, SerialHex: "serial-entry", Status: storage.PKICertificateStatusActive, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)},
			{ID: exitCertID, AuthorityID: authority.ID, SerialHex: "serial-exit", Status: storage.PKICertificateStatusActive, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)},
		},
	}
	certificates := indexMigrationCertificates(pki)
	manifest := migrationManifest{
		agents: []migrationParticipant{
			{id: "entry-a", desired: 1, applied: 1},
			{id: "exit-b", desired: 1, applied: 1},
		},
	}
	makeChannelReport := func(localID, localCert, peerID, peerSerial, role, activeConn, proofConn string, observedAt, expiresAt time.Time, blocker string) AgentControlMigrationReport {
		var proof *migrationRelayProof
		if proofConn != "" {
			proof = &migrationRelayProof{
				Generation: "gen-1", ConnectionID: proofConn, Transport: "tls_tcp",
				PKIDomainID: domainID, PKIEpoch: 1, SecurityRevision: 5,
				LocalAgentID: localID, LocalCertificateID: localCert, LocalCAGeneration: 2,
				PeerAgentID: peerID, PeerCertificateSerial: peerSerial, PeerCAGeneration: 2,
				TLSVersion: tls.VersionTLS13, TLSGroup: tls.X25519MLKEM768.String(),
				ObservedAt: observedAt, ExpiresAt: expiresAt,
			}
		}
		raw, err := json.Marshal([]migrationChannelProof{{
			SessionID: sessionID, ActiveConnectionID: activeConn, Role: role,
			PeerAgentID: peerID, Proof: proof, Blocker: blocker,
		}})
		if err != nil {
			t.Fatal(err)
		}
		return AgentControlMigrationReport{
			Version: pkicrypto.ControlMigrationVersion, Carrier: pkicrypto.ControlMigrationCarrierPOST,
			Mode: pkicrypto.TransportStrict, Adopted: true, Generation: "gen-1",
			PKIDomainID: domainID, PKIEpoch: 1, SecurityRevision: 5, CAGeneration: 2,
			CertificateID: localCert, Relay: json.RawMessage("[]"), Channel: raw, RPC: json.RawMessage("[]"),
		}
	}

	history := make(map[migrationChannelProofKey][]migrationChannelProof)
	evaluate := func(entryRep, exitRep AgentControlMigrationReport, at time.Time) []ControlMigrationBlocker {
		channels := make(map[string][]migrationChannelEndpoint)
		blockers := migrationLinkBlockersWithHistory(manifest, "entry-a", entryRep, certificates, authority, at, channels, nil, history)
		blockers = append(blockers, migrationLinkBlockersWithHistory(manifest, "exit-b", exitRep, certificates, authority, at, channels, nil, history)...)
		for sid, endpoints := range channels {
			if len(endpoints) != 2 || endpoints[0].agent == endpoints[1].agent ||
				endpoints[0].role == endpoints[1].role || endpoints[0].peer != endpoints[1].agent ||
				endpoints[1].peer != endpoints[0].agent || endpoints[0].active != endpoints[1].active ||
				!channelConnectionsOverlap(endpoints[0].connections, endpoints[1].connections) {
				blockers = append(blockers, ControlMigrationBlocker{Kind: "channel", Resource: sid, Code: "channel_peer_pending"})
			}
		}
		return blockers
	}

	// 1. Initial paired proof conn-A on active-1.
	entryA := makeChannelReport("entry-a", entryCertID, "exit-b", "serial-exit", "entry", "active-1", "conn-A", now, now.Add(5*time.Minute), "")
	exitA := makeChannelReport("exit-b", exitCertID, "entry-a", "serial-entry", "exit", "active-1", "conn-A", now, now.Add(5*time.Minute), "")
	if blockers := evaluate(entryA, exitA, now.Add(10*time.Second)); len(blockers) != 0 {
		t.Fatalf("expected paired conn-A to pass, got %+v", blockers)
	}

	// 2. Exit renews early to conn-B at T+3m30s while entry still holds unexpired conn-A.
	tRenew := now.Add(3*time.Minute + 30*time.Second)
	exitB := makeChannelReport("exit-b", exitCertID, "entry-a", "serial-entry", "exit", "active-1", "conn-B", tRenew, tRenew.Add(5*time.Minute), "")
	if blockers := evaluate(entryA, exitB, tRenew.Add(2*time.Second)); len(blockers) != 0 {
		t.Fatalf("expected seamless handover during proactive renewal, got %+v", blockers)
	}

	// 3. Entry catches up to conn-B; after conn-A expires at T+5m10s both stay valid on conn-B.
	entryB := makeChannelReport("entry-a", entryCertID, "exit-b", "serial-exit", "entry", "active-1", "conn-B", tRenew, tRenew.Add(5*time.Minute), "")
	if blockers := evaluate(entryB, exitB, now.Add(5*time.Minute+10*time.Second)); len(blockers) != 0 {
		t.Fatalf("expected conn-B to remain valid after conn-A expires, got %+v", blockers)
	}

	// 4. Switching active mux (active-2) MUST NOT match previous history from active-1.
	exitReconnect := makeChannelReport("exit-b", exitCertID, "entry-a", "serial-entry", "exit", "active-2", "conn-C", tRenew.Add(time.Minute), tRenew.Add(6*time.Minute), "")
	if blockers := evaluate(entryB, exitReconnect, tRenew.Add(time.Minute+time.Second)); len(blockers) != 1 || blockers[0].Code != "channel_peer_pending" {
		t.Fatalf("expected active mux mismatch to fail with channel_peer_pending, got %+v", blockers)
	}

	// 5. A current failure MUST NOT be masked by retained history.
	exitFailed := makeChannelReport("exit-b", exitCertID, "entry-a", "serial-entry", "exit", "active-1", "", time.Time{}, time.Time{}, "probe failed")
	if blockers := evaluate(entryB, exitFailed, tRenew.Add(time.Minute+time.Second)); len(blockers) == 0 || blockers[0].Code != "channel_handshake_pending" {
		t.Fatalf("expected current failure to report channel_handshake_pending, got %+v", blockers)
	}
}
