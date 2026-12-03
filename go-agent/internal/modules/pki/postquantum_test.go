//go:build !fast && !integration

package pki

import (
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

func TestMLDSAIdentityTrustTransitionAndRestart(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	dataRoot := t.TempDir()
	store, err := NewStore(dataRoot, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	legacy := newTestAuthority(t, now, "legacy-root", 1)
	key, err := pkicrypto.GenerateKey(pkicrypto.MLDSA65, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	modern := newTestAuthorityWithKey(t, now, "modern-root", 2, key, x509.MLDSA65, nil)
	const domain = "domain-a"
	legacySnapshot := legacy.snapshot(t, domain, 0, 1, true, nil, nil, now)
	if _, err := store.ApplySecuritySnapshot(legacySnapshot); err != nil {
		t.Fatal(err)
	}
	expectation := CredentialExpectation{DomainID: domain, AgentID: "agent-a", Kind: model.PKIIdentityKindAgent, Purpose: model.PKICertificatePurposeClient}
	spec := EnrollmentSpec{
		StorageIdentity: "agent", DomainID: domain, AgentID: expectation.AgentID, Kind: expectation.Kind, Purpose: expectation.Purpose,
	}
	oldPending, err := store.PrepareEnrollment(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	legacyCredential := legacy.issueCredential(t, oldPending, expectation, "identity-a", "legacy-certificate", now)
	if _, err := store.ActivateCredential(t.Context(), ActivateRequest{
		StorageIdentity: "agent", RequestID: oldPending.Request.RequestID, Credential: legacyCredential,
		Security: legacySnapshot, Expectation: expectation,
	}); err != nil {
		t.Fatalf("activate P-256 credential and persist legacy acknowledgement: %v", err)
	}

	prepared := modern.root
	prepared.Status = "prepared"
	changedProjection := signV2Fixture(t, legacy, legacySnapshot, []model.PKITrustRoot{legacy.root, prepared}, 1, []string{"unrelated"})
	if _, err := store.ApplySecuritySnapshot(changedProjection); !errors.Is(err, ErrSecurityInvalid) {
		t.Fatalf("same-revision upgrade silently changed the legacy payload: %v", err)
	}
	preparedSnapshot := signV2Fixture(t, legacy, legacySnapshot, []model.PKITrustRoot{legacy.root, prepared}, 1, nil)
	if _, err := store.ApplySecuritySnapshot(preparedSnapshot); err != nil {
		t.Fatalf("upgrade an already accepted legacy projection at the same revision: %v", err)
	}
	store, err = NewStore(dataRoot, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("reopen same-revision mixed history: %v", err)
	}
	stored, err := store.LoadSecuritySnapshot()
	if err != nil || stored.Snapshot.FormatVersion != pkicrypto.SnapshotV2 {
		t.Fatalf("version-two prepared snapshot did not survive restart: %v", err)
	}
	ack, err := store.SecurityAcknowledgement("agent")
	if err != nil || ack.FormatVersion != pkicrypto.SnapshotV2 || !slices.Equal(ack.TrustGenerations, []int64{1, 2}) {
		t.Fatalf("durable acknowledgement did not follow the augmented trust set: %+v %v", ack, err)
	}
	activeProfile, err := EnrollmentKeyProfile(stored.Snapshot, 0)
	if err != nil || activeProfile != "" {
		t.Fatalf("legacy renewal changed before cutover: %q, %v", activeProfile, err)
	}
	preparedProfile, err := EnrollmentKeyProfile(stored.Snapshot, 2)
	if err != nil || preparedProfile != pkicrypto.MLDSA65 {
		t.Fatalf("prepared generation did not select ML-DSA-65: %q, %v", preparedProfile, err)
	}

	spec.KeyProfile = preparedProfile
	pending, err := store.PrepareEnrollment(t.Context(), spec)
	if err != nil {
		t.Fatal(err)
	}
	csr, err := parseCSRPEM([]byte(pending.Request.CSRPEM))
	if err != nil || csr.SignatureAlgorithm != x509.MLDSA65 || csr.CheckSignature() != nil {
		t.Fatalf("expected a signed ML-DSA-65 CSR: %v", err)
	}
	credential := modern.issueCredential(t, pending, expectation, "identity-a", "certificate-a", now)
	if _, err := store.ActivateCredential(t.Context(), ActivateRequest{
		StorageIdentity: "agent", RequestID: pending.Request.RequestID, Credential: credential,
		Security: preparedSnapshot, Expectation: expectation,
	}); err != nil {
		t.Fatalf("activate the prepared generation's leaf: %v", err)
	}

	retiring := legacy.root
	retiring.Status = "retiring"
	activeSnapshot := signV2Fixture(t, modern, legacySnapshot, []model.PKITrustRoot{retiring, modern.root}, 2, nil)
	if _, err := store.ApplySecuritySnapshot(activeSnapshot); err != nil {
		t.Fatalf("activate the previously trusted ML-DSA-65 signer: %v", err)
	}
	store, err = NewStore(dataRoot, WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	newerLegacy := legacy.snapshot(t, domain, 0, 3, true, nil, nil, now)
	if _, err := store.ApplySecuritySnapshot(newerLegacy); !errors.Is(err, ErrSecurityDowngrade) {
		t.Fatalf("legacy downgrade after restart = %v", err)
	}
	replacementKey, err := pkicrypto.GenerateKey(pkicrypto.MLDSA65, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	replacement := newTestAuthorityWithKey(t, now, "replacement-root", 3, replacementKey, x509.MLDSA65, nil)
	selfSigned := signV2Fixture(t, replacement, legacySnapshot, []model.PKITrustRoot{replacement.root}, 3, nil)
	if _, err := store.ApplySecuritySnapshot(selfSigned); !errors.Is(err, ErrSecurityInvalid) {
		t.Fatalf("untrusted self-signed replacement = %v", err)
	}
	var tlsConfig tls.Config
	if _, err := store.InstallTLSCertificate("agent", &tlsConfig); err != nil {
		t.Fatalf("restore the ML-DSA-65 credential after restart: %v", err)
	}
	installed, err := tlsConfig.GetClientCertificate(&tls.CertificateRequestInfo{})
	if err != nil || installed.Leaf.SignatureAlgorithm != x509.MLDSA65 {
		t.Fatalf("install an ML-DSA-65 leaf = %v", err)
	}
	revocation := signV2Fixture(t, modern, legacySnapshot, activeSnapshot.TrustRoots, 3, []string{credential.IdentityID})
	if _, err := store.ApplySecuritySnapshot(revocation); err != nil {
		t.Fatalf("verify ML-DSA-65 revocation: %v", err)
	}
	if _, err := store.LoadActiveCredential("agent"); !errors.Is(err, ErrCredentialInvalid) {
		t.Fatalf("revoked credential still available: %v", err)
	}
	if _, err := store.ApplySecuritySnapshot(activeSnapshot); !errors.Is(err, ErrSecurityDowngrade) {
		t.Fatalf("pre-revocation replay not rejected: %v", err)
	}
	if _, err := NewStore(dataRoot, WithClock(func() time.Time { return now })); err != nil {
		t.Fatalf("reopen signed revocation history: %v", err)
	}
}

func TestPreviouslyAdmittedLegacyAgentVerifiesSignedMigrationAndRetirement(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	dataRoot := t.TempDir()
	store, err := NewStore(dataRoot, WithClock(clock))
	if err != nil {
		t.Fatal(err)
	}
	legacy := newTestAuthority(t, now, "legacy-root", 1)
	key, err := pkicrypto.GenerateKey(pkicrypto.MLDSA65, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	modern := newTestAuthorityWithKey(t, now, "modern-root", 2, key, x509.MLDSA65, nil)
	const domain = "domain-a"
	legacyView := legacy.snapshot(t, domain, 0, 7, true, nil, nil, now)
	expectation := CredentialExpectation{DomainID: domain, AgentID: "agent-a", Kind: model.PKIIdentityKindAgent, Purpose: model.PKICertificatePurposeClient}
	pending := prepareKnownAgent(t, store, expectation)
	oldCredential := legacy.issueCredential(t, pending, expectation, "already-admitted", "legacy-certificate", now)
	if _, err := store.ActivateCredential(t.Context(), ActivateRequest{
		StorageIdentity: "agent", RequestID: pending.Request.RequestID, Credential: oldCredential,
		Security: legacyView, Expectation: expectation,
	}); err != nil {
		t.Fatalf("persist the old projection from overlap enrollment: %v", err)
	}

	deadline := now.Add(time.Hour)
	retiring := legacy.root
	retiring.Status = "retiring"
	retiring.RetireDeadline = &deadline
	active := signV2Fixture(t, modern, legacyView, []model.PKITrustRoot{retiring, modern.root}, 7, nil)
	if _, err := store.ApplySecuritySnapshot(active); !errors.Is(err, ErrSecurityInvalid) {
		t.Fatalf("unknown active ML-DSA root without prior trust or a proof = %v", err)
	}
	proofSignature, err := pkicrypto.SignSnapshotMigration(rand.Reader, legacy.key, v2FixturePayload(t, active))
	if err != nil {
		t.Fatal(err)
	}
	active.MigrationProof = &model.PKISnapshotMigrationProof{SignerGeneration: 1, Signature: proofSignature}
	differentRevision := signV2Fixture(t, modern, active, active.TrustRoots, 8, nil)
	if _, err := store.ApplySecuritySnapshot(differentRevision); !errors.Is(err, ErrSecurityInvalid) {
		t.Fatalf("valid migration proof replay from another revision = %v", err)
	}
	if _, err := store.ApplySecuritySnapshot(active); err != nil {
		t.Fatalf("authorize the already-active root from the same legacy revision: %v", err)
	}
	store, err = NewStore(dataRoot, WithClock(clock))
	if err != nil {
		t.Fatalf("reopen durable legacy-to-active transition: %v", err)
	}
	ack, err := store.SecurityAcknowledgement("agent")
	if err != nil || ack.FormatVersion != pkicrypto.SnapshotV2 || ack.CertificateID != oldCredential.CertificateID {
		t.Fatalf("modern reader lost the old leaf during overlap: %+v %v", ack, err)
	}
	extendedDeadline := deadline.Add(time.Hour)
	extended := retiring
	extended.RetireDeadline = &extendedDeadline
	extendedView := signV2Fixture(t, modern, legacyView, []model.PKITrustRoot{extended, modern.root}, 8, nil)
	if _, err := store.ApplySecuritySnapshot(extendedView); !errors.Is(err, ErrSecurityInvalid) {
		t.Fatalf("extension of the signed retirement deadline = %v", err)
	}
	now = deadline
	if _, err := store.LoadActiveCredential("agent"); !errors.Is(err, ErrCredentialInvalid) {
		t.Fatalf("otherwise unexpired legacy credential remained usable at retirement: %v", err)
	}
	state, err := store.LoadSecuritySnapshot()
	if err != nil || state.Snapshot.FormatVersion != pkicrypto.SnapshotV2 || state.Snapshot.MigrationProof == nil {
		t.Fatalf("last verified transition was lost with legacy credential expiry: %+v %v", state.Snapshot.MigrationProof, err)
	}
}

func TestPendingClientProbeReplaysOnlyPreviouslyIssuedRetiringCredential(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.UTC)
	rootDir := t.TempDir()
	clock := WithClock(func() time.Time { return now })
	store, err := NewStore(rootDir, clock)
	if err != nil {
		t.Fatal(err)
	}
	makeAuthority := func(name string, generation int64) testAuthority {
		key, err := pkicrypto.GenerateKey(pkicrypto.MLDSA65, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return newTestAuthorityWithKey(t, now, name, generation, key, x509.MLDSA65, nil)
	}
	previous := makeAuthority("previous", 1)
	next := makeAuthority("next", 2)
	template := model.PKISecuritySnapshot{PKIDomainID: "trial-domain", PKIEpoch: 1, Full: true, IssuedAt: now}
	prepared := next.root
	prepared.Status = "prepared"
	preparation := signV2Fixture(t, previous, template, []model.PKITrustRoot{previous.root, prepared}, 1, nil)
	if _, err := store.ApplySecuritySnapshot(preparation); err != nil {
		t.Fatal(err)
	}
	expectation := CredentialExpectation{
		DomainID: template.PKIDomainID, AgentID: "agent-a", Kind: model.PKIIdentityKindAgent, Purpose: model.PKICertificatePurposeClient,
	}
	prepare := func(identity string) PendingEnrollment {
		pending, err := store.PrepareEnrollment(t.Context(), EnrollmentSpec{
			StorageIdentity: identity, DomainID: expectation.DomainID, AgentID: expectation.AgentID,
			Kind: expectation.Kind, Purpose: expectation.Purpose, KeyProfile: pkicrypto.MLDSA65,
		})
		if err != nil {
			t.Fatal(err)
		}
		return pending
	}
	before := prepare("agent")
	early := previous.issueCredential(t, before, expectation, "agent-identity", "early", now)
	now = now.Add(2 * time.Minute)
	retiring := previous.root
	deadline := now.Add(10 * time.Minute)
	retiring.Status, retiring.RetireDeadline = "retiring", &deadline
	template.IssuedAt = now
	promoted := signV2Fixture(t, next, template, []model.PKITrustRoot{retiring, next.root}, 2, nil)
	if _, err := store.ApplySecuritySnapshot(promoted); err != nil {
		t.Fatal(err)
	}
	store, err = NewStore(rootDir, clock)
	if err != nil {
		t.Fatal(err)
	}
	request := ActivateRequest{
		StorageIdentity: before.StorageIdentity, RequestID: before.Request.RequestID, Credential: early, Expectation: expectation, Security: promoted,
	}
	var trial tls.Config
	if err := store.InstallPendingClientCertificate(request, &trial); err != nil || trial.GetClientCertificate == nil {
		t.Fatalf("response-loss replay could not prove possession after restart: %v", err)
	}
	if _, err := store.LoadActiveCredential("agent"); !errors.Is(err, ErrActiveCredential) {
		t.Fatalf("trial changed the active credential: %v", err)
	}
	if err := store.InstallPendingRegistrationClientCertificate(request, &tls.Config{}); !errors.Is(err, ErrCredentialInvalid) {
		t.Fatalf("bootstrap treated a retiring authority as an installed replay: %v", err)
	}
	now = now.Add(2 * time.Minute)
	late := previous.issueCredential(t, before, expectation, "agent-identity", "late", now)
	lateRequest := request
	lateRequest.Credential = late
	if err := store.InstallPendingClientCertificate(lateRequest, &tls.Config{}); !errors.Is(err, ErrCredentialInvalid) {
		t.Fatalf("late certificate from a retiring signer was allowed: %v", err)
	}
	after := prepare("late-agent")
	lateRequest.StorageIdentity, lateRequest.RequestID = after.StorageIdentity, after.Request.RequestID
	lateRequest.Credential = previous.issueCredential(t, after, expectation, "agent-identity", "backdated", template.IssuedAt)
	if err := store.InstallPendingClientCertificate(lateRequest, &tls.Config{}); !errors.Is(err, ErrCredentialInvalid) {
		t.Fatalf("post-cutover request with a backdated cert was allowed: %v", err)
	}
	now = deadline
	if err := store.InstallPendingClientCertificate(request, &tls.Config{}); !errors.Is(err, ErrCredentialInvalid) {
		t.Fatalf("retirement deadline was ignored: %v", err)
	}
	template.IssuedAt = now
	revoked := signV2Fixture(t, next, template, []model.PKITrustRoot{retiring, next.root}, 3, []string{early.IdentityID})
	if _, err := store.ApplySecuritySnapshot(revoked); err != nil {
		t.Fatal(err)
	}
	if err := store.InstallPendingClientCertificate(request, &tls.Config{}); !errors.Is(err, ErrSecurityDowngrade) {
		t.Fatalf("probe accepted stale snapshot after revocation: %v", err)
	}
	request.Security = revoked
	if err := store.InstallPendingClientCertificate(request, &tls.Config{}); !errors.Is(err, ErrCredentialInvalid) {
		t.Fatalf("probe accepted a revoked candidate: %v", err)
	}
}

func signV2Fixture(t *testing.T, authority testAuthority, template model.PKISecuritySnapshot, roots []model.PKITrustRoot, revision int64, revoked []string) model.PKISecuritySnapshot {
	t.Helper()
	template.FormatVersion = pkicrypto.SnapshotV2
	template.TrustRoots = slices.Clone(roots)
	template.SecurityRevision = revision
	template.SignerGeneration = authority.root.Generation
	template.RevokedIdentityIDs = revoked
	var err error
	template.Signature, err = pkicrypto.SignSnapshot(rand.Reader, authority.key, pkicrypto.SnapshotV2, v2FixturePayload(t, template))
	if err != nil {
		t.Fatal(err)
	}
	return template
}

func v2FixturePayload(t *testing.T, snapshot model.PKISecuritySnapshot) []byte {
	t.Helper()
	var generations []int64
	var descriptors []backendSecurityTrustDescriptorFixture
	for _, root := range snapshot.TrustRoots {
		generations = append(generations, root.Generation)
		descriptors = append(descriptors, backendSecurityTrustDescriptorFixture{
			AuthorityID: root.AuthorityID, Generation: root.Generation, Status: root.Status,
			FingerprintSHA256: root.FingerprintSHA256, NotBefore: root.NotBefore.UTC(), NotAfter: root.NotAfter.UTC(),
			RetireDeadline: root.RetireDeadline,
		})
	}
	payload, err := json.Marshal(backendSecurityPayloadFixture{
		PKIDomainID: snapshot.PKIDomainID,
		Version:     backendSecuritySnapshotVersionFixture{Version: backendSecurityVersionFixture{PKIEpoch: snapshot.PKIEpoch, SecurityRevision: snapshot.SecurityRevision}, Full: snapshot.Full},
		IssuedAt:    snapshot.IssuedAt.UTC(), TrustGenerations: generations, TrustRoots: descriptors,
		RevokedIdentityIDs: snapshot.RevokedIdentityIDs, RevokedSerials: snapshot.RevokedSerials,
	})
	if err != nil {
		t.Fatal(err)
	}
	return payload
}
