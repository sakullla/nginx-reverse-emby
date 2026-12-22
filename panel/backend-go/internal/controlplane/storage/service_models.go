package storage

import (
	"encoding/json"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/servicehealth"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// Service kinds. A web service publishes an HTTP(S) frontend URL; a port
// service publishes a TCP/UDP listener (single port, port range, tls_sni or
// proxy entry).
const (
	ServiceKindWeb  = "web"
	ServiceKindPort = "port"
)

// Port service transport protocols. tcp_udp compiles into a primary TCP L4
// rule (service.ID) and a secondary UDP L4 rule (service.State.SecondaryEntryID).
const (
	ServiceProtocolTCP    = "tcp"
	ServiceProtocolUDP    = "udp"
	ServiceProtocolTCPUDP = "tcp_udp"
)

// Runtime entry kinds produced by the service compiler.
const (
	ServiceEntryKindHTTP = "http"
	ServiceEntryKindL4   = "l4"
)

// Service path modes. auto lets the planner choose direct or relay; direct
// dials the backend from the entry node; relay forwards through one
// service-side listener (usually managed by the service); custom keeps
// user-authored multi-hop relay_layers.
const (
	ServicePathAuto   = "auto"
	ServicePathDirect = "direct"
	ServicePathRelay  = "relay"
	ServicePathCustom = "custom"
)

// Entry cutover modes used when an entry moves to another node.
const (
	ServiceCutoverReplace  = "replace"
	ServiceCutoverParallel = "parallel"
)

// Cutover phases.
const (
	ServiceCutoverPhasePreparing = "preparing"
	ServiceCutoverPhaseWaiting   = "waiting"
	ServiceCutoverPhaseRetiring  = "retiring"
)

// ServiceRow is the persisted form of a service. The services table is the only
// business source of truth for published web and port services; rule-era
// tables are legacy inputs of the one-time migration (legacy_rule_models.go).
// Service IDs share the historical HTTP/L4 rule ID pool, so traffic, logs,
// metrics, policy overrides and audit targets keep their keys.
type ServiceRow struct {
	ID                int    `gorm:"column:id;primaryKey;autoIncrement:false"`
	Kind              string `gorm:"column:kind;not null;default:'';index:idx_services_kind"`
	Name              string `gorm:"column:name;not null;default:''"`
	EntryAgentID      string `gorm:"column:entry_agent_id;not null;default:'';index:idx_services_entry_agent"`
	ServiceAgentID    string `gorm:"column:service_agent_id;not null;default:'';index:idx_services_service_agent"`
	Enabled           bool   `gorm:"column:enabled;not null;default:false"`
	TagsJSON          string `gorm:"column:tags;not null;default:'[]'"`
	EntryJSON         string `gorm:"column:entry;not null;default:'{}'"`
	BackendsJSON      string `gorm:"column:backends;not null;default:'[]'"`
	LoadBalancingJSON string `gorm:"column:load_balancing;not null;default:'{}'"`
	RoutingJSON       string `gorm:"column:routing;not null;default:'{}'"`
	OptionsJSON       string `gorm:"column:options;not null;default:'{}'"`
	PolicyRefJSON     string `gorm:"column:policy_ref;not null;default:''"`
	EgressProfileID   *int   `gorm:"column:egress_profile_id"`
	AccessLogEnabled  *bool  `gorm:"column:access_log_enabled"`
	EntryToken        string `gorm:"column:entry_token;size:64;not null;default:''" json:"-"`
	ConfigVersion     string `gorm:"column:config_version;size:96;not null;default:''" json:"-"`
	Revision          int    `gorm:"column:revision;not null;default:0"`
	StateJSON         string `gorm:"column:state;not null;default:'{}'"`
	CreatedAt         string `gorm:"column:created_at;not null;default:''"`
	UpdatedAt         string `gorm:"column:updated_at;not null;default:''"`
}

func (ServiceRow) TableName() string { return "services" }

// Service is the decoded domain form of a ServiceRow.
type Service struct {
	ID               int               `json:"id"`
	Kind             string            `json:"kind"`
	Name             string            `json:"name"`
	EntryAgentID     string            `json:"entry_agent_id"`
	ServiceAgentID   string            `json:"service_agent_id,omitempty"`
	Enabled          bool              `json:"enabled"`
	Tags             []string          `json:"tags"`
	Entry            ServiceEntryPoint `json:"entry"`
	Backends         []ServiceBackend  `json:"backends"`
	LoadBalancing    LoadBalancing     `json:"load_balancing"`
	Routing          ServiceRouting    `json:"routing"`
	Options          ServiceOptions    `json:"options"`
	PolicyRef        *PolicyRef        `json:"policy_ref,omitempty"`
	EgressProfileID  *int              `json:"egress_profile_id,omitempty"`
	AccessLogEnabled *bool             `json:"access_log_enabled,omitempty"`
	// EntryToken identifies the runtime entry for plugin policy overrides. It
	// is preserved across migration and never exposed through JSON.
	EntryToken string `json:"-"`
	// ConfigVersion is independent of the node revision. It changes on
	// metadata edits too and is deliberately excluded from backups.
	ConfigVersion string       `json:"-"`
	Revision      int          `json:"revision"`
	State         ServiceState `json:"state"`
	CreatedAt     string       `json:"created_at,omitempty"`
	UpdatedAt     string       `json:"updated_at,omitempty"`
}

// ServiceEntryPoint describes how clients reach a service. Web services use
// the frontend/redirect/http3 fields; port services use the listener fields.
type ServiceEntryPoint struct {
	FrontendURL         string `json:"frontend_url,omitempty"`
	RedirectHTTPToHTTPS bool   `json:"redirect_http_to_https,omitempty"`
	RedirectHTTPStatus  int    `json:"redirect_http_status,omitempty"`
	HTTP3Enabled        *bool  `json:"http3_enabled,omitempty"`

	Protocol        string            `json:"protocol,omitempty"`
	ListenHost      string            `json:"listen_host,omitempty"`
	ListenPort      int               `json:"listen_port,omitempty"`
	ListenPortEnd   int               `json:"listen_port_end,omitempty"`
	ListenMode      string            `json:"listen_mode,omitempty"`
	SNIHosts        []string          `json:"sni_hosts,omitempty"`
	SNIDefault      bool              `json:"sni_default,omitempty"`
	ProxyEntryAuth  *L4ProxyEntryAuth `json:"proxy_entry_auth,omitempty"`
	BackendPortMode string            `json:"backend_port_mode,omitempty"`
}

// ServiceBackend is a web backend (url or plugin provider) or a port backend
// (host and port), depending on the service kind.
type ServiceBackend struct {
	Kind           string                           `json:"kind,omitempty"`
	URL            string                           `json:"url,omitempty"`
	PluginProvider *pluginsdk.HTTPPluginProviderRef `json:"plugin_provider,omitempty"`
	Host           string                           `json:"host,omitempty"`
	Port           int                              `json:"port,omitempty"`
}

// ServiceRouting stores the forwarding path between the entry node and the
// backend. RelayLayers always holds the resolved runtime layers for relay,
// custom and planned auto paths; ManagedListenerID is the service-owned
// listener (relay_listeners.managed_by_service_id).
type ServiceRouting struct {
	PathMode          string  `json:"path_mode,omitempty"`
	RelayLayers       [][]int `json:"relay_layers,omitempty"`
	RelayObfs         bool    `json:"relay_obfs,omitempty"`
	ManagedListenerID int     `json:"managed_listener_id,omitempty"`
	RelayListenPort   int     `json:"relay_listen_port,omitempty"`
	RelayPublicHost   string  `json:"relay_public_host,omitempty"`
}

type HealthCheck = servicehealth.HealthCheck
type HealthObservation = servicehealth.HealthObservation

const HealthCheckCapability = servicehealth.HealthCheckCapability

// ServiceOptions carries the advanced fields. Web services use the HTTP
// fields; port services use Tuning. LegacyUnmapped keeps rule-era values that
// the service model cannot express, verbatim, so migration never drops data.
type ServiceOptions struct {
	HealthCheck          *HealthCheck         `json:"health_check,omitempty"`
	CustomHeaders        []HTTPHeader         `json:"custom_headers,omitempty"`
	BasicAuth            *HTTPBasicAuth       `json:"basic_auth,omitempty"`
	ResponseHeaders      []HTTPResponseHeader `json:"response_headers,omitempty"`
	SecurityHeaders      *HTTPSecurityHeaders `json:"security_headers,omitempty"`
	CORS                 *HTTPCORSConfig      `json:"cors,omitempty"`
	UpstreamTLS          *HTTPUpstreamTLS     `json:"upstream_tls,omitempty"`
	Timeouts             *HTTPTimeouts        `json:"timeouts,omitempty"`
	PassProxyHeaders     bool                 `json:"pass_proxy_headers,omitempty"`
	UserAgent            string               `json:"user_agent,omitempty"`
	TrustedProxyRanges   []string             `json:"trusted_proxy_ranges,omitempty"`
	RillightAcceleration bool                 `json:"rillight_acceleration,omitempty"`
	ProxyRedirect        bool                 `json:"proxy_redirect,omitempty"`

	Tuning *L4Tuning `json:"tuning,omitempty"`

	LegacyUnmapped map[string]json.RawMessage `json:"legacy_unmapped,omitempty"`
}

// ServiceState is the observed and orchestration state of a service. It is
// owned by the control plane, not by user input.
type ServiceState struct {
	SecondaryEntryID int                      `json:"secondary_entry_id,omitempty"`
	PathSummary      string                   `json:"path_summary,omitempty"`
	Probes           []ServiceProbe           `json:"probes,omitempty"`
	Certificate      *ServiceCertificateState `json:"certificate,omitempty"`
	LastError        string                   `json:"last_error,omitempty"`
	Cutover          *ServiceCutover          `json:"cutover,omitempty"`
	Deletion         *ServiceDeletion         `json:"deletion,omitempty"`
	ClientCheck      *ServiceClientCheck      `json:"client_check,omitempty"`
	Legacy           *ServiceLegacyOrigin     `json:"legacy,omitempty"`
}

// ServiceProbe is one recorded reachability check with its location and time.
type ServiceProbe struct {
	AgentID           string `json:"agent_id"`
	Target            string `json:"target"`
	Mode              string `json:"mode,omitempty"`
	CheckedAt         string `json:"checked_at,omitempty"`
	Status            string `json:"status"`
	HTTPStatusCode    int    `json:"http_status_code,omitempty"`
	LatencyMs         int64  `json:"latency_ms,omitempty"`
	RelayListenerID   int    `json:"relay_listener_id,omitempty"`
	HasListener       bool   `json:"has_listener,omitempty"`
	Purpose           string `json:"purpose,omitempty"`
	Error             string `json:"error,omitempty"`
	TaskID            string `json:"task_id,omitempty"`
	PublishedRevision int    `json:"published_revision,omitempty"`
}

type ServiceCertificateState struct {
	State         string `json:"state"`
	CertificateID int    `json:"certificate_id,omitempty"`
	Domain        string `json:"domain,omitempty"`
	NotAfter      string `json:"not_after,omitempty"`
	LastError     string `json:"last_error,omitempty"`
	CheckedAt     string `json:"checked_at,omitempty"`
}

// ServiceCutover tracks an entry move. The service's own fields describe the
// target entry; Previous is the old entry that keeps running until the
// cutover completes (replace) or the user completes it (parallel).
type ServiceCutover struct {
	Mode             string               `json:"mode"`
	Phase            string               `json:"phase,omitempty"`
	Previous         *ServiceCutoverEntry `json:"previous,omitempty"`
	RequiredRevision map[string]int       `json:"required_revision,omitempty"`
	StartedAt        string               `json:"started_at,omitempty"`
	LastError        string               `json:"last_error,omitempty"`
}

// ServiceCutoverEntry is the old entry kept alive during a cutover. EntryID
// defaults to the service ID; migrated in-flight cutovers keep the original
// rule ID of the old entry. Config is the full old configuration; its ID and
// State are ignored.
type ServiceCutoverEntry struct {
	EntryID          int     `json:"entry_id,omitempty"`
	SecondaryEntryID int     `json:"secondary_entry_id,omitempty"`
	EntryToken       string  `json:"entry_token,omitempty"`
	Revision         int     `json:"revision,omitempty"`
	Config           Service `json:"config"`
}

type ServiceDeletion struct {
	Pending            bool                      `json:"pending"`
	RequiredRevision   map[string]int            `json:"required_revision,omitempty"`
	DeletedListenerIDs []int                     `json:"deleted_listener_ids,omitempty"`
	Retained           []ServiceRetainedResource `json:"retained,omitempty"`
	RequestedAt        string                    `json:"requested_at,omitempty"`
	Note               string                    `json:"note,omitempty"`
}

type ServiceRetainedResource struct {
	Kind   string `json:"kind"`
	ID     string `json:"id,omitempty"`
	Reason string `json:"reason"`
}

// ServiceClientCheck is the user's own confirmation that a client reached the
// service. It is recorded separately from system probes.
type ServiceClientCheck struct {
	Confirmed   bool   `json:"confirmed"`
	ConfirmedAt string `json:"confirmed_at,omitempty"`
	Note        string `json:"note,omitempty"`
}

// ServiceLegacyOrigin records which rule-era objects a migrated service came
// from.
type ServiceLegacyOrigin struct {
	RuleKind        string `json:"rule_kind,omitempty"`
	RuleAgentID     string `json:"rule_agent_id,omitempty"`
	RuleID          int    `json:"rule_id,omitempty"`
	AccessServiceID string `json:"access_service_id,omitempty"`
}
