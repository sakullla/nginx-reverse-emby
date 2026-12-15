package observability

import (
	"io"
	"strings"
	"sync"

	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
)

// BusinessMetricsRegistry stores the latest reported per-rule HTTP and L4
// business metric snapshots for remote agents and merges them with the live
// embedded local agent snapshot during Prometheus scrapes.
type BusinessMetricsRegistry struct {
	mu     sync.RWMutex
	remote map[string]agentembedded.AgentBusinessMetricsReport
}

var defaultBusinessMetricsRegistry = NewBusinessMetricsRegistry()

func DefaultBusinessMetricsRegistry() *BusinessMetricsRegistry {
	return defaultBusinessMetricsRegistry
}

func NewBusinessMetricsRegistry() *BusinessMetricsRegistry {
	return &BusinessMetricsRegistry{
		remote: make(map[string]agentembedded.AgentBusinessMetricsReport),
	}
}

func (r *BusinessMetricsRegistry) UpdateAgent(agentID string, report agentembedded.AgentBusinessMetricsReport) {
	if r == nil {
		return
	}
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return
	}
	report.AgentID = agentID
	r.mu.Lock()
	r.remote[agentID] = cloneBusinessMetricsReport(report)
	r.mu.Unlock()
}

func (r *BusinessMetricsRegistry) RemoveAgent(agentID string) {
	if r == nil {
		return
	}
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return
	}
	r.mu.Lock()
	delete(r.remote, agentID)
	r.mu.Unlock()
}

func (r *BusinessMetricsRegistry) Reset() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.remote = make(map[string]agentembedded.AgentBusinessMetricsReport)
	r.mu.Unlock()
}

func (r *BusinessMetricsRegistry) SnapshotReports(localAgentID string, includeLocal bool) []agentembedded.AgentBusinessMetricsReport {
	localAgentID = strings.TrimSpace(localAgentID)
	r.mu.RLock()
	reports := make([]agentembedded.AgentBusinessMetricsReport, 0, len(r.remote)+1)
	for id, rep := range r.remote {
		if includeLocal && localAgentID != "" && id == localAgentID {
			continue
		}
		reports = append(reports, cloneBusinessMetricsReport(rep))
	}
	r.mu.RUnlock()

	if includeLocal && localAgentID != "" {
		localSnap := agentembedded.SnapshotBusinessMetrics(localAgentID)
		if len(localSnap.HTTP) > 0 || len(localSnap.L4) > 0 {
			reports = append(reports, localSnap)
		}
	}
	return reports
}

func (r *BusinessMetricsRegistry) WritePrometheus(w io.Writer, localAgentID string, includeLocal bool) error {
	if r == nil {
		return nil
	}
	reports := r.SnapshotReports(localAgentID, includeLocal)
	if len(reports) == 0 {
		return nil
	}
	return agentembedded.WriteBusinessMetrics(w, reports)
}

func cloneBusinessMetricsReport(report agentembedded.AgentBusinessMetricsReport) agentembedded.AgentBusinessMetricsReport {
	out := agentembedded.AgentBusinessMetricsReport{
		AgentID:     report.AgentID,
		CollectedAt: report.CollectedAt,
		Buckets:     append([]float64(nil), report.Buckets...),
	}
	if len(report.HTTP) > 0 {
		out.HTTP = make([]agentembedded.HTTPRuleMetricsReport, len(report.HTTP))
		for i, item := range report.HTTP {
			cloned := item
			if len(item.RequestsByStatus) > 0 {
				cloned.RequestsByStatus = make(map[string]uint64, len(item.RequestsByStatus))
				for k, v := range item.RequestsByStatus {
					cloned.RequestsByStatus[k] = v
				}
			}
			cloned.DurationBuckets = append([]uint64(nil), item.DurationBuckets...)
			out.HTTP[i] = cloned
		}
	}
	if len(report.L4) > 0 {
		out.L4 = make([]agentembedded.L4RuleMetricsReport, len(report.L4))
		for i, item := range report.L4 {
			cloned := item
			if len(item.ConnectionsByOutcome) > 0 {
				cloned.ConnectionsByOutcome = make(map[string]uint64, len(item.ConnectionsByOutcome))
				for k, v := range item.ConnectionsByOutcome {
					cloned.ConnectionsByOutcome[k] = v
				}
			}
			out.L4[i] = cloned
		}
	}
	return out
}
