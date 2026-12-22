package diagnostics

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/core"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

type DiagnosticHandler struct {
	store        core.Store
	httpProber   *HTTPProber
	tcpProber    *TCPProber
	nodeID       string
	now          func() time.Time
	probeTimeout time.Duration
	probeLiteral func(context.Context, *url.URL, time.Duration) literalDialObservation
	probeTCP     func(context.Context, string, time.Duration) tcpDialObservation
	probeHop     func(context.Context, relay.Hop, relay.TLSMaterialProvider) ([]relay.ProbeTiming, error)
}

func NewDiagnosticHandler(st core.Store, httpProber *HTTPProber, tcpProber *TCPProber) *DiagnosticHandler {
	return &DiagnosticHandler{
		store:      st,
		httpProber: httpProber,
		tcpProber:  tcpProber,
	}
}

func (h *DiagnosticHandler) SetNodeID(nodeID string) {
	if h == nil {
		return
	}
	h.nodeID = strings.TrimSpace(nodeID)
}

func (h *DiagnosticHandler) HandleTask(ctx context.Context, msg control.TaskMessage) (map[string]any, error) {
	if h == nil || h.store == nil {
		return nil, fmt.Errorf("diagnostic handler store is required")
	}
	if strings.TrimSpace(msg.TaskType) == control.TaskTypeProbeBackendReachability {
		return h.probeBackendReachability(ctx, msg.RawPayload)
	}
	target, err := diagnosticTaskTarget(msg.TaskType, msg.RawPayload)
	if err != nil {
		return nil, err
	}
	snapshot, err := h.loadSnapshot()
	if err != nil {
		return nil, err
	}

	switch target.kind {
	case diagnosticKindHTTP:
		if h.httpProber == nil {
			return nil, fmt.Errorf("http prober is required")
		}
		rule, err := findHTTPRule(snapshot.Rules, target.id)
		if err != nil {
			return nil, err
		}
		if _, scoped := msg.RawPayload["authorized_targets"]; scoped {
			targets := make([]string, 0, len(rule.Backends))
			for _, b := range rule.Backends {
				if b.PluginProvider != nil {
					return nil, errDiagnosticScope
				}
				targets = append(targets, b.URL)
			}
			if !rule.Enabled || rule.EgressProfileID != nil || !matchesDiagnosticScope(msg.RawPayload, targets, rule.RelayLayers) {
				return nil, errDiagnosticScope
			}
			ctx = context.WithValue(ctx, diagnosticScopeKey{}, true)
		}
		report, err := h.httpProber.Diagnose(ctx, rule, snapshot.RelayListeners)
		if err != nil {
			return nil, err
		}
		return reportToMap(report), nil
	case diagnosticKindL4:
		if h.tcpProber == nil {
			return nil, fmt.Errorf("tcp prober is required")
		}
		rule, err := findL4Rule(snapshot.L4Rules, target.id)
		if err != nil {
			return nil, err
		}
		if _, scoped := msg.RawPayload["authorized_targets"]; scoped {
			targets := make([]string, 0, len(rule.Backends))
			for _, b := range rule.Backends {
				targets = append(targets, net.JoinHostPort(b.Host, strconv.Itoa(b.Port)))
			}
			if !rule.Enabled || rule.ListenMode == "proxy" || rule.BackendPortMode == "offset" || rule.EgressProfileID != nil || !matchesDiagnosticScope(msg.RawPayload, targets, rule.RelayLayers) {
				return nil, errDiagnosticScope
			}
		}
		report, err := h.tcpProber.Diagnose(ctx, rule, snapshot.RelayListeners)
		if err != nil {
			return nil, err
		}
		return reportToMap(report), nil
	default:
		return nil, fmt.Errorf("unsupported diagnostic kind %q", target.kind)
	}
}

type diagnosticScopeKey struct{}

var errDiagnosticScope = fmt.Errorf("diagnostic target configuration changed")

// Compare the approved targets with the snapshot actually used for I/O,
// including after the task has waited in the agent queue.
func matchesDiagnosticScope(payload map[string]any, targets []string, layers [][]int) bool {
	if len(targets) == 0 {
		return false
	}
	actual, _ := json.Marshal(targets)
	wanted, _ := json.Marshal(payload["authorized_targets"])
	if string(actual) != string(wanted) {
		return false
	}
	if len(layers) == 0 {
		layers = nil
	}
	actual, _ = json.Marshal(layers)
	wanted, _ = json.Marshal(payload["authorized_layers"])
	return string(actual) == string(wanted)
}

func (h *DiagnosticHandler) loadSnapshot() (model.Snapshot, error) {
	snapshot, err := h.store.LoadAppliedSnapshot()
	if err == nil {
		desired, desiredErr := h.store.LoadDesiredSnapshot()
		if desiredErr == nil && canMergeSnapshotPayload(snapshot, desired) {
			snapshot = mergeMissingRuntimePayload(snapshot, desired)
		}
		if len(snapshot.Rules) > 0 || len(snapshot.L4Rules) > 0 {
			return snapshot, nil
		}
	}
	return h.store.LoadDesiredSnapshot()
}

func canMergeSnapshotPayload(snapshot, fallback model.Snapshot) bool {
	if fallback.Revision == 0 && fallback.DesiredVersion == "" {
		return false
	}
	if snapshot.Revision > 0 && fallback.Revision > 0 && snapshot.Revision != fallback.Revision {
		return false
	}
	if snapshot.DesiredVersion != "" && fallback.DesiredVersion != "" && snapshot.DesiredVersion != fallback.DesiredVersion {
		return false
	}
	return true
}

func mergeMissingRuntimePayload(snapshot, fallback model.Snapshot) model.Snapshot {
	if snapshot.Rules == nil {
		snapshot.Rules = fallback.Rules
	}
	if snapshot.L4Rules == nil {
		snapshot.L4Rules = fallback.L4Rules
	}
	if snapshot.RelayListeners == nil {
		snapshot.RelayListeners = fallback.RelayListeners
	}
	if snapshot.Certificates == nil {
		snapshot.Certificates = fallback.Certificates
	}
	if snapshot.CertificatePolicies == nil {
		snapshot.CertificatePolicies = fallback.CertificatePolicies
	}
	return snapshot
}

func findHTTPRule(rules []model.HTTPRule, ruleID int) (model.HTTPRule, error) {
	for _, rule := range rules {
		if rule.ID == ruleID {
			return rule, nil
		}
	}
	return model.HTTPRule{}, fmt.Errorf("http rule %d not found", ruleID)
}

func findL4Rule(rules []model.L4Rule, ruleID int) (model.L4Rule, error) {
	for _, rule := range rules {
		if rule.ID == ruleID {
			return rule, nil
		}
	}
	return model.L4Rule{}, fmt.Errorf("l4 rule %d not found", ruleID)
}

func reportToMap(report Report) map[string]any {
	backends := make([]map[string]any, 0, len(report.Backends))
	for _, backend := range report.Backends {
		backends = append(backends, backendReportToMap(report.Kind, backend))
	}
	payload := map[string]any{
		"kind":       report.Kind,
		"service_id": report.RuleID,
		"rule_id":    report.RuleID,
		"summary": map[string]any{
			"sent":           report.Summary.Sent,
			"succeeded":      report.Summary.Succeeded,
			"failed":         report.Summary.Failed,
			"loss_rate":      report.Summary.LossRate,
			"avg_latency_ms": report.Summary.AvgLatencyMS,
			"min_latency_ms": report.Summary.MinLatencyMS,
			"max_latency_ms": report.Summary.MaxLatencyMS,
			"quality":        report.Summary.Quality,
		},
		"backends": backends,
		"samples":  report.Samples,
	}
	if len(report.RelayPaths) > 0 {
		payload["relay_paths"] = report.RelayPaths
	}
	if len(report.SelectedRelayPath) > 0 {
		payload["selected_relay_path"] = report.SelectedRelayPath
	}
	return payload
}

func backendReportToMap(kind string, backend BackendReport) map[string]any {
	payload := map[string]any{
		"backend": backend.Backend,
		"address": backend.Address,
		"summary": map[string]any{
			"sent":           backend.Summary.Sent,
			"succeeded":      backend.Summary.Succeeded,
			"failed":         backend.Summary.Failed,
			"loss_rate":      backend.Summary.LossRate,
			"avg_latency_ms": backend.Summary.AvgLatencyMS,
			"min_latency_ms": backend.Summary.MinLatencyMS,
			"max_latency_ms": backend.Summary.MaxLatencyMS,
			"quality":        backend.Summary.Quality,
		},
	}
	if backend.Adaptive != nil {
		adaptivePayload := map[string]any{
			"preferred":          backend.Adaptive.Preferred,
			"stability":          backend.Adaptive.Stability,
			"recent_succeeded":   backend.Adaptive.RecentSucceeded,
			"recent_failed":      backend.Adaptive.RecentFailed,
			"latency_ms":         backend.Adaptive.LatencyMS,
			"state":              backend.Adaptive.State,
			"sample_confidence":  backend.Adaptive.SampleConfidence,
			"slow_start_active":  backend.Adaptive.SlowStartActive,
			"traffic_share_hint": backend.Adaptive.TrafficShareHint,
		}
		if kind == "http" {
			adaptivePayload["reason"] = backend.Adaptive.Reason
			adaptivePayload["performance_score"] = backend.Adaptive.PerformanceScore
			adaptivePayload["outlier"] = backend.Adaptive.Outlier
		}
		if kind == "http" && backend.Adaptive.SustainedThroughputBps > 0 {
			adaptivePayload["sustained_throughput_bps"] = backend.Adaptive.SustainedThroughputBps
		}
		payload["adaptive"] = adaptivePayload
	}
	if len(backend.Children) > 0 {
		children := make([]map[string]any, 0, len(backend.Children))
		for _, child := range backend.Children {
			children = append(children, backendReportToMap(kind, child))
		}
		payload["children"] = children
	}
	return payload
}
