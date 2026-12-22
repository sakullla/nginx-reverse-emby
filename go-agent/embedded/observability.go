package embedded

import (
	"io"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

type AgentBusinessMetricsReport = model.AgentBusinessMetricsReport
type HealthCheck = model.HealthCheck
type HealthObservation = model.HealthObservation

const HealthCheckCapability = model.HealthCheckCapability

type HTTPRuleMetricsReport = model.HTTPRuleMetricsReport
type L4RuleMetricsReport = model.L4RuleMetricsReport

func WriteObservabilityMetrics(w io.Writer) error {
	return observability.Default().WritePrometheus(w)
}

func SnapshotHealth(agentID string) []HealthObservation {
	return observability.DefaultBusinessMetrics().SnapshotHealth(agentID)
}

func SnapshotBusinessMetrics(agentID string) AgentBusinessMetricsReport {
	return observability.DefaultBusinessMetrics().Snapshot(agentID)
}

func WriteBusinessMetrics(w io.Writer, reports []AgentBusinessMetricsReport) error {
	return observability.WriteBusinessMetricsPrometheus(w, reports)
}
