package observability

import (
	"bytes"
	"strings"
	"testing"
	"time"

	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
)

func TestBusinessMetricsRegistryAggregatesRemoteAgents(t *testing.T) {
	reg := NewBusinessMetricsRegistry()
	reg.UpdateAgent("edge-us", agentembedded.AgentBusinessMetricsReport{
		Buckets: []float64{0.05, 0.5, 1.0},
		HTTP: []agentembedded.HTTPRuleMetricsReport{
			{
				ServiceID:          12,
				RequestsByStatus:   map[string]uint64{"2xx": 15, "4xx": 2},
				ActiveRequests:     3,
				DurationSumSeconds: 1.25,
				DurationCount:      17,
				DurationBuckets:    []uint64{10, 16, 17},
			},
		},
		L4: []agentembedded.L4RuleMetricsReport{
			{
				ServiceID:            5,
				Protocol:             "tcp",
				ActiveConnections:    4,
				ConnectionsByOutcome: map[string]uint64{"ok": 20},
			},
		},
	})

	var buf bytes.Buffer
	if err := reg.WritePrometheus(&buf, "local", false); err != nil {
		t.Fatalf("WritePrometheus: %v", err)
	}
	output := buf.String()
	for _, want := range []string{
		`nre_http_requests_total{agent_id="edge-us",service_id="12",status_class="2xx"} 15`,
		`nre_http_requests_total{agent_id="edge-us",service_id="12",status_class="4xx"} 2`,
		`nre_http_active_requests{agent_id="edge-us",service_id="12"} 3`,
		`nre_http_request_duration_seconds_count{agent_id="edge-us",service_id="12"} 17`,
		`nre_l4_active_connections{agent_id="edge-us",service_id="5",protocol="tcp"} 4`,
		`nre_l4_connections_total{agent_id="edge-us",service_id="5",protocol="tcp",outcome="ok"} 20`,
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("expected %q in output:\n%s", want, output)
		}
	}

	reg.RemoveAgent("edge-us")
	buf.Reset()
	if err := reg.WritePrometheus(&buf, "local", false); err != nil {
		t.Fatalf("WritePrometheus after remove: %v", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("expected empty output after agent removal, got %q", buf.String())
	}
}

func TestBusinessMetricsRegistryClearsOnEmptyRestartAndZeroesStaleGauges(t *testing.T) {
	now := time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC)
	reg := NewBusinessMetricsRegistry()
	reg.SetClock(func() time.Time { return now })
	reg.SetStaleAfter(1 * time.Minute)

	reg.UpdateAgent("edge-1", agentembedded.AgentBusinessMetricsReport{
		HTTP: []agentembedded.HTTPRuleMetricsReport{
			{ServiceID: 1, ActiveRequests: 7, RequestsByStatus: map[string]uint64{"2xx": 4}},
		},
		L4: []agentembedded.L4RuleMetricsReport{
			{ServiceID: 2, Protocol: "tcp", ActiveConnections: 5, ConnectionsByOutcome: map[string]uint64{"ok": 3}},
		},
	})

	// Advance clock beyond staleness threshold -> active gauges must zero out!
	now = now.Add(2 * time.Minute)
	var buf bytes.Buffer
	if err := reg.WritePrometheus(&buf, "local", false); err != nil {
		t.Fatalf("WritePrometheus stale: %v", err)
	}
	staleOut := buf.String()
	for _, want := range []string{
		`nre_http_active_requests{agent_id="edge-1",service_id="1"} 0`,
		`nre_l4_active_connections{agent_id="edge-1",service_id="2",protocol="tcp"} 0`,
	} {
		if !strings.Contains(staleOut, want) {
			t.Fatalf("expected stale gauge zeroed %q in:\n%s", want, staleOut)
		}
	}

	// Empty snapshot from restarted remote agent replaces old rules completely.
	reg.UpdateAgent("edge-1", agentembedded.AgentBusinessMetricsReport{AgentID: "edge-1"})
	buf.Reset()
	if err := reg.WritePrometheus(&buf, "local", false); err != nil {
		t.Fatalf("WritePrometheus empty restart: %v", err)
	}
	if buf.Len() != 0 {
		t.Fatalf("expected empty output after restarted agent empty heartbeat, got:\n%s", buf.String())
	}
}
