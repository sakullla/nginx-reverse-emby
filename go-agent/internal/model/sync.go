package model

import "time"

const (
	MaxPendingPolicyEvents      = 512
	MaxPolicyEventsPerHeartbeat = 128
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
	SourceAddress       string    `json:"source_address,omitempty"`
	Code                string    `json:"code"`
	Action              string    `json:"action"`
	Disposition         string    `json:"disposition,omitempty"`
	Reason              string    `json:"reason,omitempty"`
	DomainSource        string    `json:"domain_source,omitempty"`
	RuleIndex           uint32    `json:"rule_index,omitempty"`
	RuleID              string    `json:"rule_id,omitempty"`
	Digest              string    `json:"digest,omitempty"`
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
