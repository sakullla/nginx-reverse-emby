package storage

import "time"

// PluginPolicyEventRow persists bounded policy security events forwarded from
// agents into a dedicated indexed table separate from global audit_events.
type PluginPolicyEventRow struct {
	ID                  uint64    `gorm:"primaryKey;autoIncrement"`
	EventID             string    `gorm:"size:128;not null;uniqueIndex:idx_plugin_policy_events_agent_event"`
	PluginID            string    `gorm:"size:128;not null;index:idx_plugin_policy_events_lookup,priority:1"`
	InstanceID          string    `gorm:"size:128;not null;default:''"`
	AgentID             string    `gorm:"size:128;not null;uniqueIndex:idx_plugin_policy_events_agent_event;index:idx_plugin_policy_events_lookup,priority:2"`
	ResourceGroupID     string    `gorm:"size:128;not null;default:''"`
	GenerationID        string    `gorm:"size:128;not null;default:''"`
	PolicyID            string    `gorm:"size:128;not null;default:''"`
	EntryID             string    `gorm:"size:128;not null;default:''"`
	Site                string    `gorm:"size:256;not null;default:''"`
	Path                string    `gorm:"size:512;not null;default:''"`
	Method              string    `gorm:"size:16;not null;default:''"`
	Target              string    `gorm:"size:32;not null;default:''"`
	Category            string    `gorm:"size:32;not null;default:''"`
	Score               uint32    `gorm:"not null;default:0"`
	MatchedSample       string    `gorm:"size:160;not null;default:''"`
	RequestID           string    `gorm:"size:64;not null;default:''"`
	SourceAddress       string    `gorm:"size:64;not null;default:''"`
	Code                string    `gorm:"size:64;not null;default:'';index:idx_plugin_policy_events_code"`
	Action              string    `gorm:"size:32;not null;default:''"`
	Disposition         string    `gorm:"size:32;not null;default:''"`
	Reason              string    `gorm:"size:128;not null;default:''"`
	DomainSource        string    `gorm:"size:32;not null;default:''"`
	RuleID              string    `gorm:"size:128;not null;default:''"`
	RuleIDs             string    `gorm:"size:256;not null;default:''"`
	RuleIndex           uint32    `gorm:"not null;default:0"`
	Digest              string    `gorm:"size:128;not null;default:''"`
	DatasetIndex        uint32    `gorm:"not null;default:0"`
	ClassificationIndex uint32    `gorm:"not null;default:0"`
	OutboundIndex       uint32    `gorm:"not null;default:0"`
	CreatedAt           time.Time `gorm:"not null;index:idx_plugin_policy_events_lookup,priority:3,sort:desc;index:idx_plugin_policy_events_created"`
}

func (PluginPolicyEventRow) TableName() string {
	return "plugin_policy_events"
}

// PluginPolicyEventReport is the heartbeat wire payload forwarded by an Agent.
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
	Target              string    `json:"target,omitempty"`
	Category            string    `json:"category,omitempty"`
	Score               uint32    `json:"score,omitempty"`
	MatchedSample       string    `json:"matched_sample,omitempty"`
	RequestID           string    `json:"request_id,omitempty"`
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
	DatasetIndex        uint32    `json:"dataset_index,omitempty"`
	ClassificationIndex uint32    `json:"classification_index,omitempty"`
	OutboundIndex       uint32    `json:"outbound_index,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
}

// PluginPolicyEventQuery filters and paginates persisted plugin policy events.
type PluginPolicyEventQuery struct {
	PluginID    string
	AgentID     string
	Code        string
	Path        string
	Disposition string
	Since       *time.Time
	Until       *time.Time
	Limit       int
	Cursor      string
}

// PluginPolicyEventPage holds one keyset-paginated slice of policy events.
type PluginPolicyEventPage struct {
	Rows       []PluginPolicyEventRow
	NextCursor string
}
