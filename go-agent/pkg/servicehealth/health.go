// Package servicehealth is the shared service monitor wire contract.
package servicehealth

import (
	"fmt"
	"net/url"
	"strings"
	"time"
)

const HealthCheckCapability = "service_health_v1"

// HistoryLimit covers a default ten-second heartbeat even at the fastest
// one-second probe interval. Both sides retain a bounded window per target.
const HistoryLimit = 16

// A nil policy leaves both probes and isolation disabled.
type HealthCheck struct {
	Path            string `json:"path,omitempty"`
	ExpectedStatus  int    `json:"expected_status,omitempty"`
	IntervalSeconds int    `json:"interval_seconds"`
	TimeoutSeconds  int    `json:"timeout_seconds"`
	Failures        int    `json:"failures"`
	Recoveries      int    `json:"recoveries"`
	Isolate         bool   `json:"isolate,omitempty"`
}

func (p HealthCheck) Validate(protocol string, backends int) error {
	if backends < 1 || (p.Isolate && backends < 2) {
		return fmt.Errorf("health checks require fixed targets and isolation requires multiple targets")
	}
	if p.IntervalSeconds < 1 || p.IntervalSeconds > 86400 || p.TimeoutSeconds < 1 || p.TimeoutSeconds > p.IntervalSeconds || p.TimeoutSeconds > 300 || p.Failures < 1 || p.Failures > 100 || p.Recoveries < 1 || p.Recoveries > 100 {
		return fmt.Errorf("invalid health check timing or thresholds")
	}
	switch protocol {
	case "http":
		if p.ExpectedStatus != 0 && (p.ExpectedStatus < 100 || p.ExpectedStatus > 599) {
			return fmt.Errorf("invalid health check status")
		}
		if p.Path != "" {
			u, err := url.ParseRequestURI(p.Path)
			if err != nil || u.IsAbs() || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") || strings.ContainsAny(u.Path, "\\?#\r\n") || u.RawQuery != "" || u.ForceQuery {
				return fmt.Errorf("health check requires an origin-relative path without query")
			}
		}
	case "tcp":
		if p.Path != "" || p.ExpectedStatus != 0 {
			return fmt.Errorf("HTTP options cannot be applied to TCP checks")
		}
	default:
		return fmt.Errorf("unsupported health check protocol")
	}
	return nil
}

// Backend is the zero-based index in the published entry. No credentials,
// URLs, response bodies or raw transport errors leave the agent here.
type HealthObservation struct {
	ServiceID   int       `json:"service_id"`
	Revision    int64     `json:"revision"`
	Backend     int       `json:"backend"`
	Protocol    string    `json:"protocol"`
	State       string    `json:"state"`
	CheckedAt   time.Time `json:"checked_at"`
	LastSuccess time.Time `json:"last_success"`
	LastFailure time.Time `json:"last_failure"`
	ChangedAt   time.Time `json:"changed_at"`
	LatencyMs   int64     `json:"latency_ms"`
	StatusCode  int       `json:"status_code,omitempty"`
	Reason      string    `json:"reason,omitempty"`
	Isolated    bool      `json:"isolated,omitempty"`
}
