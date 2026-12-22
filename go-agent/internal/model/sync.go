package model

import (
	"encoding/json"
	"time"
)

const (
	MaxPendingPolicyEvents      = 256
	MaxPolicyEventsPerHeartbeat = 64
	MaxPolicyEventPathBytes     = 512
	MaxPolicyEventSiteBytes     = 256
)

// PluginPolicyEventReport is one bounded policy security event captured by the
// Agent policy host and forwarded to the control plane on heartbeat.
type PluginPolicyEventReport struct {
	EventID             string    `json:"event_id"`
	Sequence            uint64    `json:"sequence,omitempty"`
	PluginID            string    `json:"plugin_id"`
	InstanceID          string    `json:"instance_id,omitempty"`
	GenerationID        string    `json:"generation_id,omitempty"`
	PolicyID            string    `json:"policy_id,omitempty"`
	EntryID             string    `json:"entry_id,omitempty"`
	Site                string    `json:"site,omitempty"`
	Path                string    `json:"path,omitempty"`
	Method              string    `json:"method,omitempty"`
	SourceAddress       string    `json:"source_address,omitempty"`
	Code                string    `json:"code"`
	Action              string    `json:"action"`
	Disposition         string    `json:"disposition,omitempty"`
	Reason              string    `json:"reason,omitempty"`
	DomainSource        string    `json:"domain_source,omitempty"`
	RuleIndex           uint32    `json:"rule_index,omitempty"`
	RuleID              string    `json:"rule_id,omitempty"`
	RuleIDs             string    `json:"rule_ids,omitempty"`
	Digest              string    `json:"digest,omitempty"`
	Target              string    `json:"target,omitempty"`
	Category            string    `json:"category,omitempty"`
	Score               uint32    `json:"score,omitempty"`
	MatchedSample       string    `json:"matched_sample,omitempty"`
	RequestID           string    `json:"request_id,omitempty"`
	DatasetIndex        uint32    `json:"dataset_index,omitempty"`
	ClassificationIndex uint32    `json:"classification_index,omitempty"`
	OutboundIndex       uint32    `json:"outbound_index,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
}

func ClonePluginPolicyEventReports(events []PluginPolicyEventReport) []PluginPolicyEventReport {
	if len(events) == 0 {
		return nil
	}
	cloned := make([]PluginPolicyEventReport, len(events))
	copy(cloned, events)
	return cloned
}

// HTTPRuleMetricsReport carries cumulative per-rule HTTP request counters,
// latency histogram buckets, and current active requests for Prometheus export.
type HTTPRuleMetricsReport struct {
	ServiceID          int               `json:"service_id"`
	RequestsByStatus   map[string]uint64 `json:"requests_by_status,omitempty"`
	ActiveRequests     int64             `json:"active_requests"`
	DurationSumSeconds float64           `json:"duration_sum_seconds"`
	DurationCount      uint64            `json:"duration_count"`
	DurationBuckets    []uint64          `json:"duration_buckets,omitempty"`
}

// L4RuleMetricsReport carries per-rule L4 active connections/sessions and
// cumulative connection counts by outcome for Prometheus export.
type L4RuleMetricsReport struct {
	ServiceID            int               `json:"service_id"`
	Protocol             string            `json:"protocol"`
	ActiveConnections    int64             `json:"active_connections"`
	ConnectionsByOutcome map[string]uint64 `json:"connections_by_outcome,omitempty"`
}

// UnmarshalJSON accepts reports from agents that predate the service center,
// which named the service identifier rule_id (the numeric value is unchanged).
func (r *HTTPRuleMetricsReport) UnmarshalJSON(data []byte) error {
	type wire HTTPRuleMetricsReport
	var decoded struct {
		wire
		LegacyRuleID int `json:"rule_id"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*r = HTTPRuleMetricsReport(decoded.wire)
	if r.ServiceID == 0 {
		r.ServiceID = decoded.LegacyRuleID
	}
	return nil
}

// UnmarshalJSON accepts the legacy rule_id name; see HTTPRuleMetricsReport.
func (r *L4RuleMetricsReport) UnmarshalJSON(data []byte) error {
	type wire L4RuleMetricsReport
	var decoded struct {
		wire
		LegacyRuleID int `json:"rule_id"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*r = L4RuleMetricsReport(decoded.wire)
	if r.ServiceID == 0 {
		r.ServiceID = decoded.LegacyRuleID
	}
	return nil
}

// AgentBusinessMetricsReport is the bounded per-agent business metrics snapshot
// exported locally and reported by remote agents on heartbeat.
type AgentBusinessMetricsReport struct {
	Health      []HealthObservation     `json:"health,omitempty"`
	AgentID     string                  `json:"agent_id,omitempty"`
	CollectedAt time.Time               `json:"collected_at,omitempty"`
	Buckets     []float64               `json:"buckets,omitempty"`
	HTTP        []HTTPRuleMetricsReport `json:"http,omitempty"`
	L4          []L4RuleMetricsReport   `json:"l4,omitempty"`
}

func CloneAgentBusinessMetricsReport(report *AgentBusinessMetricsReport) *AgentBusinessMetricsReport {
	if report == nil {
		return nil
	}
	out := &AgentBusinessMetricsReport{
		Health:      append([]HealthObservation(nil), report.Health...),
		AgentID:     report.AgentID,
		CollectedAt: report.CollectedAt,
		Buckets:     append([]float64(nil), report.Buckets...),
	}
	if len(report.HTTP) > 0 {
		out.HTTP = make([]HTTPRuleMetricsReport, len(report.HTTP))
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
		out.L4 = make([]L4RuleMetricsReport, len(report.L4))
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
