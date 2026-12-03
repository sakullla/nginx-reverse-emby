//go:build !integration

package service

import (
	"context"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/url"
	"slices"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func TestPKIProfileMigrationPersistsCompatibleSignedSnapshots(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC().Truncate(time.Second)
	vaultSigner, legacy, modern := pkiProfileAuthorities(t, now)
	legacy.Status = "active"
	modern.Status = "prepared"
	state := storage.PKICanonicalState{
		Settings: &storage.PKISettingsRow{PKIDomainID: legacy.PKIDomainID},
		Identities: []storage.PKIIdentityRow{
			{ID: "revoked-identity", State: storage.PKIIdentityStateRevoked},
		},
	}
	signer := &PKIVaultSecuritySnapshotSigner{signer: vaultSigner, random: rand.Reader}
	write := func(authorities []storage.PKIAuthorityRow, signingAuthority storage.PKIAuthorityRow) storage.PKISecuritySnapshot {
		t.Helper()
		state.Settings.SecurityRevision++
		state.Authorities = authorities
		generations, roots := projectedPKITrustRoots(authorities)
		unsigned := PKIUnsignedSecuritySnapshot{
			PKIDomainID: state.Settings.PKIDomainID,
			Version: PKISecuritySnapshotVersion{
				Version: PKISecurityVersion{SecurityRevision: state.Settings.SecurityRevision}, Full: true,
			},
			IssuedAt: now, TrustGenerations: generations, TrustRoots: roots,
			RevokedIdentityIDs: []string{"revoked-identity"},
		}
		signed, err := signer.SignPKIProjectedSecuritySnapshot(t.Context(), unsigned, authorities, signingAuthority)
		if err != nil {
			t.Fatal(err)
		}
		snapshot, err := storagePKISecuritySnapshot(state, signed)
		if err != nil {
			t.Fatal(err)
		}
		state.SecuritySnapshot = pkiProfileSnapshotRow(t, snapshot)
		persisted, err := storage.ValidateCanonicalPKISecuritySnapshot(state)
		if err != nil {
			t.Fatal(err)
		}
		return persisted
	}

	prepared := write([]storage.PKIAuthorityRow{legacy, modern}, legacy)
	legacyView, modernView := prepared.AgentProjections()
	if legacyView == nil || modernView == nil || !slices.Equal(pkiSecurityTrustGenerations(*legacyView), []int64{1}) ||
		!slices.Equal(pkiSecurityTrustGenerations(*modernView), []int64{1, 2}) ||
		legacyView.FormatVersion != pkicrypto.SnapshotLegacy || modernView.FormatVersion != pkicrypto.SnapshotV2 ||
		legacyView.LegacyProjection != nil || modernView.LegacyProjection != nil {
		t.Fatalf("incompatible prepared trust views: legacy = %+v, modern = %+v", legacyView, modernView)
	}
	for _, view := range []*storage.PKISecuritySnapshot{legacyView, modernView} {
		ack := storage.PKISecurityAcknowledgement{
			FormatVersion: view.FormatVersion, PKIDomainID: view.PKIDomainID, PKIEpoch: view.PKIEpoch,
			SecurityRevision: view.SecurityRevision, Full: view.Full, CertificateID: "credential",
			TrustGenerations: pkiSecurityTrustGenerations(*view),
		}
		if err := validatePKISecurityAcknowledgementForState(state, "agent", ack); err != nil {
			t.Fatal(err)
		}
		ack.FormatVersion = pkicrypto.SnapshotLegacy
		if view == modernView && validatePKISecurityAcknowledgementForState(state, "agent", ack) == nil {
			t.Fatal("legacy acknowledgement accepted modern trust")
		}
	}
	for _, projection := range []string{"canonical", "legacy"} {
		tampered := prepared
		if projection == "canonical" {
			tampered.Signature = slices.Clone(prepared.Signature)
			tampered.Signature[0] ^= 1
		} else {
			legacy := *prepared.LegacyProjection
			legacy.RevokedIdentityIDs = nil
			tampered.LegacyProjection = &legacy
		}
		state.SecuritySnapshot = pkiProfileSnapshotRow(t, tampered)
		if _, err := storage.ValidateCanonicalPKISecuritySnapshot(state); !errors.Is(err, storage.ErrPKIInvariant) {
			t.Fatalf("tampered %s snapshot accepted: %v", projection, err)
		}
	}

	legacy.Status = "retiring"
	deadline := now.Add(PKIMaxCAOverlap)
	legacy.RetireDeadline = &deadline
	modern.Status = "active"
	overlap := write([]storage.PKIAuthorityRow{legacy, modern}, modern)
	legacyView, modernView = overlap.AgentProjections()
	if legacyView == nil || modernView == nil || legacyView.SignerGeneration != 1 ||
		legacyView.TrustRoots[0].Status != "active" || legacyView.TrustRoots[0].RetireDeadline != nil ||
		legacyView.MigrationProof != nil || modernView.SignerGeneration != 2 ||
		modernView.TrustRoots[0].RetireDeadline == nil || !modernView.TrustRoots[0].RetireDeadline.Equal(deadline) ||
		modernView.MigrationProof == nil || modernView.MigrationProof.SignerGeneration != 1 {
		t.Fatal("invalid signed overlap profiles")
	}
	for _, corruption := range []string{"remove proof", "tamper proof", "extend deadline"} {
		tampered := overlap
		switch corruption {
		case "remove proof":
			tampered.MigrationProof = nil
		case "tamper proof":
			proof := *overlap.MigrationProof
			proof.Signature = slices.Clone(proof.Signature)
			proof.Signature[0] ^= 1
			tampered.MigrationProof = &proof
		case "extend deadline":
			tampered.TrustRoots = slices.Clone(overlap.TrustRoots)
			later := deadline.Add(time.Second)
			tampered.TrustRoots[0].RetireDeadline = &later
		}
		state.SecuritySnapshot = pkiProfileSnapshotRow(t, tampered)
		if _, err := storage.ValidateCanonicalPKISecuritySnapshot(state); !errors.Is(err, storage.ErrPKIInvariant) {
			t.Fatalf("invalid migration projection (%s) accepted: %v", corruption, err)
		}
	}
	legacy.Status = "retired"
	legacy.RetireDeadline = nil
	retired := write([]storage.PKIAuthorityRow{legacy, modern}, modern)
	legacyView, modernView = retired.AgentProjections()
	if legacyView != nil || modernView == nil || modernView.MigrationProof != nil ||
		!slices.Equal(pkiSecurityTrustGenerations(*modernView), []int64{2}) {
		t.Fatal("retired legacy authority remained on the wire")
	}
}

func TestPKIMLDSAVaultAndBackupPreserveAuthorityProfile(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC().Truncate(time.Second)
	vaultSigner, legacy, modern := pkiProfileAuthorities(t, now)
	modern.Status = "active"
	legacy.Status = "retired"
	if profile, migration, err := pkiRotationKeyProfile(modern, ""); err != nil || migration || profile != pkicrypto.MLDSA65 {
		t.Fatalf("emergency replacement would change profile: %q, %t, %v", profile, migration, err)
	}
	if _, _, err := pkiRotationKeyProfile(modern, pkicrypto.P256); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("rotation accepted profile downgrade: %v", err)
	}
	privateSigner, err := vaultSigner.LoadSigner(t.Context(), modern)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8, err := x509.MarshalPKCS8PrivateKey(privateSigner)
	if err != nil {
		t.Fatal(err)
	}
	defer clear(pkcs8)
	state := storage.PKICanonicalState{Authorities: []storage.PKIAuthorityRow{legacy, modern}}
	if err := validatePKIBackupAuthorityKeys(state, []PKIBackupAuthorityKey{{AuthorityID: modern.ID, Generation: modern.Generation, PKCS8: pkcs8}}); err != nil {
		t.Fatal(err)
	}
	legacy.Status = "active"
	current := PKIBackupTargetState{SnapshotFormat: pkicrypto.SnapshotV2, ActiveKeyProfile: pkicrypto.MLDSA65}
	if err := validatePKIBackupProfileContinuity(current, storage.PKICanonicalState{Authorities: []storage.PKIAuthorityRow{legacy}}); !errors.Is(err, ErrPKIBackupActivation) {
		t.Fatalf("protected restore accepted profile downgrade: %v", err)
	}
	state.Settings = &storage.PKISettingsRow{PKIDomainID: modern.PKIDomainID}
	current.PKIDomainID = state.Settings.PKIDomainID
	current.ActiveSignerFingerprint = modern.FingerprintSHA256
	if err := validatePKIBackupProfileContinuity(current, state); err != nil {
		t.Fatalf("protected restore rejected a related modern snapshot: %v", err)
	}
	current.ActiveSignerFingerprint = legacy.FingerprintSHA256
	if err := validatePKIBackupProfileContinuity(current, state); !errors.Is(err, ErrPKIBackupActivation) {
		t.Fatalf("protected restore accepted a different modern signer: %v", err)
	}

	uri, err := url.Parse("spiffe://" + modern.PKIDomainID + "/agent/edge")
	if err != nil {
		t.Fatal(err)
	}
	leafKey, err := pkicrypto.GenerateKey(pkicrypto.MLDSA65, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: uri.String()}, URIs: []*url.URL{uri},
	}, leafKey)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := parsePKIEnrollmentCSR(string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: encoded})))
	if err != nil {
		t.Fatal(err)
	}
	binding, err := newPKIIdentityBinding(modern.PKIDomainID, storage.PKIIdentityKindAgent, "edge", "", storage.PKICertificatePurposeClient, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := validatePKIEnrollmentCSRBinding(csr, binding, false); err != nil {
		t.Fatal(err)
	}
	leaf, err := issuePKIIdentityCertificate(rand.Reader, now, time.Hour, modern, false, privateSigner, csr, binding)
	if err != nil {
		t.Fatal(err)
	}
	leafCertificate, err := parsePKIAuthorityCertificate(leaf.CertificatePEM)
	if err != nil {
		t.Fatal(err)
	}
	root, err := parsePKIAuthorityCertificate(modern.CertificatePEM)
	if err != nil {
		t.Fatal(err)
	}
	if leafCertificate.SignatureAlgorithm != x509.MLDSA65 || pkicrypto.KeyProfile(leafCertificate.PublicKey) != pkicrypto.MLDSA65 ||
		leafCertificate.CheckSignatureFrom(root) != nil {
		t.Fatal("enrollment did not yield a valid ML-DSA-65 chain")
	}
}

func TestPKIProfileMigrationWaitsForOfflineParticipants(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	job := PKICARotationJob{
		ID: "migration", Phase: PKICARotationPhaseDistributeTrust, State: PKICARotationStateRunning,
		CurrentGeneration: 1, CurrentKeyFingerprint: "old-key", CurrentCertFingerprint: "old-cert",
		NewGeneration: 2, AckDeadline: now,
	}
	input := PKICARotationInput{
		Now: now, HeartbeatInterval: time.Second, RequireAllParticipants: true,
		Participants: []PKICARotationParticipant{
			{IdentityID: "offline", CanReceiveRevision: true},
			{IdentityID: "online", CanReceiveRevision: true, LastHeartbeatAt: now, TrustAcked: true},
		},
	}
	next, action, err := AdvancePKICARotation(job, input)
	if err != nil || next.State != PKICARotationStateBlocked || action.RequestReissue ||
		!slices.Equal(next.BlockedIdentityIDs, []string{"offline"}) {
		t.Fatalf("unexpected offline cutover state: next=%+v action=%+v error=%v", next, action, err)
	}
	input.Participants[0].TrustAcked = true
	next, action, err = AdvancePKICARotation(next, input)
	if err != nil || next.Phase != PKICARotationPhaseReissue || !action.RequestReissue {
		t.Fatalf("trust acknowledgement did not resume migration: next=%+v action=%+v error=%v", next, action, err)
	}
}

func TestPKIProfileMigrationRechecksAcknowledgementsAtRetirement(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	job := PKICARotationJob{
		ID: "migration", Phase: PKICARotationPhaseOverlap, State: PKICARotationStateRunning,
		CurrentGeneration: 1, CurrentKeyFingerprint: "old-key", CurrentCertFingerprint: "old-cert",
		NewGeneration: 2, CutoverAt: now.Add(-PKIMaxCAOverlap), RetireDeadline: now,
	}
	input := PKICARotationInput{
		Now: now, HeartbeatInterval: time.Second, RequireAllParticipants: true,
		Participants: []PKICARotationParticipant{
			{IdentityID: "old-runner", CanReceiveRevision: true},
			{IdentityID: "ready", CutoverAcked: true},
		},
	}
	next, action, err := AdvancePKICARotation(job, input)
	if err != nil || next.State != PKICARotationStateBlocked || action.RemoveOldTrust ||
		!action.RequestCutover || !next.RetireDeadline.Equal(job.RetireDeadline) ||
		!slices.Equal(next.BlockedIdentityIDs, []string{"old-runner"}) {
		t.Fatalf("unmigrated identity did not hold old signer at original deadline: next=%+v action=%+v error=%v", next, action, err)
	}
	input.Participants[0].Revoked = true
	next, action, err = AdvancePKICARotation(next, input)
	if err != nil || next.Phase != PKICARotationPhaseRetire || !action.RemoveOldTrust || !action.DestroyOldPrivateKey {
		t.Fatalf("explicit revocation did not unblock retirement: next=%+v action=%+v error=%v", next, action, err)
	}
}

func pkiProfileAuthorities(t *testing.T, now time.Time) (*PKIVaultAuthoritySigner, storage.PKIAuthorityRow, storage.PKIAuthorityRow) {
	t.Helper()
	root := t.TempDir()
	vault, err := OpenPKIVault(PKIVaultConfig{DataRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	generator, err := NewPKIVaultAuthorityGenerator(PKIVaultAuthorityGeneratorOptions{
		Vault: vault, PKIDomainID: "pki-profile-test", Clock: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	generate := func(generation int64, profile string) storage.PKIAuthorityRow {
		t.Helper()
		material, err := generatePKIAuthorityWithProfile(context.Background(), generator, generation, "profile test", profile)
		if err != nil {
			t.Fatal(err)
		}
		return storage.PKIAuthorityRow{
			ID: pkiRuntimeAuthorityID("pki-profile-test", generation), PKIDomainID: "pki-profile-test", Generation: generation,
			CertificatePEM: material.CertificatePEM, EncryptedKeyRef: &material.KeyReference,
			FingerprintSHA256: material.CertificateFingerprint, NotBefore: material.NotBefore, NotAfter: material.NotAfter,
		}
	}
	legacy := generate(1, pkicrypto.P256)
	modern := generate(2, pkicrypto.MLDSA65)
	vault.Close()
	reopened, err := OpenPKIVault(PKIVaultConfig{DataRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(reopened.Close)
	signer, err := NewPKIVaultAuthoritySigner(reopened)
	if err != nil {
		t.Fatal(err)
	}
	return signer, legacy, modern
}

func pkiProfileSnapshotRow(t *testing.T, snapshot storage.PKISecuritySnapshot) *storage.PKISecuritySnapshotRow {
	t.Helper()
	encoded, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	return &storage.PKISecuritySnapshotRow{
		PKIDomainID: snapshot.PKIDomainID, PKIEpoch: snapshot.PKIEpoch,
		SecurityRevision: snapshot.SecurityRevision, SnapshotJSON: string(encoded),
	}
}
