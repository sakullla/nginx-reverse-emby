package observability

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

const maxTrackedBusinessMetricRules = 2048

// DefaultHTTPLatencyBuckets defines standard Prometheus histogram buckets (seconds).
var DefaultHTTPLatencyBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type httpRuleMetricState struct {
	requestsByStatus map[string]uint64
	activeRequests   int64
	durationSumSec   float64
	durationCount    uint64
	durationBuckets  []uint64
}

type l4RuleMetricKey struct {
	ruleID   int
	protocol string
}

type l4RuleMetricState struct {
	activeConnections    int64
	connectionsByOutcome map[string]uint64
}

// BusinessMetrics collects per-rule HTTP request counts, status classes,
// latency histograms, active requests, and L4 active connections/totals.
type BusinessMetrics struct {
	healthMu sync.Mutex
	health   map[*HealthGroup]struct{}
	mu       sync.Mutex
	buckets  []float64
	http     map[int]*httpRuleMetricState
	l4       map[l4RuleMetricKey]*l4RuleMetricState
}

var defaultBusinessMetrics = NewBusinessMetrics()

func DefaultBusinessMetrics() *BusinessMetrics {
	return defaultBusinessMetrics
}

func NewBusinessMetrics() *BusinessMetrics {
	return &BusinessMetrics{
		buckets: append([]float64(nil), DefaultHTTPLatencyBuckets...),
		http:    make(map[int]*httpRuleMetricState),
		l4:      make(map[l4RuleMetricKey]*l4RuleMetricState),
	}
}

// HTTPStatusClass maps an HTTP status code to "2xx", "3xx", "4xx", "5xx", or "other".
func HTTPStatusClass(status int) string {
	switch {
	case status >= 200 && status < 300:
		return "2xx"
	case status >= 300 && status < 400:
		return "3xx"
	case status >= 400 && status < 500:
		return "4xx"
	case status >= 500 && status < 600:
		return "5xx"
	default:
		return "other"
	}
}

func (m *BusinessMetrics) getOrCreateHTTPLocked(ruleID int) *httpRuleMetricState {
	state, ok := m.http[ruleID]
	if ok {
		return state
	}
	if len(m.http) >= maxTrackedBusinessMetricRules {
		return nil
	}
	state = &httpRuleMetricState{
		requestsByStatus: make(map[string]uint64),
		durationBuckets:  make([]uint64, len(m.buckets)),
	}
	m.http[ruleID] = state
	return state
}

func (m *BusinessMetrics) getOrCreateL4Locked(ruleID int, protocol string) *l4RuleMetricState {
	protocol = normalizeL4MetricProtocol(protocol)
	key := l4RuleMetricKey{ruleID: ruleID, protocol: protocol}
	state, ok := m.l4[key]
	if ok {
		return state
	}
	if len(m.l4) >= maxTrackedBusinessMetricRules {
		return nil
	}
	state = &l4RuleMetricState{
		connectionsByOutcome: make(map[string]uint64),
	}
	m.l4[key] = state
	return state
}

func (m *BusinessMetrics) ObserveHTTPStart(ruleID int) {
	if m == nil || ruleID <= 0 {
		return
	}
	m.mu.Lock()
	if state := m.getOrCreateHTTPLocked(ruleID); state != nil {
		state.activeRequests++
	}
	m.mu.Unlock()
}

func (m *BusinessMetrics) ObserveHTTPEnd(ruleID int, status int, duration time.Duration) {
	if m == nil || ruleID <= 0 {
		return
	}
	if duration < 0 {
		duration = 0
	}
	seconds := duration.Seconds()
	class := HTTPStatusClass(status)

	m.mu.Lock()
	if state := m.getOrCreateHTTPLocked(ruleID); state != nil {
		if state.activeRequests > 0 {
			state.activeRequests--
		}
		state.requestsByStatus[class]++
		state.durationSumSec += seconds
		state.durationCount++
		for i, bound := range m.buckets {
			if seconds <= bound {
				state.durationBuckets[i]++
			}
		}
	}
	m.mu.Unlock()
}

func (m *BusinessMetrics) ObserveL4Start(ruleID int, protocol string) {
	if m == nil || ruleID <= 0 {
		return
	}
	m.mu.Lock()
	if state := m.getOrCreateL4Locked(ruleID, protocol); state != nil {
		state.activeConnections++
	}
	m.mu.Unlock()
}

func (m *BusinessMetrics) ObserveL4End(ruleID int, protocol, outcome string) {
	if m == nil || ruleID <= 0 {
		return
	}
	outcome = normalizeL4MetricOutcome(outcome)
	m.mu.Lock()
	if state := m.getOrCreateL4Locked(ruleID, protocol); state != nil {
		if state.activeConnections > 0 {
			state.activeConnections--
		}
		state.connectionsByOutcome[outcome]++
	}
	m.mu.Unlock()
}

func (m *BusinessMetrics) Snapshot(agentID string) model.AgentBusinessMetricsReport {
	if m == nil {
		return model.AgentBusinessMetricsReport{AgentID: agentID}
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	report := model.AgentBusinessMetricsReport{
		Health:      m.SnapshotHealth(agentID),
		AgentID:     strings.TrimSpace(agentID),
		CollectedAt: time.Now().UTC(),
		Buckets:     append([]float64(nil), m.buckets...),
	}

	httpIDs := make([]int, 0, len(m.http))
	for id := range m.http {
		httpIDs = append(httpIDs, id)
	}
	sort.Ints(httpIDs)
	for _, id := range httpIDs {
		state := m.http[id]
		statuses := make(map[string]uint64, len(state.requestsByStatus))
		for k, v := range state.requestsByStatus {
			statuses[k] = v
		}
		report.HTTP = append(report.HTTP, model.HTTPRuleMetricsReport{
			ServiceID:          id,
			RequestsByStatus:   statuses,
			ActiveRequests:     state.activeRequests,
			DurationSumSeconds: state.durationSumSec,
			DurationCount:      state.durationCount,
			DurationBuckets:    append([]uint64(nil), state.durationBuckets...),
		})
	}

	l4Keys := make([]l4RuleMetricKey, 0, len(m.l4))
	for key := range m.l4 {
		l4Keys = append(l4Keys, key)
	}
	sort.Slice(l4Keys, func(i, j int) bool {
		if l4Keys[i].ruleID != l4Keys[j].ruleID {
			return l4Keys[i].ruleID < l4Keys[j].ruleID
		}
		return l4Keys[i].protocol < l4Keys[j].protocol
	})
	for _, key := range l4Keys {
		state := m.l4[key]
		outcomes := make(map[string]uint64, len(state.connectionsByOutcome))
		for k, v := range state.connectionsByOutcome {
			outcomes[k] = v
		}
		report.L4 = append(report.L4, model.L4RuleMetricsReport{
			ServiceID:            key.ruleID,
			Protocol:             key.protocol,
			ActiveConnections:    state.activeConnections,
			ConnectionsByOutcome: outcomes,
		})
	}

	return report
}

func (m *BusinessMetrics) WritePrometheus(w io.Writer, agentID string) error {
	report := m.Snapshot(agentID)
	return WriteBusinessMetricsPrometheus(w, []model.AgentBusinessMetricsReport{report})
}

// WriteBusinessMetricsPrometheus renders one or more agent business metric snapshots
// in standard Prometheus exposition text format.
func WriteBusinessMetricsPrometheus(w io.Writer, reports []model.AgentBusinessMetricsReport) error {
	if len(reports) == 0 {
		return nil
	}
	sorted := make([]model.AgentBusinessMetricsReport, len(reports))
	copy(sorted, reports)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].AgentID < sorted[j].AgentID
	})

	hasHTTP := false
	hasL4 := false
	for _, r := range sorted {
		if len(r.HTTP) > 0 {
			hasHTTP = true
		}
		if len(r.L4) > 0 {
			hasL4 = true
		}
	}

	if hasHTTP {
		if _, err := io.WriteString(w, "# HELP nre_http_requests_total Total HTTP proxy requests by agent, rule, and status class.\n# TYPE nre_http_requests_total counter\n"); err != nil {
			return err
		}
		for _, r := range sorted {
			agentID := r.AgentID
			for _, item := range r.HTTP {
				classes := make([]string, 0, len(item.RequestsByStatus))
				for c := range item.RequestsByStatus {
					classes = append(classes, c)
				}
				sort.Strings(classes)
				for _, c := range classes {
					if _, err := fmt.Fprintf(w, "nre_http_requests_total{agent_id=%q,service_id=%q,status_class=%q} %d\n", agentID, strconv.Itoa(item.ServiceID), c, item.RequestsByStatus[c]); err != nil {
						return err
					}
				}
			}
		}

		if _, err := io.WriteString(w, "# HELP nre_http_active_requests Current in-flight HTTP proxy requests by agent and rule.\n# TYPE nre_http_active_requests gauge\n"); err != nil {
			return err
		}
		for _, r := range sorted {
			agentID := r.AgentID
			for _, item := range r.HTTP {
				if _, err := fmt.Fprintf(w, "nre_http_active_requests{agent_id=%q,service_id=%q} %d\n", agentID, strconv.Itoa(item.ServiceID), item.ActiveRequests); err != nil {
					return err
				}
			}
		}

		if _, err := io.WriteString(w, "# HELP nre_http_request_duration_seconds HTTP proxy request latency histogram in seconds.\n# TYPE nre_http_request_duration_seconds histogram\n"); err != nil {
			return err
		}
		for _, r := range sorted {
			agentID := r.AgentID
			buckets := r.Buckets
			if len(buckets) == 0 {
				buckets = DefaultHTTPLatencyBuckets
			}
			for _, item := range r.HTTP {
				ruleID := strconv.Itoa(item.ServiceID)
				for i, bound := range buckets {
					var count uint64
					if i < len(item.DurationBuckets) {
						count = item.DurationBuckets[i]
					}
					if _, err := fmt.Fprintf(w, "nre_http_request_duration_seconds_bucket{agent_id=%q,service_id=%q,le=%q} %d\n", agentID, ruleID, strconv.FormatFloat(bound, 'g', -1, 64), count); err != nil {
						return err
					}
				}
				if _, err := fmt.Fprintf(w, "nre_http_request_duration_seconds_bucket{agent_id=%q,service_id=%q,le=\"+Inf\"} %d\n", agentID, ruleID, item.DurationCount); err != nil {
					return err
				}
				if _, err := fmt.Fprintf(w, "nre_http_request_duration_seconds_sum{agent_id=%q,service_id=%q} %.6f\n", agentID, ruleID, item.DurationSumSeconds); err != nil {
					return err
				}
				if _, err := fmt.Fprintf(w, "nre_http_request_duration_seconds_count{agent_id=%q,service_id=%q} %d\n", agentID, ruleID, item.DurationCount); err != nil {
					return err
				}
			}
		}
	}

	if hasL4 {
		if _, err := io.WriteString(w, "# HELP nre_l4_active_connections Current active L4 TCP connections or UDP sessions by agent, rule, and protocol.\n# TYPE nre_l4_active_connections gauge\n"); err != nil {
			return err
		}
		for _, r := range sorted {
			agentID := r.AgentID
			for _, item := range r.L4 {
				if _, err := fmt.Fprintf(w, "nre_l4_active_connections{agent_id=%q,service_id=%q,protocol=%q} %d\n", agentID, strconv.Itoa(item.ServiceID), item.Protocol, item.ActiveConnections); err != nil {
					return err
				}
			}
		}

		if _, err := io.WriteString(w, "# HELP nre_l4_connections_total Total completed L4 connections/sessions by agent, rule, protocol, and outcome.\n# TYPE nre_l4_connections_total counter\n"); err != nil {
			return err
		}
		for _, r := range sorted {
			agentID := r.AgentID
			for _, item := range r.L4 {
				outcomes := make([]string, 0, len(item.ConnectionsByOutcome))
				for o := range item.ConnectionsByOutcome {
					outcomes = append(outcomes, o)
				}
				sort.Strings(outcomes)
				for _, o := range outcomes {
					if _, err := fmt.Fprintf(w, "nre_l4_connections_total{agent_id=%q,service_id=%q,protocol=%q,outcome=%q} %d\n", agentID, strconv.Itoa(item.ServiceID), item.Protocol, o, item.ConnectionsByOutcome[o]); err != nil {
						return err
					}
				}
			}
		}
	}

	return nil
}

func normalizeL4MetricProtocol(protocol string) string {
	switch strings.ToLower(strings.TrimSpace(protocol)) {
	case "tcp", "udp", "tls_sni", "proxy":
		return strings.ToLower(strings.TrimSpace(protocol))
	default:
		return "tcp"
	}
}

func normalizeL4MetricOutcome(outcome string) string {
	switch strings.ToLower(strings.TrimSpace(outcome)) {
	case "ok", "error", "denied", "blocked":
		return strings.ToLower(strings.TrimSpace(outcome))
	default:
		return "ok"
	}
}
