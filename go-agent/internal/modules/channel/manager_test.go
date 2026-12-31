package channel

import (
	"context"
	"crypto/tls"
	"io"
	"math/rand/v2"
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

func TestIntegrationChannelReadinessRejectsRelayFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("requires live Relay TCP and QUIC connections")
	}
	restoreTimeouts := relay.ConfigureTimeouts(relay.TimeoutConfig{HandshakeTimeout: 600 * time.Millisecond})
	defer restoreTimeouts()
	ca := newTestCAWithProfile(t, "channel-relay-readiness.test", pkicrypto.MLDSA65)
	rig := newChannelTestRig(t, ca, ProtocolTCP, startTCPEcho(t))
	pki := newTestTunnelPKI(t, ca)
	pki.issueAgent("relay-agent")
	const listenerID = 72
	pki.issueListener("relay-agent", listenerID, "relay.test")
	pendingQUIC := reserveRelayPort(t)
	port := pendingQUIC.LocalAddr().(*net.UDPAddr).Port
	listener := model.RelayListener{
		ID: listenerID, AgentID: "relay-agent", ListenHost: "127.0.0.1", BindHosts: []string{"127.0.0.1"},
		ListenPort: port, PublicHost: "relay.test", PublicPort: port, Enabled: true, Revision: 1,
		TLSMode: relay.TLSModePKIMTLS, PKIIdentityID: pki.listenerIdentityID(listenerID), TransportMode: relay.ListenerTransportModeTLSTCP,
	}
	start := func(value model.RelayListener) {
		t.Helper()
		server, err := relay.StartWithOptions(t.Context(), []model.RelayListener{value}, tunnelOnlyMaterialProvider{tunnel: pki}, relay.StartOptions{GenerationID: "running-relay"})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = server.Close() })
	}
	start(listener)
	listener.TransportMode, listener.AllowTransportFallback = relay.ListenerTransportModeQUIC, true
	rig.spec.RelayChain = []relay.Hop{{
		Address: pendingQUIC.LocalAddr().String(), ServerName: listener.PublicHost, Listener: listener,
	}}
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
	if err := pendingQUIC.Close(); err != nil {
		t.Fatal(err)
	}
	listener.AllowTransportFallback = false
	start(listener)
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

// The relay starts on TCP and later adds QUIC on the same port.
// A free TCP port can be occupied or excluded for UDP, especially on Windows.
func reserveRelayPort(t *testing.T) net.PacketConn {
	t.Helper()
	var lastErr error
	for range 16 {
		// Consecutive ephemeral ports can all fall in a reserved range for the other protocol.
		addr := &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 10000 + rand.IntN(39000)}
		udp, err := net.ListenUDP("udp4", addr)
		if err != nil {
			lastErr = err
			continue
		}
		tcp, err := net.Listen("tcp4", udp.LocalAddr().String())
		if err != nil {
			lastErr = err
			_ = udp.Close()
			continue
		}
		_ = tcp.Close()
		t.Cleanup(func() { _ = udp.Close() })
		return udp
	}
	t.Fatalf("could not allocate a loopback port for TCP and UDP: %v", lastErr)
	return nil
}
