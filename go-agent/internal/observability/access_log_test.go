package observability

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

func TestRedactHelpersScrubSensitiveValues(t *testing.T) {
	redactedPath := RedactPath("/api/items", "page=2&token=supersecret123&api_key=abc&password=pw&safe=ok")
	if strings.Contains(redactedPath, "supersecret123") || strings.Contains(redactedPath, "abc") || strings.Contains(redactedPath, "pw") {
		t.Fatalf("expected sensitive query params redacted, got %q", redactedPath)
	}
	if !strings.Contains(redactedPath, "page=2") || !strings.Contains(redactedPath, "safe=ok") {
		t.Fatalf("expected non-sensitive query params preserved, got %q", redactedPath)
	}
	if !strings.Contains(redactedPath, "token=[REDACTED]") {
		t.Fatalf("expected token placeholder, got %q", redactedPath)
	}

	headers := http.Header{}
	headers.Set("Authorization", "Bearer my-secret-jwt-token")
	headers.Set("Cookie", "nre_panel_token=abc123; sid=xyz")
	headers.Set("X-Metrics-Token", "metrics-secret")
	headers.Set("X-Register-Token", "reg-secret")
	headers.Set("User-Agent", "Mozilla/5.0")
	redactedHeaders := RedactHeaders(headers)
	for _, key := range []string{"Authorization", "Cookie", "X-Metrics-Token", "X-Register-Token"} {
		if redactedHeaders[key] != RedactedPlaceholder {
			t.Fatalf("expected header %s redacted, got %q", key, redactedHeaders[key])
		}
	}
	if redactedHeaders["User-Agent"] != "Mozilla/5.0" {
		t.Fatalf("expected User-Agent preserved, got %q", redactedHeaders["User-Agent"])
	}

	text := RedactText("failed dial https://admin:secretpass@example.com/hook?bot_token=12345 Authorization: Bearer tok_99999")
	for _, secret := range []string{"secretpass", "12345", "tok_99999"} {
		if strings.Contains(text, secret) {
			t.Fatalf("expected secret %q scrubbed from %q", secret, text)
		}
	}
}

func TestAccessLogStoreBoundedRotationAndFiltering(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "logs", "access.jsonl")
	store, err := NewAccessLogStore(AccessLogConfig{
		Enabled:       true,
		Path:          logPath,
		RingCapacity:  5,
		MaxFileBytes:  450,
		MaxTotalBytes: 1200,
		MaxArchives:   2,
		Retention:     time.Hour,
		MinFreeBytes:  0,
	})
	if err != nil {
		t.Fatalf("NewAccessLogStore: %v", err)
	}
	defer store.Close()

	baseTime := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	for i := 1; i <= 8; i++ {
		status := 200
		if i%3 == 0 {
			status = 502
		}
		store.Record(AccessLogEntry{
			Timestamp:  baseTime.Add(time.Duration(i) * time.Second),
			Protocol:   "https",
			ServiceID:  10 + (i % 2),
			ClientIP:   "198.51.100.10",
			Method:     "GET",
			Host:       "app.example.com",
			Path:       "/stream?token=secret-value&item=42",
			Status:     status,
			Outcome:    "ok",
			DurationMs: int64(i * 10),
			Headers: map[string]string{
				"Authorization": "Basic dXNlcjpwYXNz",
				"Cookie":        "session=topsecret",
			},
		})
	}

	// Ring capacity is 5, so only entries 4..8 remain in ring buffer, newest first.
	res := store.Query(AccessLogQuery{Limit: 10})
	if res.Total != 5 || len(res.Entries) != 5 {
		t.Fatalf("expected 5 ring entries, got total=%d len=%d", res.Total, len(res.Entries))
	}
	if !res.Entries[0].Timestamp.After(res.Entries[4].Timestamp) {
		t.Fatalf("expected newest-first ordering")
	}
	if strings.Contains(res.Entries[0].Path, "secret-value") {
		t.Fatalf("expected path query secret redacted, got %q", res.Entries[0].Path)
	}
	if res.Entries[0].Headers["Authorization"] != RedactedPlaceholder || res.Entries[0].Headers["Cookie"] != RedactedPlaceholder {
		t.Fatalf("expected headers redacted, got %#v", res.Entries[0].Headers)
	}

	// Filter by status class 5xx.
	fiveXX := store.Query(AccessLogQuery{StatusClass: "5xx"})
	if fiveXX.Total != 1 || fiveXX.Entries[0].Status != 502 {
		t.Fatalf("expected 1 5xx entry, got %#v", fiveXX)
	}

	// Filter by rule ID.
	rule11 := store.Query(AccessLogQuery{ServiceID: 11})
	for _, entry := range rule11.Entries {
		if entry.ServiceID != 11 {
			t.Fatalf("expected only rule 11, got %d", entry.ServiceID)
		}
	}

	// Check JSONL file exists and contains no leaked secrets.
	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read active access log: %v", err)
	}
	if strings.Contains(string(data), "secret-value") || strings.Contains(string(data), "topsecret") || strings.Contains(string(data), "dXNlcjpwYXNz") {
		t.Fatalf("found leaked secret in access log file: %s", string(data))
	}
	// Rotation should keep archives bounded (archive .3 must not exist when MaxArchives=2).
	if _, err := os.Stat(logPath + ".3"); err == nil {
		t.Fatalf("expected archive .3 to be pruned")
	}
}

func TestProcessLogBufferAndSlogCapture(t *testing.T) {
	buf := NewProcessLogBuffer(4)
	var sink bytes.Buffer
	handler := buf.WrapSlogHandler(slog.NewTextHandler(&sink, &slog.HandlerOptions{Level: slog.LevelDebug}))
	logger := slog.New(handler)

	logger.Info("agent sync ready", "agent_id", "node-1", "api_token", "raw-secret-tok")
	logger.Error("upstream dial failed", "url", "https://user:pass123@backend.local/x")
	_, _ = buf.LineWriter("stderr").Write([]byte("[proxy] warn: slow upstream token=abc999\n"))

	res := buf.Query(ProcessLogQuery{Limit: 10})
	if res.Total != 3 {
		t.Fatalf("expected 3 process logs, got %d", res.Total)
	}
	for _, entry := range res.Entries {
		for _, secret := range []string{"raw-secret-tok", "pass123", "abc999"} {
			if strings.Contains(entry.Message, secret) {
				t.Fatalf("leaked secret %q in process log %q", secret, entry.Message)
			}
		}
	}

	errOnly := buf.Query(ProcessLogQuery{Level: "error"})
	if errOnly.Total != 1 || !strings.Contains(errOnly.Entries[0].Message, "upstream dial failed") {
		t.Fatalf("expected 1 error log, got %#v", errOnly)
	}
}

func TestBusinessMetricsPrometheusExport(t *testing.T) {
	bm := NewBusinessMetrics()
	bm.ObserveHTTPStart(7)
	bm.ObserveHTTPEnd(7, 200, 42*time.Millisecond)
	bm.ObserveHTTPStart(7)
	bm.ObserveHTTPEnd(7, 502, 120*time.Millisecond)
	bm.ObserveHTTPStart(7) // 1 active in-flight

	bm.ObserveL4Start(9, "tcp")
	bm.ObserveL4End(9, "tcp", "ok")
	bm.ObserveL4Start(9, "udp") // 1 active UDP session

	var out bytes.Buffer
	if err := bm.WritePrometheus(&out, "local"); err != nil {
		t.Fatalf("WritePrometheus: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		`nre_http_requests_total{agent_id="local",service_id="7",status_class="2xx"} 1`,
		`nre_http_requests_total{agent_id="local",service_id="7",status_class="5xx"} 1`,
		`nre_http_active_requests{agent_id="local",service_id="7"} 1`,
		`nre_http_request_duration_seconds_count{agent_id="local",service_id="7"} 2`,
		`nre_l4_active_connections{agent_id="local",service_id="9",protocol="tcp"} 0`,
		`nre_l4_active_connections{agent_id="local",service_id="9",protocol="udp"} 1`,
		`nre_l4_connections_total{agent_id="local",service_id="9",protocol="tcp",outcome="ok"} 1`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("expected prometheus output to contain %q\ngot:\n%s", want, text)
		}
	}
}

func TestAccessLogPerRuleOverrideAndEnabledFlag(t *testing.T) {
	storeEnabled, err := NewAccessLogStore(AccessLogConfig{Enabled: true, RingCapacity: 10})
	if err != nil {
		t.Fatalf("NewAccessLogStore: %v", err)
	}
	f := false
	tr := true
	storeEnabled.RecordWithOverride(&f, AccessLogEntry{Protocol: "http", ServiceID: 1, Host: "suppressed.example.com"})
	storeEnabled.RecordWithOverride(nil, AccessLogEntry{Protocol: "http", ServiceID: 2, Host: "inherited.example.com"})
	res := storeEnabled.Query(AccessLogQuery{Limit: 10})
	if !res.Enabled {
		t.Fatalf("expected Enabled=true")
	}
	if res.Total != 1 || res.Entries[0].ServiceID != 2 {
		t.Fatalf("expected only rule 2 logged, got %#v", res)
	}

	storeDisabled, err := NewAccessLogStore(AccessLogConfig{Enabled: false, RingCapacity: 10})
	if err != nil {
		t.Fatalf("NewAccessLogStore disabled: %v", err)
	}
	storeDisabled.RecordWithOverride(nil, AccessLogEntry{Protocol: "http", ServiceID: 3, Host: "global-off.example.com"})
	storeDisabled.RecordWithOverride(&tr, AccessLogEntry{Protocol: "http", ServiceID: 4, Host: "forced-on.example.com"})
	resOff := storeDisabled.Query(AccessLogQuery{Limit: 10})
	if resOff.Enabled {
		t.Fatalf("expected Enabled=false when global access logging is disabled")
	}
	if resOff.Total != 1 || resOff.Entries[0].ServiceID != 4 {
		t.Fatalf("expected only explicit override rule 4 logged, got %#v", resOff)
	}
}

func TestProcessLogCaptureNoDuplicateAndRecorderLoggerSafe(t *testing.T) {
	buf := NewProcessLogBuffer(16)
	var stderrSink bytes.Buffer
	handler := buf.WrapSlogHandler(slog.NewTextHandler(&stderrSink, nil))
	logger := slog.New(handler)

	// Log one slog record containing a sensitive key and verify it appears once and redacted.
	logger.Info("sync completed", "agent_id", "edge-1", "api_token", "raw-token-secret-xyz")
	res := buf.Query(ProcessLogQuery{Limit: 10})
	if res.Total != 1 {
		t.Fatalf("expected exactly 1 captured slog entry (no double capture), got %d", res.Total)
	}
	if strings.Contains(res.Entries[0].Message, "raw-token-secret-xyz") {
		t.Fatalf("expected sensitive attr redacted, got %q", res.Entries[0].Message)
	}

	// Verify concurrent Observe + SetLogger does not race.
	rec := NewRecorder(logger)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 50; i++ {
			rec.SetLogger(slog.New(slog.NewTextHandler(&bytes.Buffer{}, nil)))
		}
	}()
	for i := 0; i < 50; i++ {
		rec.Observe(t.Context(), Event{Name: RevisionApply, Outcome: "applied"})
	}
	<-done
}

func TestAccessLogEntryUsesServiceIDAndAcceptsLegacyRuleID(t *testing.T) {
	encoded, err := json.Marshal(AccessLogEntry{Protocol: "http", ServiceID: 42})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"service_id":42`) || strings.Contains(string(encoded), "rule_id") {
		t.Fatalf("access log entry wire = %s", encoded)
	}
	var legacy AccessLogEntry
	if err := json.Unmarshal([]byte(`{"protocol":"http","rule_id":7}`), &legacy); err != nil || legacy.ServiceID != 7 {
		t.Fatalf("legacy entry decode = %+v err=%v", legacy, err)
	}
	var current AccessLogEntry
	if err := json.Unmarshal(encoded, &current); err != nil || current.ServiceID != 42 {
		t.Fatalf("current entry decode = %+v err=%v", current, err)
	}
}

func TestBusinessMetricsReportUsesServiceIDAndAcceptsLegacyRuleID(t *testing.T) {
	encoded, err := json.Marshal(model.AgentBusinessMetricsReport{
		HTTP: []model.HTTPRuleMetricsReport{{ServiceID: 3}},
		L4:   []model.L4RuleMetricsReport{{ServiceID: 4, Protocol: "tcp"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "rule_id") || strings.Count(string(encoded), `"service_id"`) != 2 {
		t.Fatalf("metrics report wire = %s", encoded)
	}
	var legacy model.AgentBusinessMetricsReport
	if err := json.Unmarshal([]byte(`{"http":[{"rule_id":3}],"l4":[{"rule_id":4,"protocol":"udp"}]}`), &legacy); err != nil {
		t.Fatal(err)
	}
	if len(legacy.HTTP) != 1 || legacy.HTTP[0].ServiceID != 3 || len(legacy.L4) != 1 || legacy.L4[0].ServiceID != 4 {
		t.Fatalf("legacy metrics decode = %+v", legacy)
	}
}
