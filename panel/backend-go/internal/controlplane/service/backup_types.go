package service

import (
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	// BackupPackageVersion is the version written by Export: services.json
	// replaces the rule-era http_rules.json/l4_rules.json.
	BackupPackageVersion = 2
	// BackupPackageVersionV1 is the rule-era package (http_rules.json and
	// l4_rules.json). Preview and Import still accept it and convert its rules
	// to services with legacy.ConvertToServices.
	BackupPackageVersionV1       = 1
	BackupSourceArchitectureGo   = "pure-go"
	BackupSourceArchitectureMain = "main-legacy"
)

type BackupManifest struct {
	PackageVersion       int          `json:"package_version"`
	SourceArchitecture   string       `json:"source_architecture"`
	SourceAppVersion     string       `json:"source_app_version,omitempty"`
	SourceLocalAgentID   string       `json:"source_local_agent_id,omitempty"`
	ExportedAt           time.Time    `json:"exported_at"`
	IncludesCertificates bool         `json:"includes_certificates"`
	Counts               BackupCounts `json:"counts"`
}

type BackupCounts struct {
	Agents   int `json:"agents"`
	Services int `json:"services"`
	// HTTPRules and L4Rules count rule-era items: v1 manifests and skipped v1
	// rules that never became services.
	HTTPRules        int `json:"http_rules,omitempty"`
	L4Rules          int `json:"l4_rules,omitempty"`
	RelayListeners   int `json:"relay_listeners"`
	EgressProfiles   int `json:"egress_profiles,omitempty"`
	Certificates     int `json:"certificates"`
	VersionPolicies  int `json:"version_policies"`
	TrafficPolicies  int `json:"traffic_policies,omitempty"`
	TrafficBaselines int `json:"traffic_baselines,omitempty"`
	AlertRules       int `json:"alert_rules,omitempty"`
}

type BackupBundle struct {
	Manifest BackupManifest `json:"manifest"`
	Agents   []BackupAgent  `json:"agents"`
	// Services is the v2 content (services.json).
	Services []BackupService `json:"services,omitempty"`
	// HTTPRules and L4Rules are the v1 content (http_rules.json, l4_rules.json).
	HTTPRules        []BackupHTTPRule        `json:"http_rules,omitempty"`
	L4Rules          []BackupL4Rule          `json:"l4_rules,omitempty"`
	EgressProfiles   []BackupEgressProfile   `json:"egress_profiles,omitempty"`
	RelayListeners   []BackupRelayListener   `json:"relay_listeners"`
	Certificates     []BackupCertificate     `json:"certificates"`
	VersionPolicies  []BackupVersionPolicy   `json:"version_policies"`
	TrafficPolicies  []BackupTrafficPolicy   `json:"traffic_policies,omitempty"`
	TrafficBaselines []BackupTrafficBaseline `json:"traffic_baselines,omitempty"`
	AlertRules       []BackupAlertRule       `json:"alert_rules,omitempty"`
	Materials        []BackupCertificateFile `json:"-"`
}

type BackupAgent struct {
	ID                     string              `json:"id"`
	Name                   string              `json:"name"`
	AgentURL               string              `json:"agent_url,omitempty"`
	AgentToken             string              `json:"agent_token,omitempty"`
	Version                string              `json:"version,omitempty"`
	Platform               string              `json:"platform,omitempty"`
	RuntimePackageVersion  string              `json:"runtime_package_version,omitempty"`
	RuntimePackagePlatform string              `json:"runtime_package_platform,omitempty"`
	RuntimePackageArch     string              `json:"runtime_package_arch,omitempty"`
	RuntimePackageSHA256   string              `json:"runtime_package_sha256,omitempty"`
	DesiredVersion         string              `json:"desired_version,omitempty"`
	DesiredRevision        int                 `json:"desired_revision,omitempty"`
	OutboundProxyURL       string              `json:"outbound_proxy_url,omitempty"`
	TrafficStatsInterval   string              `json:"traffic_stats_interval,omitempty"`
	Tags                   []string            `json:"tags,omitempty"`
	Capabilities           []string            `json:"capabilities,omitempty"`
	Mode                   string              `json:"mode,omitempty"`
	DdnsConfig             *storage.DDNSConfig `json:"ddns_config,omitempty"`

	DownloadRelayListenerID int `json:"download_relay_listener_id,omitempty"`
}

// BackupService is one exported service (services.json). The entry token is
// never exported; the importer assigns a fresh one. Observed state (probes,
// certificate, last error), in-flight cutovers and pending deletions are not
// restored.
type BackupService = storage.Service

type BackupHTTPRule struct {
	ID                   int                    `json:"id"`
	AgentID              string                 `json:"agent_id"`
	FrontendURL          string                 `json:"frontend_url"`
	BackendURL           string                 `json:"backend_url,omitempty"`
	Backends             []HTTPRuleBackend      `json:"backends,omitempty"`
	LoadBalancing        HTTPLoadBalancing      `json:"load_balancing,omitempty"`
	Enabled              bool                   `json:"enabled"`
	Tags                 []string               `json:"tags,omitempty"`
	ProxyRedirect        bool                   `json:"proxy_redirect"`
	RillightAcceleration bool                   `json:"rillight_acceleration"`
	RelayChain           []int                  `json:"relay_chain,omitempty"`
	RelayLayers          [][]int                `json:"relay_layers,omitempty"`
	RelayObfs            bool                   `json:"relay_obfs,omitempty"`
	PassProxyHeaders     bool                   `json:"pass_proxy_headers"`
	UserAgent            string                 `json:"user_agent,omitempty"`
	CustomHeaders        []HTTPCustomHeader     `json:"custom_headers,omitempty"`
	EgressProfileID      *int                   `json:"egress_profile_id,omitempty"`
	TrustedProxyRanges   []string               `json:"trusted_proxy_ranges,omitempty"`
	PolicyRef            *storage.PolicyRef     `json:"policy_ref,omitempty"`
	RedirectHTTPToHTTPS  bool                   `json:"redirect_http_to_https,omitempty"`
	RedirectHTTPStatus   int                    `json:"redirect_http_status,omitempty"`
	HTTP3Enabled         *bool                  `json:"http3_enabled,omitempty"`
	BasicAuth            *storage.HTTPBasicAuth `json:"basic_auth,omitempty"`
	ResponseHeaders      []HTTPResponseHeader   `json:"response_headers,omitempty"`
	SecurityHeaders      *HTTPSecurityHeaders   `json:"security_headers,omitempty"`
	CORS                 *HTTPCORSConfig        `json:"cors,omitempty"`
	UpstreamTLS          *HTTPUpstreamTLS       `json:"upstream_tls,omitempty"`
	Timeouts             *HTTPTimeouts          `json:"timeouts,omitempty"`
	AccessLogEnabled     *bool                  `json:"access_log_enabled,omitempty"`
	Revision             int                    `json:"revision,omitempty"`
}

type BackupL4Rule struct {
	ID               int                `json:"id"`
	AgentID          string             `json:"agent_id"`
	Name             string             `json:"name"`
	Protocol         string             `json:"protocol"`
	ListenHost       string             `json:"listen_host"`
	ListenPort       int                `json:"listen_port"`
	ListenPortEnd    int                `json:"listen_port_end,omitempty"`
	BackendPortMode  string             `json:"backend_port_mode,omitempty"`
	UpstreamHost     string             `json:"upstream_host,omitempty"`
	UpstreamPort     int                `json:"upstream_port,omitempty"`
	Backends         []L4Backend        `json:"backends,omitempty"`
	LoadBalancing    L4LoadBalancing    `json:"load_balancing,omitempty"`
	Tuning           L4Tuning           `json:"tuning,omitempty"`
	RelayChain       []int              `json:"relay_chain,omitempty"`
	RelayLayers      [][]int            `json:"relay_layers,omitempty"`
	RelayObfs        bool               `json:"relay_obfs,omitempty"`
	ListenMode       string             `json:"listen_mode,omitempty"`
	SNIHosts         []string           `json:"sni_hosts,omitempty"`
	SNIDefault       bool               `json:"sni_default,omitempty"`
	EgressProfileID  *int               `json:"egress_profile_id,omitempty"`
	ProxyEgressMode  string             `json:"proxy_egress_mode,omitempty"`
	ProxyEgressURL   string             `json:"proxy_egress_url,omitempty"`
	ProxyEntryAuth   L4ProxyEntryAuth   `json:"proxy_entry_auth,omitempty"`
	PolicyRef        *storage.PolicyRef `json:"policy_ref,omitempty"`
	AccessLogEnabled *bool              `json:"access_log_enabled,omitempty"`
	Enabled          bool               `json:"enabled"`
	Tags             []string           `json:"tags,omitempty"`
	Revision         int                `json:"revision,omitempty"`
}

type BackupRelayListener struct {
	ID                      int        `json:"id"`
	AgentID                 string     `json:"agent_id"`
	AgentName               string     `json:"agent_name,omitempty"`
	Name                    string     `json:"name"`
	ListenHost              string     `json:"listen_host"`
	BindHosts               []string   `json:"bind_hosts"`
	ListenPort              int        `json:"listen_port"`
	PublicHost              string     `json:"public_host"`
	PublicPort              int        `json:"public_port"`
	Enabled                 bool       `json:"enabled"`
	CertificateID           *int       `json:"certificate_id"`
	TLSMode                 string     `json:"tls_mode"`
	TransportMode           string     `json:"transport_mode"`
	AllowTransportFallback  bool       `json:"allow_transport_fallback"`
	RelayAcceleration       bool       `json:"relay_acceleration"`
	ObfsMode                string     `json:"obfs_mode"`
	PinSet                  []RelayPin `json:"pin_set"`
	TrustedCACertificateIDs []int      `json:"trusted_ca_certificate_ids"`
	AllowSelfSigned         bool       `json:"allow_self_signed"`
	Tags                    []string   `json:"tags"`
	Revision                int        `json:"revision"`
	// ManagedByServiceID is the backup service ID that owns this listener
	// (relay_listeners.managed_by_service_id); v2 only.
	ManagedByServiceID *int `json:"managed_by_service_id,omitempty"`
}

type BackupCertificate = ManagedCertificate
type BackupVersionPolicy = VersionPolicy

type BackupEgressProfile struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	ProxyURL    string `json:"proxy_url,omitempty"`
	Enabled     bool   `json:"enabled"`
	Description string `json:"description,omitempty"`
	Revision    int    `json:"revision,omitempty"`
}

type BackupTrafficPolicy struct {
	AgentID                string `json:"agent_id"`
	Direction              string `json:"direction"`
	CycleStartDay          int    `json:"cycle_start_day"`
	MonthlyQuotaBytes      *int64 `json:"monthly_quota_bytes,omitempty"`
	BlockWhenExceeded      bool   `json:"block_when_exceeded"`
	HourlyRetentionDays    int    `json:"hourly_retention_days"`
	DailyRetentionMonths   int    `json:"daily_retention_months"`
	MonthlyRetentionMonths *int   `json:"monthly_retention_months,omitempty"`
	UpdatedAt              string `json:"updated_at,omitempty"`
	CreatedAt              string `json:"created_at,omitempty"`
}

type BackupTrafficBaseline struct {
	AgentID           string `json:"agent_id"`
	CycleStart        string `json:"cycle_start"`
	RawRXBytes        uint64 `json:"raw_rx_bytes"`
	RawTXBytes        uint64 `json:"raw_tx_bytes"`
	RawAccountedBytes uint64 `json:"raw_accounted_bytes"`
	AdjustUsedBytes   int64  `json:"adjust_used_bytes"`
	UpdatedAt         string `json:"updated_at,omitempty"`
	CreatedAt         string `json:"created_at,omitempty"`
}

type BackupCertificateFile struct {
	Domain  string `json:"domain"`
	CertPEM string `json:"cert_pem"`
	KeyPEM  string `json:"key_pem"`
}

type BackupAlertRule struct {
	ID              string              `json:"id"`
	Name            string              `json:"name"`
	Description     string              `json:"description,omitempty"`
	Enabled         bool                `json:"enabled"`
	TriggerType     string              `json:"trigger_type"`
	Condition       AlertRuleCondition  `json:"condition"`
	Scope           AlertRuleScope      `json:"scope"`
	Severity        string              `json:"severity"`
	ChannelIDs      []string            `json:"channel_ids"`
	CooldownSeconds int                 `json:"cooldown_seconds"`
	NotifyRecovery  bool                `json:"notify_recovery"`
	QuietHours      AlertRuleQuietHours `json:"quiet_hours"`
}
