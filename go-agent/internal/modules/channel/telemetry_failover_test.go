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
