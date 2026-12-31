package service

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/coordinator"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/observability"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/plugins"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

var ErrAgentNotFound = errors.New("agent not found")
var ErrAgentUnauthorized = errors.New("agent unauthorized")

type agentRegistrationError string

func (e agentRegistrationError) Error() string { return string(e) }
func (e agentRegistrationError) Is(target error) bool {
	return target == ErrInvalidArgument
}

func currentRuntimePlatform() string {
	return runtime.GOOS + "-" + runtime.GOARCH
}

func defaultLocalCapabilitiesForOS(goos string) []string {
	caps := []string{
		"http_rules",
		"local_acme",
		"cert_install",
		managedCertificateReportsCapability,
		"l4",
		"l4.rule.acl.v1",
		"channel.reverse.v2",
		"relay_quic",
		"egress_profiles",
		packageManifestCapability,
	}
	if !strings.EqualFold(strings.TrimSpace(goos), "windows") {
		caps = append(caps, storage.PluginGenerationCapability)
	}
	caps = append(caps, storage.ServiceSnapshotCapability, storage.HealthCheckCapability, "scoped_diagnosis_v1")
	return caps
}

var defaultLocalCapabilities = defaultLocalCapabilitiesForOS(runtime.GOOS)

const (
	packageManifestCapability           = "package_manifest_v1"
	managedCertificateReportsCapability = "managed_certificate_reports_v1"
)

type agentStore interface {
	ListAgents(context.Context) ([]storage.AgentRow, error)
	ListHTTPRules(context.Context, string) ([]storage.HTTPRuleRow, error)
	ListL4Rules(context.Context, string) ([]storage.L4RuleRow, error)
	ListRelayListeners(context.Context, string) ([]storage.RelayListenerRow, error)
	LoadLocalAgentState(context.Context) (storage.LocalAgentStateRow, error)
	LoadLocalRuntimeState(context.Context) (storage.RuntimeState, error)
	LoadAgentSnapshot(context.Context, string, storage.AgentSnapshotInput) (storage.Snapshot, error)
	LoadLocalSnapshot(context.Context, string) (storage.Snapshot, error)
	ListManagedCertificates(context.Context) ([]storage.ManagedCertificateRow, error)
	SaveAgent(context.Context, storage.AgentRow) error
	SaveRelayListeners(context.Context, string, []storage.RelayListenerRow) error
	SaveLocalRuntimeState(context.Context, string, storage.RuntimeState) error
	SaveManagedCertificates(context.Context, []storage.ManagedCertificateRow) error
	LoadManagedCertificateMaterial(context.Context, string) (storage.ManagedCertificateBundle, bool, error)
	SaveManagedCertificateMaterial(context.Context, string, storage.ManagedCertificateBundle) error
	CleanupManagedCertificateMaterial(context.Context, []storage.ManagedCertificateRow, []storage.ManagedCertificateRow) error
	DeleteAgent(context.Context, string) error
}

type agentHeartbeatStore interface {
	SaveRemoteAgentHeartbeat(context.Context, storage.AgentRow, storage.AgentRow) error
}

type agentSummaryInputStore interface {
	LoadAgentSummaryInputs(context.Context, string) (storage.AgentSummaryInputs, error)
}

type agentPluginRuntimeReportStore interface {
	RecordPluginAgentRuntimeReport(context.Context, storage.PluginGenerationReport) (storage.PluginAgentRuntimeStatusRow, bool, error)
}

type agentCoherentHeartbeatSnapshotStore interface {
	LoadAgentHeartbeatSnapshot(context.Context, string, storage.AgentHeartbeatSnapshotOverlay) (storage.AgentHeartbeatSnapshot, error)
}

type agentTrafficStateStore interface {
	SaveAgentTrafficState(context.Context, string, bool, string) error
}

type agentRevisionActionStore interface {
	GetAgentRevisionPointer(context.Context, string) (storage.AgentRevisionPointerRow, bool, error)
	GetCoordinatorRevision(context.Context, string, int64) (storage.AgentRevisionRow, bool, error)
	RetryCoordinatorRevision(context.Context, string, int64, time.Time) (storage.AgentRevisionRow, error)
}

type agentHeartbeatRevisionIssuer interface {
	EnsureAgentHeartbeatRevision(context.Context, string, storage.Snapshot, []byte, string, time.Time) (storage.AgentRevisionRow, error)
}

type agentDurableRevisionSnapshotStore interface {
	LoadCoordinatorRuntimeSnapshot(context.Context, string, int64) (storage.CoordinatorRuntimeSnapshot, bool, error)
}

type agentRevisionRepository interface {
	RevisionRepository
	coordinator.Repository
}

// AgentPKIController extends the existing token-authenticated control paths
// with tunnel PKI payloads. It never owns a listener or transport of its own.
type AgentPKIController interface {
	RegisterAgent(context.Context, RegisterRequest, storage.AgentRow) (PKIRegistrationReply, error)
	ControlSync(context.Context, string, *storage.PKISecurityAcknowledgement, []PKIControlEnrollmentRequest) (storage.PKISecuritySnapshot, []PKIControlCredential, error)
	PrepareRelayListeners(context.Context, string, []storage.RelayListener) ([]storage.RelayListener, error)
	ControlSyncAndPrepare(context.Context, string, *storage.PKISecurityAcknowledgement, []PKIControlEnrollmentRequest, []storage.RelayListener) (storage.PKISecuritySnapshot, []PKIControlCredential, []storage.RelayListener, error)
}

type AgentSummary struct {
	ID                     string              `json:"id"`
	Name                   string              `json:"name"`
	AgentURL               string              `json:"agent_url"`
	Version                string              `json:"version"`
	Platform               string              `json:"platform"`
	RuntimePackageVersion  string              `json:"runtime_package_version"`
	RuntimePackagePlatform string              `json:"runtime_package_platform"`
	RuntimePackageArch     string              `json:"runtime_package_arch"`
	RuntimePackageSHA256   string              `json:"runtime_package_sha256"`
	DesiredPackageSHA256   string              `json:"desired_package_sha256"`
	PackageSyncStatus      string              `json:"package_sync_status"`
	DesiredVersion         string              `json:"desired_version"`
	VersionLockSupported   bool                `json:"version_lock_supported,omitempty"`
	Tags                   []string            `json:"tags"`
	OutboundProxyURL       string              `json:"outbound_proxy_url"`
	TrafficStatsInterval   string              `json:"traffic_stats_interval"`
	Mode                   string              `json:"mode"`
	DesiredRevision        int                 `json:"desired_revision"`
	CurrentRevision        int                 `json:"current_revision"`
	LastApplyRevision      int                 `json:"last_apply_revision"`
	LastApplyStatus        string              `json:"last_apply_status"`
	LastApplyMessage       string              `json:"last_apply_message"`
	LastSeenAt             string              `json:"last_seen_at"`
	Status                 string              `json:"status"`
	Error                  string              `json:"error"`
	IsLocal                bool                `json:"is_local"`
	LastSeenIP             string              `json:"last_seen_ip"`
	LastSeenIPv4           string              `json:"last_seen_ipv4"`
	LastSeenIPv6           string              `json:"last_seen_ipv6"`
	DdnsDomain             string              `json:"ddns_domain"`
	DdnsStatus             storage.DdnsStatus  `json:"ddns_status,omitempty"`
	DdnsConfig             *storage.DDNSConfig `json:"ddns_config,omitempty"`
	Capabilities           []string            `json:"capabilities"`

	DownloadRelayListenerID int `json:"download_relay_listener_id"`
	// ServicesCount counts the services the agent runs, by kind (web
	// entries, port entries); a cutover's previous entry counts on its node.
	ServicesCount            AgentServicesCount    `json:"services_count"`
	ConfigBlocked            string                `json:"config_blocked,omitempty"` // needs_upgrade: see agent_config_gate.go
	RegistrationControlToken string                `json:"-"`
	PKIRegistration          *PKIRegistrationReply `json:"-"`
}

// PKIRegistrationReply is returned only by the existing agent registration
// route. It contains public certificate/trust material and the existing
// per-agent control token, never an endpoint private key.
// AgentServicesCount is the per-kind service count of an agent summary. It
// replaces the rule-era http_rules_count/l4_rules_count.
type AgentServicesCount struct {
	Web  int `json:"web"`
	Port int `json:"port"`
}

type PKIRegistrationReply struct {
	AgentID          string                      `json:"agent_id"`
	AgentToken       string                      `json:"agent_token"`
	TunnelCredential storage.PKITunnelCredential `json:"tunnel_credential"`
	SecuritySnapshot storage.PKISecuritySnapshot `json:"security_snapshot"`
}

type HTTPRuleBackend = pluginsdk.HTTPBackend

type HTTPLoadBalancing struct {
	Strategy string `json:"strategy"`
}

type HTTPCustomHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type HTTPBasicAuthUser struct {
	Username     string `json:"username"`
	HasPassword  bool   `json:"has_password,omitempty"`
	PasswordHash string `json:"-"`
}

type HTTPBasicAuth struct {
	Enabled bool                `json:"enabled"`
	Realm   string              `json:"realm,omitempty"`
	Users   []HTTPBasicAuthUser `json:"users,omitempty"`
}

type HTTPResponseHeader struct {
	Name      string `json:"name"`
	Value     string `json:"value,omitempty"`
	Operation string `json:"operation,omitempty"`
}

type HTTPSecurityHeaders struct {
	HSTS                  bool   `json:"hsts,omitempty"`
	HSTSMaxAge            int    `json:"hsts_max_age,omitempty"`
	HSTSIncludeSubDomains bool   `json:"hsts_include_subdomains,omitempty"`
	HSTSPreload           bool   `json:"hsts_preload,omitempty"`
	XFrameOptions         string `json:"x_frame_options,omitempty"`
	ReferrerPolicy        string `json:"referrer_policy,omitempty"`
}

type HTTPCORSConfig struct {
	Enabled          bool     `json:"enabled"`
	AllowOrigins     []string `json:"allow_origins,omitempty"`
	AllowMethods     []string `json:"allow_methods,omitempty"`
	AllowHeaders     []string `json:"allow_headers,omitempty"`
	ExposeHeaders    []string `json:"expose_headers,omitempty"`
	AllowCredentials bool     `json:"allow_credentials,omitempty"`
	MaxAge           int      `json:"max_age,omitempty"`
}

type HTTPUpstreamTLS struct {
	InsecureSkipVerify bool   `json:"insecure_skip_verify,omitempty"`
	ServerName         string `json:"server_name,omitempty"`
}

type HTTPTimeouts struct {
	DialMs           int `json:"dial_ms,omitempty"`
	TLSHandshakeMs   int `json:"tls_handshake_ms,omitempty"`
	ResponseHeaderMs int `json:"response_header_ms,omitempty"`
}

type HTTPRule struct {
	ID                   int                  `json:"id"`
	AgentID              string               `json:"agent_id"`
	AgentName            string               `json:"agent_name,omitempty"`
	FrontendURL          string               `json:"frontend_url"`
	BackendURL           string               `json:"-"`
	Backends             []HTTPRuleBackend    `json:"backends"`
	LoadBalancing        HTTPLoadBalancing    `json:"load_balancing"`
	Enabled              bool                 `json:"enabled"`
	Tags                 []string             `json:"tags"`
	ProxyRedirect        bool                 `json:"proxy_redirect"`
	RillightAcceleration bool                 `json:"rillight_acceleration"`
	RelayChain           []int                `json:"-"`
	RelayLayers          [][]int              `json:"relay_layers"`
	RelayObfs            bool                 `json:"relay_obfs"`
	PassProxyHeaders     bool                 `json:"pass_proxy_headers"`
	UserAgent            string               `json:"user_agent"`
	CustomHeaders        []HTTPCustomHeader   `json:"custom_headers"`
	EgressProfileID      *int                 `json:"egress_profile_id,omitempty"`
	TrustedProxyRanges   []string             `json:"trusted_proxy_ranges,omitempty"`
	PolicyRef            *storage.PolicyRef   `json:"policy_ref,omitempty"`
	RedirectHTTPToHTTPS  bool                 `json:"redirect_http_to_https,omitempty"`
	RedirectHTTPStatus   int                  `json:"redirect_http_status,omitempty"`
	HTTP3Enabled         *bool                `json:"http3_enabled,omitempty"`
	BasicAuth            *HTTPBasicAuth       `json:"basic_auth,omitempty"`
	ResponseHeaders      []HTTPResponseHeader `json:"response_headers,omitempty"`
	SecurityHeaders      *HTTPSecurityHeaders `json:"security_headers,omitempty"`
	CORS                 *HTTPCORSConfig      `json:"cors,omitempty"`
	UpstreamTLS          *HTTPUpstreamTLS     `json:"upstream_tls,omitempty"`
	Timeouts             *HTTPTimeouts        `json:"timeouts,omitempty"`
	AccessLogEnabled     *bool                `json:"access_log_enabled,omitempty"`
	Revision             int                  `json:"revision"`
}

type HeartbeatRequest struct {
	Name                      string                                    `json:"name"`
	AgentID                   string                                    `json:"agent_id"`
	CurrentRevision           int64                                     `json:"current_revision"`
	LastApplyRevision         int64                                     `json:"last_apply_revision"`
	Version                   string                                    `json:"version"`
	Platform                  string                                    `json:"platform"`
	RuntimePackage            RuntimePackageInfo                        `json:"runtime_package"`
	AgentURL                  string                                    `json:"agent_url"`
	Tags                      []string                                  `json:"tags"`
	Capabilities              []string                                  `json:"capabilities"`
	Stats                     AgentStats                                `json:"stats"`
	LastSeenIP                string                                    `json:"last_seen_ip"`
	LastSeenIPv4              string                                    `json:"last_seen_ipv4"`
	LastSeenIPv6              string                                    `json:"last_seen_ipv6"`
	LastApplyStatus           string                                    `json:"last_apply_status"`
	LastApplyMessage          string                                    `json:"last_apply_message"`
	ManagedCertificateReports []ManagedCertificateHeartbeatReport       `json:"managed_certificate_reports"`
	PKISecurityAck            *storage.PKISecurityAcknowledgement       `json:"pki_security_ack,omitempty"`
	PKIEnrollmentRequests     []PKIControlEnrollmentRequest             `json:"pki_enrollment_requests,omitempty"`
	PluginStatuses            []storage.PluginRuntimeStatus             `json:"plugin_statuses,omitempty"`
	PluginLogs                []storage.PluginRuntimeLogReport          `json:"plugin_logs,omitempty"`
	PolicyEvents              []storage.PluginPolicyEventReport         `json:"policy_events,omitempty"`
	BusinessMetrics           *agentembedded.AgentBusinessMetricsReport `json:"business_metrics,omitempty"`
	HasAgentURL               bool                                      `json:"-"`
	HasTags                   bool                                      `json:"-"`
	HasCapabilities           bool                                      `json:"-"`
}

type HeartbeatReply struct {
	HealthAck            bool                               `json:"health_ack,omitempty"`
	AuthenticatedAgentID string                             `json:"-"`
	HasUpdate            bool                               `json:"has_update"`
	DesiredVersion       string                             `json:"desired_version"`
	DesiredRevision      int64                              `json:"desired_revision"`
	SnapshotDigest       string                             `json:"snapshot_digest,omitempty"`
	CurrentRevision      int64                              `json:"current_revision"`
	VersionPackage       string                             `json:"version_package,omitempty"`
	VersionPackageMeta   *storage.VersionPackage            `json:"version_package_meta,omitempty"`
	VersionSHA256        string                             `json:"version_sha256,omitempty"`
	Rules                []storage.HTTPRule                 `json:"rules"`
	L4Rules              []storage.L4Rule                   `json:"l4_rules"`
	PluginGenerations    []storage.PluginGeneration         `json:"plugin_generations"`
	PluginDependencies   []storage.PluginDependencyEdge     `json:"plugin_dependencies"`
	PluginPolicies       []storage.PluginPolicy             `json:"plugin_policies"`
	Datasets             []storage.DatasetSnapshot          `json:"datasets"`
	RelayListeners       []storage.RelayListener            `json:"relay_listeners"`
	DownloadRelay        *storage.RelayListener             `json:"download_relay,omitempty"`
	EgressProfiles       []storage.EgressProfile            `json:"egress_profiles"`
	Certificates         []storage.ManagedCertificateBundle `json:"certificates"`
	CertificatePolicies  []storage.ManagedCertificatePolicy `json:"certificate_policies"`
	PKISecurity          *storage.PKISecuritySnapshot       `json:"pki_security,omitempty"`
	PKICredentials       []PKIControlCredential             `json:"pki_credentials,omitempty"`
	PKIStatus            *PKIControlStatus                  `json:"pki_status,omitempty"`
	DDNSConfig           *storage.DDNSConfig                `json:"ddns_config,omitempty"`
	ConfigBlocked        string                             `json:"config_blocked,omitempty"` // withheld delivery forces HasUpdate=false
	OutboundProxyURL     string                             `json:"-"`
	TrafficStatsInterval string                             `json:"-"`
	TrafficStatsEnabled  *bool                              `json:"-"`
	TrafficBlocked       bool                               `json:"-"`
	TrafficBlockReason   string                             `json:"-"`
}

type PKIControlStatus struct {
	Status       string `json:"status"`
	Code         string `json:"code,omitempty"`
	RecoveryHint string `json:"recovery_hint,omitempty"`
}

type AgentRuntimeConfig struct {
	OutboundProxyURL     string `json:"outbound_proxy_url"`
	TrafficStatsInterval string `json:"traffic_stats_interval,omitempty"`
	TrafficStatsEnabled  *bool  `json:"traffic_stats_enabled,omitempty"`
	TrafficBlocked       bool   `json:"traffic_blocked,omitempty"`
	TrafficBlockReason   string `json:"traffic_block_reason,omitempty"`
}

type RuntimePackageInfo struct {
	Version  string `json:"version"`
	Platform string `json:"platform"`
	Arch     string `json:"arch"`
	SHA256   string `json:"sha256"`
	Staging  bool   `json:"staging,omitempty"`
}

type RegisterRequest struct {
	AgentID                string                              `json:"agent_id,omitempty"`
	Name                   string                              `json:"name"`
	AgentURL               string                              `json:"agent_url"`
	AgentToken             string                              `json:"agent_token"`
	Version                string                              `json:"version"`
	Platform               string                              `json:"platform"`
	Tags                   []string                            `json:"tags"`
	Capabilities           []string                            `json:"capabilities"`
	Mode                   string                              `json:"mode"`
	RegisterToken          string                              `json:"register_token"`
	PKIEnrollmentRequestID string                              `json:"pki_enrollment_request_id,omitempty"`
	TunnelCSRPEM           string                              `json:"tunnel_csr_pem,omitempty"`
	PKISecurityAck         *storage.PKISecurityAcknowledgement `json:"pki_security_ack,omitempty"`
	HasCapabilities        bool                                `json:"-"`
	// RegisterTokenAuthorized is set only by the HTTP boundary after it has
	// validated the configured static registration token. It preserves the
	// legacy registration path when canonical tunnel PKI exists without
	// weakening CSR enrollment, which continues to use a one-time PKI token.
	RegisterTokenAuthorized bool `json:"-"`
}

// PKIControlEnrollmentRequest is carried by the existing authenticated
// heartbeat flow for tunnel-client renewal and listener CSR enrollment.
type PKIControlEnrollmentRequest struct {
	RequestID    string   `json:"request_id"`
	Kind         string   `json:"kind"`
	ListenerID   string   `json:"listener_id,omitempty"`
	Purpose      string   `json:"purpose"`
	CSRPEM       string   `json:"csr_pem"`
	DNSNames     []string `json:"dns_names,omitempty"`
	IPAddresses  []string `json:"ip_addresses,omitempty"`
	controlToken string
}

type PKIControlCredential struct {
	RequestID  string                      `json:"request_id"`
	Credential storage.PKITunnelCredential `json:"credential,omitempty"`
	Error      string                      `json:"error,omitempty"`
}

type UpdateAgentRequest struct {
	Name                   *string             `json:"name,omitempty"`
	AgentURL               *string             `json:"agent_url,omitempty"`
	AgentToken             *string             `json:"agent_token,omitempty"`
	Version                *string             `json:"version,omitempty"`
	DesiredVersion         *string             `json:"desired_version,omitempty"`
	ExpectedDesiredVersion *string             `json:"expected_desired_version,omitempty"`
	Tags                   *[]string           `json:"tags,omitempty"`
	Capabilities           *[]string           `json:"capabilities,omitempty"`
	OutboundProxyURL       *string             `json:"outbound_proxy_url,omitempty"`
	TrafficStatsInterval   *string             `json:"traffic_stats_interval,omitempty"`
	DdnsConfig             *storage.DDNSConfig `json:"ddns_config,omitempty"`

	DownloadRelayListenerID *int `json:"download_relay_listener_id,omitempty"`
}

type AgentStats map[string]any

type ApplyAgentResult struct {
	Message         string `json:"message"`
	DesiredRevision int64  `json:"desired_revision,omitempty"`
	Pending         bool   `json:"pending,omitempty"`
}

type agentService struct {
	cfg                        config.Config
	store                      agentStore
	trafficService             heartbeatTrafficService
	settingsMutation           *revision.Executor
	revisionActions            agentRevisionActionStore
	revisionAPI                *RevisionAPI
	pki                        AgentPKIController
	pkiAgentRevoker            func(context.Context, *storage.GormStore, string) (func(), error)
	now                        func() time.Time
	localMonitorRefreshTrigger func(context.Context) error
	ddnsReconciler             DDNSReconciler
	alertEmitter               AlertEmitter
	bundledCacheMu             sync.Mutex
	bundledCache               map[string]bundledPackageCacheEntry
	managedCertificateUpdateMu sync.Mutex
	monitorMu                  sync.Mutex
	monitorSubscribers         map[chan AgentMonitorUpdate]struct{}

	// Read model: List serves a cached snapshot (stores that report a
	// fingerprint only); Register, Update, Delete, Apply and heartbeats that
	// change what the list shows invalidate it through bus. The TTL is
	// measured with snapshotClock, or with now (the clock agent status is
	// derived from) when it is nil.
	bus            *InvalidationBus
	snapshots      readSnapshotCache[agentSnapshot]
	snapshotTTL    time.Duration
	snapshotClock  func() time.Time
	snapshotBuilds atomic.Int64
}

func (s *agentService) readModelClock() time.Time {
	if s.snapshotClock != nil {
		return s.snapshotClock()
	}
	return s.now()
}

// agentSnapshot is one cached, read-only agent list.
type agentSnapshot struct {
	generation  uint64
	fingerprint string
	builtAt     time.Time
	agents      []AgentSummary
}

type heartbeatTrafficService interface {
	IngestHeartbeat(context.Context, string, AgentStats) error
	Summary(context.Context, string) (TrafficSummary, error)
	BlockState(context.Context, string) (bool, string, error)
}

// DDNSReconciler triggers master-side A/AAAA reconciliation after an agent
// heartbeat reports fresh IPs. It is implemented by the DDNS service (see
// service/ddns*.go) and injected via SetDDNSReconciler. The Heartbeat path
// invokes it fire-and-forget: the caller swallows any panic and ignores the
// outcome, so DNS resolution issues can never break the heartbeat main path.
// The method carries no Cloudflare credential — the implementer reads CF tokens
// from the master environment exclusively (R7).
type DDNSReconciler interface {
	ReconcileAfterHeartbeat(ctx context.Context, agentID string)
}

type bundledPackageCacheEntry struct {
	modTimeUnixNano int64
	size            int64
	pkg             storage.VersionPackage
}

func NewAgentService(cfg config.Config, store agentStore) *agentService {
	cfg.TrafficStatsEnabled = agentTrafficStatsEnabled(cfg)
	svc := &agentService{
		cfg:                cfg,
		store:              store,
		now:                time.Now,
		bundledCache:       make(map[string]bundledPackageCacheEntry),
		monitorSubscribers: make(map[chan AgentMonitorUpdate]struct{}),
		bus:                DefaultInvalidationBus(),
		snapshotTTL:        DefaultReadSnapshotTTL,
	}
	if mutationStore, ok := store.(revision.Store); ok {
		svc.settingsMutation = newMutationExecutor(
			cfg,
			mutationStore,
			revision.WithSnapshotBuilder(revision.SnapshotBuilderFunc(buildAgentSettingsSnapshot)),
		)
	}
	if actionStore, ok := store.(agentRevisionActionStore); ok {
		svc.revisionActions = actionStore
	}
	if repository, ok := store.(agentRevisionRepository); ok {
		revisionCoordinator, err := coordinator.New(repository, coordinator.OptionsFromConfig(cfg.RevisionCoordinator))
		if err == nil {
			svc.revisionAPI = newRevisionAPI(cfg, repository, revisionCoordinator)
		}
	}
	if trafficStore, ok := store.(trafficStore); ok {
		trafficCfg, err := NewTrafficServiceConfig(cfg.TrafficStatsEnabled, cfg.Timezone)
		if err == nil {
			svc.trafficService = NewTrafficService(trafficCfg, trafficStore)
		}
	}
	return svc
}

func (s *agentService) RevisionAPI() *RevisionAPI {
	if s == nil {
		return nil
	}
	return s.revisionAPI
}

func agentTrafficStatsEnabled(cfg config.Config) bool {
	if cfg.TrafficStatsEnabled {
		return true
	}
	return strings.TrimSpace(cfg.ListenAddr) == "" &&
		strings.TrimSpace(cfg.DataDir) == "" &&
		strings.TrimSpace(cfg.DatabaseDriver) == "" &&
		strings.TrimSpace(cfg.FrontendDistDir) == "" &&
		strings.TrimSpace(cfg.PublicAgentAssetsDir) == ""
}

func (s *agentService) SetTrafficService(trafficService heartbeatTrafficService) {
	s.trafficService = trafficService
}

func (s *agentService) SetPKIController(controller AgentPKIController) {
	s.pki = controller
}

func (s *agentService) SetPKIAgentRevoker(revoker func(context.Context, *storage.GormStore, string) (func(), error)) {
	s.pkiAgentRevoker = revoker
}

func (s *agentService) SetLocalApplyTrigger(trigger func(context.Context) error) {
	_ = trigger
}

func (s *agentService) SetLocalMonitorRefreshTrigger(trigger func(context.Context) error) {
	s.localMonitorRefreshTrigger = wrapLocalApplyTrigger(trigger)
}

// SetDDNSReconciler injects the master DDNS reconciler (T5). nil leaves the
// heartbeat path with a no-op trigger, which is the default until wired.
func (s *agentService) SetDDNSReconciler(reconciler DDNSReconciler) {
	s.ddnsReconciler = reconciler
}

func (s *agentService) SetAlertEmitter(emitter AlertEmitter) {
	s.alertEmitter = emitter
}

// triggerDDNSReconcile fires the master DDNS reconciler after a heartbeat,
// swallowing any panic so DNS issues never break the heartbeat main path.
func (s *agentService) triggerDDNSReconcile(ctx context.Context, agentID string) {
	if s.ddnsReconciler == nil {
		return
	}
	defer func() { _ = recover() }()
	s.ddnsReconciler.ReconcileAfterHeartbeat(ctx, agentID)
}

func (s *agentService) invalidate() {
	if s != nil {
		s.bus.Invalidate()
	}
}

// List returns every agent summary. Stores that report a read-model
// fingerprint (the SQL store) are served from a snapshot rebuilt under
// singleflight when invalidated, when the fingerprint changed or after
// DefaultReadSnapshotTTL; other stores are read on every call. The slice
// is the caller's own; its elements must be treated as read-only.
func (s *agentService) List(ctx context.Context) ([]AgentSummary, error) {
	generation := s.bus.Generation()
	fingerprint, cacheable, err := readModelFingerprint(ctx, s.store)
	if err != nil {
		return nil, err
	}
	if !cacheable {
		return s.listUncached(ctx)
	}
	if current := s.snapshots.load(); current != nil &&
		snapshotFresh(current.builtAt, current.generation, current.fingerprint, s.readModelClock(), s.snapshotTTL, generation, fingerprint) {
		return append([]AgentSummary(nil), current.agents...), nil
	}
	value, err, _ := s.snapshots.group.Do(snapshotKey(generation, fingerprint), func() (any, error) {
		if current := s.snapshots.load(); current != nil &&
			snapshotFresh(current.builtAt, current.generation, current.fingerprint, s.readModelClock(), s.snapshotTTL, generation, fingerprint) {
			return current, nil
		}
		builtAt := s.readModelClock()
		agents, err := s.listUncached(context.WithoutCancel(ctx))
		if err != nil {
			return nil, err
		}
		s.snapshotBuilds.Add(1)
		built := &agentSnapshot{generation: generation, fingerprint: fingerprint, builtAt: builtAt, agents: agents}
		s.snapshots.store(built, func(current, next *agentSnapshot) bool { return next.generation >= current.generation })
		return built, nil
	})
	if err != nil {
		return nil, err
	}
	return append([]AgentSummary(nil), value.(*agentSnapshot).agents...), nil
}

// listUncached reads the agent summaries. With a summary-input store the
// services are loaded and compiled once for every agent, the local one
// included.
func (s *agentService) listUncached(ctx context.Context) ([]AgentSummary, error) {
	rows, err := s.store.ListAgents(ctx)
	if err != nil {
		return nil, err
	}

	agents := make([]AgentSummary, 0, len(rows)+1)
	var inputs storage.AgentSummaryInputs
	loader, directSummary := s.store.(agentSummaryInputStore)
	if directSummary {
		inputs, err = loader.LoadAgentSummaryInputs(ctx, "")
		if err != nil {
			return nil, err
		}
	}
	if s.cfg.EnableLocalAgent {
		var summary AgentSummary
		if directSummary {
			summary, err = s.localSummaryFromRows(ctx, rows, inputs.WebServiceCounts[s.cfg.LocalAgentID], inputs.PortServiceCounts[s.cfg.LocalAgentID])
		} else {
			summary, err = s.localSummary(ctx)
		}
		if err != nil {
			return nil, err
		}
		agents = append(agents, summary)
	}

	for _, row := range rows {
		if row.IsLocal || (s.cfg.EnableLocalAgent && row.ID == s.cfg.LocalAgentID) {
			continue
		}
		if directSummary {
			agents = append(agents, s.agentSummaryFromInputs(row, inputs))
			continue
		}

		summary, err := s.summaryForRow(ctx, row)
		if err != nil {
			return nil, err
		}
		agents = append(agents, summary)
	}

	return agents, nil
}

func (s *agentService) Get(ctx context.Context, agentID string) (AgentSummary, error) {
	if s.cfg.EnableLocalAgent && agentID == s.cfg.LocalAgentID {
		return s.localSummary(ctx)
	}
	row, err := s.findAgentByID(ctx, agentID)
	if err != nil {
		return AgentSummary{}, err
	}
	return s.summaryForRow(ctx, row)
}

func (s *agentService) GetByToken(ctx context.Context, agentToken string) (AgentSummary, error) {
	token := strings.TrimSpace(agentToken)
	if token == "" {
		return AgentSummary{}, ErrAgentUnauthorized
	}
	row, err := s.findAgentByToken(ctx, token)
	if err != nil {
		if errors.Is(err, ErrAgentNotFound) {
			return AgentSummary{}, ErrAgentUnauthorized
		}
		return AgentSummary{}, err
	}
	return s.summaryForRow(ctx, row)
}

// AuthenticateRemoteAgentToken returns only the identity needed by control
// routes. Rebuilding the UI summary here would compile every service on
// every heartbeat, task and package request.
func (s *agentService) AuthenticateRemoteAgentToken(ctx context.Context, agentToken string) (AgentSummary, error) {
	token := strings.TrimSpace(agentToken)
	if token == "" {
		return AgentSummary{}, ErrAgentUnauthorized
	}
	identities, ok := s.store.(interface {
		AgentTokenCandidates(context.Context, string, string) ([]storage.AgentRow, error)
	})
	if !ok {
		return s.GetByToken(ctx, token)
	}
	verifiedID, _ := ctx.Value(remoteAgentIdentityKey{}).(string)
	rows, err := identities.AgentTokenCandidates(ctx, token, verifiedID)
	if err != nil {
		return AgentSummary{}, err
	}
	for i := range rows {
		if s.matchesRemoteAgent(&rows[i], token, verifiedID) {
			return AgentSummary{ID: rows[i].ID}, nil
		}
	}
	return AgentSummary{}, ErrAgentUnauthorized
}

func (s *agentService) Register(ctx context.Context, request RegisterRequest, headerAgentToken string) (AgentSummary, error) {
	defer s.invalidate()
	name := strings.TrimSpace(request.Name)
	if name == "" {
		return AgentSummary{}, agentRegistrationError("name is required")
	}
	agentURL := trimTrailingSlash(request.AgentURL)
	if agentURL != "" && !validateAgentURL(agentURL) {
		return AgentSummary{}, agentRegistrationError("agent_url must be a valid http/https URL")
	}

	agentToken := strings.TrimSpace(request.AgentToken)
	if agentToken == "" {
		agentToken = strings.TrimSpace(headerAgentToken)
	}
	if agentToken == "" && strings.TrimSpace(request.TunnelCSRPEM) != "" {
		generatedToken, tokenErr := randomAgentControlToken()
		if tokenErr != nil {
			return AgentSummary{}, fmt.Errorf("generate agent control token: %w", tokenErr)
		}
		agentToken = generatedToken
	}
	if agentToken == "" {
		return AgentSummary{}, agentRegistrationError("agent_token is required")
	}

	rows, err := s.store.ListAgents(ctx)
	if err != nil {
		return AgentSummary{}, err
	}
	pkiSettingsPresent := false
	if source, ok := s.store.(interface {
		LoadPKICanonicalState(context.Context) (storage.PKICanonicalState, error)
	}); ok && strings.TrimSpace(request.TunnelCSRPEM) == "" {
		state, stateErr := source.LoadPKICanonicalState(ctx)
		if stateErr != nil {
			return AgentSummary{}, stateErr
		}
		pkiSettingsPresent = state.Settings != nil
	}
	var authenticatedRow *storage.AgentRow
	if pkiSettingsPresent && !request.RegisterTokenAuthorized {
		presentedToken := strings.TrimSpace(headerAgentToken)
		if presentedToken == "" {
			return AgentSummary{}, ErrAgentUnauthorized
		}
		for index := range rows {
			existing := &rows[index]
			if !existing.IsLocal && existing.ID != s.cfg.LocalAgentID && existing.AgentToken == presentedToken {
				authenticatedRow = existing
				break
			}
		}
		if authenticatedRow == nil || strings.TrimSpace(authenticatedRow.AgentToken) == "" {
			return AgentSummary{}, ErrAgentUnauthorized
		}
		if requestedID := strings.TrimSpace(request.AgentID); requestedID != "" && requestedID != authenticatedRow.ID {
			return AgentSummary{}, ErrAgentUnauthorized
		}
		if bodyToken := strings.TrimSpace(request.AgentToken); bodyToken != "" && bodyToken != authenticatedRow.AgentToken {
			return AgentSummary{}, ErrAgentUnauthorized
		}
		agentToken = authenticatedRow.AgentToken
	}

	hasCapabilities := request.HasCapabilities || len(request.Capabilities) > 0
	capabilities := []string{"http_rules"}
	if hasCapabilities {
		capabilities = request.Capabilities
	}

	row := storage.AgentRow{
		ID:               randomAgentID(),
		DesiredVersion:   "",
		TagsJSON:         marshalStringArray(normalizeAgentTags(request.Tags)),
		CapabilitiesJSON: marshalStringArray(normalizeCapabilities(capabilities)),
		Mode:             resolveRemoteAgentMode(agentURL),
		LastApplyStatus:  "success",
	}
	if authenticatedRow != nil {
		row = *authenticatedRow
	}
	reusedPullByName := false
	for _, existing := range rows {
		if authenticatedRow != nil {
			break
		}
		// The embedded local agent has no public credential. Never let the
		// registration endpoint reuse or convert its persisted settings row.
		if existing.IsLocal || existing.ID == s.cfg.LocalAgentID {
			continue
		}
		existingAgentURL := trimTrailingSlash(existing.AgentURL)
		if (strings.TrimSpace(request.AgentID) != "" && existing.ID == strings.TrimSpace(request.AgentID)) ||
			existing.AgentToken == agentToken ||
			(existingAgentURL != "" && existingAgentURL == agentURL) {
			row = existing
			break
		}
		if existingAgentURL == "" && existing.Name == name {
			row = existing
			reusedPullByName = true
			break
		}
	}

	row.Name = name
	row.AgentURL = agentURL
	row.AgentToken = agentToken
	row.Version = strings.TrimSpace(request.Version)
	row.Platform = strings.TrimSpace(request.Platform)
	row.TagsJSON = marshalStringArray(normalizeAgentTags(request.Tags))
	row.CapabilitiesJSON = marshalStringArray(normalizeCapabilities(capabilities))
	row.Mode = resolveRemoteAgentMode(agentURL)
	row.IsLocal = false
	if reusedPullByName {
		row.DesiredRevision = 0
		row.CurrentRevision = 0
		row.LastApplyRevision = 0
		row.LastApplyStatus = "success"
		row.LastApplyMessage = ""
		row.RuntimePackageVersion = ""
		row.RuntimePackagePlatform = ""
		row.RuntimePackageArch = ""
		row.RuntimePackageSHA256 = ""
		row.LastReportedStatsJSON = ""
		row.LastSeenAt = ""
		row.LastSeenIP = ""
	}

	if strings.TrimSpace(request.TunnelCSRPEM) != "" {
		if s.pki == nil {
			return AgentSummary{}, fmt.Errorf("%w: internal PKI service is unavailable", ErrPKIEnrollmentAuthorityUnavailable)
		}
		registration, err := s.pki.RegisterAgent(ctx, request, row)
		if err != nil {
			return AgentSummary{}, err
		}
		persisted, err := s.findAgentByID(ctx, registration.AgentID)
		if err != nil {
			return AgentSummary{}, err
		}
		summary, err := s.summaryForRow(ctx, persisted)
		if err != nil {
			return AgentSummary{}, err
		}
		summary.RegistrationControlToken = registration.AgentToken
		summary.PKIRegistration = &registration
		return summary, nil
	}

	if authenticatedRow != nil {
		if authenticatedStore, ok := s.store.(interface {
			SaveAuthenticatedAgentRegistration(context.Context, string, storage.AgentRow) error
		}); ok {
			if err := authenticatedStore.SaveAuthenticatedAgentRegistration(ctx, agentToken, row); err != nil {
				if errors.Is(err, storage.ErrAgentControlTokenChanged) {
					return AgentSummary{}, ErrAgentUnauthorized
				}
				return AgentSummary{}, err
			}
		} else if err := s.store.SaveAgent(ctx, row); err != nil {
			return AgentSummary{}, err
		}
	} else if err := s.store.SaveAgent(ctx, row); err != nil {
		return AgentSummary{}, err
	}

	return s.summaryForRow(ctx, row)
}

func (s *agentService) ListHTTPRules(ctx context.Context, agentID string) ([]HTTPRule, error) {
	if agentID == "" {
		agentID = s.cfg.LocalAgentID
	}
	if err := s.ensureAgentExists(ctx, agentID); err != nil {
		return nil, err
	}

	rows, err := s.store.ListHTTPRules(ctx, agentID)
	if err != nil {
		return nil, err
	}

	rules := make([]HTTPRule, 0, len(rows))
	for _, row := range rows {
		rules = append(rules, httpRuleFromRow(row))
	}

	return rules, nil
}

func (s *agentService) Update(ctx context.Context, agentID string, input UpdateAgentRequest) (AgentSummary, error) {
	defer s.invalidate()
	isLocal := s.cfg.EnableLocalAgent && agentID == s.cfg.LocalAgentID
	var row storage.AgentRow
	var err error
	if isLocal {
		if s.settingsMutation == nil {
			return AgentSummary{}, fmt.Errorf("%w: local agent cannot be modified", ErrInvalidArgument)
		}
		row, err = s.localSettingsRow(ctx)
	} else {
		row, err = s.findAgentByID(ctx, agentID)
	}
	if err != nil {
		return AgentSummary{}, err
	}

	before := row
	name := strings.TrimSpace(row.Name)
	if input.Name != nil {
		name = strings.TrimSpace(*input.Name)
	}
	if name == "" {
		return AgentSummary{}, fmt.Errorf("%w: name is required", ErrInvalidArgument)
	}

	agentURL := strings.TrimSpace(row.AgentURL)
	if input.AgentURL != nil {
		agentURL = trimTrailingSlash(*input.AgentURL)
	}
	if agentURL != "" && !validateAgentURL(agentURL) {
		return AgentSummary{}, fmt.Errorf("%w: agent_url must be a valid http/https URL", ErrInvalidArgument)
	}

	agentToken := ""
	if !isLocal {
		agentToken = strings.TrimSpace(row.AgentToken)
		if input.AgentToken != nil {
			agentToken = strings.TrimSpace(*input.AgentToken)
		}
		if agentToken == "" {
			return AgentSummary{}, fmt.Errorf("%w: agent_token is required", ErrInvalidArgument)
		}
	}

	row.Name = name
	row.AgentURL = agentURL
	row.AgentToken = agentToken
	if isLocal {
		row.Mode = "local"
		row.IsLocal = true
	} else {
		row.Mode = resolveRemoteAgentMode(agentURL)
	}
	if input.Version != nil {
		row.Version = strings.TrimSpace(*input.Version)
	}
	configChanged := false
	if input.DesiredVersion != nil {
		desiredVersion := strings.TrimSpace(*input.DesiredVersion)
		if err := validateAgentVersionChange(row, input); err != nil {
			return AgentSummary{}, err
		}
		if desiredVersion != strings.TrimSpace(row.DesiredVersion) {
			configChanged = true
		}
		row.DesiredVersion = desiredVersion
	}
	if input.Tags != nil {
		row.TagsJSON = marshalStringArray(normalizeAgentTags(*input.Tags))
	}
	if input.Capabilities != nil {
		previousCapabilities := canonicalCapabilities(parseStringArray(row.CapabilitiesJSON))
		nextCapabilities := canonicalCapabilities(*input.Capabilities)
		if isLocal {
			nextCapabilities = canonicalCapabilities(defaultLocalCapabilities)
		}
		if !slices.Equal(previousCapabilities, nextCapabilities) {
			configChanged = true
		}
		row.CapabilitiesJSON = marshalStringArray(nextCapabilities)
	}
	if input.DownloadRelayListenerID != nil {
		id := *input.DownloadRelayListenerID
		if id < 0 || (id != 0 && (isLocal || row.IsLocal)) {
			return AgentSummary{}, fmt.Errorf("%w: invalid download_relay_listener_id", ErrInvalidArgument)
		}
		if id > 0 {
			if err := s.validateDownloadRelay(ctx, row.ID, id); err != nil {
				return AgentSummary{}, err
			}
		}
		// Downloads must be routable before a new revision can be staged.
		// Like tags, this setting alone needs no runtime configuration apply.
		row.DownloadRelayListenerID = id
	}
	if input.OutboundProxyURL != nil {
		previousOutboundProxyURL := strings.TrimSpace(row.OutboundProxyURL)
		outboundProxyURL, err := normalizeOutboundProxyURLUpdate(*input.OutboundProxyURL, row.OutboundProxyURL)
		if err != nil {
			return AgentSummary{}, err
		}
		if outboundProxyURL != "" {
			if err := validateProxyURL(outboundProxyURL); err != nil {
				return AgentSummary{}, fmt.Errorf("%w: invalid outbound_proxy_url: %v", ErrInvalidArgument, err)
			}
		}
		row.OutboundProxyURL = outboundProxyURL
		if outboundProxyURL != previousOutboundProxyURL {
			configChanged = true
		}
	}
	if input.TrafficStatsInterval != nil {
		previousTrafficStatsInterval := normalizeStoredTrafficStatsInterval(row.TrafficStatsInterval)
		trafficStatsInterval, err := normalizeTrafficStatsInterval(*input.TrafficStatsInterval)
		if err != nil {
			return AgentSummary{}, err
		}
		row.TrafficStatsInterval = trafficStatsInterval
		if trafficStatsInterval != previousTrafficStatsInterval {
			configChanged = true
		}
	}
	// DDNS config is an optional, pointer-guarded update (nil = leave untouched,
	// matching Tags/Capabilities). Only a semantic change bumps the desired
	// revision; routing an unchanged DDNS value through the revision executor can
	// turn a metadata-only PATCH into a no-op rollback.
	if input.DdnsConfig != nil {
		nextDDNSConfigJSON, ddnsConfigChanged := updatedDDNSConfigJSON(row.DdnsConfigJSON, input.DdnsConfig)
		row.DdnsConfigJSON = nextDDNSConfigJSON
		if ddnsConfigChanged {
			configChanged = true
		}
	}
	if configChanged {
		if s.settingsMutation != nil {
			var replaySummary AgentSummary
			target := revisionTimeoutTarget(s.cfg, row.ID)
			validationTarget := revision.Target{
				AgentID:      row.ID,
				Capabilities: canonicalCapabilities(parseStringArray(row.CapabilitiesJSON)),
			}
			if isLocal {
				target.Local = true
				target.Platform = runtime.GOOS + "-" + runtime.GOARCH
				target.Capabilities = append([]string(nil), defaultLocalCapabilities...)
				validationTarget.Local = true
				validationTarget.Platform = target.Platform
				validationTarget.Capabilities = append([]string(nil), defaultLocalCapabilities...)
			}
			_, err := s.settingsMutation.Execute(ctx, revision.MutationRequest{
				Kind: "agent.settings.update",
				Request: map[string]any{
					"agent_id":                   row.ID,
					"capabilities":               validationTarget.Capabilities,
					"desired_version":            row.DesiredVersion,
					"outbound_proxy_url":         row.OutboundProxyURL,
					"traffic_stats_interval":     row.TrafficStatsInterval,
					"ddns_config":                row.DdnsConfigJSON,
					"download_relay_listener_id": row.DownloadRelayListenerID,
				},
				Targets:             []revision.Target{target},
				ResourceState:       agentSettingsCapabilityState,
				ReplayResourceField: "agent",
				ReplayResource:      func() any { return replaySummary },
				Mutate: func(mutateCtx context.Context, tx *storage.GormStore, revisions map[string]int64) error {
					row.DesiredRevision = int(revisions[row.ID])
					if err := saveAgentSettings(mutateCtx, tx, before, &row); err != nil {
						return err
					}
					snapshot, err := buildAgentSettingsSnapshot(mutateCtx, tx, validationTarget)
					if err != nil {
						return err
					}
					intentSnapshot, err := buildAgentSettingsIntentSnapshot(mutateCtx, tx, validationTarget)
					if err != nil {
						return err
					}
					if err := (FullSnapshotValidator{}).Validate(mutateCtx, revision.SnapshotValidation{
						Target: validationTarget, Snapshot: snapshot, IntentSnapshot: &intentSnapshot,
					}); err != nil {
						return err
					}
					replaySummary, err = s.summaryForRowWithStore(mutateCtx, tx, row)
					replaySummary = RedactAgentSummary(replaySummary)
					return err
				},
			})
			if err != nil {
				return AgentSummary{}, err
			}
			if isLocal {
				return s.localSummary(ctx)
			}
			return s.summaryForRow(ctx, row)
		}
		allocator, err := newConfigIdentityAllocatorFromStore(ctx, s.cfg, s.store)
		if err != nil {
			return AgentSummary{}, err
		}
		row.DesiredRevision = allocator.AllocateRevisionForAgent(row.ID, row.DesiredRevision)
	}

	if err := saveAgentSettings(ctx, s.store, before, &row); err != nil {
		return AgentSummary{}, err
	}
	if isLocal {
		return s.localSummary(ctx)
	}
	return s.summaryForRow(ctx, row)
}

func saveAgentSettings(ctx context.Context, store agentStore, before storage.AgentRow, row *storage.AgentRow) error {
	patcher, ok := store.(interface {
		PatchRemoteAgentSettings(context.Context, storage.AgentRow, storage.AgentRow) (storage.AgentRow, bool, error)
	})
	if !ok || row.IsLocal {
		return store.SaveAgent(ctx, *row)
	}
	saved, applied, err := patcher.PatchRemoteAgentSettings(ctx, before, *row)
	if err != nil {
		return err
	}
	if !applied {
		return fmt.Errorf("%w: node settings or running package changed, refresh before saving", ErrInvalidArgument)
	}
	*row = saved
	return nil
}

func updatedDDNSConfigJSON(current string, next *storage.DDNSConfig) (string, bool) {
	current = marshalDDNSConfigJSON(parseDDNSConfig(current))
	normalizedNext := marshalDDNSConfigJSON(next)
	return normalizedNext, normalizedNext != current
}

func normalizeOutboundProxyURLUpdate(raw string, fallback string) (string, error) {
	normalized, err := normalizeProxyURLUpdate(raw, fallback)
	if err != nil {
		return "", fmt.Errorf("%w: outbound_proxy_url password is redacted; re-enter the password before saving changes", ErrInvalidArgument)
	}
	return normalized, nil
}

func normalizeTrafficStatsInterval(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	dur, err := time.ParseDuration(trimmed)
	if err != nil || dur <= 0 {
		return "", fmt.Errorf("%w: traffic_stats_interval must be a positive duration", ErrInvalidArgument)
	}
	return dur.String(), nil
}

func normalizeStoredTrafficStatsInterval(raw string) string {
	normalized, err := normalizeTrafficStatsInterval(raw)
	if err != nil {
		return strings.TrimSpace(raw)
	}
	return normalized
}

func (s *agentService) Delete(ctx context.Context, agentID string) (AgentSummary, error) {
	defer s.invalidate()
	agentID = strings.TrimSpace(agentID)
	if agentID == "" {
		return AgentSummary{}, fmt.Errorf("%w: agent id is required", ErrInvalidArgument)
	}
	if s.cfg.EnableLocalAgent && agentID == s.cfg.LocalAgentID {
		return AgentSummary{}, fmt.Errorf("%w: local agent cannot be deleted", ErrInvalidArgument)
	}

	row, err := s.findAgentByID(ctx, agentID)
	if errors.Is(err, ErrAgentNotFound) {
		if _, ok := s.store.(interface {
			DeleteAgentWithAssociations(context.Context, string) ([]storage.ManagedCertificateRow, []storage.ManagedCertificateRow, error)
		}); ok {
			originalCertificates, nextCertificates, cleanupErr := s.deleteAgentWithAssociations(ctx, agentID)
			if cleanupErr != nil {
				if errors.Is(cleanupErr, storage.ErrPKIAgentIdentityNotRevoked) {
					return AgentSummary{}, fmt.Errorf("%w: revoke the agent PKI identity before deletion", ErrInvalidArgument)
				}
				if errors.Is(cleanupErr, storage.ErrAgentRelayListenerReferenced) {
					return AgentSummary{}, fmt.Errorf("%w: %v", ErrInvalidArgument, cleanupErr)
				}
				return AgentSummary{}, cleanupErr
			}
			cleanupManagedCertificateMaterialBestEffort(ctx, s.store, originalCertificates, nextCertificates)
			return AgentSummary{ID: agentID}, nil
		}
		if cleanupErr := s.store.DeleteAgent(ctx, agentID); cleanupErr != nil {
			return AgentSummary{}, cleanupErr
		}
		return AgentSummary{ID: agentID}, nil
	}
	if err != nil {
		return AgentSummary{}, err
	}
	if s.pkiAgentRevoker == nil {
		if guard, ok := s.store.(interface {
			RequireAgentPKIRevokedForDeletion(context.Context, string) error
		}); ok {
			if err := guard.RequireAgentPKIRevokedForDeletion(ctx, agentID); err != nil {
				if errors.Is(err, storage.ErrPKIAgentIdentityNotRevoked) {
					return AgentSummary{}, fmt.Errorf("%w: revoke the agent PKI identity before deletion", ErrInvalidArgument)
				}
				return AgentSummary{}, err
			}
		}
	}
	deleted, err := s.summaryForRow(ctx, row)
	if err != nil {
		return AgentSummary{}, err
	}

	listeners, err := s.store.ListRelayListeners(ctx, agentID)
	if err != nil {
		return AgentSummary{}, err
	}
	for _, listener := range listeners {
		if refs, err := s.findRelayListenerReferences(ctx, agentID, listener.ID); err != nil {
			return AgentSummary{}, err
		} else if len(refs) > 0 {
			listenerID := listener.ID
			return AgentSummary{}, newServiceReferenceError(refs, func(list string) string {
				return fmt.Sprintf("cannot delete agent %s: relay listener %d is used by %s", agentID, listenerID, list)
			})
		}
	}
	if _, ok := s.store.(interface {
		DeleteAgentWithAssociations(context.Context, string) ([]storage.ManagedCertificateRow, []storage.ManagedCertificateRow, error)
	}); ok {
		originalCertificates, nextCertificates, err := s.deleteAgentWithAssociations(ctx, agentID)
		if err != nil {
			if errors.Is(err, storage.ErrPKIAgentIdentityNotRevoked) {
				return AgentSummary{}, fmt.Errorf("%w: revoke the agent PKI identity before deletion", ErrInvalidArgument)
			}
			if errors.Is(err, storage.ErrAgentRelayListenerReferenced) {
				return AgentSummary{}, fmt.Errorf("%w: %v", ErrInvalidArgument, err)
			}
			return AgentSummary{}, err
		}
		cleanupManagedCertificateMaterialBestEffort(ctx, s.store, originalCertificates, nextCertificates)
		return deleted, nil
	}

	if services, ok := s.store.(agentDeletionServiceStore); ok {
		rows, err := services.ListServices(ctx)
		if err != nil {
			return AgentSummary{}, err
		}
		updated, deletedServices := storage.ServicesAfterAgentDeletion(rows, agentID, time.Now().UTC().Format(time.RFC3339))
		for _, service := range deletedServices {
			if err := services.DeleteService(ctx, service.ID); err != nil {
				return AgentSummary{}, err
			}
		}
		for _, service := range updated {
			if err := services.SaveService(ctx, service); err != nil {
				return AgentSummary{}, err
			}
		}
	}
	if err := s.store.SaveRelayListeners(ctx, agentID, nil); err != nil {
		return AgentSummary{}, err
	}

	certRows, err := s.store.ListManagedCertificates(ctx)
	if err != nil {
		return AgentSummary{}, err
	}
	originalCertRows := append([]storage.ManagedCertificateRow(nil), certRows...)
	nextCertRows := make([]storage.ManagedCertificateRow, 0, len(certRows))
	certsChanged := false
	for _, row := range certRows {
		cert := managedCertificateFromRow(row)
		if !containsString(cert.TargetAgentIDs, agentID) {
			nextCertRows = append(nextCertRows, row)
			continue
		}
		certsChanged = true
		cert.TargetAgentIDs = removeString(cert.TargetAgentIDs, agentID)
		delete(cert.AgentReports, agentID)
		if len(cert.TargetAgentIDs) == 0 {
			continue
		}
		nextCertRows = append(nextCertRows, managedCertificateToRow(cert))
	}
	if certsChanged {
		if err := s.store.SaveManagedCertificates(ctx, nextCertRows); err != nil {
			return AgentSummary{}, err
		}
		cleanupManagedCertificateMaterialBestEffort(ctx, s.store, originalCertRows, nextCertRows)
	}

	if err := s.store.DeleteAgent(ctx, agentID); err != nil {
		if errors.Is(err, storage.ErrPKIAgentIdentityNotRevoked) {
			return AgentSummary{}, fmt.Errorf("%w: revoke the agent PKI identity before deletion", ErrInvalidArgument)
		}
		return AgentSummary{}, err
	}
	observability.DefaultBusinessMetricsRegistry().RemoveAgent(agentID)
	return deleted, nil
}

func (s *agentService) deleteAgentWithAssociations(ctx context.Context, agentID string) ([]storage.ManagedCertificateRow, []storage.ManagedCertificateRow, error) {
	atomicStore, ok := s.store.(interface {
		DeleteAgentWithAssociations(context.Context, string) ([]storage.ManagedCertificateRow, []storage.ManagedCertificateRow, error)
	})
	if !ok {
		return nil, nil, fmt.Errorf("agent association cleanup is unavailable")
	}
	gormStore, ok := s.store.(*storage.GormStore)
	if !ok || s.pkiAgentRevoker == nil {
		return atomicStore.DeleteAgentWithAssociations(ctx, agentID)
	}
	var originalCertificates, nextCertificates []storage.ManagedCertificateRow
	var postCommit func()
	err := gormStore.WithRevisionMutation(ctx, func(tx *storage.GormStore) (storage.RevisionMutationDecision, error) {
		var err error
		postCommit, err = s.pkiAgentRevoker(ctx, tx, agentID)
		if err != nil {
			return storage.RevisionMutationDecision{}, err
		}
		originalCertificates, nextCertificates, err = tx.DeleteAgentWithAssociations(ctx, agentID)
		return storage.RevisionMutationDecision{}, err
	})
	if err != nil {
		return nil, nil, err
	}
	if postCommit != nil {
		postCommit()
	}
	return originalCertificates, nextCertificates, nil
}

func (s *agentService) Stats(ctx context.Context, agentID string) (AgentStats, error) {
	if s.cfg.EnableLocalAgent && agentID == s.cfg.LocalAgentID {
		runtimeState, err := s.store.LoadLocalRuntimeState(ctx)
		if err != nil {
			return nil, err
		}
		if runtimeState.Metadata != nil {
			if stats := parseAgentStats(runtimeState.Metadata["stats"]); len(stats) > 0 {
				if _, ok := stats["status"]; !ok {
					stats["status"] = "运行中"
				}
				return stats, nil
			}
		}
		return localFallbackStats(), nil
	}
	row, err := s.findAgentByID(ctx, agentID)
	if err != nil {
		return nil, err
	}
	if stats := parseAgentStats(row.LastReportedStatsJSON); len(stats) > 0 {
		return stats, nil
	}
	status := "离线"
	if s.agentStatus(row) == "online" {
		status = "运行中"
	}
	return AgentStats{
		"totalRequests": "0",
		"status":        status,
	}, nil
}

func localFallbackStats() AgentStats {
	return AgentStats{
		"activeConnections": "0",
		"totalRequests":     "0",
		"status":            "运行中",
	}
}

func (s *agentService) Apply(ctx context.Context, agentID string) (ApplyAgentResult, error) {
	defer s.invalidate()
	isLocal := s.cfg.EnableLocalAgent && agentID == s.cfg.LocalAgentID
	var row storage.AgentRow
	if !isLocal {
		var err error
		row, err = s.findAgentByID(ctx, agentID)
		if err != nil {
			return ApplyAgentResult{}, err
		}
	}
	if s.revisionActions != nil {
		pointer, found, err := s.revisionActions.GetAgentRevisionPointer(ctx, agentID)
		if err != nil {
			return ApplyAgentResult{}, err
		}
		if found {
			desired := pointer.DesiredRevision
			revisionRow, revisionFound, err := s.revisionActions.GetCoordinatorRevision(ctx, agentID, desired)
			if err != nil {
				return ApplyAgentResult{}, err
			}
			message := "current desired revision is already scheduled"
			if revisionFound && revisionRow.State == storage.AgentRevisionStateFailed {
				if _, err := s.revisionActions.RetryCoordinatorRevision(ctx, agentID, desired, s.now().UTC()); err != nil {
					return ApplyAgentResult{}, err
				}
				message = "retry scheduled for current desired revision"
			}
			return ApplyAgentResult{Message: message, DesiredRevision: desired, Pending: true}, nil
		}
	}

	var snapshot storage.Snapshot
	var err error
	if isLocal {
		snapshot, err = s.store.LoadLocalSnapshot(ctx, s.cfg.LocalAgentID)
	} else {
		snapshot, err = s.store.LoadAgentSnapshot(ctx, row.ID, storage.AgentSnapshotInput{
			DesiredVersion: row.DesiredVersion, DesiredRevision: row.DesiredRevision,
			CurrentRevision: row.CurrentRevision, Platform: row.Platform,
		})
	}
	if err != nil {
		return ApplyAgentResult{}, err
	}
	return ApplyAgentResult{
		Message:         "current desired revision is already scheduled",
		DesiredRevision: snapshot.Revision,
		Pending:         true,
	}, nil
}

func buildAgentSettingsSnapshot(ctx context.Context, tx *storage.GormStore, target revision.Target) (storage.Snapshot, error) {
	return buildAgentSettingsSnapshotMode(ctx, tx, target, false)
}

func buildAgentSettingsIntentSnapshot(ctx context.Context, tx *storage.GormStore, target revision.Target) (storage.Snapshot, error) {
	return buildAgentSettingsSnapshotMode(ctx, tx, target, true)
}

func buildAgentSettingsSnapshotMode(ctx context.Context, tx *storage.GormStore, target revision.Target, intent bool) (storage.Snapshot, error) {
	if target.Local {
		state, err := tx.LoadLocalAgentState(ctx)
		if err != nil {
			return storage.Snapshot{}, err
		}
		desiredVersion := state.DesiredVersion
		desiredRevision := state.DesiredRevision
		rows, err := tx.ListAgents(ctx)
		if err != nil {
			return storage.Snapshot{}, err
		}
		for _, row := range rows {
			if row.ID != target.AgentID {
				continue
			}
			desiredVersion = row.DesiredVersion
			if row.DesiredRevision > desiredRevision {
				desiredRevision = row.DesiredRevision
			}
			break
		}
		input := storage.AgentSnapshotInput{
			DesiredVersion: desiredVersion, DesiredRevision: desiredRevision,
			CurrentRevision: state.CurrentRevision, Platform: runtime.GOOS + "-" + runtime.GOARCH,
		}
		if intent {
			return tx.LoadAgentIntentSnapshot(ctx, target.AgentID, input)
		}
		return tx.LoadAgentSnapshot(ctx, target.AgentID, input)
	}
	rows, err := tx.ListAgents(ctx)
	if err != nil {
		return storage.Snapshot{}, err
	}
	for _, row := range rows {
		if row.ID != target.AgentID {
			continue
		}
		input := storage.AgentSnapshotInput{
			DesiredVersion: row.DesiredVersion, DesiredRevision: row.DesiredRevision,
			CurrentRevision: row.CurrentRevision, Platform: row.Platform,
		}
		if intent {
			return tx.LoadAgentIntentSnapshot(ctx, row.ID, input)
		}
		return tx.LoadAgentSnapshot(ctx, row.ID, input)
	}
	return storage.Snapshot{}, ErrAgentNotFound
}

func agentSettingsCapabilityState(ctx context.Context, tx *storage.GormStore, target revision.Target) (any, error) {
	if target.Local {
		return canonicalCapabilities(defaultLocalCapabilities), nil
	}
	rows, err := tx.ListAgents(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.ID == target.AgentID {
			return canonicalCapabilities(parseStringArray(row.CapabilitiesJSON)), nil
		}
	}
	return nil, ErrAgentNotFound
}

func (s *agentService) localSettingsRow(ctx context.Context) (storage.AgentRow, error) {
	rows, err := s.store.ListAgents(ctx)
	if err != nil {
		return storage.AgentRow{}, err
	}
	for _, row := range rows {
		if row.ID == s.cfg.LocalAgentID {
			return row, nil
		}
	}
	state, err := s.store.LoadLocalAgentState(ctx)
	if err != nil {
		return storage.AgentRow{}, err
	}
	return localAgentSettingsRow(s.cfg, state), nil
}

func localAgentSettingsRow(cfg config.Config, state storage.LocalAgentStateRow) storage.AgentRow {
	version, _ := plugins.NormalizeBuildVersion(cfg.AppVersion)
	if strings.TrimSpace(state.Version) != "" {
		version = state.Version
	}
	return storage.AgentRow{
		ID: cfg.LocalAgentID, Name: cfg.LocalAgentName,
		Version:        version,
		Platform:       currentRuntimePlatform(),
		DesiredVersion: state.DesiredVersion, DesiredRevision: state.DesiredRevision,
		CurrentRevision: state.CurrentRevision, LastApplyRevision: state.LastApplyRevision,
		LastApplyStatus: state.LastApplyStatus, LastApplyMessage: state.LastApplyMessage,
		Mode: "local", IsLocal: true, CapabilitiesJSON: marshalStringArray(defaultLocalCapabilities),
	}
}

// EnsureLocalAgentBuild persists the embedded Agent's concrete build identity
// so plugin compatibility checks observe production state after a restart.
func (s *agentService) EnsureLocalAgentBuild(ctx context.Context) error {
	store, ok := s.store.(interface {
		SetLocalAgentBuild(context.Context, string, bool) error
	})
	if !ok {
		return errors.New("local agent build persistence is unavailable")
	}
	if !s.cfg.EnableLocalAgent {
		return store.SetLocalAgentBuild(ctx, "", false)
	}
	version, err := plugins.NormalizeBuildVersion(s.cfg.AppVersion)
	if err != nil {
		return err
	}
	return store.SetLocalAgentBuild(ctx, version, true)
}

func (s *agentService) Heartbeat(ctx context.Context, request HeartbeatRequest, agentToken string) (HeartbeatReply, error) {
	if strings.TrimSpace(agentToken) == "" {
		return HeartbeatReply{}, ErrAgentUnauthorized
	}

	row, err := s.findAgentByToken(ctx, agentToken)
	if err != nil {
		return HeartbeatReply{}, err
	}

	previousRow := row
	row.Version = defaultString(request.Version, row.Version)
	row.Platform = defaultString(request.Platform, row.Platform)
	applyHeartbeatRuntimePackage(&row, previousRow, request)
	hasAgentURL := request.HasAgentURL || strings.TrimSpace(request.AgentURL) != ""
	if hasAgentURL {
		agentURL := trimTrailingSlash(request.AgentURL)
		if agentURL != "" && !validateAgentURL(agentURL) {
			return HeartbeatReply{}, fmt.Errorf("%w: agent_url must be a valid http/https URL", ErrInvalidArgument)
		}
		row.AgentURL = agentURL
		row.Mode = resolveRemoteAgentMode(agentURL)
	}
	hasTags := request.HasTags || len(request.Tags) > 0
	if hasTags {
		row.TagsJSON = marshalStringArray(normalizeAgentTags(request.Tags))
	}
	hasCapabilities := request.HasCapabilities || len(request.Capabilities) > 0
	if hasCapabilities {
		nextCapabilities := normalizeCapabilities(request.Capabilities)
		row.CapabilitiesJSON = marshalStringArray(nextCapabilities)
	}
	trafficStatsEnabled := s.cfg.TrafficStatsEnabled
	currentSeenAt := s.now().UTC().Format(time.RFC3339)
	if request.Stats != nil {
		persistedStats := monitorPersistentAgentStats(request.Stats)
		persistedStats = statsWithMonitorRates(persistedStats, parseAgentStats(previousRow.LastReportedStatsJSON), previousRow.LastSeenAt, currentSeenAt)
		if len(persistedStats) == 0 {
			row.LastReportedStatsJSON = ""
		} else {
			row.LastReportedStatsJSON = marshalAgentStats(persistedStats)
		}
		if trafficStatsEnabled && s.trafficService != nil {
			if err := s.trafficService.IngestHeartbeat(ctx, row.ID, request.Stats); err != nil && !errors.Is(err, storage.ErrQuotaExceeded) {
				return HeartbeatReply{}, err
			}
		}
	}
	if strings.TrimSpace(request.LastSeenIP) != "" {
		row.LastSeenIP = strings.TrimSpace(request.LastSeenIP)
	}
	// Agent-reported address families overwrite only when non-empty, mirroring the
	// storage layer: a family transiently absent this cycle keeps its last value.
	if v4 := strings.TrimSpace(request.LastSeenIPv4); v4 != "" {
		row.LastSeenIPv4 = v4
	}
	if v6 := strings.TrimSpace(request.LastSeenIPv6); v6 != "" {
		row.LastSeenIPv6 = v6
	}
	row.CurrentRevision = int(request.CurrentRevision)
	if request.LastApplyRevision > 0 {
		row.LastApplyRevision = int(request.LastApplyRevision)
	} else if row.LastApplyRevision <= 0 {
		row.LastApplyRevision = int(request.CurrentRevision)
	}
	row.LastApplyStatus = defaultString(request.LastApplyStatus, row.LastApplyStatus)
	row.LastApplyMessage = request.LastApplyMessage
	row.LastSeenAt = currentSeenAt

	if heartbeatStore, ok := s.store.(agentHeartbeatStore); ok {
		if err := heartbeatStore.SaveRemoteAgentHeartbeat(ctx, previousRow, row); err != nil {
			if errors.Is(err, storage.ErrAgentControlTokenChanged) {
				return HeartbeatReply{}, ErrAgentUnauthorized
			}
			return HeartbeatReply{}, err
		}
	} else {
		if err := s.store.SaveAgent(ctx, row); err != nil {
			return HeartbeatReply{}, err
		}
	}
	if agentHeartbeatChangesSummary(previousRow, row, s.agentStatus(previousRow)) {
		s.invalidate()
	}
	if reportStore, ok := s.store.(agentPluginRuntimeReportStore); ok {
		for _, status := range request.PluginStatuses {
			report := storage.PluginGenerationReport{
				OperationID: status.OperationID, AgentID: row.ID, InstanceID: status.InstanceID, PluginID: status.PluginID,
				Revision: status.Revision, GenerationID: status.GenerationID, PackageDigest: status.PackageDigest,
				ArtifactDigest: status.ArtifactDigest, State: status.State, Sequence: status.Sequence,
				ErrorCode: status.ErrorCode, SafeDetail: status.SafeDetail, Details: append(json.RawMessage(nil), status.Details...),
				Budget: append(json.RawMessage(nil), status.Budget...), ReportedAt: s.now().UTC(),
			}
			var err error
			complete := false
			if s.revisionAPI != nil && s.revisionAPI.pluginLifecycle != nil && s.revisionAPI.repository != nil {
				revisionRow, found, revisionErr := s.revisionAPI.repository.GetCoordinatorRevision(ctx, row.ID, report.Revision)
				if revisionErr != nil {
					return HeartbeatReply{}, revisionErr
				}
				complete = found && revisionRow.State == storage.AgentRevisionStateApplied
			}
			if complete {
				_, err = s.revisionAPI.pluginLifecycle.Reconcile(
					WithSystemMutationPrincipal(ctx, "system:agent-plugin-report:"+row.ID), report, row.ID,
				)
			} else {
				_, _, err = reportStore.RecordPluginAgentRuntimeReport(ctx, report)
			}
			if err != nil {
				if discardPluginHeartbeatTelemetryError(err) {
					continue
				}
				return HeartbeatReply{}, err
			}
		}
	}
	if logStore, ok := s.store.(interface {
		RecordPluginRuntimeLogReport(context.Context, string, storage.PluginRuntimeLogReport) (bool, error)
	}); ok {
		for _, report := range request.PluginLogs {
			if _, err := logStore.RecordPluginRuntimeLogReport(ctx, row.ID, report); err != nil {
				if discardPluginHeartbeatTelemetryError(err) {
					continue
				}
				return HeartbeatReply{}, err
			}
		}
	} else if len(request.PluginLogs) > 0 {
		return HeartbeatReply{}, errors.New("plugin runtime log ingestion is unavailable")
	}
	if len(request.PolicyEvents) > 0 {
		if policyEventStore, ok := s.store.(interface {
			RecordPluginPolicyEvents(context.Context, string, []storage.PluginPolicyEventReport) (int, error)
		}); ok {
			if _, err := policyEventStore.RecordPluginPolicyEvents(ctx, row.ID, request.PolicyEvents); err != nil {
				if !discardPluginHeartbeatTelemetryError(err) {
					return HeartbeatReply{}, err
				}
			}
		}
	}
	healthAck := false
	if request.BusinessMetrics != nil {
		observability.DefaultBusinessMetricsRegistry().UpdateAgent(row.ID, *request.BusinessMetrics)
		if storage.AgentCapabilitiesInclude(row.CapabilitiesJSON, storage.HealthCheckCapability) && s.agentConfigBlockedReason(row) == "" {
			healthAck = ingestServiceHealth(ctx, s.store, s.alertEmitter, row.ID, request.BusinessMetrics.Health, s.now().UTC())
		}
	}
	// Fire-and-forget: fresh reported IPs may warrant a master-side A/AAAA
	// refresh. This MUST NOT affect the heartbeat return — triggerDDNSReconcile
	// swallows panics and the reconciler handles its own errors (R-主链路阻塞).
	s.triggerDDNSReconcile(ctx, row.ID)
	if err := s.reconcileManagedCertificatesFromHeartbeat(ctx, row, request); err != nil {
		return HeartbeatReply{}, err
	}

	heartbeatSnapshot, err := s.loadCoherentHeartbeatSnapshot(ctx, row)
	if err != nil {
		return HeartbeatReply{}, err
	}
	snapshot := heartbeatSnapshot.Snapshot
	snapshotMetadata := heartbeatSnapshot.Metadata
	pkiDegraded := false
	wireRelayListeners := append([]storage.RelayListener(nil), snapshot.RelayListeners...)
	downloadRelay := heartbeatSnapshot.DownloadRelay
	if !storage.CapabilityListIncludes(request.Capabilities, downloadRelayCapability) {
		downloadRelay = nil
	}
	var wirePKISecurity *storage.PKISecuritySnapshot
	var pkiCredentials []PKIControlCredential
	var pkiStatus *PKIControlStatus
	if s.pki != nil {
		for index := range request.PKIEnrollmentRequests {
			request.PKIEnrollmentRequests[index].controlToken = agentToken
		}
		var pkiSnapshot storage.PKISecuritySnapshot
		var credentials []PKIControlCredential
		var controlErr error
		// Resolve the download listener's identity from the same PKI state.
		// Keep this live route out of the immutable listener set and its digest.
		if downloadRelay != nil {
			wireRelayListeners = append(wireRelayListeners, *downloadRelay)
		}
		pkiSnapshot, credentials, wireRelayListeners, controlErr = s.pki.ControlSyncAndPrepare(
			ctx, row.ID, request.PKISecurityAck, request.PKIEnrollmentRequests, wireRelayListeners,
		)
		if downloadRelay != nil {
			n := len(snapshot.RelayListeners)
			downloadRelay = nil
			if controlErr == nil && len(wireRelayListeners) == n+1 {
				downloadRelay = &wireRelayListeners[n]
				wireRelayListeners = wireRelayListeners[:n:n]
			}
		}
		if controlErr != nil {
			if isPKIControlClientError(controlErr) {
				return HeartbeatReply{}, controlErr
			}
			// A nil list tells the agent to keep its current listeners. An empty
			// slice is the removal signal and fences live pki_mtls sockets.
			pkiDegraded = true
			wireRelayListeners = nil
			wirePKISecurity = nil
		} else {
			if pkiSnapshot.PKIDomainID != "" {
				wirePKISecurity = &pkiSnapshot
			}
			pkiCredentials = credentials
			// Fresh heartbeat revisions are pulled from their immutable artifact.
			// Persist the canonical listener identities there as well as in the
			// heartbeat so generation preparation receives the same PKI bindings.
			snapshot.RelayListeners = slices.Clone(wireRelayListeners)
		}
		if pkiDegraded {
			pkiStatus = &PKIControlStatus{Status: "degraded", Code: "runtime_unavailable", RecoveryHint: "retry ordinary control sync; relay credentials remain disabled"}
		} else {
			pkiStatus = &PKIControlStatus{Status: "ready"}
		}
	}

	trafficBlocked, trafficBlockReason, err := s.heartbeatTrafficBlockState(
		ctx, row.ID, trafficStatsEnabled, snapshotMetadata.TrafficBlocked, snapshotMetadata.TrafficBlockReason,
	)
	if err != nil {
		return HeartbeatReply{}, err
	}
	if err := s.persistHeartbeatTrafficBlockState(ctx, &row, trafficBlocked, trafficBlockReason); err != nil {
		return HeartbeatReply{}, err
	}
	// VersionPackage is a live overlay outside the immutable revision. Bind
	// configuration to the durable snapshot when rematerialization drifted so
	// the overlay still ships instead of failing the entire heartbeat.
	versionPackage := snapshot.VersionPackage
	configBlocked := s.agentConfigBlockedReason(row)
	if !row.IsLocal && row.ID != s.cfg.LocalAgentID && snapshot.RequiresHealthChecks() && !storage.AgentCapabilitiesInclude(row.CapabilitiesJSON, storage.HealthCheckCapability) {
		configBlocked = storage.AgentConfigBlockedNeedsUpgrade
	}
	snapshotDigest := ""
	if configBlocked == "" {
		snapshotDigest, snapshot, err = s.ensureHeartbeatRevision(ctx, row.ID, snapshot)
		if err != nil {
			return HeartbeatReply{}, err
		}
	} else {
		// A gated agent keeps its last applied configuration: no revision is
		// issued and no listener set is pushed (nil keeps the current one).
		snapshot = withheldHeartbeatSnapshot(snapshot, snapshotMetadata)
		wireRelayListeners = nil
	}
	// A gated agent never receives a new revision or live configuration
	// (HasUpdate stays false). In the hot-restart deadlock only the version
	// package is deferred: the agent always pulls its desired revision after
	// handling a pending update, and the revision it already had persisted
	// before the gate (desired > current) clears the deadlock through the
	// revision pull API.
	deferVersionPackage := shouldDeferVersionPackageForHotRestartRecovery(request, previousRow, snapshot.Revision)
	// Report the actual target even when its delivery is deferred for a
	// recovery heartbeat. Use the same read as the package selection.
	row.DesiredVersion = snapshotMetadata.DesiredVersion
	row.DesiredRevision = snapshotMetadata.DesiredRevision
	s.broadcastMonitorUpdate(ctx, row, versionPackage)
	if deferVersionPackage {
		versionPackage = nil
	}
	snapshot.VersionPackage = versionPackage
	reply := HeartbeatReply{
		HealthAck:            healthAck,
		AuthenticatedAgentID: row.ID,
		ConfigBlocked:        configBlocked,
		HasUpdate: configBlocked == "" &&
			(request.CurrentRevision < snapshot.Revision || !strings.EqualFold(snapshotMetadata.LastApplyStatus, "success")),
		DesiredVersion:       snapshot.DesiredVersion,
		DesiredRevision:      snapshot.Revision,
		SnapshotDigest:       snapshotDigest,
		CurrentRevision:      int64(snapshotMetadata.CurrentRevision),
		Rules:                snapshot.Rules,
		L4Rules:              snapshot.L4Rules,
		PluginGenerations:    snapshot.PluginGenerations,
		PluginDependencies:   snapshot.PluginDependencies,
		PluginPolicies:       snapshot.PluginPolicies,
		Datasets:             snapshot.Datasets,
		RelayListeners:       wireRelayListeners,
		DownloadRelay:        readyDownloadRelay(downloadRelay),
		EgressProfiles:       snapshot.EgressProfiles,
		Certificates:         snapshot.Certificates,
		CertificatePolicies:  snapshot.CertificatePolicies,
		PKISecurity:          wirePKISecurity,
		PKICredentials:       pkiCredentials,
		PKIStatus:            pkiStatus,
		DDNSConfig:           snapshot.DDNSConfig,
		OutboundProxyURL:     snapshot.AgentConfig.OutboundProxyURL,
		TrafficStatsInterval: snapshot.AgentConfig.TrafficStatsInterval,
		TrafficStatsEnabled:  heartbeatBoolPtr(trafficStatsEnabled),
		TrafficBlocked:       trafficBlocked,
		TrafficBlockReason:   strings.TrimSpace(trafficBlockReason),
	}
	if snapshot.VersionPackage != nil {
		pkgCopy := *snapshot.VersionPackage
		reply.VersionPackage = pkgCopy.URL
		reply.VersionSHA256 = pkgCopy.SHA256
		reply.VersionPackageMeta = &pkgCopy
	}
	if !reply.HasUpdate {
		reply.Rules = nil
		reply.L4Rules = nil
		reply.EgressProfiles = nil
		reply.Certificates = nil
		reply.CertificatePolicies = nil
		reply.DDNSConfig = nil
	}
	return reply, nil
}

func (s *agentService) ensureHeartbeatRevision(ctx context.Context, agentID string, snapshot storage.Snapshot) (string, storage.Snapshot, error) {
	if snapshot.Revision <= 0 {
		return "", heartbeatRevisionSnapshot(snapshot), nil
	}
	// The bundled runtime package is a live heartbeat delivery overlay. It is
	// sent outside the immutable configuration snapshot and may change when the
	// control-plane image changes without allocating a configuration revision.
	// Exclude it from revision identity comparisons and heartbeat-issued
	// artifacts while continuing to return it in HeartbeatReply below.
	revisionSnapshot := heartbeatRevisionSnapshot(snapshot)
	payload, digest, err := revision.CanonicalSnapshotPayload(revisionSnapshot)
	if err != nil {
		return "", storage.Snapshot{}, err
	}
	foundRevision := false
	if s.revisionActions != nil {
		row, found, err := s.revisionActions.GetCoordinatorRevision(ctx, agentID, snapshot.Revision)
		if err != nil {
			return "", storage.Snapshot{}, err
		}
		if found {
			if durableStore, ok := s.store.(agentDurableRevisionSnapshotStore); ok {
				durable, durableFound, loadErr := durableStore.LoadCoordinatorRuntimeSnapshot(ctx, agentID, snapshot.Revision)
				if loadErr != nil {
					return "", storage.Snapshot{}, loadErr
				}
				if !durableFound {
					return "", storage.Snapshot{}, errors.New("heartbeat durable revision snapshot is missing")
				}
				boundDigest, boundSnapshot, drifted, bindErr := bindHeartbeatRevision(revisionSnapshot, durable.Snapshot, durable.Revision.SnapshotDigest)
				if bindErr != nil {
					return "", storage.Snapshot{}, bindErr
				}
				if drifted {
					// Keep the durable identity and body. A rematerialized live
					// snapshot must not fail-close the heartbeat channel that
					// delivers VersionPackage.
					return boundDigest, boundSnapshot, nil
				}
				if issuer, ok := s.store.(agentHeartbeatRevisionIssuer); ok {
					issued, issueErr := issuer.EnsureAgentHeartbeatRevision(
						ctx, agentID, durable.Snapshot, durable.Artifact.Payload,
						durable.Revision.SnapshotDigest, s.now().UTC(),
					)
					if issueErr != nil {
						return "", storage.Snapshot{}, issueErr
					}
					if issued.Revision != durable.Revision.Revision ||
						!strings.EqualFold(issued.SnapshotDigest, durable.Revision.SnapshotDigest) {
						return "", storage.Snapshot{}, errors.New("heartbeat revision issuer returned a conflicting durable identity")
					}
				}
				return boundDigest, boundSnapshot, nil
			}
			if !strings.EqualFold(strings.TrimSpace(row.SnapshotDigest), digest) {
				return "", storage.Snapshot{}, errors.New("heartbeat snapshot differs from its durable revision")
			}
			foundRevision = true
		}
	}
	issuer, ok := s.store.(agentHeartbeatRevisionIssuer)
	if !ok {
		if len(snapshot.PluginPolicies) > 0 || len(snapshot.PluginGenerations) > 0 || len(snapshot.PluginDependencies) > 0 || len(snapshot.Datasets) > 0 || !foundRevision {
			return "", storage.Snapshot{}, errors.New("heartbeat snapshot has no durable revision issuer")
		}
		return strings.ToLower(digest), revisionSnapshot, nil
	}
	issued, err := issuer.EnsureAgentHeartbeatRevision(ctx, agentID, revisionSnapshot, payload, digest, s.now().UTC())
	if err != nil {
		return "", storage.Snapshot{}, err
	}
	if issued.Revision != snapshot.Revision || !strings.EqualFold(issued.SnapshotDigest, digest) {
		return "", storage.Snapshot{}, errors.New("heartbeat revision issuer returned a conflicting identity")
	}
	return strings.ToLower(digest), revisionSnapshot, nil
}

func bindHeartbeatRevision(live, durable storage.Snapshot, durableDigest string) (string, storage.Snapshot, bool, error) {
	if strings.TrimSpace(durableDigest) == "" {
		return "", storage.Snapshot{}, false, errors.New("heartbeat durable revision has no snapshot digest")
	}
	// Older immutable artifacts may contain a PKI security projection.
	// Version packages are likewise delivered outside the immutable
	// configuration contract. Compare those live overlays out while
	// preserving and returning the original artifact digest used by its
	// lease and pull response.
	durable.PKISecurity = nil
	durable = heartbeatRevisionSnapshot(durable)
	live = heartbeatRevisionSnapshot(live)
	_, durableComparableDigest, err := revision.CanonicalSnapshotPayload(heartbeatComparableSnapshot(durable))
	if err != nil {
		return "", storage.Snapshot{}, false, err
	}
	_, liveComparableDigest, err := revision.CanonicalSnapshotPayload(heartbeatComparableSnapshot(live))
	if err != nil {
		return "", storage.Snapshot{}, false, err
	}
	if !strings.EqualFold(durableComparableDigest, liveComparableDigest) {
		return strings.ToLower(durableDigest), durable, true, nil
	}
	return strings.ToLower(durableDigest), live, false, nil
}

// shouldDeferVersionPackageForHotRestartRecovery breaks a deadlock on older
// Agents whose desired-snapshot.json points at a failed candidate revision:
// pre-pull package activation fails with "durable generation is not ready for
// hot restart" before PullRevision can run. Omitting VersionPackage for one
// heartbeat while a newer revision is queued lets the Agent pull and apply the
// clean revision, after which the next heartbeat delivers VersionPackage again.
func shouldDeferVersionPackageForHotRestartRecovery(request HeartbeatRequest, previous storage.AgentRow, desiredRevision int64) bool {
	if desiredRevision <= request.CurrentRevision {
		return false
	}
	return isHotRestartNotReadyMessage(request.LastApplyMessage) ||
		isHotRestartNotReadyMessage(previous.LastApplyMessage)
}

func isHotRestartNotReadyMessage(message string) bool {
	normalized := strings.ToLower(strings.TrimSpace(message))
	return strings.HasPrefix(normalized, "durable generation is not ready for hot restart")
}

func heartbeatRevisionSnapshot(snapshot storage.Snapshot) storage.Snapshot {
	snapshot.VersionPackage = nil
	return snapshot
}

func heartbeatComparableSnapshot(snapshot storage.Snapshot) storage.Snapshot {
	snapshot = heartbeatRevisionSnapshot(snapshot)
	// A durable v1 artifact and the live v2 snapshot compare by content, not
	// by wire schema.
	snapshot.LegacyRuleWire = false
	// Comparison must not erase the live identity subsequently returned to the
	// Agent or persisted as a fresh immutable heartbeat revision.
	snapshot.RelayListeners = slices.Clone(snapshot.RelayListeners)
	for index := range snapshot.RelayListeners {
		snapshot.RelayListeners[index].PKIIdentityID = ""
		snapshot.RelayListeners[index].PKIIdentityState = ""
		snapshot.RelayListeners[index].PKICertificateID = ""
	}
	return snapshot
}

func isPKIControlClientError(err error) bool {
	return errors.Is(err, ErrInvalidArgument) || errors.Is(err, ErrPKIEpochStale) ||
		errors.Is(err, errPKIEnrollmentClientRequest) || errors.Is(err, ErrPKIEnrollmentCSR) ||
		errors.Is(err, ErrPKIEnrollmentOwnerMismatch) || errors.Is(err, ErrPKIEnrollmentTokenRejected) ||
		errors.Is(err, ErrPKIEnrollmentPublicKeyReuse)
}

func (s *agentService) persistHeartbeatTrafficBlockState(ctx context.Context, row *storage.AgentRow, blocked bool, reason string) error {
	if row == nil {
		return nil
	}
	reason = strings.TrimSpace(reason)
	if row.TrafficBlocked == blocked && row.TrafficBlockReason == reason {
		if stateStore, ok := s.store.(agentTrafficStateStore); ok {
			return stateStore.SaveAgentTrafficState(ctx, row.ID, blocked, reason)
		}
		return nil
	}
	previousBlocked := row.TrafficBlocked
	previousReason := row.TrafficBlockReason
	row.TrafficBlocked = blocked
	row.TrafficBlockReason = reason
	if stateStore, ok := s.store.(agentTrafficStateStore); ok {
		if err := stateStore.SaveAgentTrafficState(ctx, row.ID, blocked, reason); err != nil {
			return err
		}
	} else {
		if err := s.store.SaveAgent(ctx, *row); err != nil {
			return err
		}
	}
	if previousBlocked != blocked || previousReason != reason {
		if err := s.recordTrafficEvent(ctx, row.ID, "traffic_block_state_changed", "traffic block state changed", map[string]any{
			"previous_blocked": previousBlocked,
			"previous_reason":  previousReason,
			"blocked":          blocked,
			"reason":           reason,
		}); err != nil {
			return err
		}
		if observer, ok := s.trafficService.(interface{ ObservesTrafficBlockAlerts() bool }); !ok || !observer.ObservesTrafficBlockAlerts() {
			emitTrafficBlockStateAlert(s.alertEmitter, s.now().UTC(), row.ID, previousBlocked, blocked, reason)
		}
	}
	return nil
}

func (s *agentService) recordTrafficEvent(ctx context.Context, agentID, eventType, message string, payload map[string]any) error {
	eventStore, ok := s.store.(trafficEventStore)
	if !ok {
		return nil
	}
	payloadJSON, _ := json.Marshal(payload)
	return eventStore.SaveTrafficEvent(ctx, storage.AgentTrafficEventRow{
		AgentID:   agentID,
		EventType: eventType,
		Message:   message,
		Payload:   string(payloadJSON),
		CreatedAt: s.now().UTC().Format(time.RFC3339),
	})
}

func (s *agentService) heartbeatTrafficBlockState(ctx context.Context, agentID string, enabled bool, fallbackBlocked bool, fallbackReason string) (bool, string, error) {
	if !enabled || s.trafficService == nil {
		return false, "", nil
	}
	blocked, reason, err := s.trafficService.BlockState(ctx, agentID)
	if err != nil {
		return fallbackBlocked, strings.TrimSpace(fallbackReason), nil
	}
	if !blocked {
		return false, "", nil
	}
	return true, reason, nil
}

func heartbeatBoolPtr(value bool) *bool {
	return &value
}

func (s *agentService) reconcileManagedCertificatesFromHeartbeat(ctx context.Context, row storage.AgentRow, request HeartbeatRequest) error {
	rules, err := s.store.ListHTTPRules(ctx, row.ID)
	if err != nil {
		return err
	}

	capabilities := parseStringArray(row.CapabilitiesJSON)
	now := s.now()
	var failureAlerts []AlertEvent
	update := func(rows []storage.ManagedCertificateRow) ([]storage.ManagedCertificateRow, bool, error) {
		failureAlerts = nil
		nextRows, reportedCertIDs, reportAlerts, changed := applyManagedCertificateHeartbeatReportsWithAlerts(rows, row.ID, request.ManagedCertificateReports, now)
		nextRows, reconcileAlerts, reconciled := reconcileLocalHTTP01CertificatesForAgentWithAlerts(nextRows, row.ID, capabilities, rules, row.LastApplyRevision, row.LastApplyStatus, row.LastApplyMessage, reportedCertIDs, now)
		failureAlerts = append(reportAlerts, reconcileAlerts...)
		return nextRows, changed || reconciled, nil
	}
	if atomicStore, ok := s.store.(storage.ManagedCertificateUpdateStore); ok {
		if err := atomicStore.UpdateManagedCertificates(ctx, update); err != nil {
			return err
		}
	} else {
		if err := func() error {
			s.managedCertificateUpdateMu.Lock()
			defer s.managedCertificateUpdateMu.Unlock()
			rows, err := s.store.ListManagedCertificates(ctx)
			if err != nil {
				return err
			}
			nextRows, changed, err := update(rows)
			if err != nil {
				return err
			}
			if !changed {
				return nil
			}
			return s.store.SaveManagedCertificates(ctx, nextRows)
		}(); err != nil {
			return err
		}
	}
	emitter := s.alertEmitter
	if emitter == nil {
		emitter = effectiveDefaultCertificateAlertEmitter()
	}
	if emitter != nil {
		for _, event := range failureAlerts {
			emitter.Emit(event)
		}
	}
	fullStore, ok := s.store.(storage.Store)
	if !ok {
		return nil
	}
	if _, ok := s.store.(storage.ManagedCertificateGenerationStore); !ok {
		return nil
	}
	_, err = NewCertificateService(s.cfg, fullStore).reconcileManagedCertificateGenerationPromotions(ctx)
	return err
}

func (s *agentService) loadCoherentHeartbeatSnapshot(ctx context.Context, row storage.AgentRow) (storage.AgentHeartbeatSnapshot, error) {
	if coherentStore, ok := s.store.(agentCoherentHeartbeatSnapshotStore); ok {
		result, err := coherentStore.LoadAgentHeartbeatSnapshot(ctx, row.ID, func(ctx context.Context, tx *storage.GormStore, agentID string, snapshot storage.Snapshot) (storage.Snapshot, error) {
			certificateCtx := WithSystemMutationPrincipal(ctx, "system:agent-heartbeat-certificates:"+agentID)
			return overlayPendingManagedCertificateGenerationsForConfig(certificateCtx, s.cfg, tx, agentID, snapshot)
		})
		if err != nil {
			return storage.AgentHeartbeatSnapshot{}, err
		}
		result.Snapshot.PKISecurity = nil
		result.Snapshot.VersionPackage = s.resolveDesiredPackage(result.Snapshot.VersionPackage, result.Metadata.Platform, result.Metadata.DesiredVersion)
		return result, nil
	}
	snapshot, err := s.store.LoadAgentSnapshot(ctx, row.ID, storage.AgentSnapshotInput{
		DesiredVersion:  row.DesiredVersion,
		DesiredRevision: row.DesiredRevision,
		CurrentRevision: row.CurrentRevision,
		Platform:        row.Platform,
	})
	if err != nil {
		return storage.AgentHeartbeatSnapshot{}, err
	}
	certificateCtx := WithSystemMutationPrincipal(ctx, "system:agent-heartbeat-certificates:"+row.ID)
	snapshot, err = overlayPendingManagedCertificateGenerationsForConfig(certificateCtx, s.cfg, s.store, row.ID, snapshot)
	if err != nil {
		return storage.AgentHeartbeatSnapshot{}, err
	}
	snapshot.PKISecurity = nil
	snapshot.VersionPackage = s.resolveDesiredPackage(snapshot.VersionPackage, row.Platform, row.DesiredVersion)
	return storage.AgentHeartbeatSnapshot{
		Snapshot: snapshot,
		Metadata: storage.AgentSnapshotMetadata{
			Platform: strings.TrimSpace(row.Platform), DesiredVersion: strings.TrimSpace(row.DesiredVersion),
			DesiredRevision: row.DesiredRevision, CurrentRevision: row.CurrentRevision,
			LastApplyStatus:  strings.TrimSpace(row.LastApplyStatus),
			OutboundProxyURL: strings.TrimSpace(row.OutboundProxyURL), TrafficInterval: strings.TrimSpace(row.TrafficStatsInterval),
			TrafficBlocked: row.TrafficBlocked, TrafficBlockReason: strings.TrimSpace(row.TrafficBlockReason),
		},
	}, nil
}

func (s *agentService) loadHeartbeatSnapshot(ctx context.Context, row storage.AgentRow) (storage.Snapshot, error) {
	result, err := s.loadCoherentHeartbeatSnapshot(ctx, row)
	return result.Snapshot, err
}

func (s *agentService) ensureAgentExists(ctx context.Context, agentID string) error {
	if s.cfg.EnableLocalAgent && agentID == s.cfg.LocalAgentID {
		return nil
	}

	if getter, ok := s.store.(agentRowGetter); ok {
		_, found, err := getter.GetAgent(ctx, agentID)
		if err != nil {
			return err
		}
		if !found {
			return ErrAgentNotFound
		}
		return nil
	}
	rows, err := s.store.ListAgents(ctx)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.ID == agentID {
			return nil
		}
	}
	return ErrAgentNotFound
}

// agentRowGetter is the single-row agent lookup of the SQL store.
type agentRowGetter interface {
	GetAgent(context.Context, string) (storage.AgentRow, bool, error)
}

func (s *agentService) findAgentByToken(ctx context.Context, agentToken string) (storage.AgentRow, error) {
	tlsAgentID, _ := ctx.Value(remoteAgentIdentityKey{}).(string)
	if tlsAgentID != "" {
		// Only the already verified certificate can restrict this lookup.
		// Re-read the live token so a revoke takes effect on pooled connections.
		row, err := s.findAgentByID(ctx, tlsAgentID)
		if err != nil {
			return storage.AgentRow{}, err
		}
		if !s.matchesRemoteAgent(&row, agentToken, tlsAgentID) {
			return storage.AgentRow{}, ErrAgentNotFound
		}
		return row, nil
	}
	rows, err := s.store.ListAgents(ctx)
	if err != nil {
		return storage.AgentRow{}, err
	}
	for i := range rows {
		if s.matchesRemoteAgent(&rows[i], agentToken, tlsAgentID) {
			return rows[i], nil
		}
	}
	return storage.AgentRow{}, ErrAgentNotFound
}

// Local snapshots contain control-plane-owned secrets. Legacy rows can
// identify the embedded agent by any of these three markers.
func (s *agentService) matchesRemoteAgent(row *storage.AgentRow, token, verifiedID string) bool {
	return token != "" && row.AgentToken == token && row.ID != "" && (verifiedID == "" || verifiedID == row.ID) &&
		!row.IsLocal && row.ID != s.cfg.LocalAgentID && !strings.EqualFold(strings.TrimSpace(row.Mode), "local")
}

func (s *agentService) findAgentByID(ctx context.Context, agentID string) (storage.AgentRow, error) {
	if getter, ok := s.store.(agentRowGetter); ok {
		row, found, err := getter.GetAgent(ctx, agentID)
		if err != nil {
			return storage.AgentRow{}, err
		}
		if !found || row.ID != agentID {
			return storage.AgentRow{}, ErrAgentNotFound
		}
		return row, nil
	}
	rows, err := s.store.ListAgents(ctx)
	if err != nil {
		return storage.AgentRow{}, err
	}
	for _, row := range rows {
		if row.ID == agentID {
			return row, nil
		}
	}
	return storage.AgentRow{}, ErrAgentNotFound
}

func (s *agentService) localSummary(ctx context.Context) (AgentSummary, error) {
	if loader, ok := s.store.(agentSummaryInputStore); ok {
		// One services load and compile (the per-agent counts) instead of
		// one per runtime kind.
		inputs, err := loader.LoadAgentSummaryInputs(ctx, s.cfg.LocalAgentID)
		if err != nil {
			return AgentSummary{}, err
		}
		agentRows, err := s.localSettingsRows(ctx)
		if err != nil {
			return AgentSummary{}, err
		}
		return s.localSummaryFromRows(ctx, agentRows, inputs.WebServiceCounts[s.cfg.LocalAgentID], inputs.PortServiceCounts[s.cfg.LocalAgentID])
	}
	localRules, err := s.store.ListHTTPRules(ctx, s.cfg.LocalAgentID)
	if err != nil {
		return AgentSummary{}, err
	}
	localL4Rules, err := s.store.ListL4Rules(ctx, s.cfg.LocalAgentID)
	if err != nil {
		return AgentSummary{}, err
	}
	agentRows, err := s.store.ListAgents(ctx)
	if err != nil {
		return AgentSummary{}, err
	}
	return s.localSummaryFromRows(ctx, agentRows, len(localRules), len(localL4Rules))
}

// localSettingsRows returns the stored settings row of the local agent (a
// single-row lookup when the store supports it).
func (s *agentService) localSettingsRows(ctx context.Context) ([]storage.AgentRow, error) {
	if getter, ok := s.store.(agentRowGetter); ok {
		row, found, err := getter.GetAgent(ctx, s.cfg.LocalAgentID)
		if err != nil || !found {
			return nil, err
		}
		return []storage.AgentRow{row}, nil
	}
	return s.store.ListAgents(ctx)
}

// localSummaryFromRows projects the local agent from its state, its stored
// settings row (looked up in agentRows) and its service counts.
func (s *agentService) localSummaryFromRows(ctx context.Context, agentRows []storage.AgentRow, webCount, portCount int) (AgentSummary, error) {
	localState, err := s.store.LoadLocalAgentState(ctx)
	if err != nil {
		return AgentSummary{}, err
	}
	var settings storage.AgentRow
	for _, row := range agentRows {
		if row.ID == s.cfg.LocalAgentID {
			settings = row
			break
		}
	}
	desiredVersion := localState.DesiredVersion
	desiredRevision := localState.DesiredRevision
	if settings.ID != "" {
		desiredVersion = settings.DesiredVersion
		if settings.DesiredRevision > desiredRevision {
			desiredRevision = settings.DesiredRevision
		}
	}
	version := settings.Version
	if version == "" {
		version = localState.Version
	}
	ddnsConfig := parseDDNSConfig(settings.DdnsConfigJSON)
	ddnsDomain := ""
	if ddnsConfig != nil {
		ddnsDomain = strings.TrimSpace(ddnsConfig.Domain)
	}
	platform := strings.TrimSpace(settings.Platform)
	if platform == "" {
		platform = currentRuntimePlatform()
	}
	return AgentSummary{
		ID:                   s.cfg.LocalAgentID,
		Name:                 s.cfg.LocalAgentName,
		Version:              version,
		Platform:             platform,
		DesiredVersion:       desiredVersion,
		OutboundProxyURL:     strings.TrimSpace(settings.OutboundProxyURL),
		TrafficStatsInterval: strings.TrimSpace(settings.TrafficStatsInterval),
		Mode:                 "local",
		DesiredRevision:      desiredRevision,
		CurrentRevision:      localState.CurrentRevision,
		LastApplyRevision:    localState.LastApplyRevision,
		LastApplyStatus:      localState.LastApplyStatus,
		LastApplyMessage:     localState.LastApplyMessage,
		Status:               "online",
		IsLocal:              true,
		LastSeenIP:           settings.LastSeenIP,
		LastSeenIPv4:         settings.LastSeenIPv4,
		LastSeenIPv6:         settings.LastSeenIPv6,
		DdnsDomain:           ddnsDomain,
		DdnsStatus:           parseDdnsStatus(settings.DdnsStatusJSON),
		DdnsConfig:           ddnsConfig,
		Capabilities:         append([]string(nil), defaultLocalCapabilities...),
		ServicesCount:        AgentServicesCount{Web: webCount, Port: portCount},
	}, nil
}

func (s *agentService) summaryForRow(ctx context.Context, row storage.AgentRow) (AgentSummary, error) {
	return s.summaryForRowWithStore(ctx, s.store, row)
}

func (s *agentService) summaryForRowWithStore(ctx context.Context, store agentStore, row storage.AgentRow) (AgentSummary, error) {
	if loader, ok := store.(agentSummaryInputStore); ok {
		inputs, err := loader.LoadAgentSummaryInputs(ctx, row.ID)
		if err != nil {
			return AgentSummary{}, err
		}
		return s.agentSummaryFromInputs(row, inputs), nil
	}
	rules, err := store.ListHTTPRules(ctx, row.ID)
	if err != nil {
		return AgentSummary{}, err
	}
	l4Rules, err := store.ListL4Rules(ctx, row.ID)
	if err != nil {
		return AgentSummary{}, err
	}
	snapshot, err := store.LoadAgentSnapshot(ctx, row.ID, storage.AgentSnapshotInput{
		DesiredVersion:  row.DesiredVersion,
		DesiredRevision: row.DesiredRevision,
		CurrentRevision: row.CurrentRevision,
		Platform:        row.Platform,
	})
	if err != nil {
		return AgentSummary{}, err
	}
	return s.projectAgentSummary(row, snapshot.VersionPackage, snapshot.DDNSConfig, len(rules), len(l4Rules)), nil
}

func (s *agentService) agentSummaryFromInputs(row storage.AgentRow, inputs storage.AgentSummaryInputs) AgentSummary {
	return s.projectAgentSummary(row, inputs.VersionPackage(row.DesiredVersion, row.Platform),
		storage.DispatchDDNSConfig(row.DdnsConfigJSON), inputs.WebServiceCounts[row.ID], inputs.PortServiceCounts[row.ID])
}

func (s *agentService) projectAgentSummary(row storage.AgentRow, versionPackage *storage.VersionPackage, ddnsConfig *storage.DDNSConfig, httpCount, l4Count int) AgentSummary {
	versionPackage = s.resolveDesiredPackage(versionPackage, row.Platform, row.DesiredVersion)
	desiredPackageSHA256, packageSyncStatus := agentPackageTarget(row, versionPackage)
	// DDNS fields: domain is flattened for display; the full dispatched config is
	// also exposed so the edit form can seed and round-trip family state without
	// clobbering it; resolution status comes from the master-written runtime
	// column. None carries a Cloudflare credential — DDNSConfig holds only domain
	// + per-family {enabled,source,interface} (R7).
	ddnsDomain := ""
	if ddnsConfig != nil {
		ddnsDomain = strings.TrimSpace(ddnsConfig.Domain)
	}

	return AgentSummary{
		ID:                     row.ID,
		Name:                   row.Name,
		AgentURL:               row.AgentURL,
		Version:                row.Version,
		Platform:               row.Platform,
		RuntimePackageVersion:  row.RuntimePackageVersion,
		RuntimePackagePlatform: row.RuntimePackagePlatform,
		RuntimePackageArch:     row.RuntimePackageArch,
		RuntimePackageSHA256:   row.RuntimePackageSHA256,
		DesiredPackageSHA256:   desiredPackageSHA256,
		PackageSyncStatus:      packageSyncStatus,
		DesiredVersion:         row.DesiredVersion,
		VersionLockSupported:   true,
		Tags:                   parseStringArray(row.TagsJSON),
		OutboundProxyURL:       strings.TrimSpace(row.OutboundProxyURL),
		TrafficStatsInterval:   strings.TrimSpace(row.TrafficStatsInterval),
		Mode:                   defaultString(row.Mode, "pull"),
		DesiredRevision:        row.DesiredRevision,
		CurrentRevision:        row.CurrentRevision,
		LastApplyRevision:      row.LastApplyRevision,
		LastApplyStatus:        row.LastApplyStatus,
		LastApplyMessage:       row.LastApplyMessage,
		LastSeenAt:             row.LastSeenAt,
		Status:                 s.agentStatus(row),
		Error:                  "",
		IsLocal:                false,
		LastSeenIP:             row.LastSeenIP,
		LastSeenIPv4:           row.LastSeenIPv4,
		LastSeenIPv6:           row.LastSeenIPv6,
		DdnsDomain:             ddnsDomain,
		DdnsStatus:             parseDdnsStatus(row.DdnsStatusJSON),
		DdnsConfig:             ddnsConfig,
		Capabilities:           normalizeCapabilities(parseStringArray(row.CapabilitiesJSON)),
		ServicesCount:          AgentServicesCount{Web: httpCount, Port: l4Count},
		ConfigBlocked:          s.agentConfigBlockedReason(row),

		DownloadRelayListenerID: row.DownloadRelayListenerID,
	}
}

func RedactAgentSummary(agent AgentSummary) AgentSummary {
	agent.RegistrationControlToken = ""
	agent.PKIRegistration = nil
	parsed, err := url.Parse(agent.OutboundProxyURL)
	if err != nil || parsed.User == nil {
		return agent
	}
	password, ok := parsed.User.Password()
	if !ok || password == "" {
		return agent
	}
	parsed.User = url.UserPassword(parsed.User.Username(), "xxxxx")
	agent.OutboundProxyURL = parsed.String()
	return agent
}

// parseDdnsStatus decodes the master-written runtime DDNS status column for
// display. Empty/malformed values yield a zero status (omitted from JSON). The
// status never contains credentials — it is runtime resolution state only (R7).
func parseDdnsStatus(raw string) storage.DdnsStatus {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return storage.DdnsStatus{}
	}
	var status storage.DdnsStatus
	if err := json.Unmarshal([]byte(raw), &status); err != nil {
		return storage.DdnsStatus{}
	}
	return status
}

func applyHeartbeatRuntimePackage(row *storage.AgentRow, previous storage.AgentRow, request HeartbeatRequest) {
	incomingSHA := strings.TrimSpace(request.RuntimePackage.SHA256)
	storedSHA := strings.TrimSpace(previous.RuntimePackageSHA256)
	if request.RuntimePackage.Staging {
		row.Version = previous.Version
		row.RuntimePackageVersion = previous.RuntimePackageVersion
		row.RuntimePackagePlatform = previous.RuntimePackagePlatform
		row.RuntimePackageArch = previous.RuntimePackageArch
		row.RuntimePackageSHA256 = storedSHA
		return
	}
	row.RuntimePackageVersion = defaultString(request.RuntimePackage.Version, previous.RuntimePackageVersion)
	row.RuntimePackagePlatform = defaultString(request.RuntimePackage.Platform, previous.RuntimePackagePlatform)
	row.RuntimePackageArch = defaultString(request.RuntimePackage.Arch, previous.RuntimePackageArch)
	row.RuntimePackageSHA256 = defaultString(incomingSHA, storedSHA)
}

func (s *agentService) resolveDesiredPackage(pkg *storage.VersionPackage, platform, desiredVersion string) *storage.VersionPackage {
	desiredVersion = strings.TrimSpace(desiredVersion)
	if !supportsBundledAgentPackage(platform) || strings.HasPrefix(desiredVersion, "sha256:") {
		return nil
	}
	if pkg != nil && agentPackageDigestHex(pkg.SHA256) != "" && strings.TrimSpace(pkg.URL) != "" &&
		(strings.TrimSpace(pkg.Platform) == "" || strings.EqualFold(strings.TrimSpace(pkg.Platform), strings.TrimSpace(platform))) {
		copyValue := *pkg
		copyValue.SHA256 = strings.ToLower(strings.TrimSpace(pkg.SHA256))
		return &copyValue
	}
	// A missing platform or withdrawn policy cannot authorize a different
	// binary. Only unpinned agents follow the panel bundle.
	if desiredVersion != "" {
		return nil
	}
	return s.bundledAgentPackageInfo(platform)
}

func supportsBundledAgentPackage(platform string) bool {
	switch strings.ToLower(strings.TrimSpace(platform)) {
	case "linux-amd64", "linux-arm64", "windows-amd64", "windows-arm64":
		// Heartbeat delivery is the compatibility channel that serves bundled
		// agent packages for supported Linux and Windows platforms.
		return true
	default:
		return false
	}
}

func (s *agentService) bundledAgentPackageInfo(platform string) *storage.VersionPackage {
	return bundledAgentPackageInfoCached(s.cfg.PublicAgentAssetsDir, platform, &s.bundledCacheMu, s.bundledCache)
}

func bundledAgentPackageInfoCached(assetRoot string, platform string, mu *sync.Mutex, cache map[string]bundledPackageCacheEntry) *storage.VersionPackage {
	normalizedPlatform := strings.ToLower(strings.TrimSpace(platform))
	normalizedRoot := strings.TrimSpace(assetRoot)
	if normalizedPlatform == "" || normalizedRoot == "" {
		return nil
	}
	if !isSafeBundledAgentPlatform(normalizedPlatform) {
		return nil
	}
	filename := "nre-agent-" + normalizedPlatform
	if strings.HasPrefix(normalizedPlatform, "windows-") {
		filename += ".exe"
	}
	assetPath := filepath.Join(normalizedRoot, filename)
	info, err := os.Stat(assetPath)
	compressed := errors.Is(err, os.ErrNotExist)
	if compressed {
		assetPath += ".gz"
		info, err = os.Stat(assetPath)
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	cacheKey := filepath.Clean(assetPath)
	if mu != nil && cache != nil {
		mu.Lock()
		if entry, ok := cache[cacheKey]; ok && entry.size == info.Size() && entry.modTimeUnixNano == info.ModTime().UnixNano() {
			copyValue := entry.pkg
			mu.Unlock()
			return &copyValue
		}
		mu.Unlock()
	}

	shaValue, size, err := agentPackageDigest(assetPath, compressed)
	if err != nil || size == 0 {
		return nil
	}
	pkg := storage.VersionPackage{
		Platform: normalizedPlatform,
		URL:      "/panel-api/public/agent-assets/" + filename,
		SHA256:   shaValue,
		Filename: filename,
		Size:     size,
	}
	if mu != nil && cache != nil {
		mu.Lock()
		cache[cacheKey] = bundledPackageCacheEntry{
			modTimeUnixNano: info.ModTime().UnixNano(),
			size:            info.Size(),
			pkg:             pkg,
		}
		mu.Unlock()
	}
	return &pkg
}

func isSafeBundledAgentPlatform(platform string) bool {
	if platform == "." || platform == ".." || strings.Contains(platform, "..") {
		return false
	}
	for _, r := range platform {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '-' || r == '_' || r == '.':
		default:
			return false
		}
	}
	return true
}

// Heartbeats describe the executable, regardless of its on-disk encoding.
func agentPackageDigest(path string, compressed bool) (string, int64, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer file.Close()

	var body io.Reader = file
	if compressed {
		reader, err := gzip.NewReader(file)
		if err != nil {
			return "", 0, err
		}
		defer reader.Close()
		body = reader
	}
	hash := sha256.New()
	size, err := io.Copy(hash, body)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}

// agentDeletionServiceStore is the service persistence agent deletion uses
// when the store has no transactional DeleteAgentWithAssociations.
type agentDeletionServiceStore interface {
	ListServices(context.Context) ([]storage.Service, error)
	SaveService(context.Context, storage.Service) error
	DeleteService(context.Context, int) error
}

var _ agentDeletionServiceStore = (*storage.GormStore)(nil)

// findRelayListenerReferences lists the services on other agents whose relay
// path uses the listener; services entered on excludedAgentID go with it.
func (s *agentService) findRelayListenerReferences(ctx context.Context, excludedAgentID string, listenerID int) ([]ServiceReference, error) {
	services, ok, err := listServicesIfSupported(ctx, s.store)
	if err != nil {
		return nil, err
	}
	if ok {
		return servicesReferencingListener(services, listenerID, excludedAgentID), nil
	}
	agentIDs, err := s.allKnownAgentIDs(ctx)
	if err != nil {
		return nil, err
	}
	return ruleEntriesReferencingListener(ctx, s.store, agentIDs, listenerID, excludedAgentID)
}

func (s *agentService) allKnownAgentIDs(ctx context.Context) ([]string, error) {
	return allKnownAgentIDs(ctx, s.cfg, s.store)
}

func (s *agentService) agentStatus(row storage.AgentRow) string {
	now := s.now
	if now == nil {
		now = time.Now
	}
	// Keep the two-state agent API. An unknown timestamp cannot confirm
	// connectivity and does not establish an offline duration either.
	if agentHeartbeatStatus(row.LastSeenAt, now(), s.cfg.HeartbeatInterval) == "online" {
		return "online"
	}
	return "offline"
}

func agentHeartbeatStatus(lastSeenAt string, now time.Time, interval time.Duration) string {
	lastSeen, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(lastSeenAt))
	if err != nil || lastSeen.IsZero() || lastSeen.After(now) {
		return "unknown"
	}
	timeout := interval * 3
	if timeout <= 0 {
		timeout = 90 * time.Second
	}
	if now.Sub(lastSeen) <= timeout {
		return "online"
	}
	return "offline"
}

func defaultString(value string, fallback string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fallback
	}
	return trimmed
}

func discardPluginHeartbeatTelemetryError(err error) bool {
	return errors.Is(err, storage.ErrPluginGenerationStale) || errors.Is(err, storage.ErrPluginGenerationConflict)
}

func parseStringArray(raw string) []string {
	var values []string
	if err := json.Unmarshal([]byte(defaultString(raw, "[]")), &values); err != nil {
		return []string{}
	}
	if values == nil {
		return []string{}
	}
	return values
}

func parseIntArray(raw string) []int {
	var values []int
	if err := json.Unmarshal([]byte(defaultString(raw, "[]")), &values); err != nil {
		return []int{}
	}
	if values == nil {
		return []int{}
	}
	return values
}

func parseIntLayers(raw string) [][]int {
	var values [][]int
	if err := json.Unmarshal([]byte(defaultString(raw, "[]")), &values); err != nil {
		return [][]int{}
	}
	if values == nil {
		return [][]int{}
	}
	return values
}

func parseBackends(raw string) []HTTPRuleBackend {
	var values []HTTPRuleBackend
	if err := json.Unmarshal([]byte(defaultString(raw, "[]")), &values); err != nil {
		return []HTTPRuleBackend{}
	}
	normalized := make([]HTTPRuleBackend, 0, len(values))
	for _, value := range values {
		if (value.Kind == "" || value.Kind == pluginsdk.HTTPBackendKindURL) && value.PluginProvider == nil {
			value.URL = strings.TrimSpace(value.URL)
			if value.URL == "" {
				continue
			}
			value.Kind = ""
		}
		normalized = append(normalized, value)
	}
	if err := pluginsdk.ValidateHTTPBackends(normalized); err != nil {
		return []HTTPRuleBackend{}
	}
	return normalized
}

func parseLoadBalancing(raw string) HTTPLoadBalancing {
	value := struct {
		Strategy string `json:"strategy"`
	}{Strategy: "adaptive"}
	if err := json.Unmarshal([]byte(defaultString(raw, "{}")), &value); err != nil {
		return HTTPLoadBalancing{Strategy: "adaptive"}
	}
	switch strings.ToLower(strings.TrimSpace(value.Strategy)) {
	case "round_robin", "random", "adaptive":
		value.Strategy = strings.ToLower(strings.TrimSpace(value.Strategy))
	default:
		value.Strategy = "adaptive"
	}
	return HTTPLoadBalancing{Strategy: value.Strategy}
}

func parseCustomHeaders(raw string) []HTTPCustomHeader {
	type header struct {
		Name  string `json:"name"`
		Value string `json:"value"`
	}

	var values []header
	if err := json.Unmarshal([]byte(defaultString(raw, "[]")), &values); err != nil {
		return []HTTPCustomHeader{}
	}

	normalized := make([]HTTPCustomHeader, 0, len(values))
	for _, item := range values {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		normalized = append(normalized, HTTPCustomHeader{
			Name:  name,
			Value: item.Value,
		})
	}
	return normalized
}

func marshalStringArray(values []string) string {
	data, err := json.Marshal(values)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func normalizeAgentTags(values []string) []string {
	seen := map[string]struct{}{}
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		item := strings.TrimSpace(value)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		normalized = append(normalized, item)
	}
	return normalized
}

func normalizeCapabilities(values []string) []string {
	allowed := map[string]struct{}{
		"http_rules":                        {},
		"local_acme":                        {},
		"cert_install":                      {},
		managedCertificateReportsCapability: {},
		"l4":                                {},
		"relay_quic":                        {},
		"egress_profiles":                   {},
		"http3_ingress":                     {},
		packageManifestCapability:           {},
		storage.PluginGenerationCapability:  {},
		storage.ServiceSnapshotCapability:   {},
		storage.HealthCheckCapability:       {},
		downloadRelayCapability:             {},
		"scoped_diagnosis_v1":               {},
	}
	seen := map[string]struct{}{}
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		item := strings.TrimSpace(value)
		if _, ok := allowed[item]; !ok {
			continue
		}
		if _, ok := seen[item]; ok {
			continue
		}
		seen[item] = struct{}{}
		normalized = append(normalized, item)
	}
	return normalized
}

func canonicalCapabilities(values []string) []string {
	normalized := normalizeCapabilities(values)
	slices.Sort(normalized)
	return normalized
}

func parseAgentStats(raw string) AgentStats {
	var stats AgentStats
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &stats); err != nil {
		return nil
	}
	if len(stats) == 0 {
		return nil
	}
	return stats
}

func marshalAgentStats(stats AgentStats) string {
	data, err := json.Marshal(stats)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func monitorPersistentAgentStats(stats AgentStats) AgentStats {
	if _, ok := stats["traffic"]; !ok {
		return stats
	}
	persisted := make(AgentStats, len(stats)-1)
	for key, value := range stats {
		if key == "traffic" {
			continue
		}
		persisted[key] = value
	}
	if len(persisted) == 0 {
		return nil
	}
	return persisted
}

// agentHeartbeatChangesSummary reports whether a heartbeat changed what the
// agent list or the service states show: identity and package fields,
// revisions and apply result, addresses, or an offline agent coming back.
// A plain liveness heartbeat (last_seen_at, stats) does not invalidate the
// cached read models; its effect is bounded by their TTL.
func agentHeartbeatChangesSummary(previous, next storage.AgentRow, previousStatus string) bool {
	return previousStatus != "online" ||
		agentHeartbeatMetadataChanged(previous, next) ||
		previous.Version != next.Version ||
		previous.Platform != next.Platform ||
		previous.RuntimePackageVersion != next.RuntimePackageVersion ||
		previous.RuntimePackagePlatform != next.RuntimePackagePlatform ||
		previous.RuntimePackageArch != next.RuntimePackageArch ||
		previous.RuntimePackageSHA256 != next.RuntimePackageSHA256 ||
		previous.CurrentRevision != next.CurrentRevision ||
		previous.LastApplyRevision != next.LastApplyRevision ||
		previous.LastApplyStatus != next.LastApplyStatus ||
		previous.LastApplyMessage != next.LastApplyMessage ||
		previous.LastSeenIP != next.LastSeenIP ||
		previous.LastSeenIPv4 != next.LastSeenIPv4 ||
		previous.LastSeenIPv6 != next.LastSeenIPv6
}

func agentHeartbeatMetadataChanged(previous, next storage.AgentRow) bool {
	trim := func(value string) string {
		return strings.TrimSpace(value)
	}
	return trim(previous.AgentURL) != trim(next.AgentURL) ||
		trim(previous.TagsJSON) != trim(next.TagsJSON) ||
		trim(previous.CapabilitiesJSON) != trim(next.CapabilitiesJSON) ||
		trim(previous.Mode) != trim(next.Mode)
}

func trimTrailingSlash(value string) string {
	return strings.TrimRight(strings.TrimSpace(value), "/")
}

func validateAgentURL(value string) bool {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	return strings.TrimSpace(parsed.Host) != ""
}

func resolveRemoteAgentMode(agentURL string) string {
	if trimTrailingSlash(agentURL) != "" {
		return "master"
	}
	return "pull"
}

func randomAgentID() string {
	var buffer [16]byte
	if _, err := rand.Read(buffer[:]); err != nil {
		return "agent-" + time.Now().UTC().Format("20060102150405")
	}
	return hex.EncodeToString(buffer[:])
}

var agentControlTokenRandom io.Reader = rand.Reader

func randomAgentControlToken() (string, error) {
	var buffer [32]byte
	if _, err := io.ReadFull(agentControlTokenRandom, buffer[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer[:]), nil
}

// ---- agent list query (GET /agents paged mode, GET /agents/options) ----

// Agent list status values. They follow the panel's agent status: offline
// wins, then a failed apply, then a pending revision; upgrade marks agents
// that need an agent upgrade before they can receive configuration.
const (
	AgentListStatusOnline  = "online"
	AgentListStatusOffline = "offline"
	AgentListStatusFailed  = "failed"
	AgentListStatusPending = "pending"
	AgentListStatusUpgrade = "upgrade"
)

const (
	// MaxAgentOptionsPageSize caps /agents/options pages.
	MaxAgentOptionsPageSize = 200
	// DefaultAgentOptionsPageSize is the /agents/options page size when none
	// is given.
	DefaultAgentOptionsPageSize = 50
	// MaxAgentOptionIDs caps ids_only results (select all matching).
	MaxAgentOptionIDs = 10000
)

// AgentListQuery filters, sorts and pages agent summaries in memory (over
// the cached agent snapshot). Q searches id, name, agent URL, DDNS domain,
// reported addresses and tags ("#id=<id>" matches one ID exactly). Status
// is one of the AgentListStatus values. Connection, Sync and Upgrade can
// also be filtered independently, including the last sync result of an
// offline agent. OfflineFor is the minimum time since its last valid
// heartbeat, zero disables the filter. Mode and Tag match exactly; IDs
// keeps only the listed agents. Sort is a field (name, last_seen_at,
// services_count, web_services_count, port_services_count, status, id),
// "-" prefixed for descending; empty keeps the list order. TagFacet asks
// for the tag counts over every filter except Tag.
type AgentListQuery struct {
	Q          string
	Status     string
	Connection string
	Sync       string
	Upgrade    *bool
	OfflineFor time.Duration
	Mode       string
	Tag        string
	IDs        []string
	Sort       string
	Page       int
	PageSize   int
	TagFacet   bool
}

// AgentListPage is one filtered page. Total counts every match; Counts
// (all and each status) follow every filter except status.
type AgentListPage struct {
	Agents   []AgentSummary
	Total    int
	Page     int
	PageSize int
	Counts   map[string]int
	// Matched is every match in sort order (before paging).
	Matched []AgentSummary
	// Facets["tags"] counts the agents carrying each tag over every filter
	// except tag (only with AgentListQuery.TagFacet).
	Facets map[string]map[string]int
}

// AgentOption is the lightweight picker row of /agents/options.
type AgentOption struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Platform string   `json:"platform,omitempty"`
	Status   string   `json:"status"`
	Online   bool     `json:"online"`
	Mode     string   `json:"mode"`
	Tags     []string `json:"tags"`
	Host     string   `json:"host"`
	LastSeen string   `json:"last_seen"`
}

// AgentListStatus is the panel status of an agent (see the AgentListStatus
// constants; upgrade is reported through ConfigBlocked, not here).
func AgentListStatus(agent AgentSummary) string {
	if strings.EqualFold(strings.TrimSpace(agent.Status), "offline") {
		return AgentListStatusOffline
	}
	return agentApplyStatus(agent)
}

func agentApplyStatus(agent AgentSummary) string {
	desired := agent.DesiredRevision
	current := agent.CurrentRevision
	if current < 0 {
		current = 0
	}
	lastApply := agent.LastApplyRevision
	if lastApply < 0 {
		lastApply = current
	}
	failed := agentListApplyFailed(agent, current, lastApply)
	if desired > current {
		if failed && lastApply >= desired {
			return AgentListStatusFailed
		}
		return AgentListStatusPending
	}
	if failed {
		return AgentListStatusFailed
	}
	return AgentListStatusOnline
}

func agentMatchesSync(agent AgentSummary, sync string) bool {
	status := agentApplyStatus(agent)
	if sync == "synced" {
		// Without an actual version, "online" only confirms connectivity.
		return status == AgentListStatusOnline && agent.CurrentRevision > 0
	}
	return status == sync
}

func agentOfflineFor(agent AgentSummary, now time.Time, minimum time.Duration) bool {
	if !serviceAgentOffline(agent) {
		return false
	}
	last := agentLastSeenUnix(&agent)
	return !last.IsZero() && now.Sub(last) >= minimum
}

func agentListApplyFailed(agent AgentSummary, current, lastApply int) bool {
	status := agent.LastApplyStatus
	if status == "" || status == "success" {
		return false
	}
	return !agentReportOnlyFailure(agent.LastApplyMessage, current, lastApply)
}

// A failed receipt for an already running revision is not an apply failure.
// Joined errors may carry an independent runtime failure and must stay visible.
func agentReportOnlyFailure(message string, current, lastApply int) bool {
	message = strings.ToLower(strings.TrimSpace(message))
	return current > 0 && lastApply <= current && !strings.ContainsAny(message, "\r\n") &&
		(strings.HasPrefix(message, "revision request /api/agent-revisions/") || strings.HasPrefix(message, "post /api/agent-revisions/")) &&
		strings.Contains(message, "/report failed")
}

func agentMatchesListStatus(agent AgentSummary, status string) bool {
	if status == AgentListStatusUpgrade {
		return strings.TrimSpace(agent.ConfigBlocked) != ""
	}
	return AgentListStatus(agent) == status
}

// AgentHostLabel is the display address of an agent: the DDNS domain, the
// agent URL host or the last reported address.
func AgentHostLabel(agent AgentSummary) string {
	if domain := strings.TrimSpace(agent.DdnsDomain); domain != "" {
		return domain
	}
	if raw := strings.TrimSpace(agent.AgentURL); raw != "" {
		if parsed, err := url.Parse(raw); err == nil && parsed.Hostname() != "" {
			return parsed.Hostname()
		}
	}
	for _, value := range []string{agent.LastSeenIP, agent.LastSeenIPv4, agent.LastSeenIPv6} {
		if value = strings.TrimSpace(value); value != "" {
			return value
		}
	}
	return ""
}

// AgentOptionOf projects an agent summary into its picker row.
func AgentOptionOf(agent AgentSummary) AgentOption {
	tags := agent.Tags
	if tags == nil {
		tags = []string{}
	}
	return AgentOption{
		ID: agent.ID, Name: agent.Name, Platform: strings.TrimSpace(agent.Platform), Status: AgentListStatus(agent),
		Online: !strings.EqualFold(strings.TrimSpace(agent.Status), "offline"),
		Mode:   agent.Mode, Tags: tags, Host: AgentHostLabel(agent), LastSeen: agent.LastSeenAt,
	}
}

func agentMatchesListQuery(agent AgentSummary, q string) bool {
	if q == "" {
		return true
	}
	if strings.HasPrefix(q, "#id=") {
		return agent.ID == strings.TrimSpace(strings.TrimPrefix(q, "#id="))
	}
	needle := strings.ToLower(q)
	values := []string{agent.ID, agent.Name, agent.AgentURL, agent.DdnsDomain, agent.LastSeenIP, agent.LastSeenIPv4, agent.LastSeenIPv6}
	values = append(values, agent.Tags...)
	for _, value := range values {
		if value != "" && strings.Contains(strings.ToLower(value), needle) {
			return true
		}
	}
	return false
}

// FilterAgentList applies an AgentListQuery. Page <= 0 is page 1;
// PageSize <= 0 returns every match on one page.
func FilterAgentList(agents []AgentSummary, query AgentListQuery) AgentListPage {
	return filterAgentListAt(agents, query, time.Now())
}

func filterAgentListAt(agents []AgentSummary, query AgentListQuery, now time.Time) AgentListPage {
	q := strings.TrimSpace(query.Q)
	status := strings.ToLower(strings.TrimSpace(query.Status))
	mode := strings.TrimSpace(query.Mode)
	tag := strings.TrimSpace(query.Tag)
	var wanted map[string]struct{}
	if len(query.IDs) > 0 {
		wanted = make(map[string]struct{}, len(query.IDs))
		for _, id := range query.IDs {
			if id = strings.TrimSpace(id); id != "" {
				wanted[id] = struct{}{}
			}
		}
	}
	counts := map[string]int{
		"all":                  0,
		AgentListStatusOnline:  0,
		AgentListStatusOffline: 0,
		AgentListStatusFailed:  0,
		AgentListStatusPending: 0,
		AgentListStatusUpgrade: 0,
	}
	var tagFacet []AgentSummary
	matched := make([]AgentSummary, 0, len(agents))
	for _, agent := range agents {
		if wanted != nil {
			if _, ok := wanted[agent.ID]; !ok {
				continue
			}
		}
		if mode != "" && agent.Mode != mode {
			continue
		}
		if query.Connection != "" && !strings.EqualFold(strings.TrimSpace(agent.Status), query.Connection) {
			continue
		}
		if query.OfflineFor > 0 && !agentOfflineFor(agent, now, query.OfflineFor) {
			continue
		}
		if query.Upgrade != nil && *query.Upgrade != agentMatchesListStatus(agent, AgentListStatusUpgrade) {
			continue
		}
		if query.Sync != "" && !agentMatchesSync(agent, query.Sync) {
			continue
		}
		if !agentMatchesListQuery(agent, q) {
			continue
		}
		if query.TagFacet && (status == "" || agentMatchesListStatus(agent, status)) {
			tagFacet = append(tagFacet, agent)
		}
		if tag != "" && !containsString(agent.Tags, tag) {
			continue
		}
		counts["all"]++
		counts[AgentListStatus(agent)]++
		if strings.TrimSpace(agent.ConfigBlocked) != "" {
			counts[AgentListStatusUpgrade]++
		}
		if status != "" && !agentMatchesListStatus(agent, status) {
			continue
		}
		matched = append(matched, agent)
	}
	sortAgentList(matched, query.Sort)
	page, pageSize := query.Page, query.PageSize
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = len(matched)
		if pageSize == 0 {
			pageSize = 1
		}
	}
	start, end := len(matched), len(matched)
	if pageIndex := page - 1; pageIndex <= (len(matched)-1)/pageSize {
		start = pageIndex * pageSize
		end = start + pageSize
		if end > len(matched) {
			end = len(matched)
		}
	}
	result := AgentListPage{
		Agents: append([]AgentSummary{}, matched[start:end]...), Total: len(matched),
		Page: page, PageSize: pageSize, Counts: counts, Matched: matched,
	}
	if query.TagFacet {
		result.Facets = map[string]map[string]int{ServiceFacetTags: TagFacet(tagFacet, AgentTags)}
	}
	return result
}

func sortAgentList(agents []AgentSummary, order string) {
	order = strings.TrimSpace(order)
	if order == "" {
		return
	}
	desc := strings.HasPrefix(order, "-")
	key := strings.TrimPrefix(order, "-")
	byName := func(left, right *AgentSummary) int {
		if compared := strings.Compare(strings.ToLower(left.Name), strings.ToLower(right.Name)); compared != 0 {
			return compared
		}
		return strings.Compare(left.ID, right.ID)
	}
	total := func(agent *AgentSummary) int { return agent.ServicesCount.Web + agent.ServicesCount.Port }
	primary := func(left, right *AgentSummary) int { return 0 }
	switch key {
	case "name":
		primary = byName
	case "id":
		primary = func(left, right *AgentSummary) int { return strings.Compare(left.ID, right.ID) }
	case "status":
		primary = func(left, right *AgentSummary) int {
			return strings.Compare(AgentListStatus(*left), AgentListStatus(*right))
		}
	case "services_count":
		primary = func(left, right *AgentSummary) int { return total(left) - total(right) }
	case "web_services_count", "http_rules_count":
		primary = func(left, right *AgentSummary) int { return left.ServicesCount.Web - right.ServicesCount.Web }
	case "port_services_count", "l4_rules_count":
		primary = func(left, right *AgentSummary) int { return left.ServicesCount.Port - right.ServicesCount.Port }
	case "last_seen_at":
		primary = func(left, right *AgentSummary) int {
			return agentLastSeenUnix(left).Compare(agentLastSeenUnix(right))
		}
	default:
		return
	}
	slices.SortStableFunc(agents, func(left, right AgentSummary) int {
		compared := primary(&left, &right)
		if desc {
			compared = -compared
		}
		if compared != 0 {
			return compared
		}
		// Ties stay ascending by name, then ID, in both directions.
		return byName(&left, &right)
	})
}

func agentLastSeenUnix(agent *AgentSummary) time.Time {
	if agent.IsLocal {
		// The local agent is always live.
		return time.Unix(1<<40, 0)
	}
	parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(agent.LastSeenAt))
	if err != nil {
		return time.Time{}
	}
	return parsed
}
