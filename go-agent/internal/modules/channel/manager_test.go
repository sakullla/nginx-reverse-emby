package channel

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

func testManagerConfig(agentID string, credentials relay.TunnelCredentialProvider) Config {
	return Config{
		AgentID:        agentID,
		Credentials:    credentials,
		BackoffBase:    20 * time.Millisecond,
		BackoffLimit:   200 * time.Millisecond,
		ConnectTimeout: 5 * time.Second,
		UDPIdleTimeout: 2 * time.Second,
	}
}

func startTCPEcho(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen backend: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}()
		}
	}()
	return listener.Addr().String()
}

func startUDPEcho(t *testing.T) string {
	t.Helper()
	address, err := net.ResolveUDPAddr("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("resolve backend: %v", err)
	}
	socket, err := net.ListenUDP("udp", address)
	if err != nil {
		t.Fatalf("listen backend: %v", err)
	}
	t.Cleanup(func() { _ = socket.Close() })
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, peer, err := socket.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = socket.WriteToUDP(buf[:n], peer)
		}
	}()
	return socket.LocalAddr().String()
}

type channelTestRig struct {
	t       *testing.T
	entry   *Manager
	exit    *Manager
	ingress string
	bridge  string
	spec    SessionSpec
}

func newChannelTestRig(t *testing.T, ca *testCA, protocol, backend string) *channelTestRig {
	t.Helper()
	entryPKI := newTestTunnelPKI(t, ca)
	entryPKI.issueAgent("entry-agent")
	exitPKI := newTestTunnelPKI(t, ca)
	exitPKI.issueAgent("exit-agent")

	entry, err := NewManager(testManagerConfig("entry-agent", entryPKI))
	if err != nil {
		t.Fatalf("entry manager: %v", err)
	}
	t.Cleanup(func() { _ = entry.Close() })
	exit, err := NewManager(testManagerConfig("exit-agent", exitPKI))
	if err != nil {
		t.Fatalf("exit manager: %v", err)
	}
	t.Cleanup(func() { _ = exit.Close() })

	entryStatus, err := entry.Ensure(context.Background(), SessionSpec{
		SessionID:    "session-1",
		Role:         RoleEntry,
		Protocol:     protocol,
		EntryAgentID: "entry-agent",
		ExitAgentID:  "exit-agent",
	})
	if err != nil {
		t.Fatalf("entry ensure: %v", err)
	}
	if entryStatus.IngressAddress == "" || entryStatus.BridgeAddress == "" {
		t.Fatalf("entry status lacks bound addresses: %+v", entryStatus)
	}
	_, ingressPort, _ := net.SplitHostPort(entryStatus.IngressAddress)

	return &channelTestRig{
		t:       t,
		entry:   entry,
		exit:    exit,
		ingress: net.JoinHostPort("127.0.0.1", ingressPort),
		bridge:  entryStatus.BridgeAddress,
		spec: SessionSpec{
			SessionID:      "session-1",
			Role:           RoleExit,
			Protocol:       protocol,
			EntryAgentID:   "entry-agent",
			ExitAgentID:    "exit-agent",
			DialAddress:    net.JoinHostPort("127.0.0.1", ingressPort),
			BackendAddress: backend,
		},
	}
}

func (rig *channelTestRig) ensureExit(t *testing.T) SessionStatus {
	t.Helper()
	status, err := rig.exit.Ensure(context.Background(), rig.spec)
	if err != nil {
		t.Fatalf("exit ensure: %v", err)
	}
	return status
}

func waitForStatus(t *testing.T, manager *Manager, sessionID, want string) SessionStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		status, err := manager.Status(context.Background(), sessionID)
		if err != nil {
			t.Fatalf("status: %v", err)
		}
		if status.State == want {
			return status
		}
		time.Sleep(10 * time.Millisecond)
	}
	status, _ := manager.Status(context.Background(), sessionID)
	t.Fatalf("session %s did not reach state %q, last %+v", sessionID, want, status)
	return SessionStatus{}
}

func assertBridgeEcho(t *testing.T, bridge string, message string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", bridge, 2*time.Second)
	if err != nil {
		t.Fatalf("dial bridge: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte(message)); err != nil {
		t.Fatalf("write: %v", err)
	}
	buf := make([]byte, len(message))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(buf) != message {
		t.Fatalf("echo = %q, want %q", buf, message)
	}
}

func TestChannelTCPEndToEndDirect(t *testing.T) {
	rig := newChannelTestRig(t, newTestCA(t, "domain-1"), ProtocolTCP, startTCPEcho(t))
	status := rig.ensureExit(t)
	if status.State != StateOnline {
		t.Fatalf("exit status = %+v, want online", status)
	}
	waitForStatus(t, rig.entry, "session-1", StateOnline)
	assertBridgeEcho(t, rig.bridge, "hello reverse channel")
}

func TestIntegrationChannelStrictSwitchClosesActiveMux(t *testing.T) {
	if testing.Short() {
		t.Skip("requires live TLS and bridged TCP sessions")
	}
	rig := newChannelTestRig(t, newTestCAWithProfile(t, "strict-channel.test", pkicrypto.MLDSA65), ProtocolTCP, startTCPEcho(t))
	if status := rig.ensureExit(t); status.State != StateOnline {
		t.Fatalf("compatibility channel status = %+v", status)
	}
	waitForStatus(t, rig.entry, "session-1", StateOnline)
	rig.entry.mu.Lock()
	entry := rig.entry.sessions["session-1"].runtime.(*entryRuntime)
	rig.entry.mu.Unlock()
	oldMux := entry.currentMux()
	if oldMux == nil {
		t.Fatal("compatibility connection disappeared before policy switch")
	}
	old, err := net.DialTimeout("tcp", rig.bridge, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	_ = old.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err := old.Write([]byte("old")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 3)
	if _, err := io.ReadFull(old, buf); err != nil || string(buf) != "old" {
		t.Fatalf("compatibility channel returned %q: %v", buf, err)
	}
	for _, manager := range []*Manager{rig.entry, rig.exit} {
		provider := manager.cfg.Credentials.(*testTunnelPKI)
		provider.mu.Lock()
		provider.security.TransportMode = pkicrypto.TransportStrict
		provider.mu.Unlock()
	}
	if _, err := old.Read(buf); err == nil {
		t.Fatal("compatibility stream survived transport policy change")
	} else if timeout, ok := err.(net.Error); ok && timeout.Timeout() {
		t.Fatal("policy change did not close compatibility stream")
	}
	// The old stream can close before the entry publishes the replacement mux.
	var active *mux
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		active = entry.currentMux()
		if active != nil && active != oldMux {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if active == nil || active == oldMux {
		t.Fatal("entry did not publish a replacement mux after the policy switch")
	}
	state := active.conn.(*tls.Conn).ConnectionState()
	if err := pkicrypto.ValidateStrictNegotiation(state); err != nil {
		t.Fatal(err)
	}
	if len(state.PeerCertificates) != 2 || state.PeerCertificates[0].SignatureAlgorithm != x509.MLDSA65 || state.PeerCertificates[1].SignatureAlgorithm != x509.MLDSA65 {
		t.Fatal("strict Channel did not present an ML-DSA-65 chain")
	}
	assertBridgeEcho(t, rig.bridge, "strict channel reconnected")
	t.Logf("Channel reconnected with TLS version %x, group %s, signature %s", state.Version, state.CurveID, state.PeerCertificates[0].SignatureAlgorithm)
	client, err := relay.AgentTunnelClientTLSConfig(context.Background(), rig.exit.cfg.Credentials, "entry-agent")
	if err != nil {
		t.Fatal(err)
	}
	client.CurvePreferences = []tls.CurveID{tls.X25519}
	if conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", rig.ingress, client); err == nil {
		_ = conn.Close()
		t.Fatal("strict Channel accepted a client with only a traditional group")
	}
}

func TestIntegrationChannelReadinessTracksFreshActiveMux(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a real post-quantum Channel handshake")
	}
	rig := newChannelTestRig(t, newTestCAWithProfile(t, "channel-readiness.test", pkicrypto.MLDSA65), ProtocolTCP, startTCPEcho(t))
	if got := rig.ensureExit(t); got.State != StateOnline {
		t.Fatalf("initial Channel status = %+v", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	read := func(m *Manager, generation string) StrictSessionReadiness {
		t.Helper()
		reports, err := m.StrictReadiness(ctx, generation)
		if err != nil || len(reports) != 1 {
			t.Fatalf("read active Channel: %+v, %v", reports, err)
		}
		return reports[0]
	}
	if result := read(rig.entry, "first"); result.Proof != nil || result.Blocker == "" {
		t.Fatalf("adopted a Channel mux established before readiness collection: %+v", result)
	}
	waitPair := func(generation string) (StrictSessionReadiness, StrictSessionReadiness) {
		t.Helper()
		for ctx.Err() == nil {
			entry := read(rig.entry, generation)
			exit := read(rig.exit, generation)
			if entry.Proof != nil && exit.Proof != nil && entry.Proof.ConnectionID == exit.Proof.ConnectionID {
				return entry, exit
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("missing paired Channel readiness proofs")
		return StrictSessionReadiness{}, StrictSessionReadiness{}
	}
	entry, exit := waitPair("first")
	if entry.PeerAgentID != "exit-agent" || exit.PeerAgentID != "entry-agent" || entry.Proof.PeerCertificateSHA256 != exit.Proof.LocalCertificateSHA256 ||
		entry.ActiveConnectionID == "" || entry.ActiveConnectionID != exit.ActiveConnectionID {
		t.Fatalf("Channel proof identity differs from the active pair: %+v, %+v", entry, exit)
	}
	if result := read(rig.entry, "second"); result.Proof != nil {
		t.Fatal("a changed generation reused the old Channel proof")
	}
	_ = read(rig.exit, "second")
	newEntry, _ := waitPair("second")
	if newEntry.Proof.Generation != "second" || newEntry.Proof.ConnectionID == entry.Proof.ConnectionID || newEntry.ActiveConnectionID != entry.ActiveConnectionID {
		t.Fatal("a new generation did not establish a fresh Channel handshake")
	}
	assertBridgeEcho(t, rig.bridge, "Channel remains reachable")
}

func TestIntegrationChannelReadinessRefreshesStrictGeneration(t *testing.T) {
	if testing.Short() {
		t.Skip("requires new strict TLS handshakes")
	}
	rig := newChannelTestRig(t, newTestCAWithProfile(t, "strict-renewed-channel.test", pkicrypto.MLDSA65), ProtocolTCP, startTCPEcho(t))
	ctx, cancel := context.WithTimeout(t.Context(), 12*time.Second)
	defer cancel()
	for _, manager := range []*Manager{rig.entry, rig.exit} {
		provider := manager.cfg.Credentials.(*testTunnelPKI)
		provider.mu.Lock()
		provider.security.TransportMode = pkicrypto.TransportStrict
		provider.mu.Unlock()
		if _, err := manager.StrictReadiness(ctx, "original"); err != nil {
			t.Fatal(err)
		}
	}
	if status := rig.ensureExit(t); status.State != StateOnline {
		t.Fatalf("initial strict Channel is offline: %+v", status)
	}
	waitForStatus(t, rig.entry, rig.spec.SessionID, StateOnline)
	original := waitForPairedChannelProof(t, ctx, rig, "original")
	if status := readOneChannelProof(t, ctx, rig.entry, "replacement"); status.Proof != nil || status.Blocker == "" {
		t.Fatalf("strict Channel used an earlier generation as fresh evidence: %+v", status)
	}
	replacement := waitForPairedChannelProof(t, ctx, rig, "replacement")
	if replacement.Proof.Generation != "replacement" || replacement.Proof.ConnectionID == original.Proof.ConnectionID ||
		replacement.ActiveConnectionID != original.ActiveConnectionID {
		t.Fatalf("strict Channel did not renew proof on the same business mux: %+v", replacement)
	}
	assertBridgeEcho(t, rig.bridge, "strict Channel traffic survives the generation change")
}

func TestIntegrationChannelReadinessRejectsRelayFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("requires live Relay TCP and QUIC connections")
	}
	restoreTimeouts := relay.ConfigureTimeouts(relay.TimeoutConfig{HandshakeTimeout: 250 * time.Millisecond})
	defer restoreTimeouts()
	ca := newTestCAWithProfile(t, "channel-relay-readiness.test", pkicrypto.MLDSA65)
	rig := newChannelTestRig(t, ca, ProtocolTCP, startTCPEcho(t))
	pki := newTestTunnelPKI(t, ca)
	pki.issueAgent("relay-agent")
	listeners := make([]model.RelayListener, 0, 2)
	for _, id := range []int{71, 72} {
		pki.issueListener("relay-agent", id, "relay.test")
		port := freeTCPPort(t)
		listeners = append(listeners, model.RelayListener{
			ID: id, AgentID: "relay-agent", ListenHost: "127.0.0.1", BindHosts: []string{"127.0.0.1"},
			ListenPort: port, PublicHost: "relay.test", PublicPort: port, Enabled: true, Revision: 1,
			TLSMode: relay.TLSModePKIMTLS, PKIIdentityID: pki.listenerIdentityID(id), TransportMode: relay.ListenerTransportModeTLSTCP,
		})
	}
	start := func(values []model.RelayListener) {
		t.Helper()
		server, err := relay.StartWithOptions(t.Context(), values, tunnelOnlyMaterialProvider{tunnel: pki}, relay.StartOptions{GenerationID: "running-relay"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = server.Close() })
	}
	start(listeners)
	quicHop := listeners[1]
	quicHop.TransportMode, quicHop.AllowTransportFallback = relay.ListenerTransportModeQUIC, true
	for _, listener := range []model.RelayListener{listeners[0], quicHop} {
		rig.spec.RelayChain = append(rig.spec.RelayChain, relay.Hop{
			Address: net.JoinHostPort("127.0.0.1", fmt.Sprint(listener.ListenPort)), ServerName: listener.PublicHost, Listener: listener,
		})
	}
	if status := rig.ensureExit(t); status.State != StateOnline {
		t.Fatalf("compatibility fallback did not bring the Channel online: %+v", status)
	}
	waitForStatus(t, rig.entry, rig.spec.SessionID, StateOnline)
	assertBridgeEcho(t, rig.bridge, "compatibility traffic uses TCP fallback")

	ctx, cancel := context.WithTimeout(t.Context(), 14*time.Second)
	defer cancel()
	entry := readOneChannelProof(t, ctx, rig.entry, "routed")
	blocked := readOneChannelProof(t, ctx, rig.exit, "routed")
	if entry.Proof != nil || blocked.Proof != nil || !strings.Contains(blocked.Blocker, "fresh quic Relay listener 72") {
		t.Fatalf("fallback became a readiness proof: entry %+v exit %+v", entry, blocked)
	}
	assertBridgeEcho(t, rig.bridge, "failed strict probe preserves the original mux")

	// Bring up the requested UDP leg while the original TCP fallback stays live.
	quicHop.AllowTransportFallback = false
	start([]model.RelayListener{quicHop})
	proved := waitForPairedChannelProof(t, ctx, rig, "routed")
	if proved.ActiveConnectionID != blocked.ActiveConnectionID {
		t.Fatal("strict probe replaced the business mux")
	}
	assertBridgeEcho(t, rig.bridge, "fresh QUIC proof preserves compatibility traffic")
}

func readOneChannelProof(t *testing.T, ctx context.Context, manager *Manager, generation string) StrictSessionReadiness {
	t.Helper()
	reports, err := manager.StrictReadiness(ctx, generation)
	if err != nil || len(reports) != 1 {
		t.Fatalf("read Channel evidence: %+v, %v", reports, err)
	}
	return reports[0]
}

func waitForPairedChannelProof(t *testing.T, ctx context.Context, rig *channelTestRig, generation string) StrictSessionReadiness {
	t.Helper()
	var left, right StrictSessionReadiness
	for ctx.Err() == nil {
		left = readOneChannelProof(t, ctx, rig.entry, generation)
		right = readOneChannelProof(t, ctx, rig.exit, generation)
		if left.Proof != nil && right.Proof != nil && left.Proof.ConnectionID == right.Proof.ConnectionID &&
			left.ActiveConnectionID == right.ActiveConnectionID {
			return left
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("paired Channel proof unavailable: entry %+v exit %+v", left, right)
	return StrictSessionReadiness{}
}

func TestChannelUDPEndToEndDirect(t *testing.T) {
	rig := newChannelTestRig(t, newTestCA(t, "domain-1"), ProtocolUDP, startUDPEcho(t))
	status := rig.ensureExit(t)
	if status.State != StateOnline {
		t.Fatalf("exit status = %+v, want online", status)
	}
	waitForStatus(t, rig.entry, "session-1", StateOnline)

	bridgeAddress, err := net.ResolveUDPAddr("udp", rig.bridge)
	if err != nil {
		t.Fatalf("resolve bridge: %v", err)
	}
	conn, err := net.DialUDP("udp", nil, bridgeAddress)
	if err != nil {
		t.Fatalf("dial bridge: %v", err)
	}
	defer conn.Close()
	messages := [][]byte{[]byte("udp datagram"), bytes.Repeat([]byte{0xa5}, 65000), []byte("tail")}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 64*1024)
	for i, message := range messages {
		if _, err := conn.Write(message); err != nil {
			t.Fatalf("write: %v", err)
		}
		n, err := conn.Read(buf)
		if err != nil || !bytes.Equal(buf[:n], message) {
			t.Fatalf("datagram %d: received %d bytes, error %v, want %d matching bytes", i, n, err, len(message))
		}
	}
}

func TestChannelUDPReopensAfterSilentBackendTimesOut(t *testing.T) {
	if testing.Short() {
		t.Skip("requires live TLS and UDP sockets")
	}
	backend, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer backend.Close()
	rig := newChannelTestRig(t, newTestCA(t, "domain-1"), ProtocolUDP, backend.LocalAddr().String())
	rig.exit.cfg.UDPIdleTimeout = 100 * time.Millisecond
	rig.ensureExit(t)
	waitForStatus(t, rig.entry, "session-1", StateOnline)
	addr, err := net.ResolveUDPAddr("udp", rig.bridge)
	if err != nil {
		t.Fatal(err)
	}
	client, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	deliver := func(message string) {
		t.Helper()
		if _, err := client.Write([]byte(message)); err != nil {
			t.Fatal(err)
		}
		if err := backend.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		var payload [64]byte
		n, _, err := backend.ReadFromUDP(payload[:])
		if err != nil || string(payload[:n]) != message {
			t.Fatalf("backend received %q, error %v, want %q", payload[:n], err, message)
		}
	}
	deliver("first")
	rig.entry.mu.Lock()
	entry := rig.entry.sessions["session-1"].runtime.(*entryRuntime)
	rig.entry.mu.Unlock()
	tunnel := entry.currentMux()
	tunnel.mu.Lock()
	first := tunnel.streams[1]
	tunnel.mu.Unlock()
	if first != nil {
		select {
		case <-first.done:
		case <-time.After(time.Second):
			t.Fatal("exit failed to retire the silent backend stream")
		}
	}
	deliver("first packet after idle")
}

// startHalfCloseResponser serves one response per connection, but only after
// the peer half-closes: the response bytes are generated strictly after the
// channel propagated the FIN, so a stream aborted on first EOF loses them.
func startHalfCloseResponser(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen backend: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				request, err := io.ReadAll(conn)
				if err != nil {
					return
				}
				response := append([]byte("response: "), request...)
				response = append(response, " (after fin)"...)
				_, _ = conn.Write(response)
			}()
		}
	}()
	return listener.Addr().String()
}

func TestChannelTCPHalfCloseDeliversTailResponse(t *testing.T) {
	rig := newChannelTestRig(t, newTestCA(t, "domain-1"), ProtocolTCP, startHalfCloseResponser(t))
	if status := rig.ensureExit(t); status.State != StateOnline {
		t.Fatalf("exit status = %+v, want online", status)
	}
	waitForStatus(t, rig.entry, "session-1", StateOnline)

	conn, err := net.DialTimeout("tcp", rig.bridge, 2*time.Second)
	if err != nil {
		t.Fatalf("dial bridge: %v", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte("half-close payload")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if tcp, ok := conn.(*net.TCPConn); ok {
		if err := tcp.CloseWrite(); err != nil {
			t.Fatalf("client half-close: %v", err)
		}
	}
	response, err := io.ReadAll(conn)
	if err != nil {
		t.Fatalf("read response after half-close: %v", err)
	}
	if want := "response: half-close payload (after fin)"; string(response) != want {
		t.Fatalf("response = %q, want %q", response, want)
	}
}

func TestChannelConcurrentEnsureKeepsSingleRuntime(t *testing.T) {
	rig := newChannelTestRig(t, newTestCA(t, "domain-1"), ProtocolTCP, startTCPEcho(t))

	const concurrency = 4
	results := make(chan SessionStatus, concurrency)
	for i := 0; i < concurrency; i++ {
		go func() {
			status, err := rig.exit.Ensure(context.Background(), rig.spec)
			if err != nil {
				t.Errorf("concurrent ensure: %v", err)
				return
			}
			results <- status
		}()
	}
	online := false
	for i := 0; i < concurrency; i++ {
		select {
		case status := <-results:
			if status.State == StateOnline {
				online = true
			}
		case <-time.After(10 * time.Second):
			t.Fatal("concurrent ensures did not return")
		}
	}
	if !online {
		waitForStatus(t, rig.exit, "session-1", StateOnline)
	}
	waitForStatus(t, rig.entry, "session-1", StateOnline)

	// Exactly one runtime may survive the concurrent ensures: a leaked loser
	// would reconnect after teardown and flip the entry back online.
	if err := rig.exit.Teardown(context.Background(), "session-1"); err != nil {
		t.Fatalf("teardown: %v", err)
	}
	waitForStatus(t, rig.entry, "session-1", StateOffline)
	time.Sleep(500 * time.Millisecond)
	status, err := rig.entry.Status(context.Background(), "session-1")
	if err != nil {
		t.Fatalf("entry status: %v", err)
	}
	if status.State != StateOffline {
		t.Fatalf("a leaked runtime reconnected after teardown: %+v", status)
	}
}

func TestChannelReconnectsAfterChannelKilled(t *testing.T) {
	rig := newChannelTestRig(t, newTestCA(t, "domain-1"), ProtocolTCP, startTCPEcho(t))
	if status := rig.ensureExit(t); status.State != StateOnline {
		t.Fatalf("exit status = %+v, want online", status)
	}
	waitForStatus(t, rig.entry, "session-1", StateOnline)

	// Kill the established channel at the entry side without touching the
	// ingress listener: the exit must observe the drop and reconnect.
	rig.entry.mu.Lock()
	current := rig.entry.sessions["session-1"]
	rig.entry.mu.Unlock()
	if current == nil {
		t.Fatal("entry session is missing")
	}
	entry, ok := current.runtime.(*entryRuntime)
	if !ok {
		t.Fatalf("entry runtime type %T", current.runtime)
	}
	entry.mu.Lock()
	active := entry.active
	entry.mu.Unlock()
	if active == nil {
		t.Fatal("entry has no active channel")
	}
	_ = active.Close()

	// Wait until both peers observed the drop before waiting for the
	// reconnect, so the online states below cannot be stale.
	waitForStatus(t, rig.entry, "session-1", StateOffline)
	waitForStatus(t, rig.exit, "session-1", StateOffline)
	waitForStatus(t, rig.exit, "session-1", StateOnline)
	waitForStatus(t, rig.entry, "session-1", StateOnline)
	assertBridgeEcho(t, rig.bridge, "after reconnect")
}

// expectTLSAlert asserts the peer tears the connection down. TLS 1.3 clients
// finish their handshake before the server validates the client certificate,
// so a rejected peer is only observable on the first record exchange.
func expectTLSAlert(t *testing.T, conn *tls.Conn, what string) {
	t.Helper()
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write([]byte{1}); err != nil {
		return
	}
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		_ = conn.Close()
		t.Fatalf("expected %s to be rejected", what)
	}
}

func TestChannelRejectsNonMTLSHandshake(t *testing.T) {
	ca := newTestCA(t, "domain-1")
	rig := newChannelTestRig(t, ca, ProtocolTCP, startTCPEcho(t))

	// A peer without any client credential must be rejected. The server may
	// only signal the rejection after the TLS 1.3 client finished, so probe
	// with a record exchange when the client-side handshake returns nil.
	plain := &tls.Config{InsecureSkipVerify: true, MinVersion: tls.VersionTLS13} //nolint:gosec // test probes rejection
	conn, err := tls.Dial("tcp", rig.ingress, plain)
	if err == nil {
		expectTLSAlert(t, conn, "handshake without client certificate")
	}

	// A peer with a credential from a different authority must be rejected.
	foreignCA := newTestCA(t, "domain-1")
	foreign := newTestTunnelPKI(t, foreignCA)
	foreign.issueAgent("exit-agent")
	foreignConfig, err := relay.AgentTunnelClientTLSConfig(context.Background(), foreign, "entry-agent")
	if err != nil {
		t.Fatalf("foreign client config: %v", err)
	}
	rawConn, err := net.DialTimeout("tcp", rig.ingress, 2*time.Second)
	if err != nil {
		t.Fatalf("dial ingress: %v", err)
	}
	foreignConn := tls.Client(rawConn, foreignConfig)
	if err := foreignConn.Handshake(); err == nil {
		expectTLSAlert(t, foreignConn, "handshake with foreign credential")
	}

	status, err := rig.entry.Status(context.Background(), "session-1")
	if err != nil {
		t.Fatalf("entry status: %v", err)
	}
	if status.State != StateOffline {
		t.Fatalf("entry status = %+v, want offline after rejected handshakes", status)
	}
}

func TestChannelRejectsWrongAgentIdentity(t *testing.T) {
	ca := newTestCA(t, "domain-1")
	rig := newChannelTestRig(t, ca, ProtocolTCP, startTCPEcho(t))

	// A valid credential owned by a different agent must be rejected: the
	// session pins the expected exit agent identity.
	impostor := newTestTunnelPKI(t, ca)
	impostor.issueAgent("impostor-agent")
	config, err := relay.AgentTunnelClientTLSConfig(context.Background(), impostor, "entry-agent")
	if err != nil {
		t.Fatalf("impostor client config: %v", err)
	}
	rawConn, err := net.DialTimeout("tcp", rig.ingress, 2*time.Second)
	if err != nil {
		t.Fatalf("dial ingress: %v", err)
	}
	conn := tls.Client(rawConn, config)
	if err := conn.Handshake(); err == nil {
		expectTLSAlert(t, conn, "handshake from the wrong agent identity")
	}
}

func TestChannelExitReportsOfflineWhenEntryUnreachable(t *testing.T) {
	rig := newChannelTestRig(t, newTestCA(t, "domain-1"), ProtocolTCP, startTCPEcho(t))
	rig.spec.DialAddress = "127.0.0.1:1" // unreachable
	status := rig.ensureExit(t)
	if status.State != StateOffline {
		t.Fatalf("exit status = %+v, want offline", status)
	}
	if status.LastError == "" {
		t.Fatal("exit status should report the dial failure")
	}
}

func TestChannelEnsureIsIdempotentAndTeardownReleases(t *testing.T) {
	rig := newChannelTestRig(t, newTestCA(t, "domain-1"), ProtocolTCP, startTCPEcho(t))
	first := rig.ensureExit(t)
	second := rig.ensureExit(t)
	if first.State != StateOnline || second.State != StateOnline {
		t.Fatalf("idempotent ensure states = %+v / %+v", first, second)
	}

	entryReensure, err := rig.entry.Ensure(context.Background(), SessionSpec{
		SessionID: "session-1", Role: RoleEntry, Protocol: ProtocolTCP,
		EntryAgentID: "entry-agent", ExitAgentID: "exit-agent",
	})
	if err != nil {
		t.Fatalf("entry re-ensure: %v", err)
	}
	if entryReensure.IngressAddress != rig.ingress && entryReensure.IngressAddress == "" {
		t.Fatalf("entry re-ensure lost ingress address: %+v", entryReensure)
	}

	if err := rig.exit.Teardown(context.Background(), "session-1"); err != nil {
		t.Fatalf("exit teardown: %v", err)
	}
	status, err := rig.exit.Status(context.Background(), "session-1")
	if err != nil {
		t.Fatalf("exit status: %v", err)
	}
	if status.State != StateOffline {
		t.Fatalf("status after teardown = %+v, want offline", status)
	}
	// Teardown is idempotent and rejects malformed identities.
	if err := rig.exit.Teardown(context.Background(), "session-1"); err != nil {
		t.Fatalf("repeat teardown: %v", err)
	}
	if err := rig.exit.Teardown(context.Background(), "bad\nid"); err == nil {
		t.Fatal("teardown accepted an invalid session id")
	}
}

func TestChannelDialThroughRelayChain(t *testing.T) {
	ca := newTestCA(t, "domain-1")
	backend := startTCPEcho(t)

	// The relay hop runs on a third agent and terminates pki_mtls itself.
	relayPKI := newTestTunnelPKI(t, ca)
	relayPKI.issueAgent("relay-agent")
	relayPKI.issueListener("relay-agent", 71, "relay.test")

	listenPort := freeTCPPort(t)
	listener := model.RelayListener{
		ID:                     71,
		AgentID:                "relay-agent",
		ListenHost:             "127.0.0.1",
		BindHosts:              []string{"127.0.0.1"},
		ListenPort:             listenPort,
		PublicHost:             "relay.test",
		PublicPort:             listenPort,
		Enabled:                true,
		TLSMode:                relay.TLSModePKIMTLS,
		PKIIdentityID:          relayPKI.listenerIdentityID(71),
		AllowTransportFallback: true,
	}
	server, err := relay.Start(context.Background(), []model.RelayListener{listener}, tunnelOnlyMaterialProvider{tunnel: relayPKI})
	if err != nil {
		t.Fatalf("start relay: %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })

	rig := newChannelTestRig(t, ca, ProtocolTCP, backend)
	rig.spec.SessionID = "session-1"
	rig.spec.RelayChain = []relay.Hop{{
		Address:    net.JoinHostPort("127.0.0.1", fmt.Sprint(listenPort)),
		ServerName: "relay.test",
		Listener:   listener,
	}}
	status := rig.ensureExit(t)
	if status.State != StateOnline {
		t.Fatalf("exit status through relay = %+v, want online", status)
	}
	waitForStatus(t, rig.entry, "session-1", StateOnline)
	assertBridgeEcho(t, rig.bridge, "through the relay chain")
}

func freeTCPPort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("allocate port: %v", err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

func TestChannelStatusObservesCallerCancel(t *testing.T) {
	ca := newTestCA(t, "domain-1")
	pki := newTestTunnelPKI(t, ca)
	pki.issueAgent("entry-agent")
	manager, err := NewManager(testManagerConfig("entry-agent", pki))
	if err != nil {
		t.Fatalf("manager: %v", err)
	}
	t.Cleanup(func() { _ = manager.Close() })

	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := manager.Status(canceled, "session-1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled status error = %v", err)
	}

	deadline, cancelDeadline := context.WithTimeout(context.Background(), time.Nanosecond)
	defer cancelDeadline()
	<-deadline.Done()
	if _, err := manager.Status(deadline, "session-1"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline status error = %v", err)
	}

	if _, err := manager.Ensure(context.Background(), SessionSpec{
		SessionID: "session-1", Role: RoleEntry, Protocol: ProtocolTCP,
		EntryAgentID: "entry-agent", ExitAgentID: "exit-agent",
	}); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	status, err := manager.Status(context.Background(), "session-1")
	if err != nil {
		t.Fatalf("live status: %v", err)
	}
	if status.SessionID != "session-1" || status.State == "" {
		t.Fatalf("live status = %+v", status)
	}
	if _, err := manager.Status(canceled, "session-1"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled live status error = %v", err)
	}
}

func TestChannelProofNeedsRenewalBeforeExpiry(t *testing.T) {
	now := time.Now().UTC()
	ca := newTestCAWithProfile(t, "channel-renew.test", pkicrypto.MLDSA65)
	rig := newChannelTestRig(t, ca, ProtocolTCP, startTCPEcho(t))
	if got := rig.ensureExit(t); got.State != StateOnline {
		t.Fatalf("initial Channel status = %+v", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	entry := waitForPairedChannelProof(t, ctx, rig, "gen-1")
	provider := rig.entry.cfg.Credentials.(*testTunnelPKI)
	security, err := provider.LoadTunnelSecurity(ctx)
	if err != nil {
		t.Fatal(err)
	}
	local, err := provider.LoadTunnelCredential(ctx, relay.AgentTunnelCredentialIdentity)
	if err != nil {
		t.Fatal(err)
	}
	proof := *entry.Proof
	// Fresh 5m proof should not renew immediately.
	if channelProofNeedsRenewal(&proof, security, local, "gen-1", proof.ObservedAt.Add(time.Minute)) {
		t.Fatalf("fresh proof unexpectedly requested early renewal")
	}
	// Within 90s of expiry it must proactively renew before expiring.
	if !channelProofNeedsRenewal(&proof, security, local, "gen-1", proof.ExpiresAt.Add(-60*time.Second)) {
		t.Fatalf("proof within 60s of expiry did not request proactive renewal")
	}
	// Short-lived proof (60s) caps lead time at lifetime/3 (20s).
	shortProof := proof
	shortProof.ObservedAt = now
	shortProof.ExpiresAt = now.Add(60 * time.Second)
	if channelProofNeedsRenewal(&shortProof, security, local, "gen-1", now.Add(30*time.Second)) {
		t.Fatalf("short proof renewed earlier than lifetime/3")
	}
	if !channelProofNeedsRenewal(&shortProof, security, local, "gen-1", now.Add(45*time.Second)) {
		t.Fatalf("short proof did not renew inside lifetime/3")
	}
}
