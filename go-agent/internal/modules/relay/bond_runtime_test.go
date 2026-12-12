//go:build !integration

package relay

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"maps"
	"math/big"
	"net"
	"net/url"
	"strconv"
	"strings"
	"sync"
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

// A single small write fits entirely in a bond window. One ready socket may
// finish that burst while another is writing a control frame. Keep one
// business transfer backlogged across windows and drain its echo concurrently.
func checkSustainedBondTransfer(t *testing.T, c *bond.Conn) []bond.LaneStats {
	t.Helper()
	before := c.LaneStats()
	if len(before) != 2 || before[0].LocalAddr == before[1].LocalAddr {
		t.Fatalf("expected two physical connections: %+v", before)
	}
	data := make([]byte, 16<<20)
	for offset := 0; offset < len(data); offset += 8 {
		binary.LittleEndian.PutUint64(data[offset:], uint64(offset))
	}
	wrote := make(chan error, 1)
	go func() {
		n, err := c.Write(data)
		if n != len(data) && err == nil {
			err = io.ErrShortWrite
		}
		if err != nil {
			_ = c.Close()
		}
		wrote <- err
	}()
	got := make([]byte, len(data))
	_, readErr := io.ReadFull(c, got)
	if readErr != nil {
		_ = c.Close()
	}
	if writeErr := <-wrote; writeErr != nil || readErr != nil || !bytes.Equal(got, data) {
		t.Fatalf("sustained echo differs or incomplete: write=%v read=%v", writeErr, readErr)
	}
	after := c.LaneStats()
	if len(after) != len(before) {
		t.Fatalf("lost a physical connection: %+v", after)
	}
	var received uint64
	for i, l := range after {
		if l.LocalAddr != before[i].LocalAddr || l.RemoteAddr != before[i].RemoteAddr {
			t.Fatalf("physical connection changed: %+v -> %+v", before, after)
		}
		received += l.ReceivedBytes - before[i].ReceivedBytes
	}
	if received < uint64(len(data)) {
		t.Fatalf("received byte accounting %d < %d", received, len(data))
	}
	// The echo contained exactly len(data) distinct byte positions. Even
	// charging all received duplicates against the smaller lane must leave
	// at least one frame's useful data on each socket in each direction.
	duplicates := received - uint64(len(data))
	const useful = 32 << 10
	for i, l := range after {
		sent := l.SentBytes - before[i].SentBytes
		replayed := l.ReplayBytes - before[i].ReplayBytes
		if sent < replayed+useful || l.ReceivedBytes-before[i].ReceivedBytes < duplicates+useful {
			t.Fatalf("insufficient distinct payload on lane %d; before=%+v after=%+v duplicate echo bytes=%d", i, before, after, duplicates)
		}
	}
	return after
}

func TestBondProductionTransport(t *testing.T) {
	if testing.Short() {
		t.Skip("real TLS/QUIC and PKI")
	}
	for _, mode := range []string{ListenerTransportModeTLSTCP, ListenerTransportModeQUIC} {
		t.Run(mode, func(t *testing.T) {
			p := testBondPKI(t)
			l, hop := bondTestListener(t, 71, mode, true)
			s, err := Start(t.Context(), []Listener{l}, p)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { s.Close() })
			target, accepts, _ := bondCountedTarget(t)
			prefix := []byte("initial bytes")
			conn, _, err := DialWithResult(t.Context(), "tcp", target, []Hop{hop}, p, DialOptions{InitialPayload: prefix})
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			c, ok := conn.(*bond.Conn)
			if !ok {
				t.Fatalf("wrong transport %T", conn)
			}
			if err := c.SetDeadline(time.Now().Add(6 * time.Second)); err != nil {
				t.Fatal(err)
			}
			expected := bytes.Repeat([]byte{2, 3, 4, 5}, 1<<18)
			got := make([]byte, len(prefix))
			if _, err := io.ReadFull(c, got); err != nil || !bytes.Equal(prefix, got) {
				t.Fatalf("initial data %q, %v", got, err)
			}
			lanes := checkSustainedBondTransfer(t, c)
			// Cut one real socket (or QUIC connection), including its control
			// path, while keeping the logical stream and destination alive.
			_, victim, _ := net.SplitHostPort(lanes[0].LocalAddr)
			s.mu.Lock()
			var cut func()
			for raw := range s.conns {
				if _, port, _ := net.SplitHostPort(raw.RemoteAddr().String()); port == victim {
					cut = func() { _ = raw.Close() }
					break
				}
			}
			for session := range s.quicConns {
				if _, port, _ := net.SplitHostPort(session.RemoteAddr().String()); port == victim {
					cut = func() { _ = session.CloseWithError(0, "injected lane failure") }
					break
				}
			}
			s.mu.Unlock()
			if cut == nil {
				t.Fatal("physical lane not found")
			}
			cut()
			assertRoundTrip(t, c, expected)
			if err := c.CloseWrite(); err != nil {
				t.Fatal(err)
			}
			tail, err := io.ReadAll(c)
			if err != nil || !bytes.Equal(tail, []byte{42}) {
				t.Fatalf("half-close tail=%v err=%v", tail, err)
			}
			if n := accepts.Load(); n != 1 {
				t.Fatalf("target accepted %d connections", n)
			}
		})
	}
}

func TestBondMixedChainAndOldPeer(t *testing.T) {
	if testing.Short() {
		t.Skip("real TLS and PKI")
	}
	for _, tc := range []struct {
		name                 string
		first, second, stale bool
	}{
		{"first accelerated", true, false, false},
		{"second accelerated", false, true, false},
		{"both accelerated", true, true, false},
		{"legacy final listener", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := testBondPKI(t)
			l1, h1 := bondTestListener(t, 71, ListenerTransportModeTLSTCP, tc.first)
			l2, h2 := bondTestListener(t, 72, ListenerTransportModeTLSTCP, tc.second)
			if tc.stale {
				h2.Listener.RelayAcceleration = true
			}
			s, err := Start(t.Context(), []Listener{l1, l2}, p)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			target, count, _ := bondCountedTarget(t)
			c, err := Dial(t.Context(), "tcp", target, []Hop{h1, h2}, p)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if err := c.SetDeadline(time.Now().Add(4 * time.Second)); err != nil {
				t.Fatal(err)
			}
			assertRoundTrip(t, c, bytes.Repeat([]byte{7}, 512<<10))
			if n := count.Load(); n != 1 {
				t.Fatalf("target accepts %d", n)
			}
		})
	}
}

func TestBondJoinBindsVerifiedIdentityListenerAndTransport(t *testing.T) {
	if testing.Short() {
		t.Skip("authenticated physical transports")
	}
	p := testBondPKI(t)
	l, h := bondTestListener(t, 71, ListenerTransportModeTLSTCP, true)
	l2, h2 := bondTestListener(t, 72, ListenerTransportModeTLSTCP, true)
	s, err := Start(t.Context(), []Listener{l, l2}, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	first, err := dialBondLane(t.Context(), l.TransportMode, h, p, DialOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	key := bond.Key{9, 1, 7}
	if err := writeAll(first, append([]byte{bondPrepare}, key[:]...)); err != nil {
		t.Fatal(err)
	}
	if err := readBondAccepted(first); err != nil {
		t.Fatal(err)
	}
	other := *p
	other.certs = maps.Clone(p.certs)
	other.metas = maps.Clone(p.metas)
	other.certs[AgentTunnelCredentialIdentity] = p.certs["other-client"]
	other.metas[AgentTunnelCredentialIdentity] = p.metas["other-client"]
	for _, tc := range []struct {
		name     string
		hop      Hop
		provider *bondTestPKI
		badProof bool
	}{
		{"different agent certificate", h, &other, false},
		{"different listener", h2, p, false},
		{"stolen session ID", h, p, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lane, err := dialBondLane(t.Context(), l.TransportMode, tc.hop, tc.provider, DialOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer lane.Close()
			proof := bondJoinProof(first.binding, lane.binding, key)
			if tc.badProof {
				proof[0] ^= 1
			}
			request := append([]byte{bondJoin}, key[:]...)
			request = append(request, proof...)
			_ = lane.SetDeadline(time.Now().Add(time.Second))
			if err := writeAll(lane, request); err != nil {
				t.Fatal(err)
			}
			if err := readBondAccepted(lane); err == nil {
				t.Fatal("invalid join admitted")
			}
		})
	}
	s.bondSessions.mu.Lock()
	entry := s.bondSessions.entries[key]
	s.bondSessions.mu.Unlock()
	if entry.conn == nil || len(entry.conn.LaneStats()) != 1 {
		t.Fatal("invalid joins changed the session")
	}
}

func TestBondRejectsUnverifiableIntermediateBeforeTargetOpen(t *testing.T) {
	if testing.Short() {
		t.Skip("old TLS peer on loopback")
	}
	p := testBondPKI(t)
	l, hop := bondTestListener(t, 71, ListenerTransportModeTLSTCP, false)
	_, next := bondTestListener(t, 72, ListenerTransportModeTLSTCP, true)
	// Emulate the previous TLS/mux binary: authenticated TLS, no
	// single-open ALPN and no support for the forwarding metadata.
	cfg, err := serverTLSConfig(t.Context(), p, l)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp4", hop.Address, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	observed := make(chan int, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		var b [1]byte
		n, _ := c.Read(b[:])
		observed <- n
	}()
	target, count, _ := bondCountedTarget(t)
	_, _, err = DialWithResult(t.Context(), "tcp", target, []Hop{hop, next}, p)
	if !errors.Is(err, errLegacyIntermediate) {
		t.Fatalf("unexpected error: %v", err)
	}
	if n := <-observed; n != 0 || count.Load() != 0 {
		t.Fatalf("legacy application bytes %d, target accepts %d", n, count.Load())
	}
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

type cancelCommitDialer struct{}

func (d cancelCommitDialer) DialTCP(ctx context.Context, address string, _ *int) (net.Conn, error) {
	conn, err := new(net.Dialer).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, err
	}
	// Simulate an origin that has accepted, but whose open result has not
	// reached the client before every acceleration lane is lost.
	<-ctx.Done()
	_ = conn.Close()
	return nil, ctx.Err()
}
func (cancelCommitDialer) OpenUDP(context.Context, string, *int) (UDPPacketPeer, error) {
	return nil, errors.New("unexpected UDP dial")
}

func TestBondCancellationAfterCommitNeverRedialsTarget(t *testing.T) {
	if testing.Short() {
		t.Skip("real TLS and PKI")
	}
	p := testBondPKI(t)
	l, h := bondTestListener(t, 71, ListenerTransportModeTLSTCP, true)
	d := cancelCommitDialer{}
	s, err := StartWithOptions(t.Context(), []Listener{l}, p, StartOptions{FinalHopDialer: d})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	target, count, accepted := bondCountedTarget(t)
	done := make(chan error, 1)
	profile := 17
	go func() {
		_, _, err := DialWithResult(ctx, "tcp", target, []Hop{h}, p, DialOptions{EgressProfileID: &profile, InitialPayload: []byte("once")})
		done <- err
	}()
	select {
	case <-accepted:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, ErrOpenCommitted) {
			t.Fatalf("outcome lost: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not stop open")
	}
	if count.Load() != 1 {
		t.Fatalf("accepted %d times", count.Load())
	}
}

// Start the baseline TLS/mux wire path, whose TLS listener negotiated no
// ALPN. This exercises fallback at the actual version boundary.
func startBondLegacyMux(t *testing.T, p *bondTestPKI, l Listener) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	old := newRelayServer(ctx, p, StartOptions{})
	cfg, err := serverTLSConfig(ctx, p, l)
	if err != nil {
		t.Fatal(err)
	}
	ln, err := tls.Listen("tcp4", net.JoinHostPort("127.0.0.1", strconv.Itoa(l.ListenPort)), cfg)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	listenerDone := make(chan struct{})
	go func() {
		defer close(listenerDone)
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			old.trackConn(c)
			wg.Add(1)
			go func() {
				defer wg.Done()
				defer old.untrackConn(c)
				defer c.Close()
				tlsConn := c.(*tls.Conn)
				if err := handshakeTLS(ctx, tlsConn); err == nil {
					old.handleMuxTLSTCPConn(c, l)
				}
			}()
		}
	}()
	t.Cleanup(func() { ln.Close(); <-listenerDone; cancel(); old.Close(); wg.Wait() })
}

func TestBondFallsBackToLegacyFinalHopOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("real TLS and PKI")
	}
	for _, newFirst := range []bool{false, true} {
		t.Run(strconv.FormatBool(newFirst), func(t *testing.T) {
			p := testBondPKI(t)
			l1, h1 := bondTestListener(t, 71, ListenerTransportModeTLSTCP, newFirst)
			l2, h2 := bondTestListener(t, 72, ListenerTransportModeTLSTCP, false)
			startBondLegacyMux(t, p, l2)
			if newFirst {
				s, err := Start(t.Context(), []Listener{l1}, p)
				if err != nil {
					t.Fatal(err)
				}
				defer s.Close()
				h2.Listener.RelayAcceleration = true
			} else {
				startBondLegacyMux(t, p, l1)
			}
			target, count, _ := bondCountedTarget(t)
			c, err := Dial(t.Context(), "tcp", target, []Hop{h1, h2}, p)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			if err := c.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
				t.Fatal(err)
			}
			assertRoundTrip(t, c, []byte("legacy path"))
			if count.Load() != 1 {
				t.Fatalf("target accepts %d", count.Load())
			}
		})
	}
}

func TestBondIntermediateReportsUnsubmittedBeforeTryingOtherRoute(t *testing.T) {
	if testing.Short() {
		t.Skip("real TLS before legacy intermediate")
	}
	p := testBondPKI(t)
	l1, h1 := bondTestListener(t, 71, ListenerTransportModeTLSTCP, true)
	l2, h2 := bondTestListener(t, 72, ListenerTransportModeTLSTCP, false)
	startBondLegacyMux(t, p, l2)
	s, err := Start(t.Context(), []Listener{l1}, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	_, h3 := newRelayEndpoint(t, p.fakeTLSMaterialProvider, 73, "tail", "pin_only", true, false)
	target, count, _ := bondCountedTarget(t)
	_, err = Dial(t.Context(), "tcp", target, []Hop{h1, h2, h3}, p)
	if err == nil || errors.Is(err, ErrOpenCommitted) || !strings.Contains(err.Error(), errLegacyIntermediate.Error()) || count.Load() != 0 {
		t.Fatalf("unsafe failure %v, accepts %d", err, count.Load())
	}
	c, err := Dial(t.Context(), "tcp", target, []Hop{h1}, p)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	assertRoundTrip(t, c, []byte("selected alternative"))
	if count.Load() != 1 {
		t.Fatalf("expected one final target, got %d", count.Load())
	}
}

// dialLegacyBondLane speaks the released nre-relay-bond/1 client handshake.
func dialLegacyBondLane(t *testing.T, hop Hop, p TLSMaterialProvider) *bondTransport {
	t.Helper()
	cfg, err := clientTLSConfig(t.Context(), p, hop.Listener, hop.Address, hop.ServerName)
	if err != nil {
		t.Fatal(err)
	}
	cfg.NextProtos = []string{relayBondALPN, relayStrictALPN}
	tc, err := tls.Dial("tcp4", hop.Address, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := tc.ConnectionState().NegotiatedProtocol; got != relayBondALPN {
		tc.Close()
		t.Fatalf("legacy client negotiated %q", got)
	}
	lane, err := authenticatedBondTransport(tc, tc.ConnectionState())
	if err != nil {
		t.Fatal(err)
	}
	return lane
}

func TestBondListenerServesReleasedVersionOneClients(t *testing.T) {
	if testing.Short() {
		t.Skip("authenticated physical transports")
	}
	p := testBondPKI(t)
	l, h := bondTestListener(t, 71, ListenerTransportModeTLSTCP, true)
	s, err := Start(t.Context(), []Listener{l}, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	target, count, _ := bondCountedTarget(t)
	first, second := dialLegacyBondLane(t, h, p), dialLegacyBondLane(t, h, p)
	defer first.Close()
	defer second.Close()
	_ = first.SetDeadline(time.Now().Add(4 * time.Second))
	_ = second.SetDeadline(time.Now().Add(4 * time.Second))
	if err := writeAll(first, []byte{bondPrepare}); err != nil {
		t.Fatal(err)
	}
	if err := readBondAccepted(first); err != nil {
		t.Fatal(err)
	}
	var key bond.Key
	if _, err := io.ReadFull(first, key[:]); err != nil {
		t.Fatal(err)
	}
	c, err := bond.New(key, first)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	request := append([]byte{bondJoin}, key[:]...)
	if err := writeAll(second, append(request, bondJoinProof(first.binding, second.binding, key)...)); err != nil {
		t.Fatal(err)
	}
	if err := readBondAccepted(second); err != nil {
		t.Fatal(err)
	}
	_ = first.SetDeadline(time.Time{})
	_ = second.SetDeadline(time.Time{})
	if err := c.Join(key, second); err != nil {
		t.Fatal(err)
	}
	if _, err := exchangeRelayOpenFrame(c, relayOpenFrame{Kind: "tcp", Target: target}); err != nil {
		t.Fatal(err)
	}
	_ = c.SetDeadline(time.Now().Add(4 * time.Second))
	assertRoundTrip(t, c, bytes.Repeat([]byte{3}, 256<<10))
	if n := count.Load(); n != 1 {
		t.Fatalf("target accepts %d", n)
	}
}

// Version 2 pipelines prepare, join and the open. A join that overtakes its
// prepare lane waits for the session instead of being rejected.
func TestBondPipelinedJoinMayArriveFirst(t *testing.T) {
	if testing.Short() {
		t.Skip("authenticated physical transports")
	}
	p := testBondPKI(t)
	l, h := bondTestListener(t, 71, ListenerTransportModeTLSTCP, true)
	s, err := Start(t.Context(), []Listener{l}, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	first, err := dialBondLane(t.Context(), l.TransportMode, h, p, DialOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := dialBondLane(t.Context(), l.TransportMode, h, p, DialOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	key := bond.Key{4, 2}
	join := append([]byte{bondJoin}, key[:]...)
	if err := writeAll(second, append(join, bondJoinProof(first.binding, second.binding, key)...)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if err := writeAll(first, append([]byte{bondPrepare}, key[:]...)); err != nil {
		t.Fatal(err)
	}
	_ = first.SetDeadline(time.Now().Add(2 * time.Second))
	_ = second.SetDeadline(time.Now().Add(2 * time.Second))
	if err := readBondAccepted(first); err != nil {
		t.Fatal(err)
	}
	if err := readBondAccepted(second); err != nil {
		t.Fatalf("join that preceded prepare: %v", err)
	}
	s.bondSessions.mu.Lock()
	entry := s.bondSessions.entries[key]
	s.bondSessions.mu.Unlock()
	if entry.conn == nil || len(entry.conn.LaneStats()) != 2 {
		t.Fatal("pipelined join did not attach")
	}
}

// The pipelined open follows a prepare that the listener refuses for
// capacity. The refusal proves the open was unread, so the ordinary path
// submits the target exactly once.
func TestBondBusyListenerFallsBackBeforeSubmitting(t *testing.T) {
	if testing.Short() {
		t.Skip("authenticated physical transports")
	}
	p := testBondPKI(t)
	l, h := bondTestListener(t, 71, ListenerTransportModeTLSTCP, true)
	s, err := Start(t.Context(), []Listener{l}, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	target, count, _ := bondCountedTarget(t)
	// Leave one slot for the initiator so only the listener is refused.
	held := 0
	for len(bondCapacity) < cap(bondCapacity)-1 {
		bondCapacity <- struct{}{}
		held++
	}
	defer func() {
		for range held {
			<-bondCapacity
		}
	}()
	c, err := Dial(t.Context(), "tcp", target, []Hop{h}, p)
	if err != nil {
		t.Fatalf("busy listener: %v", err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(4 * time.Second))
	if _, ok := c.(*bond.Conn); ok {
		t.Fatal("refused prepare still produced a bonded stream")
	}
	assertRoundTrip(t, c, []byte("ordinary after busy"))
	if n := count.Load(); n != 1 {
		t.Fatalf("target accepts %d", n)
	}
}
