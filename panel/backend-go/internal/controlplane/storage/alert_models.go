package storage

import "time"

// AlertChannelRow stores non-secret notification channel metadata and its Vault
// secret handle. Plaintext credentials are never stored in this table.
type AlertChannelRow struct {
	ID              string    `gorm:"column:id;primaryKey;size:64"`
	Name            string    `gorm:"column:name;not null;size:190"`
	Type            string    `gorm:"column:type;not null;size:32;index:idx_alert_channels_type"`
	Enabled         bool      `gorm:"column:enabled;not null"`
	EventsJSON      string    `gorm:"column:events_json;type:text;not null;default:'[]'"`
	ConfigJSON      string    `gorm:"column:config_json;type:text;not null;default:'{}'"`
	SecretRef       string    `gorm:"column:secret_ref;not null;default:'';size:128"`
	CooldownSeconds int       `gorm:"column:cooldown_seconds;not null"`
	CreatedAt       time.Time `gorm:"column:created_at;not null"`
	UpdatedAt       time.Time `gorm:"column:updated_at;not null"`
}

func (AlertChannelRow) TableName() string { return "alert_channels" }

// AlertDeliveryRow records bounded alert dispatch outcomes and deduplication
// checkpoints per channel.
type AlertDeliveryRow struct {
	ID           uint64    `gorm:"column:id;primaryKey;autoIncrement"`
	ChannelID    string    `gorm:"column:channel_id;not null;size:64;index:idx_alert_deliveries_channel_created,priority:1;index:idx_alert_deliveries_dedup,priority:1"`
	ChannelName  string    `gorm:"column:channel_name;not null;default:'';size:190"`
	ChannelType  string    `gorm:"column:channel_type;not null;default:'';size:32"`
	RuleID       string    `gorm:"column:rule_id;not null;default:'';size:64;index:idx_alert_deliveries_rule"`
	RuleName     string    `gorm:"column:rule_name;not null;default:'';size:190"`
	EventType    string    `gorm:"column:event_type;not null;size:64;index:idx_alert_deliveries_event"`
	TargetID     string    `gorm:"column:target_id;not null;default:'';size:190"`
	DedupKey     string    `gorm:"column:dedup_key;not null;default:'';size:255;index:idx_alert_deliveries_dedup,priority:2"`
	Severity     string    `gorm:"column:severity;not null;default:'warning';size:32"`
	Title        string    `gorm:"column:title;not null;default:'';size:255"`
	Summary      string    `gorm:"column:summary;type:text;not null;default:''"`
	Status       string    `gorm:"column:status;not null;size:32;index:idx_alert_deliveries_status"`
	Attempts     int       `gorm:"column:attempts;not null"`
	ErrorMessage string    `gorm:"column:error_message;type:text;not null;default:''"`
	CreatedAt    time.Time `gorm:"column:created_at;not null;index:idx_alert_deliveries_created;index:idx_alert_deliveries_channel_created,priority:2;index:idx_alert_deliveries_dedup,priority:3"`
	// Older rows can lack both the event node and time. Store each fact
	// directly on retries so it survives pruning of the previous attempt.
	EventAgentID      string     `gorm:"column:event_agent_id;not null;default:'';size:190"`
	OccurredAt        *time.Time `gorm:"column:occurred_at"`
	RetryOfDeliveryID uint64     `gorm:"column:retry_of_delivery_id;not null;default:0"`
}

func (AlertDeliveryRow) TableName() string { return "alert_deliveries" }

// AlertRuleRow stores configurable alert rules for event routing and node
// resource threshold evaluation.
type AlertRuleRow struct {
	ID              string    `gorm:"column:id;primaryKey;size:64"`
	Name            string    `gorm:"column:name;not null;size:190"`
	Description     string    `gorm:"column:description;not null;default:'';size:512"`
	Enabled         bool      `gorm:"column:enabled;not null;index:idx_alert_rules_enabled"`
	TriggerType     string    `gorm:"column:trigger_type;not null;size:64;index:idx_alert_rules_trigger"`
	ConditionJSON   string    `gorm:"column:condition_json;type:text;not null;default:'{}'"`
	ScopeJSON       string    `gorm:"column:scope_json;type:text;not null;default:'{}'"`
	Severity        string    `gorm:"column:severity;not null;default:'warning';size:32"`
	ChannelIDsJSON  string    `gorm:"column:channel_ids_json;type:text;not null;default:'[]'"`
	CooldownSeconds int       `gorm:"column:cooldown_seconds;not null"`
	NotifyRecovery  bool      `gorm:"column:notify_recovery;not null"`
	QuietHoursJSON  string    `gorm:"column:quiet_hours_json;type:text;not null;default:'{}'"`
	CreatedAt       time.Time `gorm:"column:created_at;not null"`
	UpdatedAt       time.Time `gorm:"column:updated_at;not null"`
}

func (AlertRuleRow) TableName() string { return "alert_rules" }

// AlertRuleStateRow persists per-(rule, target) evaluation state across
// control-plane restarts to preserve breach durations and prevent alert storms.
type AlertRuleStateRow struct {
	RuleID          string     `gorm:"column:rule_id;primaryKey;size:64;index:idx_alert_rule_states_rule"`
	TargetKey       string     `gorm:"column:target_key;primaryKey;size:190"`
	State           string     `gorm:"column:state;not null;size:32"`
	FirstBreachedAt *time.Time `gorm:"column:first_breached_at"`
	FiredAt         *time.Time `gorm:"column:fired_at"`
	ResolvedAt      *time.Time `gorm:"column:resolved_at"`
	LastEvaluatedAt time.Time  `gorm:"column:last_evaluated_at;not null"`
	LastValue       float64    `gorm:"column:last_value;not null;default:0"`
	LastSummary     string     `gorm:"column:last_summary;type:text;not null;default:''"`
}

func (AlertRuleStateRow) TableName() string { return "alert_rule_states" }

// AlertRuleStateSummary holds aggregated runtime firing stats for an alert rule.
type AlertRuleStateSummary struct {
	FiringCount   int
	LastFiredAt   *time.Time
	FiringTargets []AlertRuleFiringTarget
}

// AlertRuleFiringTarget is a projection of a persisted firing row. Delivery
// timestamps do not describe when this particular target started firing.
type AlertRuleFiringTarget struct {
	TargetKey       string
	FiredAt         *time.Time
	LastEvaluatedAt time.Time
}

// AlertTrafficThresholdRow stores per-agent traffic quota warning thresholds
// (0 disables warnings; default 80).
type AlertTrafficThresholdRow struct {
	AgentID                 string    `gorm:"column:agent_id;primaryKey;size:128"`
	WarningThresholdPercent int       `gorm:"column:warning_threshold_percent;not null"`
	UpdatedAt               time.Time `gorm:"column:updated_at;not null"`
}

func (AlertTrafficThresholdRow) TableName() string { return "alert_traffic_thresholds" }

// AlertNodeStateRow stores the last observed agent online/offline state for
// transition tracking across control-plane patrol ticks.
type AlertNodeStateRow struct {
	AgentID   string    `gorm:"column:agent_id;primaryKey;size:128"`
	Status    string    `gorm:"column:status;not null;size:32"`
	UpdatedAt time.Time `gorm:"column:updated_at;not null"`
}

func (AlertNodeStateRow) TableName() string { return "alert_node_states" }

// AlertGlobalMuteMetaKey is the meta table key storing global temporary alert
// mute state across restarts.
const AlertGlobalMuteMetaKey = "alert_global_mute_v1"

// AlertMuteRecord is the JSON payload stored under AlertGlobalMuteMetaKey.
type AlertMuteRecord struct {
	Snapshot   string    `json:"-"`
	MutedUntil time.Time `json:"muted_until"`
	Reason     string    `json:"reason,omitempty"`
	UpdatedAt  time.Time `json:"updated_at"`
}

// AlertDeliveryQuery filters alert delivery history reads.
type AlertDeliveryQuery struct {
	ChannelID string
	RuleID    string
	EventType string
	Status    string
	Query     string
	Since     *time.Time
	Until     *time.Time
	Limit     int
	Offset    int
	Unbounded bool
}

// AlertDeliveryPage holds a page of alert delivery rows and the matching total count.
type AlertDeliveryPage struct {
	Rows  []AlertDeliveryRow
	Total int64
}
