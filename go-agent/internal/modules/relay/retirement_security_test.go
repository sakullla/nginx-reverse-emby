//go:build !integration

package relay

import (
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/url"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

func TestTunnelRetirementRejectsLegacyClientAndServerAtDeadline(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	deadline := now.Add(time.Minute)
	legacyRoot, legacyCert, legacyKey := retirementTestRoot(t, now, 1, pkicrypto.P256)
	legacyRoot.Status = "retiring"
	legacyRoot.RetireDeadline = &deadline
	modernRoot, modernCert, modernKey := retirementTestRoot(t, now, 2, pkicrypto.MLDSA65)
	security := TunnelSecurityState{Hash: "signed-security", Snapshot: model.PKISecuritySnapshot{
		FormatVersion: pkicrypto.SnapshotV2,
		PKIDomainID:   "retirement.test",
		TrustRoots:    []model.PKITrustRoot{legacyRoot, modernRoot},
	}}
	for _, test := range []struct {
		purpose, listenerID, uriPath string
		usage                        x509.ExtKeyUsage
	}{
		{purpose: model.PKICertificatePurposeClient, uriPath: "/agent/peer", usage: x509.ExtKeyUsageClientAuth},
		{purpose: model.PKICertificatePurposeServer, listenerID: "7", uriPath: "/agent/peer/listener/7", usage: x509.ExtKeyUsageServerAuth},
	} {
		t.Run(test.purpose, func(t *testing.T) {
			expected := tunnelPeerExpectation{
				purpose: test.purpose, domain: security.Snapshot.PKIDomainID, agentID: "peer", listenerID: test.listenerID,
			}
			issueLeaf := func(issuer *x509.Certificate, signer crypto.Signer) *x509.Certificate {
				template := &x509.Certificate{
					SerialNumber: big.NewInt(100), BasicConstraintsValid: true,
					NotBefore: now.Add(-time.Minute), NotAfter: now.Add(time.Hour),
					KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{test.usage},
					URIs: []*url.URL{{Scheme: "spiffe", Host: security.Snapshot.PKIDomainID, Path: test.uriPath}},
				}
				leafKey, err := pkicrypto.GenerateKey(pkicrypto.KeyProfile(signer.Public()), rand.Reader)
				if err != nil {
					t.Fatal(err)
				}
				return retirementTestCertificate(t, template, issuer, leafKey.Public(), signer)
			}
			older := issueLeaf(legacyCert, legacyKey)
			if _, err := verifyTunnelPeerAt([]*x509.Certificate{older}, security, expected, deadline.Add(-time.Nanosecond)); err != nil {
				t.Fatalf("legacy credential rejected before signed deadline: %v", err)
			}
			if _, err := verifyTunnelPeerAt([]*x509.Certificate{older}, security, expected, deadline); err == nil {
				t.Fatal("otherwise valid legacy credential accepted at signed deadline")
			}
			newer := issueLeaf(modernCert, modernKey)
			if _, err := verifyTunnelPeerAt([]*x509.Certificate{newer}, security, expected, deadline); err != nil {
				t.Fatalf("active ML-DSA credential rejected at legacy deadline: %v", err)
			}
		})
	}
}

func TestTunnelRetirementTimerClosesTrackedConnections(t *testing.T) {
	relay := NewModule(Config{AgentID: "agent"})
	t.Cleanup(func() { _ = relay.Close() })
	server := &Server{poolScope: newRelayPoolScope()}
	relay.trackRuntime(server)
	serverConn, clientConn := net.Pipe()
	defer serverConn.Close()
	defer clientConn.Close()
	server.trackConn(serverConn)
	now := time.Now()
	deadline := now.Add(20 * time.Millisecond)
	relay.mu.Lock()
	relay.tunnelState.Snapshot.TrustRoots = []model.PKITrustRoot{{Status: "retiring", RetireDeadline: &deadline}}
	relay.scheduleTunnelRetirementLocked(now)
	relay.mu.Unlock()
	if err := clientConn.SetReadDeadline(now.Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var buf [1]byte
	if _, err := clientConn.Read(buf[:]); !errors.Is(err, io.EOF) {
		t.Fatalf("tracked Relay connection did not close at the deadline: %v", err)
	}
}

func retirementTestRoot(t *testing.T, now time.Time, generation int64, profile string) (model.PKITrustRoot, *x509.Certificate, crypto.Signer) {
	t.Helper()
	key, err := pkicrypto.GenerateKey(profile, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(generation), Subject: pkix.Name{CommonName: profile},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	certificate := retirementTestCertificate(t, template, template, key.Public(), key)
	digest := sha256.Sum256(certificate.Raw)
	return model.PKITrustRoot{
		AuthorityID: profile, Generation: generation, Status: "active",
		NotBefore: certificate.NotBefore, NotAfter: certificate.NotAfter,
		CertificatePEM:    string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Raw})),
		FingerprintSHA256: hex.EncodeToString(digest[:]),
	}, certificate, key
}

func retirementTestCertificate(t *testing.T, template, issuer *x509.Certificate, key crypto.PublicKey, signer crypto.Signer) *x509.Certificate {
	t.Helper()
	der, err := x509.CreateCertificate(rand.Reader, template, issuer, key, signer)
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return certificate
}
