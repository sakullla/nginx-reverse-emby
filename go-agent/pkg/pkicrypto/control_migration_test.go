package pkicrypto

import (
	"crypto/rand"
	"encoding/json"
	"errors"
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

func TestRestoreAgentControlMigrationRequiresDirectoryConfirmation(t *testing.T) {
	root := t.TempDir()
	const address = "http://panel.test/path"
	if _, found, err := RestoreAgentControlMigration(root); err != nil || found {
		t.Fatalf("restore of an uninitialized directory: found=%t err=%v", found, err)
	}
	notice := testControlMigrationNotice(time.Now(), ControlMigrationOffer)
	offer := verifyTestControlMigration(t, P256, notice)
	if err := PersistAgentControlMigration(root, address, offer); err != nil {
		t.Fatal(err)
	}
	confirmErr := errors.New("directory synchronization failed")
	state, found, err := loadAgentControlMigration(root, func(path string) error {
		if path != root {
			t.Errorf("confirmation used unexpected directory %q", path)
		}
		return confirmErr
	})
	if !errors.Is(err, confirmErr) || found || state != (AgentControlMigrationState{}) {
		t.Fatalf("unconfirmed state was restored: %+v found=%t err=%v", state, found, err)
	}
	if state, found, err := RestoreAgentControlMigration(root); err != nil || !found || !state.MatchesEndpoint(notice.AgentID, address) {
		t.Fatalf("restoration retry did not recover the selected route: %+v found=%t err=%v", state, found, err)
	}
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

func TestAgentMigrationResumesLatestAdoptedOperation(t *testing.T) {
	root := t.TempDir()
	const address = "http://panel.example.local:8080/prefix"
	first := testControlMigrationNotice(time.Now(), ControlMigrationOffer)
	persist := func(t *testing.T, notice ControlMigrationNotice) error {
		t.Helper()
		return PersistAgentControlMigration(root, address, verifyTestControlMigration(t, MLDSA65, notice))
	}
	commit := func(t *testing.T, policy *TransportPolicy, notice ControlMigrationNotice) error {
		t.Helper()
		notice.Phase = ControlMigrationStrict
		return policy.ApplyAgentStrict(verifyTestControlMigration(t, MLDSA65, notice))
	}
	newPolicy := func() *TransportPolicy {
		t.Helper()
		policy, err := NewTransportPolicy(root, TransportCompat, true)
		if err != nil {
			t.Fatal(err)
		}
		return policy
	}
	if err := persist(t, first); err != nil {
		t.Fatal(err)
	}
	next := first
	next.Epoch++
	next.OperationID = "next-operation"
	policy := newPolicy()
	if err := commit(t, policy, next); err == nil || policy.Mode() != TransportCompat {
		t.Fatal("strict notice for an unadopted epoch was accepted")
	}
	if err := persist(t, next); err != nil {
		t.Fatal(err)
	}
	rotated := next
	rotated.SecurityRevision++
	rotated.SignerGeneration++
	if err := persist(t, rotated); err != nil {
		t.Fatal(err)
	}
	policy = newPolicy()
	state, found, err := LoadAgentControlMigration(root)
	if err != nil || !found || !state.MatchesEndpoint(rotated.AgentID, address) ||
		state.Epoch != rotated.Epoch || state.OperationID != rotated.OperationID ||
		state.SecurityRevision != rotated.SecurityRevision || state.SignerGeneration != rotated.SignerGeneration {
		t.Fatalf("restart lost the updated adoption: %+v, found %t, %v", state, found, err)
	}
	conflict := rotated
	conflict.OperationID = "conflicting-operation"
	staleRevision := rotated
	staleRevision.SecurityRevision--
	staleSigner := rotated
	staleSigner.SignerGeneration--
	for name, rejected := range map[string]ControlMigrationNotice{
		"previous epoch": first, "different operation": conflict,
		"stale revision": staleRevision, "stale signer": staleSigner,
	} {
		t.Run(name, func(t *testing.T) {
			if err := persist(t, rejected); err == nil {
				t.Fatal("offer was accepted")
			}
			if err := commit(t, policy, rejected); err == nil || policy.Mode() != TransportCompat {
				t.Fatal("strict notice was accepted")
			}
		})
	}
	if err := commit(t, policy, rotated); err != nil || newPolicy().Mode() != TransportStrict {
		t.Fatalf("strict notice for the current operation was not persisted: %v", err)
	}
}

func TestAgentMigrationConcurrentOffersAndStrictActivation(t *testing.T) {
	now := time.Now()
	oldNotice := testControlMigrationNotice(now, ControlMigrationOffer)
	oldOffer := verifyTestControlMigration(t, P256, oldNotice)
	primaryNotice := oldNotice
	primaryNotice.Epoch++
	primaryNotice.OperationID = "primary"
	primaryOffer := verifyTestControlMigration(t, MLDSA65, primaryNotice)
	competingNotice := primaryNotice
	competingNotice.OperationID = "competing"
	competingOffer := verifyTestControlMigration(t, MLDSA65, competingNotice)
	primaryNotice.Phase = ControlMigrationStrict
	primaryCommit := verifyTestControlMigration(t, MLDSA65, primaryNotice)
	const address = "http://panel.example.local:8080/prefix"

	for range 10 {
		root := t.TempDir()
		if err := PersistAgentControlMigration(root, address, oldOffer); err != nil {
			t.Fatal(err)
		}
		policy, err := NewTransportPolicy(root, TransportCompat, true)
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var primaryErr, competingErr, strictErr error
		var wg sync.WaitGroup
		wg.Go(func() {
			<-start
			primaryErr = PersistAgentControlMigration(root, address, primaryOffer)
		})
		wg.Go(func() {
			<-start
			competingErr = PersistAgentControlMigration(root, address, competingOffer)
		})
		wg.Go(func() {
			<-start
			strictErr = policy.ApplyAgentStrict(primaryCommit)
		})
		close(start)
		wg.Wait()
		if (primaryErr == nil) == (competingErr == nil) {
			t.Fatalf("expected exactly one operation adopted in the new epoch: %v and %v", primaryErr, competingErr)
		}
		floor, err := ReadTransportFloor(root)
		if err != nil {
			t.Fatal(err)
		}
		if primaryErr != nil && strictErr == nil || (strictErr == nil) != (floor == TransportStrict) {
			t.Fatalf("strict activation did not respect the persisted operation: primary %v, strict %v, floor %s", primaryErr, strictErr, floor)
		}
		state, found, err := LoadAgentControlMigration(root)
		if err != nil || !found || state.Epoch != primaryNotice.Epoch ||
			(primaryErr == nil && state.OperationID != primaryNotice.OperationID) ||
			(competingErr == nil && state.OperationID != competingNotice.OperationID) {
			t.Fatalf("persisted operation disagrees with the accepted offer: %+v, found %t, %v", state, found, err)
		}
	}
}
