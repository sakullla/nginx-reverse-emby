package localagent

import (
	"net"
	"testing"
)

func TestLocalTCPProbeConnectsToPortServiceBackend(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()
	for _, target := range []string{address, "tcp://" + address} {
		result, err := probeLocalBackendReachability(t.Context(), "local", map[string]any{"mode": "tcp", "target_url": target})
		if err != nil {
			t.Fatal(err)
		}
		if result["status"] != "connected" || result["mode"] != "tcp" {
			t.Fatalf("tcp probe of %s = %#v", target, result)
		}
		if _, ok := result["latency_ms"].(float64); !ok {
			t.Fatalf("tcp probe has no latency: %#v", result)
		}
	}
	_ = listener.Close()

	closed, err := probeLocalBackendReachability(t.Context(), "local", map[string]any{"mode": "tcp", "target_url": address})
	if err != nil {
		t.Fatal(err)
	}
	if closed["status"] != "network_error" {
		t.Fatalf("tcp probe of a closed port = %#v", closed)
	}
	bad, err := probeLocalBackendReachability(t.Context(), "local", map[string]any{"mode": "tcp", "target_url": "http://example.com/"})
	if err != nil || bad["status"] != "untested" {
		t.Fatalf("tcp probe of an http url = %#v err=%v", bad, err)
	}
	if _, err := probeLocalBackendReachability(t.Context(), "local", map[string]any{"mode": "icmp", "target_url": address}); err == nil {
		t.Fatal("unsupported mode accepted")
	}
}
