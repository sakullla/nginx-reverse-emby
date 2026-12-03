//go:build !fast && !integration

package service

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestPKIProfileMigrationResumesRetirementAfterTrustRemoval(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("SQLite and vault recovery runs in the full test tier")
	}
	ctx := t.Context()
	now := time.Now().UTC().Truncate(time.Second)
	vaultSigner, old, active := pkiProfileAuthorities(t, now.Add(-time.Minute))
	old.Status, old.RetireDeadline = "retiring", &now
	active.Status = "active"
	old.CreatedAt, old.UpdatedAt = now, now
	active.CreatedAt, active.UpdatedAt = now, now
	settings := storage.PKISettingsRow{
		PKIDomainID: old.PKIDomainID, PKIEpoch: 1, SecurityRevision: 6,
		CALifetimeSeconds: int64((365 * 24 * time.Hour) / time.Second), EndpointLifetimeSeconds: 3600,
		AuditRetentionDays: 365, CreatedAt: now, UpdatedAt: now,
	}
	grant := PKILeaseGrant{
		PKIDomainID: settings.PKIDomainID, PKIEpoch: settings.PKIEpoch, InstanceID: "owner",
		LeaseTerm: strings.Repeat("a", 64), LeaseDeadline: now.Add(time.Hour),
	}
	job := PKICARotationJob{
		ID: "retirement-test", Phase: PKICARotationPhaseOverlap, State: PKICARotationStateRunning,
		CurrentGeneration: old.Generation, CurrentKeyFingerprint: "old-public-key", CurrentCertFingerprint: old.FingerprintSHA256,
		NewGeneration: active.Generation, NewKeyFingerprint: "new-public-key", NewCertFingerprint: active.FingerprintSHA256,
		PhaseStartedAt: now.Add(-PKIMaxCAOverlap), CutoverAt: now.Add(-PKIMaxCAOverlap), RetireDeadline: now,
	}
	payload := pkiAuthorityRuntimePayload{Rotation: job, Reason: "profile migration", OperatorID: "panel", Migration: true, KeyProfile: pkicrypto.MLDSA65}
	encoded, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	row := storage.PKILifecycleJobRow{
		ID: job.ID, OperationID: job.ID, PKIDomainID: settings.PKIDomainID, Kind: "ca_rotate",
		TargetType: "authority", TargetID: old.ID, Phase: job.Phase, State: storage.PKILifecycleJobStateRunning,
		RuntimeJSON: string(encoded), IdempotencyKey: job.ID, CreatedAt: now, UpdatedAt: now,
	}
	identity := storage.PKIIdentityRow{
		ID: "edge-identity", AgentID: "edge", PKIDomainID: settings.PKIDomainID, Kind: storage.PKIIdentityKindAgent,
		State: storage.PKIIdentityStateActive, CreatedAt: now, UpdatedAt: now,
	}
	leaf := issuePKIRetirementTestLeaf(t, now, active, vaultSigner, identity)
	root := t.TempDir()
	store, err := newServiceSQLiteStore(t, root)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: identity.AgentID, Name: "edge", AgentToken: "edge-token"}); err != nil {
		t.Fatal(err)
	}

	var published []PKISignedSecuritySnapshot
	newRuntime := func(destroyer PKIAuthorityKeyDestroyer) *PKIAuthorityRuntime {
		return &PKIAuthorityRuntime{
			store: store, lease: pkiRetirementLease{grant}, clock: func() time.Time { return now }, heartbeatInterval: time.Second,
			snapshotSigner: &PKIVaultSecuritySnapshotSigner{signer: vaultSigner, random: rand.Reader},
			snapshotPublisher: pkiRetirementPublisherFunc(func(_ context.Context, snapshot PKISignedSecuritySnapshot, _ []string) error {
				published = append(published, snapshot)
				return nil
			}),
			tasks: &TaskService{}, keyDestroyer: destroyer,
		}
	}
	interrupted := errors.New("injected interruption during key destruction")
	runtime := newRuntime(pkiRetirementDestroyerFunc(func(string, string, int64, string) error { return interrupted }))
	initial := storage.PKICanonicalState{Settings: &settings, Authorities: []storage.PKIAuthorityRow{old, active}}
	signed, err := runtime.signProjectedSnapshot(ctx, initial, initial.Authorities, active, settings.SecurityRevision)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := storagePKISecuritySnapshot(initial, signed)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.WithPKITransaction(ctx, func(tx *storage.PKITransaction) error {
		if err := tx.CreatePKISettings(ctx, settings); err != nil {
			return err
		}
		if err := tx.CreatePKIInstanceLease(ctx, storage.PKIInstanceLeaseRow{
			PKIDomainID: grant.PKIDomainID, PKIEpoch: grant.PKIEpoch, InstanceID: grant.InstanceID,
			LeaseTerm: grant.LeaseTerm, LeaseDeadline: grant.LeaseDeadline, State: storage.PKIInstanceLeaseStateHeld, UpdatedAt: now,
		}); err != nil {
			return err
		}
		for _, authority := range initial.Authorities {
			if err := tx.CreatePKIAuthority(ctx, authority); err != nil {
				return err
			}
		}
		if err := tx.CreatePKIIdentity(ctx, identity); err != nil {
			return err
		}
		if err := tx.CreatePKICertificate(ctx, leaf); err != nil {
			return err
		}
		if err := tx.SetPKIIdentityCurrentCertificate(ctx, identity.ID, leaf.ID, now); err != nil {
			return err
		}
		snapshotRow := pkiProfileSnapshotRow(t, snapshot)
		snapshotRow.UpdatedAt = now
		if err := tx.SavePKISecuritySnapshot(ctx, *snapshotRow); err != nil {
			return err
		}
		return tx.CreatePKILifecycleJob(ctx, row)
	}); err != nil {
		t.Fatal(err)
	}
	load := func() storage.PKICanonicalState {
		t.Helper()
		state, err := store.LoadPKICanonicalState(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return state
	}
	acknowledge := func(revision int64, generations ...int64) {
		t.Helper()
		ack, err := json.Marshal(storage.PKISecurityAcknowledgement{
			PKIDomainID: settings.PKIDomainID, PKIEpoch: settings.PKIEpoch, FormatVersion: pkicrypto.SnapshotV2,
			SecurityRevision: revision, Full: true, CertificateID: leaf.ID, TrustGenerations: generations,
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := store.WithPKITransaction(ctx, func(tx *storage.PKITransaction) error {
			return tx.SavePKISecurityAcknowledgement(ctx, identity.AgentID, string(ack), now)
		}); err != nil {
			t.Fatal(err)
		}
	}

	// Force an optimistic decision to retire, then let the transaction check
	// the actual persisted participants before it removes trust.
	next, action, err := AdvancePKICARotation(job, PKICARotationInput{Now: now, HeartbeatInterval: time.Second, RequireAllParticipants: true})
	if err != nil || !action.RemoveOldTrust {
		t.Fatalf("produce retirement decision: %+v, %v", action, err)
	}
	if err := runtime.commitNormalTransition(ctx, load(), row, payload, next, action, old, active); !errors.Is(err, ErrPKILifecycleConflict) {
		t.Fatalf("retirement without the current dual-trust acknowledgement: %v", err)
	}
	acknowledge(settings.SecurityRevision, old.Generation, active.Generation)
	if err := runtime.ReconcilePending(ctx); !errors.Is(err, interrupted) {
		t.Fatalf("first key destruction attempt: %v", err)
	}
	committed := load()
	retired, _ := authorityByGeneration(committed.Authorities, old.Generation)
	retireRow, _ := findPKILifecycleRow(committed, job.ID)
	retireSnapshot, err := storage.ValidateCanonicalPKISecuritySnapshot(committed)
	if err != nil || retireRow.Phase != PKICARotationPhaseRetire || retired.Status != "retired" ||
		retired.PrivateKeyDestroyPendingAt == nil || retired.PrivateKeyDestroyedAt != nil || retired.EncryptedKeyRef == nil ||
		retireSnapshot.SecurityRevision != settings.SecurityRevision+1 || retireSnapshot.LegacyProjection != nil ||
		!slices.Equal(pkiSecurityTrustGenerations(retireSnapshot), []int64{active.Generation}) || len(published) != 1 ||
		!slices.Equal(published[0].TrustGenerations, []int64{active.Generation}) {
		t.Fatalf("first retirement step did not commit exactly once: root=%s phase=%s revision=%d publications=%d error=%v",
			retired.Status, retireRow.Phase, retireSnapshot.SecurityRevision, len(published), err)
	}
	if _, err := vaultSigner.LoadSigner(ctx, old); err != nil {
		t.Fatalf("old key should still be present after the interrupted vault operation: %v", err)
	}

	acknowledge(retireSnapshot.SecurityRevision, active.Generation)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = storage.NewStore(storage.StoreConfig{Driver: "sqlite", DataRoot: root, LocalAgentID: "local", SkipBootstrapSchema: true})
	if err != nil {
		t.Fatal(err)
	}
	vault := vaultSigner.vault.(*PKIVault)
	runtime = newRuntime(pkiRetirementDestroyerFunc(func(reference, domain string, generation int64, purpose string) error {
		if err := vault.DestroyCAKey(reference, domain, generation, purpose); err != nil {
			return err
		}
		return interrupted
	}))
	if err := runtime.reconcileNormal(ctx, job.ID); !errors.Is(err, interrupted) {
		t.Fatalf("retirement did not resume key destruction after reopening SQLite: %v", err)
	}
	pending, _ := authorityByGeneration(load().Authorities, old.Generation)
	if pending.PrivateKeyDestroyedAt != nil || pending.EncryptedKeyRef == nil {
		t.Fatal("interrupted vault deletion unexpectedly recorded completion in SQLite")
	}
	if _, err := vaultSigner.LoadSigner(ctx, old); !errors.Is(err, ErrPKIEnrollmentAuthorityUnavailable) {
		t.Fatalf("interrupted destruction did not remove the vault key: %v", err)
	}
	runtime = newRuntime(vault)
	if err := runtime.ReconcilePending(ctx); err != nil {
		t.Fatal(err)
	}
	finished := load()
	retired, _ = authorityByGeneration(finished.Authorities, old.Generation)
	finishedRow, _ := findPKILifecycleRow(finished, job.ID)
	if finishedRow.State != storage.PKILifecycleJobStateSucceeded || retired.PrivateKeyDestroyedAt == nil ||
		retired.EncryptedKeyRef != nil ||
		finished.Settings.SecurityRevision != retireSnapshot.SecurityRevision ||
		finished.SecuritySnapshot.SnapshotJSON != committed.SecuritySnapshot.SnapshotJSON || len(published) != 1 {
		t.Fatalf("retirement replay changed committed trust or did not finish: state=%s revision=%d publications=%d",
			finishedRow.State, finished.Settings.SecurityRevision, len(published))
	}
}

func issuePKIRetirementTestLeaf(t *testing.T, now time.Time, authority storage.PKIAuthorityRow, vaultSigner *PKIVaultAuthoritySigner, identity storage.PKIIdentityRow) storage.PKICertificateRow {
	t.Helper()
	key, err := pkicrypto.GenerateKey(pkicrypto.MLDSA65, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := parsePKIEnrollmentCSR(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})))
	if err != nil {
		t.Fatal(err)
	}
	issuer, err := vaultSigner.LoadSigner(t.Context(), authority)
	if err != nil {
		t.Fatal(err)
	}
	binding, err := newPKIIdentityBinding(identity.PKIDomainID, identity.Kind, identity.AgentID, "", storage.PKICertificatePurposeClient, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := issuePKIIdentityCertificate(rand.Reader, now, time.Hour, authority, false, issuer, csr, binding)
	if err != nil {
		t.Fatal(err)
	}
	leaf.ID, leaf.IdentityID, leaf.CreatedAt, leaf.UpdatedAt = "edge-certificate", identity.ID, now, now
	return leaf
}

type pkiRetirementLease struct{ grant PKILeaseGrant }

func (l pkiRetirementLease) RequirePKILease(context.Context) (PKILeaseGrant, error) {
	return l.grant, nil
}

type pkiRetirementPublisherFunc func(context.Context, PKISignedSecuritySnapshot, []string) error

func (f pkiRetirementPublisherFunc) PublishPKISecuritySnapshot(ctx context.Context, snapshot PKISignedSecuritySnapshot, agents []string) error {
	return f(ctx, snapshot, agents)
}

type pkiRetirementDestroyerFunc func(string, string, int64, string) error

func (f pkiRetirementDestroyerFunc) DestroyCAKey(reference, domain string, generation int64, purpose string) error {
	return f(reference, domain, generation, purpose)
}
