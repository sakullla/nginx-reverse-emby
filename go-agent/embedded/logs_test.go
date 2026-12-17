package embedded

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

func TestEmbeddedLogQueryTasksAndRedaction(t *testing.T) {
	prev := observability.SetDefaultAccessLogStore(nil)
	defer observability.SetDefaultAccessLogStore(prev)

	RecordAccessLog(AccessLogEntry{
		Timestamp:  time.Now().UTC(),
		Protocol:   "https",
		ServiceID:  42,
		ClientIP:   "203.0.113.5",
		Method:     "GET",
		Host:       "media.example.com",
		Path:       "/play?token=secret-abc&id=99",
		Status:     200,
		Outcome:    "ok",
		DurationMs: 18,
		Headers: map[string]string{
			"Authorization": "Bearer top-secret",
			"Cookie":        "sid=secret-cookie",
		},
	})
	RecordProcessLog("error", "embedded", "upstream failure with api_key=my-secret-key")

	var rt *Runtime
	accessRes, err := rt.HandleLogTask(context.Background(), TaskTypeQueryAccessLogs, map[string]any{
		"protocol":   "http",
		"service_id": 42,
		"limit":      10,
	})
	if err != nil {
		t.Fatalf("HandleLogTask(query_access_logs): %v", err)
	}
	entries, ok := accessRes["entries"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("expected 1 access log entry, got %#v", accessRes)
	}
	first := entries[0].(map[string]any)
	if path, _ := first["path"].(string); strings.Contains(path, "secret-abc") {
		t.Fatalf("expected query secret redacted, got %q", path)
	}

	procRes, err := rt.HandleLogTask(context.Background(), TaskTypeQueryAgentLogs, map[string]any{
		"level": "error",
		"q":     "upstream failure",
		"limit": 10,
	})
	if err != nil {
		t.Fatalf("HandleLogTask(query_agent_logs): %v", err)
	}
	procEntries, ok := procRes["entries"].([]any)
	if !ok || len(procEntries) == 0 {
		t.Fatalf("expected error process log entry, got %#v", procRes)
	}
	firstProc := procEntries[0].(map[string]any)
	if msg, _ := firstProc["message"].(string); strings.Contains(msg, "my-secret-key") {
		t.Fatalf("expected process log secret redacted, got %q", msg)
	}
}

func TestEmbeddedBusinessMetricsExport(t *testing.T) {
	observability.DefaultBusinessMetrics().ObserveHTTPStart(99)
	observability.DefaultBusinessMetrics().ObserveHTTPEnd(99, 200, 15*time.Millisecond)
	snap := SnapshotBusinessMetrics("local")
	var buf bytes.Buffer
	if err := WriteBusinessMetrics(&buf, []AgentBusinessMetricsReport{snap}); err != nil {
		t.Fatalf("WriteBusinessMetrics: %v", err)
	}
	if !strings.Contains(buf.String(), `nre_http_requests_total{agent_id="local",service_id="99",status_class="2xx"}`) {
		t.Fatalf("expected rule 99 HTTP request metric, got:\n%s", buf.String())
	}
}
