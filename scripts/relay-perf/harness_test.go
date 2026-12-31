package main

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestRelayPerfBenchmarkFilterSelectsNamedBenchmarks(t *testing.T) {
	benches := []benchmarkCase{
		{name: "direct_b_c1"},
		{name: "relay_a_to_b_c1"},
		{name: "relay_a_to_b_c8"},
	}
	selected, err := selectBenchmarks("relay_a_to_b_c1,relay_a_to_b_c8", benches)
	if err != nil {
		t.Fatalf("selectBenchmarks() error = %v", err)
	}
	var names []string
	for _, bench := range selected {
		names = append(names, bench.name)
	}
	if got := strings.Join(names, ","); got != "relay_a_to_b_c1,relay_a_to_b_c8" {
		t.Fatalf("selected benchmarks = %q", got)
	}
	if _, err := selectBenchmarks("relay_a_to_b_c1,missing", benches); err == nil {
		t.Fatal("unknown benchmark silently ignored")
	}
}

func TestRelayPerfSnapshotsUseStructuredL4Backends(t *testing.T) {
	cfg := loadConfig()
	snapshots := buildSnapshots(cfg, "cert", "key", "pin")
	for agentID, ruleIndex := range map[string]int{"agent-a": 0, "agent-b": 0} {
		rule := snapshots[agentID].L4Rules[ruleIndex]
		if len(rule.Backends) != 1 {
			t.Fatalf("%s backends = %#v, want one backend", agentID, rule.Backends)
		}
		if rule.Backends[0].Host != cfg.backendHost || rule.Backends[0].Port != cfg.backendPort {
			t.Fatalf("%s backend = %#v, want %s:%d", agentID, rule.Backends[0], cfg.backendHost, cfg.backendPort)
		}
	}
}

func TestTransferForDurationDownloadsUntilDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()
	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		handleBackendConn(conn)
	}()

	deadline := time.Now().Add(150 * time.Millisecond)
	n, err := transferForDuration(ln.Addr().String(), deadline)
	if err != nil {
		t.Fatalf("transferForDuration: %v", err)
	}
	if n <= 0 {
		t.Fatalf("transferForDuration bytes = %d, want > 0", n)
	}

	select {
	case <-done:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("backend connection did not exit after timed transfer")
	}
}
