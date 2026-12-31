//go:build !integration

package relay

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/bond"
)

type bondTestPKI struct {
	*fakeTLSMaterialProvider
	security TunnelSecurityState
	metas    map[string]TunnelCredentialMetadata
	certs    map[string]tls.Certificate
}

func (p *bondTestPKI) InstallTunnelCertificate(ctx context.Context, id string, c *tls.Config) (TunnelCredentialMetadata, error) {
	m, err := p.LoadTunnelCredential(ctx, id)
	if err != nil {
		return m, err
	}
	c.Certificates = []tls.Certificate{p.certs[id]}
	return m, nil
}

func (p *bondTestPKI) LoadTunnelCredential(_ context.Context, id string) (TunnelCredentialMetadata, error) {
	m, ok := p.metas[id]
	if !ok {
		return m, errors.New("missing test identity")
	}
	return m, nil
}

func (p *bondTestPKI) LoadTunnelSecurity(context.Context) (TunnelSecurityState, error) {
	return p.security, nil
}

func testBondPKI(t *testing.T) *bondTestPKI {
	t.Helper()
	p := &bondTestPKI{fakeTLSMaterialProvider: newFakeTLSMaterialProvider(), certs: make(map[string]tls.Certificate), metas: make(map[string]TunnelCredentialMetadata)}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign}
	raw, err := x509.CreateCertificate(rand.Reader, &template, &template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	digest := sha256.Sum256(raw)
	p.security = TunnelSecurityState{Hash: "bond-test", Snapshot: model.PKISecuritySnapshot{PKIDomainID: "bond.test", PKIEpoch: 1, SecurityRevision: 2, Full: true, TrustRoots: []model.PKITrustRoot{{AuthorityID: "test", Generation: 1, Status: "active", FingerprintSHA256: hex.EncodeToString(digest[:]), CertificatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: raw}))}}}}
	for i, id := range []string{AgentTunnelCredentialIdentity, "listener-71", "listener-72", "other-client"} {
		agent := "edge"
		purpose, usage := model.PKICertificatePurposeClient, x509.ExtKeyUsageClientAuth
		listener := ""
		switch id {
		case "listener-71", "listener-72":
			purpose, usage = model.PKICertificatePurposeServer, x509.ExtKeyUsageServerAuth
			listener = id[len("listener-"):]
		case "other-client":
			agent = "other"
		}
		uri := &url.URL{Scheme: "spiffe", Host: "bond.test", Path: "/agent/" + agent}
		if listener != "" {
			uri.Path += "/listener/" + listener
		}
		leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		leaf := x509.Certificate{SerialNumber: big.NewInt(int64(i + 2)), NotBefore: template.NotBefore, NotAfter: template.NotAfter, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage}, URIs: []*url.URL{uri}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
		der, err := x509.CreateCertificate(rand.Reader, &leaf, &template, &leafKey.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		fingerprint := sha256.Sum256(der)
		p.certs[id] = tls.Certificate{Certificate: [][]byte{der}, PrivateKey: leafKey}
		p.metas[id] = TunnelCredentialMetadata{Generation: id, CredentialFingerprintSHA256: hex.EncodeToString(fingerprint[:]), IdentityID: id, CertificateID: id + "-cert", Purpose: purpose, AuthorityID: "test", CAGeneration: 1, PKIDomainID: "bond.test", PKIEpoch: 1, SecurityRevision: 2, AgentID: agent, ListenerID: listener}
	}
	return p
}

func bondTestListener(t *testing.T, id int, mode string, enabled bool) (Listener, Hop) {
	t.Helper()
	port := pickFreeDualStackPort(t)
	identity := relayListenerStorageIdentity(id)
	l := Listener{ID: id, AgentID: "edge", Name: identity, Enabled: true, ListenHost: "127.0.0.1", ListenPort: port, PublicHost: "127.0.0.1", PublicPort: port, TLSMode: TLSModePKIMTLS, TransportMode: mode, PKIIdentityID: identity, PKIIdentityState: PKIIdentityStateActive, PKICertificateID: identity + "-cert", RelayAcceleration: enabled}
	return l, Hop{Address: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), Listener: l, ServerName: "127.0.0.1"}
}

// Echo the request, then append a byte only after the client's half-close.
func bondCountedTarget(t *testing.T) (string, *atomic.Int32, <-chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	count := new(atomic.Int32)
	first := make(chan struct{})
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			if count.Add(1) == 1 {
				close(first)
			}
			go func() {
				defer c.Close()
				if _, err := io.Copy(c, c); err == nil {
					_, _ = c.Write([]byte{42})
				}
			}()
		}
	}()
	return ln.Addr().String(), count, first
}

func TestBondSecurityFenceClosesAdmittedConnection(t *testing.T) {
	if testing.Short() {
		t.Skip("real TLS and PKI")
	}
	p := testBondPKI(t)
	l, h := bondTestListener(t, 71, ListenerTransportModeTLSTCP, true)
	s, err := Start(t.Context(), []Listener{l}, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	target, _, _ := bondCountedTarget(t)
	scope := newRelayPoolScope()
	opts := DialOptions{poolScope: scope}
	conn, err := Dial(t.Context(), "tcp", target, []Hop{h}, p, opts)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := scope.Close(); err != nil {
		t.Fatal(err)
	}
	c := conn.(*bond.Conn)
	select {
	case <-c.Done():
	case <-time.After(time.Second):
		t.Fatal("outbound security fence left active bond")
	}
	if _, err := Dial(t.Context(), "tcp", target, []Hop{h}, p, opts); err == nil {
		t.Fatal("fenced generation admitted new bond")
	}
}
