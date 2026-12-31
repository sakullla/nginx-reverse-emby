package pkicrypto

import (
	"crypto/rand"
	"testing"
	"time"
)

func testControlMigrationNotice(now time.Time, phase ControlMigrationPhase) ControlMigrationNotice {
	return ControlMigrationNotice{
		Version: ControlMigrationVersion, DomainID: "domain", Epoch: 4, SecurityRevision: 8,
		SignerGeneration: 2, AgentID: "agent", OperationID: "operation",
		Carrier: ControlMigrationCarrierPOST, Phase: phase, IssuedAt: now, ExpiresAt: now.Add(time.Minute),
	}
}

func signTestControlMigration(t *testing.T, profile string, notice ControlMigrationNotice) (SignedControlMigration, ControlMigrationTrust) {
	t.Helper()
	key, err := GenerateKey(profile, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := SignControlMigration(rand.Reader, key, notice)
	if err != nil {
		t.Fatal(err)
	}
	return signed, ControlMigrationTrust{
		DomainID: notice.DomainID, Epoch: notice.Epoch, SecurityRevision: notice.SecurityRevision,
		SignerGeneration: notice.SignerGeneration, AgentID: notice.AgentID, Signer: key.Public(),
	}
}

func verifyTestControlMigration(t *testing.T, profile string, notice ControlMigrationNotice) VerifiedControlMigration {
	t.Helper()
	signed, trust := signTestControlMigration(t, profile, notice)
	verified, err := VerifyControlMigration(signed, trust, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	return verified
}

func TestAgentMigrationPersistsTunnelAndStrictFloor(t *testing.T) {
	root := t.TempDir()
	offerNotice := testControlMigrationNotice(time.Now(), ControlMigrationOffer)
	offer := verifyTestControlMigration(t, P256, offerNotice)
	strictNotice := offerNotice
	strictNotice.Phase = ControlMigrationStrict
	strictNotice.SecurityRevision++
	strictNotice.SignerGeneration++
	strict := verifyTestControlMigration(t, MLDSA65, strictNotice)
	policy, err := NewTransportPolicy(root, TransportCompat, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := policy.ApplyAgentStrict(strict); err == nil || policy.Mode() != TransportCompat {
		t.Fatal("strict notice accepted before tunnel adoption")
	}
	baseURL := "http://panel.example.local:8080/prefix"
	for range 2 {
		if err := PersistAgentControlMigration(root, baseURL+"/", offer); err != nil {
			t.Fatal(err)
		}
	}
	if err := PersistAgentControlMigration(root, "http://other.example.local/", offer); err == nil {
		t.Fatal("a second endpoint replaced the existing tunnel")
	}
	state, found, err := LoadAgentControlMigration(root)
	if err != nil || !found || !state.MatchesEndpoint(offerNotice.AgentID, baseURL) {
		t.Fatalf("load adopted tunnel: %v, found %t, state %+v", err, found, state)
	}
	mismatch := strictNotice
	mismatch.OperationID = "other-operation"
	if err := policy.ApplyAgentStrict(verifyTestControlMigration(t, MLDSA65, mismatch)); err == nil ||
		policy.Mode() != TransportCompat {
		t.Fatal("a strict notice from another operation was accepted")
	}
	if err := policy.ApplyAgentStrict(strict); err != nil || policy.Mode() != TransportStrict {
		t.Fatalf("strict promotion: %v, mode %s", err, policy.Mode())
	}
	if err := EnforceTransportFloor(root, TransportCompat); err == nil {
		t.Fatal("manual compat startup bypassed the floor")
	}
	resumed, err := NewTransportPolicy(root, TransportCompat, true)
	if err != nil || resumed.Mode() != TransportStrict {
		t.Fatalf("automatic startup lost the persisted floor: %v", err)
	}
	if loaded, found, err := LoadAgentControlMigration(root); err != nil || !found || loaded != state {
		t.Fatalf("strict activation altered tunnel selection: %v, found %t, state %+v", err, found, loaded)
	}
}
