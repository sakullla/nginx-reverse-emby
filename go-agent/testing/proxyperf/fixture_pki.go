//go:build integration

package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/pki"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

const fixtureDomain = "performance.test"

func fingerprint(raw []byte) string {
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

// Mirror the control plane's ordered signing document. The production store
// independently checks the signature, trust descriptors, CSR and generation.
func fixtureSecurity(ca *x509.Certificate, key *ecdsa.PrivateKey, now time.Time) (model.PKISecuritySnapshot, error) {
	root := model.PKITrustRoot{AuthorityID: "fixture-ca", Generation: 1, Status: "active", NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
		FingerprintSHA256: fingerprint(ca.Raw), CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.Raw}))}
	snapshot := model.PKISecuritySnapshot{PKIDomainID: fixtureDomain, PKIEpoch: 1, SecurityRevision: 1, Full: true,
		IssuedAt: now, SignerGeneration: 1, TrustRoots: []model.PKITrustRoot{root}}
	type descriptor struct {
		AuthorityID string    `json:"authority_id"`
		Generation  int64     `json:"generation"`
		Status      string    `json:"status"`
		Fingerprint string    `json:"fingerprint_sha256"`
		NotBefore   time.Time `json:"not_before"`
		NotAfter    time.Time `json:"not_after"`
	}
	doc := struct {
		Domain         string          `json:"pki_domain_id"`
		Version        json.RawMessage `json:"version"`
		IssuedAt       time.Time       `json:"issued_at"`
		Generations    []int64         `json:"trust_generations"`
		Roots          []descriptor    `json:"trust_roots"`
		RevokedIDs     []string        `json:"revoked_identity_ids"`
		RevokedSerials []string        `json:"revoked_serials"`
	}{fixtureDomain, json.RawMessage(`{"version":{"pki_epoch":1,"security_revision":1},"full":true}`), now, []int64{1},
		[]descriptor{{root.AuthorityID, root.Generation, root.Status, root.FingerprintSHA256, ca.NotBefore, ca.NotAfter}}, nil, nil}
	wire, err := json.Marshal(doc)
	if err != nil {
		return snapshot, err
	}
	digest := sha256.Sum256(wire)
	snapshot.Signature, err = ecdsa.SignASN1(rand.Reader, key, digest[:])
	return snapshot, err
}

func issueFixtureStore(dir string) error {
	// Never reuse or overwrite an existing credential directory. The issuer key
	// stays in this process. The caller removes the temporary stores after use.
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	now := time.Now().UTC().Truncate(time.Second)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	serial, err := fixtureSerial()
	if err != nil {
		return err
	}
	root := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "fixture-ca"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour), BasicConstraintsValid: true, IsCA: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, root, root, &key.PublicKey, key)
	if err != nil {
		return err
	}
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	snapshot, err := fixtureSecurity(ca, key, now)
	if err != nil {
		return err
	}
	for i, agent := range []string{"agent-a", "relay-b", "relay-c"} {
		store, err := pki.NewStore(filepath.Join(dir, agent))
		if err != nil {
			return err
		}
		spec := pki.EnrollmentSpec{StorageIdentity: relay.AgentTunnelCredentialIdentity, DomainID: fixtureDomain,
			AgentID: agent, Kind: model.PKIIdentityKindAgent, Purpose: model.PKICertificatePurposeClient}
		if err := issueFixtureLeaf(store, spec, agent, ca, key, snapshot, now); err != nil {
			return fmt.Errorf("issue %s: %w", agent, err)
		}
		if i > 0 {
			id := fmt.Sprint(i)
			spec.StorageIdentity = "listener-" + id
			spec.ListenerID = id
			spec.Kind = model.PKIIdentityKindListener
			spec.Purpose = model.PKICertificatePurposeServer
			spec.IPAddresses = []string{fmt.Sprintf("10.77.0.%d", i+2)}
			if err := issueFixtureLeaf(store, spec, agent+"-listener-"+id, ca, key, snapshot, now); err != nil {
				return err
			}
		}
	}
	return nil
}

func fixtureSerial() (*big.Int, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	b[0] |= 0x80
	return new(big.Int).SetBytes(b), nil
}

func issueFixtureLeaf(store *pki.Store, spec pki.EnrollmentSpec, identity string, ca *x509.Certificate, key *ecdsa.PrivateKey, security model.PKISecuritySnapshot, now time.Time) error {
	ctx := context.Background()
	pending, err := store.PrepareEnrollment(ctx, spec)
	if err != nil {
		return err
	}
	block, _ := pem.Decode([]byte(pending.Request.CSRPEM))
	if block == nil {
		return fmt.Errorf("invalid fixture CSR")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return err
	}
	if err := csr.CheckSignature(); err != nil {
		return err
	}
	uri := &url.URL{Scheme: "spiffe", Host: fixtureDomain, Path: "/agent/" + spec.AgentID}
	usage := x509.ExtKeyUsageClientAuth
	if spec.ListenerID != "" {
		uri.Path += "/listener/" + spec.ListenerID
		usage = x509.ExtKeyUsageServerAuth
	}
	serial, err := fixtureSerial()
	if err != nil {
		return err
	}
	leaf := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: uri.String()},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(12 * time.Hour), BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage}, URIs: []*url.URL{uri}}
	for _, ip := range spec.IPAddresses {
		leaf.IPAddresses = append(leaf.IPAddresses, net.ParseIP(ip))
	}
	der, err := x509.CreateCertificate(rand.Reader, leaf, ca, csr.PublicKey, key)
	if err != nil {
		return err
	}
	credential := model.PKITunnelCredential{IdentityID: identity, CertificateID: identity + "-cert", Purpose: spec.Purpose,
		CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})), PublicKeyFingerprint: pending.PublicKeyFingerprint,
		AuthorityID: "fixture-ca", CAGeneration: 1, NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter}
	exp := pki.CredentialExpectation{DomainID: spec.DomainID, AgentID: spec.AgentID, ListenerID: spec.ListenerID, Kind: spec.Kind,
		Purpose: spec.Purpose, IPAddresses: spec.IPAddresses}
	_, err = store.ActivateCredential(ctx, pki.ActivateRequest{StorageIdentity: spec.StorageIdentity, RequestID: pending.Request.RequestID,
		Credential: credential, Security: security, Expectation: exp})
	return err
}

type fixtureCredentials struct{ store *pki.Store }

func (f fixtureCredentials) InstallTunnelCertificate(_ context.Context, id string, c *tls.Config) (relay.TunnelCredentialMetadata, error) {
	meta, err := f.store.InstallTLSCertificate(id, c)
	return fixtureMetadata(meta, err)
}
func (f fixtureCredentials) LoadTunnelCredential(_ context.Context, id string) (relay.TunnelCredentialMetadata, error) {
	meta, err := f.store.LoadActiveCredential(id)
	return fixtureMetadata(meta, err)
}
func (f fixtureCredentials) LoadTunnelSecurity(context.Context) (relay.TunnelSecurityState, error) {
	security, err := f.store.LoadSecuritySnapshot()
	return relay.TunnelSecurityState{Hash: security.Hash, Snapshot: security.Snapshot}, err
}
func fixtureMetadata(meta pki.CredentialMetadata, err error) (relay.TunnelCredentialMetadata, error) {
	if err != nil {
		return relay.TunnelCredentialMetadata{}, err
	}
	m := meta.Manifest
	c := m.Credential
	block, _ := pem.Decode([]byte(c.CertificatePEM))
	if block == nil {
		return relay.TunnelCredentialMetadata{}, fmt.Errorf("no active fixture certificate")
	}
	return relay.TunnelCredentialMetadata{Generation: m.Generation, CredentialFingerprintSHA256: fingerprint(block.Bytes), IdentityID: c.IdentityID,
		CertificateID: c.CertificateID, Purpose: c.Purpose, AuthorityID: c.AuthorityID, CAGeneration: c.CAGeneration,
		PKIDomainID: m.PKIDomainID, PKIEpoch: m.PKIEpoch, SecurityRevision: m.SecurityRevision, AgentID: m.Expectation.AgentID, ListenerID: m.Expectation.ListenerID,
		DNSNames: m.Expectation.DNSNames, IPAddresses: m.Expectation.IPAddresses}, nil
}
