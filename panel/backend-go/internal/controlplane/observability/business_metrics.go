package observability

import (
	"io"
	"strings"
	"sync"
	"time"

	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
)

const DefaultRemoteMetricsStaleAfter = 2 * time.Minute

type remoteAgentMetricsEntry struct {
	report    agentembedded.AgentBusinessMetricsReport
	updatedAt time.Time
}

// BusinessMetricsRegistry stores the latest reported per-rule HTTP and L4
// business metric snapshots for remote agents and merges them with the live
// embedded local agent snapshot during Prometheus scrapes.
type BusinessMetricsRegistry struct {
	mu         sync.RWMutex
	remote     map[string]remoteAgentMetricsEntry
	now        func() time.Time
	staleAfter time.Duration
}

var defaultBusinessMetricsRegistry = NewBusinessMetricsRegistry()

func DefaultBusinessMetricsRegistry() *BusinessMetricsRegistry {
	return defaultBusinessMetricsRegistry
}

func NewBusinessMetricsRegistry() *BusinessMetricsRegistry {
	return &BusinessMetricsRegistry{
		remote:     make(map[string]remoteAgentMetricsEntry),
		now:        time.Now,
		staleAfter: DefaultRemoteMetricsStaleAfter,
	}
}

func (r *BusinessMetricsRegistry) SetClock(now func() time.Time) {
	if r == nil || now == nil {
		return
	}
	r.mu.Lock()
	r.now = now
	r.mu.Unlock()
}

func (r *BusinessMetricsRegistry) SetStaleAfter(d time.Duration) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.staleAfter = d
	r.mu.Unlock()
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
	nowFn := r.now
	if nowFn == nil {
		nowFn = time.Now
	}
	r.remote[agentID] = remoteAgentMetricsEntry{
		report:    cloneBusinessMetricsReport(report),
		updatedAt: nowFn().UTC(),
	}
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
	r.remote = make(map[string]remoteAgentMetricsEntry)
	r.mu.Unlock()
}

func (r *BusinessMetricsRegistry) SnapshotReports(localAgentID string, includeLocal bool) []agentembedded.AgentBusinessMetricsReport {
	localAgentID = strings.TrimSpace(localAgentID)
	r.mu.RLock()
	nowFn := r.now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn().UTC()
	staleAfter := r.staleAfter
	reports := make([]agentembedded.AgentBusinessMetricsReport, 0, len(r.remote)+1)
	for id, entry := range r.remote {
		if includeLocal && localAgentID != "" && id == localAgentID {
			continue
		}
		cloned := cloneBusinessMetricsReport(entry.report)
		if staleAfter > 0 && now.Sub(entry.updatedAt) > staleAfter {
			for i := range cloned.HTTP {
				cloned.HTTP[i].ActiveRequests = 0
			}
			for i := range cloned.L4 {
				cloned.L4[i].ActiveConnections = 0
			}
		}
		if len(cloned.HTTP) > 0 || len(cloned.L4) > 0 || len(cloned.Health) > 0 {
			reports = append(reports, cloned)
		}
	}
	r.mu.RUnlock()

	if includeLocal && localAgentID != "" {
		localSnap := agentembedded.SnapshotBusinessMetrics(localAgentID)
		if len(localSnap.HTTP) > 0 || len(localSnap.L4) > 0 || len(localSnap.Health) > 0 {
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
		Health:      append([]agentembedded.HealthObservation(nil), report.Health...),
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
