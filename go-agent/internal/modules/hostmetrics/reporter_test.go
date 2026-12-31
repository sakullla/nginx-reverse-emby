//go:build !integration

package hostmetrics

import (
	"context"
	"errors"
	"testing"
)

func TestReporterKeepsAvailableMetricsWhenOneCollectorFails(t *testing.T) {
	reporter := NewReporter(ReporterConfig{
		CPUPercent: func(context.Context) (float64, error) { return 12.5, nil },
		CPUCounts:  func(context.Context) (int, error) { return 8, nil },
		Memory: func(context.Context) (*memorySnapshot, error) {
			return &memorySnapshot{Total: 16 << 30, Used: 10 << 30, UsedPercent: 101}, nil
		},
		DiskUsage: func(context.Context, string) (*diskSnapshot, error) { return nil, errors.New("unavailable") },
		NetIO: func(context.Context) ([]networkCounter, error) {
			return []networkCounter{{BytesRecv: 100, BytesSent: 200}, {BytesRecv: 3, BytesSent: 4}}, nil
		},
		Logf: func(string, ...any) {},
	})
	report, err := reporter.HostMetricsReport(t.Context())
	if err != nil || !report.StatsPresent {
		t.Fatalf("report = %#v, %v", report, err)
	}
	host := report.Stats["host"].(map[string]any)
	if _, exists := host["disk"]; exists {
		t.Fatalf("unavailable disk present: %#v", host)
	}
	if cpu := host["cpu"].(map[string]any); cpu["used_cores"] != 1.0 {
		t.Fatalf("cpu = %#v", cpu)
	}
	if memory := host["memory"].(map[string]any); memory["usage_percent"] != float64(100) || memory["used_bytes"] != uint64(10<<30) {
		t.Fatalf("memory = %#v", memory)
	}
	total := host["network"].(map[string]any)["total"].(map[string]uint64)
	if total["rx_bytes"] != 103 || total["tx_bytes"] != 204 {
		t.Fatalf("network totals = %v", total)
	}
}
