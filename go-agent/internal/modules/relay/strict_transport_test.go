//go:build !integration

package relay

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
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

	"github.com/quic-go/quic-go"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

func TestIntegrationRelayStrictTLSAndQUIC(t *testing.T) {
	if testing.Short() {
		t.Skip("requires real TCP and QUIC Relay listeners")
	}
	for _, transport := range []string{ListenerTransportModeTLSTCP, ListenerTransportModeQUIC} {
		t.Run(transport, func(t *testing.T) {
			const identity = "relay.example.test"
			port := pickFreeDualStackPort(t)
			address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
			listener := Listener{
				ID: 21, AgentID: "entry", Name: "strict relay", Enabled: true,
				ListenHost: "127.0.0.1", ListenPort: port, PublicHost: identity, PublicPort: port,
				TransportMode: transport, TLSMode: TLSModePKIMTLS, PKIIdentityID: "entry-listener",
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			now := time.Now()
			pqRoot, pqCA, pqKey := retirementTestRoot(t, now, 2, pkicrypto.MLDSA65)
			legacyRoot, legacyCA, legacyKey := retirementTestRoot(t, now, 1, pkicrypto.P256)
			security := TunnelSecurityState{Hash: "fixture", Snapshot: model.PKISecuritySnapshot{
				PKIDomainID: "strict-relay.test", PKIEpoch: 1, SecurityRevision: 2,
				TrustRoots: []model.PKITrustRoot{pqRoot, legacyRoot},
			}}
			serverProvider := &strictTestTunnelProvider{state: security, material: map[string]strictTestTunnelCredential{
				relayListenerStorageIdentity(listener.ID): newStrictTestTunnelCredential(t, security, pqRoot, pqCA, pqKey, listener.PKIIdentityID, listener.AgentID, strconv.Itoa(listener.ID), identity),
				AgentTunnelCredentialIdentity:             newStrictTestTunnelCredential(t, security, pqRoot, pqCA, pqKey, "entry-agent", listener.AgentID, "", ""),
			}}
			clientProvider := &strictTestTunnelProvider{state: security, material: map[string]strictTestTunnelCredential{
				AgentTunnelCredentialIdentity: newStrictTestTunnelCredential(t, security, pqRoot, pqCA, pqKey, "exit-agent", "exit", "", ""),
			}}
			legacyClient := &strictTestTunnelProvider{state: security, material: map[string]strictTestTunnelCredential{
				AgentTunnelCredentialIdentity: newStrictTestTunnelCredential(t, security, legacyRoot, legacyCA, legacyKey, "legacy-agent", "legacy", "", ""),
			}}
			relay := NewModule(Config{AgentID: listener.AgentID})
			defer relay.Close()
			relay.SetTunnelCredentialProvider(serverProvider)
			runtime, err := StartWithOptions(ctx, []Listener{listener}, serverProvider, StartOptions{GenerationID: "relay-generation"})
			if err != nil {
				t.Fatal(err)
			}
			relay.trackRuntime(runtime)
			if err := relay.ReconcileTunnelSecurity(ctx); err != nil {
				t.Fatal(err)
			}
			backend, closeBackend := startTCPEchoServer(t)
			defer closeBackend()
			hops := []Hop{{Address: address, ServerName: identity, Listener: listener}}
			old, err := Dial(ctx, "tcp", backend, hops, clientProvider)
			if err != nil {
				t.Fatal(err)
			}
			defer old.Close()
			assertRelayStrictEcho(t, old)
			legacy, err := Dial(ctx, "tcp", backend, hops, legacyClient)
			if err != nil {
				t.Fatalf("compatibility Relay rejected a classical identity: %v", err)
			}
			assertRelayStrictEcho(t, legacy)
			_ = legacy.Close()
			firstProof, err := ProbeStrictTransport(ctx, hops[0], transport, "source-generation", clientProvider)
			if err != nil {
				t.Fatal(err)
			}
			secondProof, err := ProbeStrictTransport(ctx, hops[0], transport, "source-generation", clientProvider)
			if err != nil || firstProof.ConnectionID == secondProof.ConnectionID || firstProof.Transport != transport ||
				firstProof.PeerGeneration != "relay-generation" || firstProof.Generation != "source-generation" ||
				firstProof.LocalAgentID != "exit" || firstProof.PeerAgentID != "entry" {
				t.Fatalf("expected fresh authenticated Relay proofs: %+v, %+v, %v", firstProof, secondProof, err)
			}
			wrongRevision := hops[0]
			wrongRevision.Listener.Revision++
			if _, err := ProbeStrictTransport(ctx, wrongRevision, transport, "source-generation", clientProvider); err == nil {
				t.Fatal("readiness accepted a different listener revision")
			}
			if _, err := ProbeStrictTransport(ctx, hops[0], transport, "source-generation", legacyClient); err == nil {
				t.Fatal("readiness accepted a classical client certificate")
			}

			serverProvider.strict.Store(true)
			clientProvider.strict.Store(true)
			if err := relay.ReconcileTunnelSecurity(ctx); err != nil {
				t.Fatal(err)
			}
			_ = old.SetReadDeadline(time.Now().Add(time.Second))
			var buffer [1]byte
			if _, err := old.Read(buffer[:]); err == nil {
				t.Fatal("compatibility Relay stream survived transport policy change")
			} else if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
				t.Fatal("policy change did not close compatibility Relay stream")
			}
			stream, err := Dial(ctx, "tcp", backend, hops, clientProvider)
			if err != nil {
				t.Fatal(err)
			}
			assertRelayStrictEcho(t, stream)
			_ = stream.Close()
			checkHandshake := func(config *tls.Config) (tls.ConnectionState, error) {
				if transport == ListenerTransportModeQUIC {
					conn, err := quic.DialAddr(ctx, address, relayQUICTLSConfig(config), nil)
					if err != nil {
						return tls.ConnectionState{}, err
					}
					defer conn.CloseWithError(0, "done")
					return conn.ConnectionState().TLS, nil
				}
				conn, err := (&tls.Dialer{Config: config}).DialContext(ctx, "tcp", address)
				if err != nil {
					return tls.ConnectionState{}, err
				}
				defer conn.Close()
				return conn.(*tls.Conn).ConnectionState(), nil
			}
			config, err := clientTunnelTLSConfig(ctx, clientProvider, listener, address, identity)
			if err != nil {
				t.Fatal(err)
			}
			state, err := checkHandshake(config)
			if err != nil {
				t.Fatal(err)
			}
			if err := pkicrypto.ValidateStrictNegotiation(state); err != nil {
				t.Fatal(err)
			}
			if err := pkicrypto.ValidateMLDSAChain(state.PeerCertificates); err != nil {
				t.Fatal(err)
			}
			t.Logf("Relay %s: TLS version %x, group %s, signature %s", transport, state.Version, state.CurveID, state.PeerCertificates[0].SignatureAlgorithm)
			classical := config.Clone()
			classical.CurvePreferences = []tls.CurveID{tls.X25519}
			if _, err := checkHandshake(classical); err == nil {
				t.Fatal("strict Relay accepted only a traditional group")
			}
			badContext, cancelBad := context.WithTimeout(ctx, time.Second)
			defer cancelBad()
			if conn, err := Dial(badContext, "tcp", backend, hops, legacyClient); err == nil {
				_ = conn.Close()
				t.Fatal("strict Relay accepted a trusted classical certificate")
			}
		})
	}
}

func assertRelayStrictEcho(t *testing.T, conn net.Conn) {
	t.Helper()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	defer conn.SetDeadline(time.Time{})
	if _, err := conn.Write([]byte("relay echo")); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, len("relay echo"))
	if _, err := io.ReadFull(conn, data); err != nil || string(data) != "relay echo" {
		t.Fatalf("Relay echo = %q, error %v", data, err)
	}
}

type strictTestTunnelCredential struct {
	metadata TunnelCredentialMetadata
	cert     tls.Certificate
}

func newStrictTestTunnelCredential(t *testing.T, state TunnelSecurityState, root model.PKITrustRoot, ca *x509.Certificate, signer crypto.Signer, identity, agent, listener, dns string) strictTestTunnelCredential {
	t.Helper()
	purpose, usage, path := model.PKICertificatePurposeClient, x509.ExtKeyUsageClientAuth, "/agent/"+agent
	if listener != "" {
		purpose, usage, path = model.PKICertificatePurposeServer, x509.ExtKeyUsageServerAuth, path+"/listener/"+listener
	}
	key, err := pkicrypto.GenerateKey(pkicrypto.KeyProfile(signer.Public()), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{usage},
		URIs: []*url.URL{{Scheme: "spiffe", Host: state.Snapshot.PKIDomainID, Path: path}},
	}
	if dns != "" {
		template.DNSNames = []string{dns}
	}
	leaf := retirementTestCertificate(t, template, ca, key.Public(), signer)
	digest := sha256.Sum256(leaf.Raw)
	return strictTestTunnelCredential{
		metadata: TunnelCredentialMetadata{
			Generation: "active", CredentialFingerprintSHA256: hex.EncodeToString(digest[:]),
			IdentityID: identity, CertificateID: leaf.SerialNumber.Text(16), Purpose: purpose,
			AuthorityID: root.AuthorityID, CAGeneration: root.Generation, PKIDomainID: state.Snapshot.PKIDomainID,
			PKIEpoch: state.Snapshot.PKIEpoch, SecurityRevision: state.Snapshot.SecurityRevision,
			AgentID: agent, ListenerID: listener, DNSNames: template.DNSNames,
		},
		cert: tls.Certificate{Certificate: [][]byte{leaf.Raw, ca.Raw}, PrivateKey: key, Leaf: leaf},
	}
}

type strictTestTunnelProvider struct {
	TLSMaterialProvider
	state    TunnelSecurityState
	material map[string]strictTestTunnelCredential
	strict   atomic.Bool
}

func (p *strictTestTunnelProvider) InstallTunnelCertificate(_ context.Context, identity string, config *tls.Config) (TunnelCredentialMetadata, error) {
	credential, ok := p.material[identity]
	if !ok {
		return TunnelCredentialMetadata{}, errors.New("fixture credential unavailable")
	}
	config.Certificates = []tls.Certificate{credential.cert}
	return credential.metadata, nil
}

func (p *strictTestTunnelProvider) LoadTunnelCredential(_ context.Context, identity string) (TunnelCredentialMetadata, error) {
	credential, ok := p.material[identity]
	if !ok {
		return TunnelCredentialMetadata{}, errors.New("fixture credential unavailable")
	}
	return credential.metadata, nil
}

func (p *strictTestTunnelProvider) LoadTunnelSecurity(context.Context) (TunnelSecurityState, error) {
	state := p.state
	state.TransportMode = p.TunnelTransportMode()
	return state, nil
}

func (p *strictTestTunnelProvider) TunnelTransportMode() pkicrypto.TransportMode {
	if p.strict.Load() {
		return pkicrypto.TransportStrict
	}
	return pkicrypto.TransportCompat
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
