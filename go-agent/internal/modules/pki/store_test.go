//go:build !fast && !integration

package pki

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

func TestPrepareEnrollmentPersistsReplaySafeKeyAndCSR(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 2, 8, 0, 0, 0, time.UTC)
	store := newTestStore(t, now)
	spec := EnrollmentSpec{StorageIdentity: "agent", Kind: model.PKIIdentityKindAgent, Purpose: model.PKICertificatePurposeClient}

	first, err := store.PrepareEnrollment(context.Background(), spec)
	if err != nil {
		t.Fatalf("PrepareEnrollment() error = %v", err)
	}
	second, err := store.PrepareEnrollment(context.Background(), spec)
	if err != nil {
		t.Fatalf("replayed PrepareEnrollment() error = %v", err)
	}
	if first.Request.RequestID != second.Request.RequestID || first.Request.CSRPEM != second.Request.CSRPEM || first.RequestFingerprint != second.RequestFingerprint {
		t.Fatal("pending enrollment did not replay the identical request")
	}
	request, err := parseCSRPEM([]byte(first.Request.CSRPEM))
	if err != nil {
		t.Fatalf("parse generated CSR: %v", err)
	}
	if request.Subject.String() != "" || len(request.Extensions) != 0 || len(request.URIs) != 0 || len(request.DNSNames) != 0 || len(request.IPAddresses) != 0 {
		t.Fatalf("anonymous CSR is not server-bound and empty: %+v", request)
	}
	for _, name := range []string{pendingKeyName, pendingCSRName, pendingJournalName} {
		path := filepath.Join(store.Root(), identitiesDirName, "agent", pendingDirName, name)
		info, statErr := os.Stat(path)
		if statErr != nil {
			t.Fatalf("stat %s: %v", name, statErr)
		}
		if got := info.Mode().Perm(); runtime.GOOS != "windows" && got&0o077 != 0 {
			t.Fatalf("%s permissions = %o, want no group/other access", name, got)
		}
		if err := verifyPrivatePath(path, false); err != nil {
			t.Fatalf("%s platform restriction: %v", name, err)
		}
	}
	pendingRoot := filepath.Join(store.Root(), identitiesDirName, "agent", pendingDirName)
	if err := verifyPrivatePath(pendingRoot, true); err != nil {
		t.Fatalf("pending directory platform restriction: %v", err)
	}

	_, err = store.PrepareEnrollment(context.Background(), EnrollmentSpec{
		StorageIdentity: "agent", DomainID: "other-domain", AgentID: "agent-1",
		Kind: model.PKIIdentityKindAgent, Purpose: model.PKICertificatePurposeClient,
	})
	if !errors.Is(err, ErrPendingConflict) {
		t.Fatalf("conflicting PrepareEnrollment() error = %v, want ErrPendingConflict", err)
	}
}

func TestSecuritySnapshotRejectsForgedSignature(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 8, 2, 8, 0, 0, 0, time.UTC)
	store := newTestStore(t, now)
	authority := newTestAuthority(t, now, "authority-1", 1)
	snapshot := authority.snapshot(t, "domain-1", 0, 0, true, nil, nil, now)
	snapshot.Signature[0] ^= 0xff
	if _, err := store.ApplySecuritySnapshot(snapshot); !errors.Is(err, ErrSecurityInvalid) {
		t.Fatalf("forged signature error = %v, want ErrSecurityInvalid", err)
	}
}

func newTestStore(t *testing.T, now time.Time) *Store {
	t.Helper()
	store, err := NewStore(t.TempDir(), WithClock(func() time.Time { return now }))
	if err != nil {
		t.Fatalf("NewStore() error = %v", err)
	}
	return store
}

type testAuthority struct {
	key         crypto.Signer
	certificate *x509.Certificate
	root        model.PKITrustRoot
}

// These fixture types mirror the backend canonical signer contract without
// reusing the agent verifier's private payload types. A schema drift on either
// side therefore invalidates signatures instead of silently updating tests.
type backendSecurityVersionFixture struct {
	PKIEpoch         int64 `json:"pki_epoch"`
	SecurityRevision int64 `json:"security_revision"`
}

type backendSecuritySnapshotVersionFixture struct {
	Version backendSecurityVersionFixture `json:"version"`
	Full    bool                          `json:"full"`
}

type backendSecurityTrustDescriptorFixture struct {
	AuthorityID       string     `json:"authority_id"`
	Generation        int64      `json:"generation"`
	Status            string     `json:"status"`
	FingerprintSHA256 string     `json:"fingerprint_sha256"`
	NotBefore         time.Time  `json:"not_before"`
	NotAfter          time.Time  `json:"not_after"`
	RetireDeadline    *time.Time `json:"retire_deadline,omitempty"`
}

type backendSecurityPayloadFixture struct {
	PKIDomainID        string                                  `json:"pki_domain_id"`
	Version            backendSecuritySnapshotVersionFixture   `json:"version"`
	IssuedAt           time.Time                               `json:"issued_at"`
	TrustGenerations   []int64                                 `json:"trust_generations"`
	TrustRoots         []backendSecurityTrustDescriptorFixture `json:"trust_roots"`
	RevokedIdentityIDs []string                                `json:"revoked_identity_ids"`
	RevokedSerials     []string                                `json:"revoked_serials"`
}

func newTestAuthority(t *testing.T, now time.Time, authorityID string, generation int64) testAuthority {
	return newTestAuthorityWithProfile(t, now, authorityID, generation, elliptic.P256(), nil)
}

func newTestAuthorityWithProfile(t *testing.T, now time.Time, authorityID string, generation int64, curve elliptic.Curve, mutate func(*x509.Certificate)) testAuthority {
	t.Helper()
	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return newTestAuthorityWithKey(t, now, authorityID, generation, key, x509.ECDSAWithSHA256, mutate)
}

func newTestAuthorityWithKey(t *testing.T, now time.Time, authorityID string, generation int64, key crypto.Signer, algorithm x509.SignatureAlgorithm, mutate func(*x509.Certificate)) testAuthority {
	t.Helper()
	serialDigest := sha256.Sum256([]byte(authorityID + "\x00" + big.NewInt(generation).String()))
	serialNumber := new(big.Int).SetBytes(serialDigest[:16])
	serialNumber.SetBit(serialNumber, 127, 1)
	template := &x509.Certificate{
		SerialNumber: serialNumber, Subject: pkix.Name{CommonName: authorityID},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(365 * 24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage:           x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		SignatureAlgorithm: algorithm,
	}
	if mutate != nil {
		mutate(template)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := sha256.Sum256(der)
	return testAuthority{
		key: key, certificate: certificate,
		root: model.PKITrustRoot{
			AuthorityID: authorityID, Generation: generation, Status: "active",
			CertificatePEM:    string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
			FingerprintSHA256: hex.EncodeToString(fingerprint[:]), NotBefore: certificate.NotBefore, NotAfter: certificate.NotAfter,
		},
	}
}

func (authority testAuthority) snapshot(t *testing.T, domain string, epoch, revision int64, full bool, revokedIdentities, revokedSerials []string, issuedAt time.Time) model.PKISecuritySnapshot {
	t.Helper()
	identities := slices.Clone(revokedIdentities)
	serials := slices.Clone(revokedSerials)
	slices.Sort(identities)
	for index := range serials {
		serials[index] = strings.ToLower(serials[index])
	}
	slices.Sort(serials)
	descriptor := backendSecurityTrustDescriptorFixture{
		AuthorityID: authority.root.AuthorityID, Generation: authority.root.Generation, Status: authority.root.Status,
		FingerprintSHA256: authority.root.FingerprintSHA256, NotBefore: authority.root.NotBefore.UTC(), NotAfter: authority.root.NotAfter.UTC(),
	}
	payload, err := json.Marshal(backendSecurityPayloadFixture{
		PKIDomainID: domain,
		Version:     backendSecuritySnapshotVersionFixture{Version: backendSecurityVersionFixture{PKIEpoch: epoch, SecurityRevision: revision}, Full: full},
		IssuedAt:    issuedAt.UTC(), TrustGenerations: []int64{authority.root.Generation}, TrustRoots: []backendSecurityTrustDescriptorFixture{descriptor},
		RevokedIdentityIDs: identities, RevokedSerials: serials,
	})
	if err != nil {
		t.Fatal(err)
	}
	signature, err := pkicrypto.SignSnapshot(rand.Reader, authority.key, pkicrypto.SnapshotLegacy, payload)
	if err != nil {
		t.Fatal(err)
	}
	return model.PKISecuritySnapshot{
		PKIDomainID: domain, PKIEpoch: epoch, SecurityRevision: revision, Full: full, IssuedAt: issuedAt,
		TrustRoots: []model.PKITrustRoot{authority.root}, RevokedIdentityIDs: identities, RevokedSerials: serials,
		SignerGeneration: authority.root.Generation, Signature: signature,
	}
}

func (authority testAuthority) issueCredential(t *testing.T, pending PendingEnrollment, expectation CredentialExpectation, identityID, certificateID string, now time.Time) model.PKITunnelCredential {
	return authority.issueCredentialWithMutator(t, pending, expectation, identityID, certificateID, now, nil)
}

func (authority testAuthority) issueCredentialWithMutator(t *testing.T, pending PendingEnrollment, expectation CredentialExpectation, identityID, certificateID string, now time.Time, mutate func(*x509.Certificate)) model.PKITunnelCredential {
	t.Helper()
	csrBlock, _ := pem.Decode([]byte(pending.Request.CSRPEM))
	csr, err := x509.ParseCertificateRequest(csrBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	identityURI, err := url.Parse("spiffe://" + expectation.DomainID + "/agent/" + expectation.AgentID)
	if err != nil {
		t.Fatal(err)
	}
	if expectation.Kind == model.PKIIdentityKindListener {
		identityURI.Path += "/listener/" + expectation.ListenerID
	}
	usage := x509.ExtKeyUsageClientAuth
	if expectation.Purpose == model.PKICertificatePurposeServer {
		usage = x509.ExtKeyUsageServerAuth
	}
	serialDigest := sha256.Sum256([]byte(certificateID))
	serialNumber := new(big.Int).SetBytes(serialDigest[:16])
	serialNumber.SetBit(serialNumber, 127, 1)
	template := &x509.Certificate{
		SerialNumber: serialNumber, Subject: pkix.Name{CommonName: identityURI.String()},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage}, BasicConstraintsValid: true,
		SignatureAlgorithm: authority.certificate.SignatureAlgorithm,
		URIs:               []*url.URL{identityURI}, DNSNames: slices.Clone(expectation.DNSNames),
	}
	for _, value := range expectation.IPAddresses {
		template.IPAddresses = append(template.IPAddresses, net.ParseIP(value))
	}
	if mutate != nil {
		mutate(template)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, authority.certificate, csr.PublicKey, authority.key)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	fingerprint := sha256.Sum256(certificate.RawSubjectPublicKeyInfo)
	return model.PKITunnelCredential{
		IdentityID: identityID, CertificateID: certificateID, Purpose: expectation.Purpose,
		CertificatePEM:       string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		PublicKeyFingerprint: hex.EncodeToString(fingerprint[:]), AuthorityID: authority.root.AuthorityID,
		CAGeneration: authority.root.Generation, NotBefore: certificate.NotBefore, NotAfter: certificate.NotAfter,
	}
}
