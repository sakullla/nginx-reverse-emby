package observability

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	RevisionApply        = "nre_agent_revision_apply"
	GenerationDrain      = "nre_agent_generation_drain"
	GenerationCutover    = "nre_agent_generation_cutover"
	HotRestartUpgrade    = "nre_agent_hot_restart_upgrade"
	PolicyEvaluation     = "nre_agent_policy_evaluation"
	PolicyRejection      = "nre_agent_policy_rejection"
	PolicyBudget         = "nre_agent_policy_budget"
	PolicyDegraded       = "nre_agent_policy_degraded"
	PolicyHostEvent      = "nre_agent_policy_host_event"
	PolicyHostMetric     = "nre_agent_policy_host_metric"
	PolicyHostCapability = "nre_agent_policy_host_capability"
	PluginProcess        = "nre_agent_plugin_process"
	PluginRPC            = "nre_agent_plugin_rpc"
	PluginSandbox        = "nre_agent_plugin_sandbox"
	PluginBudget         = "nre_agent_plugin_budget"
)

var metricNames = map[string]struct{}{
	RevisionApply: {}, GenerationDrain: {}, GenerationCutover: {}, HotRestartUpgrade: {},
	PolicyEvaluation: {}, PolicyRejection: {}, PolicyBudget: {}, PolicyDegraded: {}, PolicyHostEvent: {}, PolicyHostMetric: {}, PolicyHostCapability: {},
	PluginProcess: {}, PluginRPC: {}, PluginSandbox: {}, PluginBudget: {},
}

var policyGuestMetrics = map[string]string{
	"ip.allowed":     "nre_agent_policy_guest_ip_allowed",
	"ip.denied":      "nre_agent_policy_guest_ip_denied",
	"policy.allowed": "nre_agent_policy_guest_allowed",
	"policy.denied":  "nre_agent_policy_guest_denied",
	"rate.allowed":   "nre_agent_policy_guest_rate_allowed",
	"rate.denied":    "nre_agent_policy_guest_rate_denied",
	"waf.matches":    "nre_agent_policy_guest_waf_matches",
}

func PolicyGuestMetric(name string) (string, bool) {
	metric, ok := policyGuestMetrics[strings.TrimSpace(name)]
	return metric, ok
}

type Event struct {
	Name             string
	Outcome          string
	OperationID      string
	AgentID          string
	Revision         int64
	GenerationID     string
	Attempt          int
	Duration         time.Duration
	PluginID         string
	InstanceID       string
	PolicyID         string
	PolicyStage      string
	Reason           string
	ForcedSessions   int
	RequestID        string
	Source           string
	SourceKind       string
	NodeLocal        bool
	GuestMetric      string
	MetricDelta      int64
	SecurityCode     string
	SecurityAction   string
	SecurityTemplate string
}

type Correlation struct {
	OperationID  string
	AgentID      string
	Revision     int64
	GenerationID string
	Attempt      int
}

type Observer interface{ Observe(context.Context, Event) }
type ObserverFunc func(context.Context, Event)

func (fn ObserverFunc) Observe(ctx context.Context, event Event) { fn(ctx, event) }

type observerContextKey struct{}
type correlationContextKey struct{}

func WithObserver(ctx context.Context, observer Observer) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, observerContextKey{}, observer)
}

func WithCorrelation(ctx context.Context, correlation Correlation) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, correlationContextKey{}, correlation)
}

func FromContext(ctx context.Context) Observer {
	if ctx != nil {
		if observer, ok := ctx.Value(observerContextKey{}).(Observer); ok && observer != nil {
			return observer
		}
	}
	return Default()
}

func Observe(ctx context.Context, event Event) {
	defer func() { _ = recover() }()
	if ctx != nil {
		if correlation, ok := ctx.Value(correlationContextKey{}).(Correlation); ok {
			if event.OperationID == "" {
				event.OperationID = correlation.OperationID
			}
			if event.AgentID == "" {
				event.AgentID = correlation.AgentID
			}
			if event.Revision == 0 {
				event.Revision = correlation.Revision
			}
			if event.GenerationID == "" {
				event.GenerationID = correlation.GenerationID
			}
			if event.Attempt == 0 {
				event.Attempt = correlation.Attempt
			}
		}
	}
	FromContext(ctx).Observe(ctx, event)
}

type metricKey struct{ name, outcome string }
type Recorder struct {
	mu           sync.Mutex
	logger       *slog.Logger
	counts       map[metricKey]uint64
	durations    map[metricKey]time.Duration
	guestMetrics map[string]int64
}

func NewRecorder(logger *slog.Logger) *Recorder {
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return &Recorder{logger: logger, counts: make(map[metricKey]uint64), durations: make(map[metricKey]time.Duration), guestMetrics: make(map[string]int64)}
}

var defaultRecorder = NewRecorder(slog.Default())

func Default() *Recorder { return defaultRecorder }

func (r *Recorder) SetLogger(logger *slog.Logger) {
	if r == nil {
		return
	}
	if logger == nil {
		logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	r.mu.Lock()
	r.logger = logger
	r.mu.Unlock()
}

func (r *Recorder) Observe(ctx context.Context, event Event) {
	if r == nil {
		return
	}
	name := normalizeName(event.Name)
	outcome := normalizeOutcome(event.Outcome)
	key := metricKey{name: name, outcome: outcome}
	r.mu.Lock()
	r.counts[key]++
	r.durations[key] += event.Duration
	metricOverflow := false
	if name == PolicyHostMetric {
		if metricName, ok := PolicyGuestMetric(event.GuestMetric); ok {
			current := r.guestMetrics[metricName]
			if (event.MetricDelta > 0 && current > math.MaxInt64-event.MetricDelta) || (event.MetricDelta < 0 && current < math.MinInt64-event.MetricDelta) {
				metricOverflow = true
			} else {
				r.guestMetrics[metricName] = current + event.MetricDelta
			}
		}
	}
	logger := r.logger
	r.mu.Unlock()
	if outcome == "noop" || logger == nil {
		return
	}
	// High-frequency benign per-request policy evaluations and normal guest
	// metric increments stay in Prometheus counters/histograms and emit at
	// Debug level so busy proxies do not saturate CPU, stdout, or the in-memory
	// process log ring buffer.
	if (name == PolicyEvaluation && (outcome == "allowed" || outcome == "checked")) ||
		(name == PolicyHostMetric && !metricOverflow) {
		if !logger.Enabled(ctx, slog.LevelDebug) {
			return
		}
		logger.DebugContext(ctx, "agent lifecycle event",
			"event", name, "outcome", outcome,
			"operation_id", clean(event.OperationID), "agent_id", clean(event.AgentID),
			"revision", event.Revision, "generation_id", clean(event.GenerationID),
			"attempt", event.Attempt, "duration_ms", event.Duration.Milliseconds(),
			"plugin_id", clean(event.PluginID), "instance_id", clean(event.InstanceID),
			"policy_id", clean(event.PolicyID), "policy_stage", clean(event.PolicyStage),
			"reason", clean(event.Reason), "request_id", clean(event.RequestID),
			"source", clean(event.Source), "source_kind", clean(event.SourceKind),
			"node_local", event.NodeLocal, "guest_metric", clean(event.GuestMetric), "metric_delta", event.MetricDelta,
			"metric_overflow", metricOverflow, "security_code", clean(event.SecurityCode),
			"security_action", clean(event.SecurityAction), "security_template", clean(event.SecurityTemplate),
		)
		return
	}
	if name == GenerationDrain {
		logger = logger.With("forced_sessions", event.ForcedSessions)
	}
	logger.InfoContext(ctx, "agent lifecycle event",
		"event", name, "outcome", outcome,
		"operation_id", clean(event.OperationID), "agent_id", clean(event.AgentID),
		"revision", event.Revision, "generation_id", clean(event.GenerationID),
		"attempt", event.Attempt, "duration_ms", event.Duration.Milliseconds(),
		"plugin_id", clean(event.PluginID), "instance_id", clean(event.InstanceID),
		"policy_id", clean(event.PolicyID), "policy_stage", clean(event.PolicyStage),
		"reason", clean(event.Reason), "request_id", clean(event.RequestID),
		"source", clean(event.Source), "source_kind", clean(event.SourceKind),
		"node_local", event.NodeLocal, "guest_metric", clean(event.GuestMetric), "metric_delta", event.MetricDelta,
		"metric_overflow", metricOverflow, "security_code", clean(event.SecurityCode),
		"security_action", clean(event.SecurityAction), "security_template", clean(event.SecurityTemplate),
	)
}

func (r *Recorder) WritePrometheus(w io.Writer) error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	keys := make([]metricKey, 0, len(r.counts))
	counts := make(map[metricKey]uint64, len(r.counts))
	durations := make(map[metricKey]time.Duration, len(r.durations))
	guestMetrics := make(map[string]int64, len(r.guestMetrics))
	for key, count := range r.counts {
		keys = append(keys, key)
		counts[key] = count
		durations[key] = r.durations[key]
	}
	for name, value := range r.guestMetrics {
		guestMetrics[name] = value
	}
	r.mu.Unlock()
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].name == keys[j].name {
			return keys[i].outcome < keys[j].outcome
		}
		return keys[i].name < keys[j].name
	})
	for _, key := range keys {
		if _, err := fmt.Fprintf(w, "%s_total{outcome=%q} %d\n", key.name, key.outcome, counts[key]); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "%s_duration_seconds_sum{outcome=%q} %.6f\n", key.name, key.outcome, durations[key].Seconds()); err != nil {
			return err
		}
	}
	guestNames := make([]string, 0, len(guestMetrics))
	for name := range guestMetrics {
		guestNames = append(guestNames, name)
	}
	sort.Strings(guestNames)
	for _, name := range guestNames {
		if _, err := fmt.Fprintf(w, "%s %d\n", name, guestMetrics[name]); err != nil {
			return err
		}
	}
	return nil
}

func SafeAttrs(fields map[string]any) []any {
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	attrs := make([]any, 0, len(keys)*2)
	for _, key := range keys {
		if sensitiveKey(key) {
			continue
		}
		attrs = append(attrs, key, fields[key])
	}
	return attrs
}

func normalizeName(name string) string {
	name = strings.TrimSpace(name)
	if _, ok := metricNames[name]; ok {
		return name
	}
	return "nre_agent_lifecycle_unknown"
}

func normalizeOutcome(outcome string) string {
	outcome = strings.ToLower(strings.TrimSpace(outcome))
	switch outcome {
	case "started", "applied", "drained", "forced", "succeeded", "failed", "rejected", "noop",
		"allowed", "denied", "observed", "degraded", "exhausted", "checked", "would-deny", "check-failed":
		return outcome
	default:
		return "unknown"
	}
}

func sensitiveKey(key string) bool {
	key = strings.ToLower(strings.TrimSpace(key))
	for _, fragment := range []string{"token", "secret", "material", "private", "password", "lease_id", "certificate", "payload"} {
		if strings.Contains(key, fragment) {
			return true
		}
	}
	return false
}

func clean(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 160 {
		return value[:160]
	}
	return value
}
