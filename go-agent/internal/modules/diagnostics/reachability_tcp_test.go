//go:build !integration

package diagnostics

import (
	"context"
	"errors"
	"net"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

func TestProbeBackendReachabilityTCPModeReportsConnectedWithLatency(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	accepted := make(chan struct{}, 2)
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			accepted <- struct{}{}
			_ = conn.Close()
		}
	}()

	snapshot := model.Snapshot{Revision: 2, L4Rules: []model.L4Rule{{ID: 9, Protocol: "tcp"}}}
	handler := newProbeHandler(t, "edge-1", snapshot)
	handler.probeLiteral = func(context.Context, *url.URL, time.Duration) literalDialObservation {
		t.Fatal("tcp mode used the http probe")
		return literalDialObservation{}
	}
	address := listener.Addr().String()
	for _, target := range []string{address, "tcp://" + address} {
		result, err := handler.HandleTask(context.Background(), control.TaskMessage{
			TaskType:   control.TaskTypeProbeBackendReachability,
			RawPayload: map[string]any{"target_url": target, "mode": "TCP"},
		})
		if err != nil {
			t.Fatalf("HandleTask(%s) error = %v", target, err)
		}
		if result[control.ProbeResultStatus] != control.ProbeStatusConnected {
			t.Fatalf("status = %#v, want connected: %#v", result[control.ProbeResultStatus], result)
		}
		assertReachabilityIdentity(t, result, "edge-1", target)
		if result[probeResultMode] != probeModeTCP {
			t.Fatalf("mode = %#v", result[probeResultMode])
		}
		latency, ok := result[probeResultLatencyMS].(float64)
		if !ok || latency < 0 {
			t.Fatalf("latency_ms = %#v", result[probeResultLatencyMS])
		}
		for _, field := range []string{control.ProbeResultHTTPStatusCode, control.ProbeResultError, control.ProbeResultRelayListenerID} {
			if _, ok := result[field]; ok {
				t.Fatalf("connected tcp probe carried %s: %#v", field, result)
			}
		}
		select {
		case <-accepted:
		case <-time.After(2 * time.Second):
			t.Fatal("target never accepted a connection")
		}
	}
	assertSnapshotUnchanged(t, handler, snapshot)
}

func TestProbeBackendReachabilityTCPModeReportsNetworkErrorWithLatency(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen() error = %v", err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	handler := newProbeHandler(t, "edge-1", model.Snapshot{})
	result, err := handler.HandleTask(context.Background(), control.TaskMessage{
		TaskType:   control.TaskTypeProbeBackendReachability,
		RawPayload: map[string]any{"target_url": address, "mode": "tcp"},
	})
	if err != nil {
		t.Fatalf("HandleTask() error = %v", err)
	}
	if result[control.ProbeResultStatus] != control.ProbeStatusNetworkError {
		t.Fatalf("status = %#v, want network_error", result[control.ProbeResultStatus])
	}
	if detail, _ := result[control.ProbeResultError].(string); detail == "" {
		t.Fatal("network error omitted dial evidence")
	}
	if _, ok := result[probeResultLatencyMS].(float64); !ok {
		t.Fatalf("latency_ms = %#v", result[probeResultLatencyMS])
	}
	if _, ok := result[control.ProbeResultHTTPStatusCode]; ok {
		t.Fatal("tcp probe carried an HTTP status")
	}
}

func TestProbeBackendReachabilityTCPModeUsesInjectedDialAndElapsed(t *testing.T) {
	handler := newProbeHandler(t, "edge-1", model.Snapshot{})
	handler.probeTimeout = 750 * time.Millisecond
	var gotAddress string
	var gotTimeout time.Duration
	handler.probeTCP = func(_ context.Context, address string, timeout time.Duration) tcpDialObservation {
		gotAddress, gotTimeout = address, timeout
		return tcpDialObservation{elapsed: 12345 * time.Microsecond}
	}
	result, err := handler.HandleTask(context.Background(), control.TaskMessage{
		TaskType:   control.TaskTypeProbeBackendReachability,
		RawPayload: map[string]any{"target_url": " tcp://[2001:db8::1]:8443 ", "mode": "tcp"},
	})
	if err != nil {
		t.Fatalf("HandleTask() error = %v", err)
	}
	if gotAddress != "[2001:db8::1]:8443" || gotTimeout != 750*time.Millisecond {
		t.Fatalf("dial address = %q timeout = %s", gotAddress, gotTimeout)
	}
	if result[control.ProbeResultStatus] != control.ProbeStatusConnected || result[probeResultLatencyMS] != 12.345 {
		t.Fatalf("result = %#v", result)
	}

	handler.probeTCP = func(context.Context, string, time.Duration) tcpDialObservation {
		return tcpDialObservation{elapsed: 2 * time.Millisecond, err: &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("i/o timeout")}}
	}
	result, err = handler.HandleTask(context.Background(), control.TaskMessage{
		TaskType:   control.TaskTypeProbeBackendReachability,
		RawPayload: map[string]any{"target_url": "media.example:9000", "mode": "tcp"},
	})
	if err != nil {
		t.Fatalf("HandleTask(timeout) error = %v", err)
	}
	if result[control.ProbeResultStatus] != control.ProbeStatusNetworkError || result[probeResultLatencyMS] != 2.0 {
		t.Fatalf("timeout result = %#v", result)
	}
	if detail, _ := result[control.ProbeResultError].(string); !strings.Contains(detail, "i/o timeout") {
		t.Fatalf("timeout detail = %#v", result[control.ProbeResultError])
	}
}

func TestProbeBackendReachabilityTCPModeKeepsInvalidTargetsUntested(t *testing.T) {
	handler := newProbeHandler(t, "edge-1", model.Snapshot{})
	handler.probeTCP = func(context.Context, string, time.Duration) tcpDialObservation {
		t.Fatal("invalid tcp target was dialed")
		return tcpDialObservation{}
	}
	for _, target := range []string{
		"media.example",
		"http://media.example:8096/emby",
		"tcp://media.example:8096/path",
		"tcp://user@media.example:8096",
		"media.example:0",
		"media.example:70000",
		"media.example:http",
		":8096",
	} {
		result, err := handler.HandleTask(context.Background(), control.TaskMessage{
			TaskType:   control.TaskTypeProbeBackendReachability,
			RawPayload: map[string]any{"target_url": target, "mode": "tcp"},
		})
		if err != nil {
			t.Fatalf("HandleTask(%q) error = %v", target, err)
		}
		if result[control.ProbeResultStatus] != control.ProbeStatusUntested {
			t.Fatalf("target %q status = %#v, want untested", target, result[control.ProbeResultStatus])
		}
		if _, ok := result[probeResultLatencyMS]; ok {
			t.Fatalf("untested target %q carried latency", target)
		}
	}
}

func TestProbeBackendReachabilityRejectsUnknownMode(t *testing.T) {
	handler := newProbeHandler(t, "edge-1", model.Snapshot{})
	for _, mode := range []any{"udp", 3} {
		if _, err := handler.HandleTask(context.Background(), control.TaskMessage{
			TaskType:   control.TaskTypeProbeBackendReachability,
			RawPayload: map[string]any{"target_url": "media.example:9000", "mode": mode},
		}); err == nil {
			t.Fatalf("mode %#v returned a result", mode)
		}
	}
}

func TestProbeBackendReachabilityHTTPModeStaysDefault(t *testing.T) {
	handler := newProbeHandler(t, "edge-1", model.Snapshot{})
	handler.probeTCP = func(context.Context, string, time.Duration) tcpDialObservation {
		t.Fatal("http mode used the tcp probe")
		return tcpDialObservation{}
	}
	calls := 0
	handler.probeLiteral = func(context.Context, *url.URL, time.Duration) literalDialObservation {
		calls++
		return literalDialObservation{statusCode: 401, tcpConnected: true}
	}
	for _, payload := range []map[string]any{
		{"target_url": "https://media.example/library"},
		{"target_url": "https://media.example/library", "mode": "http"},
		{"target_url": "https://media.example/library", "mode": ""},
	} {
		result, err := handler.HandleTask(context.Background(), control.TaskMessage{
			TaskType:   control.TaskTypeProbeBackendReachability,
			RawPayload: payload,
		})
		if err != nil {
			t.Fatalf("HandleTask(%v) error = %v", payload, err)
		}
		if result[control.ProbeResultStatus] != control.ProbeStatusHTTPStatus {
			t.Fatalf("status = %#v", result[control.ProbeResultStatus])
		}
		if _, ok := result[probeResultMode]; ok {
			t.Fatalf("http result changed shape: %#v", result)
		}
		if _, ok := result[probeResultLatencyMS]; ok {
			t.Fatalf("http result changed shape: %#v", result)
		}
	}
	if calls != 3 {
		t.Fatalf("http probe calls = %d", calls)
	}
}

func TestProbeBackendReachabilityTCPModeProbesExistingHop(t *testing.T) {
	listener := reachableProbeListener(12)
	snapshot := model.Snapshot{RelayListeners: []model.RelayListener{listener}}
	handler := newProbeHandler(t, "edge-1", snapshot)
	handler.httpProber = NewHTTPProber(HTTPProberConfig{RelayProvider: newDiagnosticTLSMaterialProvider()})
	handler.probeTCP = func(context.Context, string, time.Duration) tcpDialObservation {
		t.Fatal("hop probe dialed the backend directly")
		return tcpDialObservation{}
	}
	hopCalls := 0
	handler.probeHop = func(_ context.Context, hop relay.Hop, _ relay.TLSMaterialProvider) ([]relay.ProbeTiming, error) {
		hopCalls++
		return []relay.ProbeTiming{{ToListenerID: hop.Listener.ID, LatencyMS: 3}}, nil
	}
	result, err := handler.HandleTask(context.Background(), control.TaskMessage{
		TaskType: control.TaskTypeProbeBackendReachability,
		RawPayload: map[string]any{
			"target_url":        "10.0.0.8:5432",
			"mode":              "tcp",
			"relay_listener_id": 12,
		},
	})
	if err != nil {
		t.Fatalf("HandleTask() error = %v", err)
	}
	if hopCalls != 1 || result[control.ProbeResultStatus] != control.ProbeStatusConnected {
		t.Fatalf("hop calls = %d result = %#v", hopCalls, result)
	}
	if result[control.ProbeResultRelayListenerID] != 12 || result[probeResultMode] != probeModeTCP {
		t.Fatalf("result = %#v", result)
	}
	assertSnapshotUnchanged(t, handler, snapshot)
}

func TestProbeBackendReachabilityTCPModeReturnsCancellation(t *testing.T) {
	handler := newProbeHandler(t, "edge-1", model.Snapshot{})
	ctx, cancel := context.WithCancel(context.Background())
	handler.probeTCP = func(context.Context, string, time.Duration) tcpDialObservation {
		cancel()
		return tcpDialObservation{err: context.Canceled}
	}
	if _, err := handler.HandleTask(ctx, control.TaskMessage{
		TaskType:   control.TaskTypeProbeBackendReachability,
		RawPayload: map[string]any{"target_url": "media.example:9000", "mode": "tcp"},
	}); !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
}
