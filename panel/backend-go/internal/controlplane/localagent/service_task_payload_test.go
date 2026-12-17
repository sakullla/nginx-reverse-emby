package localagent

import (
	"net"
	"testing"
)

func TestTaskRuleIDReadsServiceIDAndLegacyRuleID(t *testing.T) {
	for name, tc := range map[string]struct {
		payload map[string]any
		want    int
		wantErr bool
	}{
		"service_id":          {payload: map[string]any{"service_id": float64(7)}, want: 7},
		"service_id string":   {payload: map[string]any{"service_id": "8"}, want: 8},
		"legacy rule_id":      {payload: map[string]any{"rule_id": 9}, want: 9},
		"both agree":          {payload: map[string]any{"service_id": 10, "rule_id": float64(10)}, want: 10},
		"both disagree":       {payload: map[string]any{"service_id": 10, "rule_id": 11}, wantErr: true},
		"missing":             {payload: map[string]any{}, wantErr: true},
		"fractional":          {payload: map[string]any{"service_id": 1.5}, wantErr: true},
		"null service legacy": {payload: map[string]any{"service_id": nil, "rule_id": 12}, want: 12},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := taskRuleID(tc.payload)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("taskRuleID(%v) = %d, want error", tc.payload, got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("taskRuleID(%v) = %d err=%v, want %d", tc.payload, got, err, tc.want)
			}
		})
	}
}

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
