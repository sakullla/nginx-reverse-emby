package pkicrypto

import (
	"crypto/rand"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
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

func TestSignedControlMigrationTrust(t *testing.T) {
	now := time.Now()
	for _, profile := range []string{P256, MLDSA65} {
		t.Run(profile, func(t *testing.T) {
			notice := testControlMigrationNotice(now, ControlMigrationOffer)
			if profile == MLDSA65 {
				notice.Phase = ControlMigrationStrict
			}
			signed, trust := signTestControlMigration(t, profile, notice)
			encoded, err := json.Marshal(signed)
			if err != nil {
				t.Fatal(err)
			}
			var received SignedControlMigration
			if err := json.Unmarshal(encoded, &received); err != nil {
				t.Fatal(err)
			}
			verified, err := VerifyControlMigration(received, trust, now)
			if err != nil || verified.Notice().OperationID != notice.OperationID {
				t.Fatalf("verify wire offer: %v, %+v", err, verified)
			}
			for name, change := range map[string]func(*ControlMigrationTrust){
				"recipient":  func(c *ControlMigrationTrust) { c.AgentID = "other-agent" },
				"domain":     func(c *ControlMigrationTrust) { c.DomainID = "other-domain" },
				"epoch":      func(c *ControlMigrationTrust) { c.Epoch++ },
				"revision":   func(c *ControlMigrationTrust) { c.SecurityRevision++ },
				"generation": func(c *ControlMigrationTrust) { c.SignerGeneration++ },
			} {
				t.Run(name, func(t *testing.T) {
					mismatch := trust
					change(&mismatch)
					if _, err := VerifyControlMigration(received, mismatch, now); err == nil {
						t.Fatal("notice accepted with different trust")
					}
				})
			}
			_, payload, err := canonicalControlMigration(received.ControlMigrationNotice)
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifySnapshot(trust.Signer, SnapshotV2, payload, received.Signature); err == nil {
				t.Fatal("a migration notice signature was accepted as a security snapshot signature")
			}
			for _, at := range []time.Time{notice.ExpiresAt, notice.IssuedAt.Add(-time.Minute)} {
				if _, err := VerifyControlMigration(received, trust, at); err == nil {
					t.Fatal("notice accepted outside validity period")
				}
			}
			received.OperationID = "other-operation"
			if _, err := VerifyControlMigration(received, trust, now); err == nil {
				t.Fatal("operation was altered without invalidating signature")
			}
		})
	}
	key, err := GenerateKey(P256, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SignControlMigration(rand.Reader, key, testControlMigrationNotice(now, ControlMigrationStrict)); err == nil {
		t.Fatal("P-256 authorized strict activation")
	}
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

func TestAgentMigrationConcurrentAdoptionAndCorruptState(t *testing.T) {
	offer := verifyTestControlMigration(t, P256, testControlMigrationNotice(time.Now(), ControlMigrationOffer))
	root := t.TempDir()
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, address := range []string{"http://panel-one.local", "http://panel-two.local"} {
		wg.Go(func() {
			<-start
			results <- PersistAgentControlMigration(root, address, offer)
		})
	}
	close(start)
	wg.Wait()
	first, second := <-results, <-results
	if (first == nil) == (second == nil) {
		t.Fatalf("expected exactly one adopted endpoint: %v and %v", first, second)
	}
	path := filepath.Join(root, agentControlMigrationFile)
	if err := os.WriteFile(path, []byte(`{"version":1}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadAgentControlMigration(root); err == nil {
		t.Fatal("invalid state appeared to be absent or valid")
	}
	if err := PersistAgentControlMigration(root, "http://panel-one.local", offer); err == nil {
		t.Fatal("an offer replaced the corrupt persisted decision")
	}
}
