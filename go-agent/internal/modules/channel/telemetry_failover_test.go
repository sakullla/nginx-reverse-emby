package channel

import (
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"
)

func startTaggedTCPResponder(t *testing.T, tag string) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tagged backend: %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				_, _ = io.WriteString(c, tag)
			}(conn)
		}
	}()
	return listener.Addr().String()
}

func TestChannelTelemetryMultiBackendFailoverAndProbe(t *testing.T) {
	ca := newTestCA(t, "channel-test")
	entryPKI := newTestTunnelPKI(t, ca)
	entryPKI.issueAgent("entry-agent")
	exitPKI := newTestTunnelPKI(t, ca)
	exitPKI.issueAgent("exit-agent")

	entryMgr, err := NewManager(testManagerConfig("entry-agent", entryPKI))
	if err != nil {
		t.Fatal(err)
	}
	defer entryMgr.Close()
	exitMgr, err := NewManager(testManagerConfig("exit-agent", exitPKI))
	if err != nil {
		t.Fatal(err)
	}
	defer exitMgr.Close()

	// Closed primary backend + live secondary backend
	deadLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadAddr := deadLn.Addr().String()
	_ = deadLn.Close()
	liveAddr := startTCPEcho(t)

	ctx := context.Background()
	entryStatus, err := entryMgr.Ensure(ctx, SessionSpec{
		SessionID:    "channel/entry-agent/exit-agent",
		Role:         RoleEntry,
		Protocol:     ProtocolTCP,
		EntryAgentID: "entry-agent",
		ExitAgentID:  "exit-agent",
		ListenHost:   "127.0.0.1",
		BridgeHost:   "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("entry Ensure: %v", err)
	}

	exitStatus, err := exitMgr.Ensure(ctx, SessionSpec{
		SessionID:             "channel/entry-agent/exit-agent",
		Role:                  RoleExit,
		Protocol:              ProtocolTCP,
		EntryAgentID:          "entry-agent",
		ExitAgentID:           "exit-agent",
		DialAddress:           entryStatus.IngressAddress,
		Backends:              []string{deadAddr, liveAddr},
		LoadBalancingStrategy: LBStrategyFailover,
	})
	if err != nil {
		t.Fatalf("exit Ensure: %v", err)
	}
	if exitStatus.State != StateOnline {
		t.Fatalf("exit state = %q (%s), want online", exitStatus.State, exitStatus.LastError)
	}
	waitForStatus(t, entryMgr, "channel/entry-agent/exit-agent", StateOnline)

	// Traffic should transparently fail over from dead primary to live secondary
	conn, err := net.DialTimeout("tcp", entryStatus.BridgeAddress, 2*time.Second)
	if err != nil {
		t.Fatalf("dial bridge: %v", err)
	}
	payload := "hello-failover-telemetry"
	if _, err := io.WriteString(conn, payload); err != nil {
		t.Fatalf("write bridge: %v", err)
	}
	reply := make([]byte, len(payload))
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := io.ReadFull(conn, reply); err != nil {
		t.Fatalf("read bridge: %v", err)
	}
	if string(reply) != payload {
		t.Fatalf("reply = %q, want %q", string(reply), payload)
	}

	// While connection is open, entry telemetry should observe active connection and bytes
	liveEntry, err := entryMgr.Status(ctx, "channel/entry-agent/exit-agent")
	if err != nil {
		t.Fatalf("entry Status: %v", err)
	}
	if liveEntry.Telemetry == nil {
		t.Fatal("expected non-nil entry telemetry")
	}
	if liveEntry.Telemetry.ActiveConnections < 1 {
		t.Fatalf("entry active_connections = %d, want >= 1", liveEntry.Telemetry.ActiveConnections)
	}
	if liveEntry.Telemetry.BytesIn < int64(len(payload)) || liveEntry.Telemetry.BytesOut < int64(len(payload)) {
		t.Fatalf("entry bytes = in:%d out:%d, want >= %d", liveEntry.Telemetry.BytesIn, liveEntry.Telemetry.BytesOut, len(payload))
	}
	if liveEntry.Telemetry.LastActiveAt == "" {
		t.Fatal("expected non-empty last_active_at")
	}
	_ = conn.Close()

	// Wait briefly for initial connect ping-pong RTT to populate on exit side
	deadline := time.Now().Add(2 * time.Second)
	var liveExit SessionStatus
	for time.Now().Before(deadline) {
		liveExit, err = exitMgr.Status(ctx, "channel/entry-agent/exit-agent")
		if err == nil && liveExit.Telemetry != nil && liveExit.Telemetry.RTTMS > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if liveExit.Telemetry == nil || liveExit.Telemetry.RTTMS <= 0 {
		t.Fatalf("expected exit RTTMS > 0 after initial connect ping, got %+v", liveExit.Telemetry)
	}

	// Active probe should find live secondary backend
	probed, err := exitMgr.Probe(ctx, "channel/entry-agent/exit-agent")
	if err != nil {
		t.Fatalf("exit Probe: %v", err)
	}
	if probed.BackendHealth == nil || !probed.BackendHealth.Reachable || probed.BackendHealth.ActiveBackend != liveAddr {
		t.Fatalf("unexpected probe result: %+v", probed.BackendHealth)
	}
	if probed.BackendHealth.CheckedAt == "" {
		t.Fatal("expected CheckedAt on probe result")
	}
}

func TestChannelRoundRobinMultiBackendAndUnreachableProbe(t *testing.T) {
	ca := newTestCA(t, "channel-rr-test")
	entryPKI := newTestTunnelPKI(t, ca)
	entryPKI.issueAgent("entry-rr")
	exitPKI := newTestTunnelPKI(t, ca)
	exitPKI.issueAgent("exit-rr")

	entryMgr, err := NewManager(testManagerConfig("entry-rr", entryPKI))
	if err != nil {
		t.Fatal(err)
	}
	defer entryMgr.Close()
	exitMgr, err := NewManager(testManagerConfig("exit-rr", exitPKI))
	if err != nil {
		t.Fatal(err)
	}
	defer exitMgr.Close()

	b1 := startTaggedTCPResponder(t, "B1")
	b2 := startTaggedTCPResponder(t, "B2")

	ctx := context.Background()
	entryStatus, err := entryMgr.Ensure(ctx, SessionSpec{
		SessionID:    "channel/entry-rr/exit-rr",
		Role:         RoleEntry,
		Protocol:     ProtocolTCP,
		EntryAgentID: "entry-rr",
		ExitAgentID:  "exit-rr",
		ListenHost:   "127.0.0.1",
		BridgeHost:   "127.0.0.1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exitMgr.Ensure(ctx, SessionSpec{
		SessionID:             "channel/entry-rr/exit-rr",
		Role:                  RoleExit,
		Protocol:              ProtocolTCP,
		EntryAgentID:          "entry-rr",
		ExitAgentID:           "exit-rr",
		DialAddress:           entryStatus.IngressAddress,
		Backends:              []string{b1, b2},
		LoadBalancingStrategy: LBStrategyRoundRobin,
	}); err != nil {
		t.Fatal(err)
	}
	waitForStatus(t, entryMgr, "channel/entry-rr/exit-rr", StateOnline)

	seen := map[string]bool{}
	for range 4 {
		conn, err := net.DialTimeout("tcp", entryStatus.BridgeAddress, 2*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
		data, err := io.ReadAll(conn)
		_ = conn.Close()
		if err != nil {
			t.Fatal(err)
		}
		seen[strings.TrimSpace(string(data))] = true
	}
	if !seen["B1"] || !seen["B2"] {
		t.Fatalf("round_robin did not visit both backends, saw %v", seen)
	}

	// Probe unreachable backend
	deadLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	deadAddr := deadLn.Addr().String()
	_ = deadLn.Close()
	if _, err := exitMgr.Ensure(ctx, SessionSpec{
		SessionID:      "channel/entry-rr/exit-rr",
		Role:           RoleExit,
		Protocol:       ProtocolTCP,
		EntryAgentID:   "entry-rr",
		ExitAgentID:    "exit-rr",
		DialAddress:    entryStatus.IngressAddress,
		BackendAddress: deadAddr,
	}); err != nil {
		t.Fatal(err)
	}
	probed, err := exitMgr.Probe(ctx, "channel/entry-rr/exit-rr")
	if err != nil {
		t.Fatal(err)
	}
	if probed.BackendHealth == nil || probed.BackendHealth.Reachable || probed.BackendHealth.Error == "" {
		t.Fatalf("expected unreachable probe error, got %+v", probed.BackendHealth)
	}
	if strings.ContainsAny(probed.BackendHealth.Error, "\r\n") {
		t.Fatalf("probe error must be single-line sanitized: %q", probed.BackendHealth.Error)
	}
}
