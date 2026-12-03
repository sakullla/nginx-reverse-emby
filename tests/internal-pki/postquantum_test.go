//go:build integration

package internalpki

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

const (
	// Optional binaries built from the pre-migration product checkout.
	legacyAgentBinaryEnv   = "NRE_TEST_LEGACY_AGENT_BINARY"
	legacyControlBinaryEnv = "NRE_TEST_LEGACY_CONTROL_BINARY"
)

type snapshotRootWire struct {
	AuthorityID       string    `json:"authority_id"`
	Generation        int64     `json:"generation"`
	Status            string    `json:"status"`
	CertificatePEM    string    `json:"certificate_pem"`
	FingerprintSHA256 string    `json:"fingerprint_sha256"`
	NotBefore         time.Time `json:"not_before"`
	NotAfter          time.Time `json:"not_after"`
}

// This is the original snapshot shape, without a format field. The old
// staged-registration and task decoders reject unknown snapshot fields.
type legacySecuritySnapshotWire struct {
	PKIDomainID        string             `json:"pki_domain_id"`
	PKIEpoch           int64              `json:"pki_epoch"`
	SecurityRevision   int64              `json:"security_revision"`
	Full               bool               `json:"full"`
	IssuedAt           time.Time          `json:"issued_at"`
	TrustRoots         []snapshotRootWire `json:"trust_roots"`
	RevokedIdentityIDs []string           `json:"revoked_identity_ids"`
	RevokedSerials     []string           `json:"revoked_serials"`
	SignerGeneration   int64              `json:"signer_generation"`
	Signature          []byte             `json:"signature"`
}

type modernSecuritySnapshotWire struct {
	legacySecuritySnapshotWire
	FormatVersion int `json:"format_version"`
}

func TestInternalPKIMLDSAAuthorityTransition(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()
	h := newTestHarness(t, ctx)
	controlData := filepath.Join(h.tempRoot, "ml-dsa-control")
	agentData := filepath.Join(h.tempRoot, "ml-dsa-agent")
	currentControlBin := h.controlBin
	legacyControlBin := os.Getenv(legacyControlBinaryEnv)
	if legacyControlBin != "" {
		h.controlBin = legacyControlBin
	}
	control := h.startControl(controlData)
	h.controlBin = currentControlBin
	h.waitForPKI(control)
	agentID, agentToken := h.joinAndReplayRemoteAgent(control, agentData)
	agent := h.startRemoteAgent(control, agentID, agentToken, agentData)
	h.waitForRemoteHeartbeat(control, agentID, agent)
	firstCredential := waitForCompleteActiveCredential(t, ctx, agentData, nil)
	assertAgentCertificateAlgorithm(t, agentData, x509.ECDSAWithSHA256)
	agent.stop()
	if legacyControlBin != "" {
		control.process.stop()
		control = h.startControl(controlData)
		h.waitForPKI(control)
		t.Log("updated Agent used the baseline control plane before the control plane upgrade")
	}

	legacyAgentBin := os.Getenv(legacyAgentBinaryEnv)
	renewalBin := h.agentBin
	if legacyAgentBin != "" {
		renewalBin = legacyAgentBin
	}
	oldSeen := h.agentLastSeen(control, agentID)
	agent = h.startRemoteAgentBinary(renewalBin, control, agentID, agentToken, agentData, nil)
	h.waitForRemoteHeartbeatAfter(control, agentID, oldSeen, agent)
	if err := processRunningFor(agent, 2*time.Second); err != nil {
		t.Fatalf("wait for task session: %v\n%s", err, agent.failureLog())
	}
	identity := h.activeAgentPKIIdentity(control, agentID)
	renewal := h.invokeConfirmedPKIAction(control, "force_rotate", identity.ID,
		"/panel-api/pki/identities/"+url.PathEscape(identity.ID)+"/force-rotate")
	h.waitForPKIOperation(control, renewal.ID, func(op pkiOperationObservation) bool { return op.State == "succeeded" })
	legacyCredential := waitForCompleteActiveCredential(t, ctx, agentData, &firstCredential)
	assertAgentCertificateAlgorithm(t, agentData, x509.ECDSAWithSHA256)
	if legacyAgentBin == "" {
		// A legacy wire reader is substituted below. Keep the updated Agent
		// from acknowledging the prepared root before both views are sampled.
		agent.stop()
	}

	rotation := h.invokeConfirmedPKIActionWithFields(control, "ca_rotate", "", "/panel-api/pki/authorities/rotate",
		map[string]string{"key_profile": "ml-dsa-65"})
	h.waitForPKIOperation(control, rotation.ID, func(op pkiOperationObservation) bool {
		return op.Phase == "distribute_trust" && op.State == "running"
	})
	h.assertPKIAuthorityStatuses(control, map[int64]string{1: "active", 2: "prepared"})
	legacy, modern := h.preparedAuthorityWireViews(control, agentID, agentToken)
	if legacyAgentBin != "" {
		waitForPersistedPKISnapshot(t, ctx, agentData, func(snapshot modernSecuritySnapshotWire) bool {
			return snapshot.FormatVersion == 0 && snapshot.SecurityRevision >= legacy.SecurityRevision && snapshot.SignerGeneration == 1
		})
		h.assertPKIAuthorityStatuses(control, map[int64]string{1: "active", 2: "prepared"})
		t.Log("baseline Agent consumed the old wire projection while the prepared ML-DSA-65 root waited for updated readers")
		agent.stop()
	}

	agent = h.startRemoteAgent(control, agentID, agentToken, agentData)
	h.waitForPKIOperation(control, rotation.ID, func(op pkiOperationObservation) bool { return op.Phase == "overlap" && op.State == "running" })
	h.assertPKIAuthorityStatuses(control, map[int64]string{1: "retiring", 2: "active"})
	upgradedCredential := waitForCompleteActiveCredential(t, ctx, agentData, &legacyCredential)
	assertAgentCertificateAlgorithm(t, agentData, x509.MLDSA65)
	waitForPersistedPKISnapshot(t, ctx, agentData, func(snapshot modernSecuritySnapshotWire) bool {
		return snapshot.FormatVersion == 2 && snapshot.SignerGeneration == 2 && snapshot.SecurityRevision > modern.SecurityRevision
	})

	agent.stop()
	control.process.stop()
	control = h.startControl(controlData)
	h.waitForPKI(control)
	h.assertPKIAuthorityStatuses(control, map[int64]string{1: "retiring", 2: "active"})
	oldSeen = h.agentLastSeen(control, agentID)
	agent = h.startRemoteAgent(control, agentID, agentToken, agentData)
	h.waitForRemoteHeartbeatAfter(control, agentID, oldSeen, agent)
	recoveredCredential := waitForCompleteActiveCredential(t, ctx, agentData, nil)
	if recoveredCredential.CertificateID != upgradedCredential.CertificateID || recoveredCredential.ManifestHash != upgradedCredential.ManifestHash {
		t.Fatalf("restart replaced the complete ML-DSA generation: before=%+v after=%+v", upgradedCredential, recoveredCredential)
	}
	relayPort := reserveLoopbackPort(t)
	h.createPKIRelayListener(control, relayPort)
	remoteCertificate := loadActiveAgentCertificate(t, agentData)
	relayAddress := fmt.Sprintf("127.0.0.1:%d", relayPort)
	if err := eventually(ctx, processTimeout, func(context.Context) (bool, error) {
		err := tlsHandshake(relayAddress, &remoteCertificate)
		return err == nil, err
	}); err != nil {
		t.Fatalf("relay did not accept the active ML-DSA-65 client credential: %v", err)
	}
	h.revokePKIIdentity(control, "agent", agentID, "")
	waitForPersistedPKISnapshot(t, ctx, filepath.Join(controlData, "embedded-agent-state"), func(snapshot modernSecuritySnapshotWire) bool {
		return snapshot.FormatVersion == 2 && snapshot.SignerGeneration == 2 && slices.Contains(snapshot.RevokedIdentityIDs, identity.ID)
	})
	if !h.identityHasState(control, identity.ID, "revoked") {
		t.Fatal("canonical Agent identity did not reach revoked state")
	}
	if err := tlsHandshake(relayAddress, &remoteCertificate); err == nil {
		t.Fatal("relay still accepts the revoked ML-DSA-65 client credential")
	}
}

func (h *testHarness) preparedAuthorityWireViews(control controlInstance, agentID, agentToken string) (legacySecuritySnapshotWire, modernSecuritySnapshotWire) {
	h.t.Helper()
	currentRevision := h.currentAgentRevision(control, agentID)
	response := h.mustJSON(http.MethodPost, control.baseURL+"/panel-api/agents/heartbeat", map[string]any{
		"agent_id": agentID, "name": "remote-e2e", "version": "e2e", "platform": runtime.GOOS,
		"current_revision": currentRevision, "last_apply_revision": currentRevision, "last_apply_status": "success",
	}, map[string]string{"X-Agent-Token": agentToken})
	if response.Status != http.StatusOK {
		h.t.Fatalf("query actual heartbeat snapshots: status %d: %s", response.Status, response.Body)
	}
	var envelope struct {
		Sync struct {
			Legacy json.RawMessage            `json:"pki_security"`
			Modern modernSecuritySnapshotWire `json:"pki_security_v2"`
		} `json:"sync"`
	}
	if err := json.Unmarshal(response.Body, &envelope); err != nil {
		h.t.Fatalf("decode mixed heartbeat reply: %v", err)
	}
	var legacy legacySecuritySnapshotWire
	decoder := json.NewDecoder(bytes.NewReader(envelope.Sync.Legacy))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&legacy); err != nil {
		h.t.Fatalf("original snapshot reader could not decode the actual legacy projection: %v", err)
	}
	modern := envelope.Sync.Modern
	if legacy.PKIDomainID != modern.PKIDomainID || legacy.PKIEpoch != modern.PKIEpoch ||
		legacy.SecurityRevision != modern.SecurityRevision || !legacy.IssuedAt.Equal(modern.IssuedAt) ||
		!slices.Equal(legacy.RevokedIdentityIDs, modern.RevokedIdentityIDs) || !slices.Equal(legacy.RevokedSerials, modern.RevokedSerials) ||
		legacy.SignerGeneration != 1 || modern.SignerGeneration != 1 || modern.FormatVersion != 2 ||
		len(legacy.Signature) == 0 || len(modern.Signature) == 0 {
		h.t.Fatal("legacy projection and prepared version-two snapshot do not describe the same security revision")
	}
	if len(legacy.TrustRoots) != 1 || len(modern.TrustRoots) != 2 {
		h.t.Fatalf("unexpected trust-set sizes: legacy=%d modern=%d", len(legacy.TrustRoots), len(modern.TrustRoots))
	}
	assertRootWireProfile(h.t, legacy.TrustRoots[0], 1, "active", x509.ECDSAWithSHA256)
	assertRootWireProfile(h.t, modern.TrustRoots[1], 2, "prepared", x509.MLDSA65)
	return legacy, modern
}

func assertRootWireProfile(t *testing.T, root snapshotRootWire, generation int64, status string, algorithm x509.SignatureAlgorithm) {
	t.Helper()
	certificate := parseSingleCertificate(t, []byte(root.CertificatePEM))
	if root.Generation != generation || root.Status != status || certificate.SignatureAlgorithm != algorithm ||
		!certificate.IsCA || certificate.CheckSignatureFrom(certificate) != nil {
		t.Fatalf("unverified authority generation %d status %q algorithm %v", root.Generation, root.Status, certificate.SignatureAlgorithm)
	}
}

func assertAgentCertificateAlgorithm(t *testing.T, dataDir string, algorithm x509.SignatureAlgorithm) {
	t.Helper()
	pair := loadActiveAgentCertificate(t, dataDir)
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || leaf.SignatureAlgorithm != algorithm {
		t.Fatalf("agent credential requires %s, parse error %v", algorithm, err)
	}
	if algorithm == x509.MLDSA65 {
		key, ok := leaf.PublicKey.(*mldsa.PublicKey)
		if !ok || key.Parameters() != mldsa.MLDSA65() {
			t.Fatal("agent leaf does not carry an ML-DSA-65 public key")
		}
	}
}

func waitForPersistedPKISnapshot(t *testing.T, ctx context.Context, dataDir string, matches func(modernSecuritySnapshotWire) bool) {
	t.Helper()
	root := filepath.Join(dataDir, "pki", "security")
	var state struct {
		Snapshot modernSecuritySnapshotWire `json:"snapshot"`
	}
	err := eventually(ctx, processTimeout, func(context.Context) (bool, error) {
		encodedPointer, err := os.ReadFile(filepath.Join(root, "active.json"))
		if err != nil {
			return false, err
		}
		var pointer securityPointerObservation
		if err := json.Unmarshal(encodedPointer, &pointer); err != nil || pointer.File == "" || filepath.Base(pointer.File) != pointer.File {
			return false, fmt.Errorf("invalid security pointer: %v", err)
		}
		encodedState, err := os.ReadFile(filepath.Join(root, "snapshots", pointer.File))
		if err != nil {
			return false, err
		}
		state.Snapshot = modernSecuritySnapshotWire{}
		if err := json.Unmarshal(encodedState, &state); err != nil {
			return false, err
		}
		return matches(state.Snapshot), nil
	})
	if err != nil {
		t.Fatalf("timed out waiting for durable snapshot format=%d revision=%d signer=%d: %v",
			state.Snapshot.FormatVersion, state.Snapshot.SecurityRevision, state.Snapshot.SignerGeneration, err)
	}
}
