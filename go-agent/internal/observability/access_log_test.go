package observability

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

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
