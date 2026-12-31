package embedded

import (
	"context"
	"fmt"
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
	access := fmt.Sprint(entries[0])
	if !strings.Contains(access, "/play") || strings.Contains(access, "secret-abc") ||
		strings.Contains(access, "top-secret") || strings.Contains(access, "secret-cookie") {
		t.Fatalf("unexpected access log redaction: %s", access)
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
