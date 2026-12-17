package storage

// Legacy rule-era row models. The service center stores every published
// service in the services table (see service_models.go); these rows remain only
// so the one-time service center migration, v1 backup import and the remaining
// legacy readers can load the pre-migration rules, l4_rules, access_services and
// access_service_operations tables.

type AccessServiceRow struct {
	ID                       string `gorm:"column:id;primaryKey"`
	Name                     string `gorm:"column:name;not null;default:''"`
	EntryAgentID             string `gorm:"column:entry_agent_id;not null;default:''"`
	ServiceAgentID           string `gorm:"column:service_agent_id;not null;default:''"`
	BackendURL               string `gorm:"column:backend_url;not null;default:''"`
	EntryURL                 string `gorm:"column:entry_url;not null;default:''"`
	RuleAgentID              string `gorm:"column:rule_agent_id;not null;default:''"`
	RuleID                   int    `gorm:"column:rule_id;not null;default:0"`
	PendingRuleAgentID       string `gorm:"column:pending_rule_agent_id;not null;default:''"`
	PendingRuleID            int    `gorm:"column:pending_rule_id;not null;default:0"`
	DedicatedListenerAgentID string `gorm:"column:dedicated_listener_agent_id;not null;default:''"`
	DedicatedListenerID      int    `gorm:"column:dedicated_listener_id;not null;default:0"`
	SwitchPhase              string `gorm:"column:switch_phase;not null;default:''"`
	PathMode                 string `gorm:"column:path_mode;not null;default:''"`
	PathSummary              string `gorm:"column:path_summary;not null;default:''"`
	ProbeJSON                string `gorm:"column:probes;not null;default:'[]'"`
	ClientConfirmJSON        string `gorm:"column:client_confirmation;not null;default:''"`
	BaselineJSON             string `gorm:"column:rule_baseline;not null;default:''"`
	RelayListenPort          int    `gorm:"column:relay_listen_port;not null;default:0"`
	RelayPublicHost          string `gorm:"column:relay_public_host;not null;default:''"`
	DeletionPending          bool   `gorm:"column:deletion_pending;not null;default:false"`
	DeletionJSON             string `gorm:"column:deletion;not null;default:''"`
	RetiredRuleAgentID       string `gorm:"column:retired_rule_agent_id;not null;default:''"`
	RetiredRevision          int    `gorm:"column:retired_revision;not null;default:0"`
	LastError                string `gorm:"column:last_error;not null;default:''"`
	CreatedAt                string `gorm:"column:created_at;not null;default:''"`
	UpdatedAt                string `gorm:"column:updated_at;not null;default:''"`
}

func (AccessServiceRow) TableName() string { return "access_services" }

type AccessServiceOperationRow struct {
	IdempotencyKey string `gorm:"column:idempotency_key;primaryKey"`
	Fingerprint    string `gorm:"column:fingerprint;not null"`
	ServiceID      string `gorm:"column:service_id;not null;default:'';index:idx_access_service_operations_service"`
	Operation      string `gorm:"column:operation;not null"`
	ResponseJSON   string `gorm:"column:response_json;not null"`
	CreatedAt      string `gorm:"column:created_at;not null"`
}

func (AccessServiceOperationRow) TableName() string { return "access_service_operations" }

type HTTPRuleRow struct {
	ID                     int    `gorm:"column:id;primaryKey"`
	AgentID                string `gorm:"column:agent_id;primaryKey;index:idx_rules_agent"`
	EntryToken             string `gorm:"column:entry_token;size:64;not null;default:''" json:"-"`
	FrontendURL            string `gorm:"column:frontend_url"`
	BackendURL             string `gorm:"column:backend_url"`
	BackendsJSON           string `gorm:"column:backends"`
	LoadBalancingJSON      string `gorm:"column:load_balancing"`
	Enabled                bool   `gorm:"column:enabled"`
	TagsJSON               string `gorm:"column:tags"`
	ProxyRedirect          bool   `gorm:"column:proxy_redirect"`
	RillightAcceleration   bool   `gorm:"column:rillight_acceleration;not null;default:false"`
	RelayChainJSON         string `gorm:"column:relay_chain"`
	RelayLayersJSON        string `gorm:"column:relay_layers"`
	RelayObfs              bool   `gorm:"column:relay_obfs"`
	PassProxyHeaders       bool   `gorm:"column:pass_proxy_headers"`
	UserAgent              string `gorm:"column:user_agent"`
	CustomHeadersJSON      string `gorm:"column:custom_headers"`
	EgressProfileID        *int   `gorm:"column:egress_profile_id"`
	TrustedProxyRangesJSON string `gorm:"column:trusted_proxy_ranges;not null;default:'[]'"`
	PolicyRefJSON          string `gorm:"column:policy_ref;not null;default:''"`
	RedirectHTTPToHTTPS    bool   `gorm:"column:redirect_http_to_https;not null;default:false"`
	RedirectHTTPStatus     int    `gorm:"column:redirect_http_status;not null;default:0"`
	HTTP3Enabled           *bool  `gorm:"column:http3_enabled"`
	BasicAuthJSON          string `gorm:"column:basic_auth;not null;default:''"`
	ResponseHeadersJSON    string `gorm:"column:response_headers;not null;default:'[]'"`
	SecurityHeadersJSON    string `gorm:"column:security_headers;not null;default:''"`
	CORSJSON               string `gorm:"column:cors;not null;default:''"`
	UpstreamTLSJSON        string `gorm:"column:upstream_tls;not null;default:''"`
	TimeoutsJSON           string `gorm:"column:timeouts;not null;default:''"`
	AccessLogEnabled       *bool  `gorm:"column:access_log_enabled"`
	Revision               int    `gorm:"column:revision"`
}

type L4RuleRow struct {
	ID                 int    `gorm:"column:id;primaryKey"`
	AgentID            string `gorm:"column:agent_id;primaryKey;index:idx_l4_rules_agent"`
	EntryToken         string `gorm:"column:entry_token;size:64;not null;default:''" json:"-"`
	Name               string `gorm:"column:name"`
	Protocol           string `gorm:"column:protocol"`
	ListenHost         string `gorm:"column:listen_host"`
	ListenPort         int    `gorm:"column:listen_port"`
	ListenPortEnd      int    `gorm:"column:listen_port_end;not null;default:0"`
	BackendPortMode    string `gorm:"column:backend_port_mode;not null;default:''"`
	UpstreamHost       string `gorm:"column:upstream_host"`
	UpstreamPort       int    `gorm:"column:upstream_port"`
	BackendsJSON       string `gorm:"column:backends"`
	LoadBalancingJSON  string `gorm:"column:load_balancing"`
	TuningJSON         string `gorm:"column:tuning"`
	RelayChainJSON     string `gorm:"column:relay_chain"`
	RelayLayersJSON    string `gorm:"column:relay_layers"`
	RelayObfs          bool   `gorm:"column:relay_obfs"`
	ListenMode         string `gorm:"column:listen_mode;not null;default:'tcp'"`
	SNIHostsJSON       string `gorm:"column:sni_hosts;not null;default:'[]'"`
	SNIDefault         bool   `gorm:"column:sni_default;not null;default:false"`
	EgressProfileID    *int   `gorm:"column:egress_profile_id"`
	ProxyEntryAuthJSON string `gorm:"column:proxy_entry_auth;not null;default:'{}'"`
	PolicyRefJSON      string `gorm:"column:policy_ref;not null;default:''"`
	AccessLogEnabled   *bool  `gorm:"column:access_log_enabled"`
	Enabled            bool   `gorm:"column:enabled"`
	TagsJSON           string `gorm:"column:tags"`
	Revision           int    `gorm:"column:revision"`
}

func (HTTPRuleRow) TableName() string {
	return "rules"
}

func (L4RuleRow) TableName() string {
	return "l4_rules"
}
