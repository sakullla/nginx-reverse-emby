package observability

import (
	"bytes"
	"strings"
	"testing"

	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
)

func TestBusinessMetricsRegistryAggregatesRemoteAgents(t *testing.T) {
	reg := NewBusinessMetricsRegistry()
	reg.UpdateAgent("edge-us", agentembedded.AgentBusinessMetricsReport{
		Buckets: []float64{0.05, 0.5, 1.0},
		HTTP: []agentembedded.HTTPRuleMetricsReport{
			{
				RuleID:             12,
				RequestsByStatus:   map[string]uint64{"2xx": 15, "4xx": 2},
				ActiveRequests:     3,
				DurationSumSeconds: 1.25,
				DurationCount:      17,
				DurationBuckets:    []uint64{10, 16, 17},
			},
		},
		L4: []agentembedded.L4RuleMetricsReport{
			{
				RuleID:               5,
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
		`nre_http_requests_total{agent_id="edge-us",rule_id="12",status_class="2xx"} 15`,
		`nre_http_requests_total{agent_id="edge-us",rule_id="12",status_class="4xx"} 2`,
		`nre_http_active_requests{agent_id="edge-us",rule_id="12"} 3`,
		`nre_http_request_duration_seconds_count{agent_id="edge-us",rule_id="12"} 17`,
		`nre_l4_active_connections{agent_id="edge-us",rule_id="5",protocol="tcp"} 4`,
		`nre_l4_connections_total{agent_id="edge-us",rule_id="5",protocol="tcp",outcome="ok"} 20`,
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
