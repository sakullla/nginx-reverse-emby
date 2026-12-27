package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type Snapshot struct {
	Datasets            []DatasetSnapshot          `json:"datasets"`
	DesiredVersion      string                     `json:"desired_version"`
	Revision            int64                      `json:"desired_revision"`
	VersionPackage      *VersionPackage            `json:"version_package,omitempty"`
	AgentConfig         AgentConfig                `json:"agent_config,omitempty"`
	DDNSConfig          *DDNSConfig                `json:"ddns_config,omitempty"`
	Rules               []HTTPRule                 `json:"rules"`
	L4Rules             []L4Rule                   `json:"l4_rules"`
	PluginGenerations   []PluginGeneration         `json:"plugin_generations"`
	PluginDependencies  []PluginDependencyEdge     `json:"plugin_dependencies"`
	PluginPolicies      []PluginPolicy             `json:"plugin_policies"`
	RelayListeners      []RelayListener            `json:"relay_listeners"`
	EgressProfiles      []EgressProfile            `json:"egress_profiles"`
	Certificates        []ManagedCertificateBundle `json:"certificates"`
	CertificatePolicies []ManagedCertificatePolicy `json:"certificate_policies"`
	PKISecurity         *PKISecuritySnapshot       `json:"pki_security,omitempty"`
	// LegacyRuleWire keeps a snapshot decoded from a pre-service-center (v1)
	// artifact in its original wire form, so immutable revision payloads stay
	// byte-identical to their recorded digest when re-served. Snapshots built
	// by the control plane are always encoded as schema version 2.
	LegacyRuleWire bool `json:"-"`
}

// Agent snapshot protocol v2. The wire form carries schema_version=2 and
// services[] (one entry per runtime HTTP or L4 entry) instead of the rule-era
// rules/l4_rules arrays. The control plane keeps Rules/L4Rules as its internal
// projection; only the JSON encoding changes.
const (
	SnapshotSchemaVersionServices = 2
	// ServiceSnapshotCapability is reported by agents that decode v2
	// snapshots. Remote agents without it receive no new configuration.
	ServiceSnapshotCapability = "service_snapshot_v2"
	// AgentConfigBlockedNeedsUpgrade marks a remote agent whose configuration
	// delivery is withheld until it upgrades to a v2-capable build.
	AgentConfigBlockedNeedsUpgrade = "needs_upgrade"
)

func (s Snapshot) RequiresHealthChecks() bool {
	for _, r := range s.Rules {
		if r.HealthCheck != nil {
			return true
		}
	}
	for _, r := range s.L4Rules {
		if r.HealthCheck != nil {
			return true
		}
	}
	return false
}

// AgentConfigBlockedReason reports why configuration delivery to an agent is
// withheld. The embedded local agent ships with the control plane and is never
// gated.
func AgentConfigBlockedReason(row AgentRow, local bool) string {
	if local || row.IsLocal {
		return ""
	}
	if AgentCapabilitiesInclude(row.CapabilitiesJSON, ServiceSnapshotCapability) {
		return ""
	}
	return AgentConfigBlockedNeedsUpgrade
}

// AgentCapabilitiesInclude reports whether a persisted capability list (JSON
// array) contains capability.
func AgentCapabilitiesInclude(capabilitiesJSON string, capability string) bool {
	var capabilities []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(capabilitiesJSON)), &capabilities); err != nil {
		return false
	}
	return CapabilityListIncludes(capabilities, capability)
}

// CapabilityListIncludes reports whether capabilities contains capability.
func CapabilityListIncludes(capabilities []string, capability string) bool {
	capability = strings.ToLower(strings.TrimSpace(capability))
	for _, value := range capabilities {
		if strings.ToLower(strings.TrimSpace(value)) == capability {
			return true
		}
	}
	return false
}

// SnapshotServiceEntry is one runtime entry of a service in a v2 snapshot.
type SnapshotServiceEntry struct {
	HealthCheck *HealthCheck `json:"health_check,omitempty"`

	ID       int                      `json:"id"`
	Kind     string                   `json:"kind"`
	AgentID  string                   `json:"agent_id,omitempty"`
	Revision int64                    `json:"revision,omitempty"`
	Enabled  bool                     `json:"enabled"`
	Tags     []string                 `json:"tags,omitempty"`
	HTTP     *SnapshotHTTPServiceSpec `json:"http,omitempty"`
	L4       *SnapshotL4ServiceSpec   `json:"l4,omitempty"`
}

// SnapshotHTTPServiceSpec is the HTTP runtime field set of a service entry.
type SnapshotHTTPServiceSpec struct {
	FrontendURL          string               `json:"frontend_url"`
	Backends             []HTTPBackend        `json:"backends,omitempty"`
	LoadBalancing        LoadBalancing        `json:"load_balancing,omitempty"`
	ProxyRedirect        bool                 `json:"proxy_redirect,omitempty"`
	RillightAcceleration bool                 `json:"rillight_acceleration,omitempty"`
	PassProxyHeaders     bool                 `json:"pass_proxy_headers,omitempty"`
	UserAgent            string               `json:"user_agent,omitempty"`
	CustomHeaders        []HTTPHeader         `json:"custom_headers,omitempty"`
	EgressProfileID      *int                 `json:"egress_profile_id,omitempty"`
	TrustedProxyRanges   []string             `json:"trusted_proxy_ranges,omitempty"`
	RelayLayers          [][]int              `json:"relay_layers,omitempty"`
	RelayObfs            bool                 `json:"relay_obfs,omitempty"`
	PolicyRef            *PolicyRef           `json:"policy_ref,omitempty"`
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
}

// SnapshotL4ServiceSpec is the L4 runtime field set of a service entry.
type SnapshotL4ServiceSpec struct {
	Name             string           `json:"name,omitempty"`
	Protocol         string           `json:"protocol"`
	ListenHost       string           `json:"listen_host"`
	ListenPort       int              `json:"listen_port"`
	ListenPortEnd    int              `json:"listen_port_end,omitempty"`
	BackendPortMode  string           `json:"backend_port_mode,omitempty"`
	Backends         []L4Backend      `json:"backends,omitempty"`
	LoadBalancing    LoadBalancing    `json:"load_balancing,omitempty"`
	Tuning           L4Tuning         `json:"tuning,omitempty"`
	RelayLayers      [][]int          `json:"relay_layers,omitempty"`
	RelayObfs        bool             `json:"relay_obfs,omitempty"`
	ListenMode       string           `json:"listen_mode,omitempty"`
	SNIHosts         []string         `json:"sni_hosts,omitempty"`
	SNIDefault       bool             `json:"sni_default,omitempty"`
	EgressProfileID  *int             `json:"egress_profile_id,omitempty"`
	ProxyEntryAuth   L4ProxyEntryAuth `json:"proxy_entry_auth,omitempty"`
	PolicyRef        *PolicyRef       `json:"policy_ref,omitempty"`
	AccessLogEnabled *bool            `json:"access_log_enabled,omitempty"`
}

// SnapshotServiceEntries converts the internal rule projection to v2 service
// entries: HTTP entries first, then L4 entries, each in their given order.
// Snapshot rules are runtime-filtered, so every entry is enabled. The result
// is never nil.
func SnapshotServiceEntries(rules []HTTPRule, l4Rules []L4Rule) []SnapshotServiceEntry {
	entries := make([]SnapshotServiceEntry, 0, len(rules)+len(l4Rules))
	for _, rule := range rules {
		entries = append(entries, SnapshotServiceEntry{
			HealthCheck: rule.HealthCheck, ID: rule.ID, Kind: ServiceEntryKindHTTP, AgentID: rule.AgentID, Revision: rule.Revision, Enabled: true,
			HTTP: &SnapshotHTTPServiceSpec{
				FrontendURL: rule.FrontendURL, Backends: rule.Backends, LoadBalancing: rule.LoadBalancing,
				ProxyRedirect: rule.ProxyRedirect, RillightAcceleration: rule.RillightAcceleration,
				PassProxyHeaders: rule.PassProxyHeaders, UserAgent: rule.UserAgent, CustomHeaders: rule.CustomHeaders,
				EgressProfileID: rule.EgressProfileID, TrustedProxyRanges: rule.TrustedProxyRanges,
				RelayLayers: rule.RelayLayers, RelayObfs: rule.RelayObfs, PolicyRef: rule.PolicyRef,
				RedirectHTTPToHTTPS: rule.RedirectHTTPToHTTPS, RedirectHTTPStatus: rule.RedirectHTTPStatus,
				HTTP3Enabled: rule.HTTP3Enabled, BasicAuth: rule.BasicAuth, ResponseHeaders: rule.ResponseHeaders,
				SecurityHeaders: rule.SecurityHeaders, CORS: rule.CORS, UpstreamTLS: rule.UpstreamTLS,
				Timeouts: rule.Timeouts, AccessLogEnabled: rule.AccessLogEnabled,
			},
		})
	}
	for _, rule := range l4Rules {
		entries = append(entries, SnapshotServiceEntry{
			HealthCheck: rule.HealthCheck, ID: rule.ID, Kind: ServiceEntryKindL4, AgentID: rule.AgentID, Revision: rule.Revision, Enabled: true,
			L4: &SnapshotL4ServiceSpec{
				Name: rule.Name, Protocol: rule.Protocol, ListenHost: rule.ListenHost, ListenPort: rule.ListenPort,
				ListenPortEnd: rule.ListenPortEnd, BackendPortMode: rule.BackendPortMode, Backends: rule.Backends,
				LoadBalancing: rule.LoadBalancing, Tuning: rule.Tuning, RelayLayers: rule.RelayLayers,
				RelayObfs: rule.RelayObfs, ListenMode: rule.ListenMode, SNIHosts: rule.SNIHosts,
				SNIDefault: rule.SNIDefault, EgressProfileID: rule.EgressProfileID, ProxyEntryAuth: rule.ProxyEntryAuth,
				PolicyRef: rule.PolicyRef, AccessLogEnabled: rule.AccessLogEnabled,
			},
		})
	}
	return entries
}

// ProjectSnapshotServiceEntries converts v2 service entries back to the
// internal rule projection. Disabled entries carry no runtime configuration.
// Both results are non-nil.
func ProjectSnapshotServiceEntries(entries []SnapshotServiceEntry) ([]HTTPRule, []L4Rule, error) {
	rules := make([]HTTPRule, 0, len(entries))
	l4Rules := make([]L4Rule, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.ID <= 0 {
			return nil, nil, fmt.Errorf("snapshot service entry id must be positive")
		}
		key := entry.Kind + ":" + strconv.Itoa(entry.ID)
		if _, duplicate := seen[key]; duplicate {
			return nil, nil, fmt.Errorf("snapshot service entry %s %d is duplicated", entry.Kind, entry.ID)
		}
		seen[key] = struct{}{}
		switch entry.Kind {
		case ServiceEntryKindHTTP:
			if entry.HTTP == nil || entry.L4 != nil {
				return nil, nil, fmt.Errorf("snapshot service entry %d of kind http must carry only an http spec", entry.ID)
			}
			if !entry.Enabled {
				continue
			}
			spec := entry.HTTP
			rules = append(rules, HTTPRule{
				HealthCheck: entry.HealthCheck, ID: entry.ID, AgentID: entry.AgentID, Revision: entry.Revision,
				FrontendURL: spec.FrontendURL, Backends: spec.Backends, LoadBalancing: spec.LoadBalancing,
				ProxyRedirect: spec.ProxyRedirect, RillightAcceleration: spec.RillightAcceleration,
				PassProxyHeaders: spec.PassProxyHeaders, UserAgent: spec.UserAgent, CustomHeaders: spec.CustomHeaders,
				EgressProfileID: spec.EgressProfileID, TrustedProxyRanges: spec.TrustedProxyRanges,
				RelayLayers: spec.RelayLayers, RelayObfs: spec.RelayObfs, PolicyRef: spec.PolicyRef,
				RedirectHTTPToHTTPS: spec.RedirectHTTPToHTTPS, RedirectHTTPStatus: spec.RedirectHTTPStatus,
				HTTP3Enabled: spec.HTTP3Enabled, BasicAuth: spec.BasicAuth, ResponseHeaders: spec.ResponseHeaders,
				SecurityHeaders: spec.SecurityHeaders, CORS: spec.CORS, UpstreamTLS: spec.UpstreamTLS,
				Timeouts: spec.Timeouts, AccessLogEnabled: spec.AccessLogEnabled,
			})
		case ServiceEntryKindL4:
			if entry.L4 == nil || entry.HTTP != nil {
				return nil, nil, fmt.Errorf("snapshot service entry %d of kind l4 must carry only an l4 spec", entry.ID)
			}
			if !entry.Enabled {
				continue
			}
			spec := entry.L4
			l4Rules = append(l4Rules, L4Rule{
				HealthCheck: entry.HealthCheck, ID: entry.ID, AgentID: entry.AgentID, Revision: entry.Revision,
				Name: spec.Name, Protocol: spec.Protocol, ListenHost: spec.ListenHost, ListenPort: spec.ListenPort,
				ListenPortEnd: spec.ListenPortEnd, BackendPortMode: spec.BackendPortMode, Backends: spec.Backends,
				LoadBalancing: spec.LoadBalancing, Tuning: spec.Tuning, RelayLayers: spec.RelayLayers,
				RelayObfs: spec.RelayObfs, ListenMode: spec.ListenMode, SNIHosts: spec.SNIHosts,
				SNIDefault: spec.SNIDefault, EgressProfileID: spec.EgressProfileID, ProxyEntryAuth: spec.ProxyEntryAuth,
				PolicyRef: spec.PolicyRef, AccessLogEnabled: spec.AccessLogEnabled,
			})
		default:
			return nil, nil, fmt.Errorf("snapshot service entry %d has unsupported kind %q", entry.ID, entry.Kind)
		}
	}
	return rules, l4Rules, nil
}

type snapshotWireAlias Snapshot

// snapshotV2Wire hides the rule-era arrays of the embedded alias: the shallower
// rules/l4_rules fields dominate the embedded ones and are always omitted.
type snapshotV2Wire struct {
	snapshotWireAlias
	Rules         json.RawMessage        `json:"rules,omitempty"`
	L4Rules       json.RawMessage        `json:"l4_rules,omitempty"`
	SchemaVersion int                    `json:"schema_version"`
	Services      []SnapshotServiceEntry `json:"services"`
}

// MarshalJSON encodes the agent wire form: schema version 2 with services[],
// or the original v1 form for a snapshot decoded from a v1 artifact.
func (s Snapshot) MarshalJSON() ([]byte, error) {
	if s.LegacyRuleWire {
		return json.Marshal(snapshotWireAlias(s))
	}
	return json.Marshal(snapshotV2Wire{
		snapshotWireAlias: snapshotWireAlias(s),
		SchemaVersion:     SnapshotSchemaVersionServices,
		Services:          SnapshotServiceEntries(s.Rules, s.L4Rules),
	})
}

// UnmarshalJSON accepts v2 snapshots and, for immutable artifacts written
// before the service center, v1 snapshots. A v2 payload may not carry the
// rule-era arrays, and unknown schema versions are rejected.
func (s *Snapshot) UnmarshalJSON(data []byte) error {
	var decoded snapshotWireAlias
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	version := 0
	if raw, ok := fields["schema_version"]; ok {
		if err := json.Unmarshal(raw, &version); err != nil {
			return fmt.Errorf("decode snapshot schema_version: %w", err)
		}
	}
	_, hasServices := fields["services"]
	if version == 0 && !hasServices {
		*s = Snapshot(decoded)
		s.LegacyRuleWire = true
		return nil
	}
	if version != SnapshotSchemaVersionServices {
		return fmt.Errorf("unsupported snapshot schema_version %d", version)
	}
	if _, ok := fields["rules"]; ok {
		return fmt.Errorf("snapshot schema_version %d must not carry rules", version)
	}
	if _, ok := fields["l4_rules"]; ok {
		return fmt.Errorf("snapshot schema_version %d must not carry l4_rules", version)
	}
	*s = Snapshot(decoded)
	s.LegacyRuleWire = false
	s.Rules, s.L4Rules = nil, nil
	var entries []SnapshotServiceEntry
	if raw := fields["services"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &entries); err != nil {
			return fmt.Errorf("decode snapshot services: %w", err)
		}
	}
	if entries == nil {
		return nil
	}
	rules, l4Rules, err := ProjectSnapshotServiceEntries(entries)
	if err != nil {
		return err
	}
	s.Rules, s.L4Rules = rules, l4Rules
	return nil
}

// PluginDependencyEdge makes a core resource's required RPC provider part of
// the signed snapshot. Generations without an edge are optional and may fail
// without blocking the core snapshot.
type PluginDependencyEdge struct {
	Consumer           PluginDependencyConsumer `json:"consumer"`
	ProviderInstanceID string                   `json:"provider_instance_id"`
	Target             PluginDependencyTarget   `json:"target"`
}

type PluginDependencyConsumer struct {
	Kind            string `json:"kind"`
	ID              string `json:"id"`
	ResourceGroupID string `json:"resource_group_id"`
	Version         string `json:"version"`
}

type PluginDependencyTarget struct {
	AgentID         string `json:"agent_id"`
	ResourceGroupID string `json:"resource_group_id"`
	Version         uint64 `json:"version"`
}

// PluginGeneration is the complete, target-specific runtime projection. It
// deliberately contains no marketplace source, cache path, manifest, UI
// metadata, or secret plaintext.
type PluginGeneration struct {
	ID                     string                                    `json:"id"`
	InstanceID             string                                    `json:"instance_id"`
	OperationID            string                                    `json:"operation_id,omitempty"`
	Revision               int64                                     `json:"revision"`
	PluginID               string                                    `json:"plugin_id"`
	PluginVersion          string                                    `json:"plugin_version"`
	PackageDigest          string                                    `json:"package_digest"`
	Runtime                PluginGenerationRuntime                   `json:"runtime"`
	Artifact               PluginGenerationArtifact                  `json:"artifact"`
	ExtensionPoints        []string                                  `json:"extension_points"`
	RequiredFeatures       []string                                  `json:"required_features"`
	HTTPBackendProviders   []pluginsdk.HTTPBackendProviderDescriptor `json:"http_backend_providers,omitempty"`
	ConfigVersion          uint64                                    `json:"config_version"`
	Config                 json.RawMessage                           `json:"config"`
	ManagedNetworkPolicy   *PolicyRef                                `json:"managed_network_policy,omitempty"`
	ManagedNetworkPolicies map[string]*PolicyRef                     `json:"managed_network_policies,omitempty"`
	Grants                 []PluginGenerationGrant                   `json:"grants"`
	SecretHandles          []PluginGenerationSecretHandle            `json:"secret_handles"`
	ResourceBudget         PluginGenerationResourceBudget            `json:"resource_budget"`
	Target                 PluginGenerationTarget                    `json:"target"`
	FailurePolicy          PluginGenerationFailurePolicy             `json:"failure_policy"`
}

type PluginGenerationArtifact struct {
	ArtifactID        string `json:"artifact_id"`
	PackageIdentity   string `json:"package_identity"`
	RelativePath      string `json:"relative_path"`
	SHA256            string `json:"sha256"`
	SizeBytes         int64  `json:"size_bytes"`
	Mode              string `json:"mode"`
	GOOS              string `json:"goos,omitempty"`
	GOARCH            string `json:"goarch,omitempty"`
	LocalPath         string `json:"local_path,omitempty"`
	SignatureVerified bool   `json:"signature_verified"`
	SignerKeyID       string `json:"signer_key_id"`
	SignerFingerprint string `json:"signer_fingerprint"`
}

type PluginGenerationRuntime struct {
	Kind      string `json:"kind"`
	ABI       string `json:"abi"`
	HostScope string `json:"host_scope"`
	Entry     string `json:"entry"`
}

type PluginGenerationGrant struct {
	Name         string `json:"name"`
	ResourceKind string `json:"resource_kind,omitempty"`
	ResourceID   string `json:"resource_id,omitempty"`
}

// PluginGenerationSecretHandle is a revocable reference. Value is never part
// of a snapshot; secret delivery remains owned by the authenticated lease.
type PluginGenerationSecretHandle struct {
	ID      string `json:"id"`
	Version uint64 `json:"version"`
	Digest  string `json:"digest"`
	Purpose string `json:"purpose,omitempty"`
}

// PluginInstanceSecretHandle binds a schema JSON pointer to an opaque Vault
// version. The plaintext is deliberately absent from every durable plugin
// configuration column and read projection.
type PluginInstanceSecretHandle struct {
	Pointer string `json:"pointer"`
	ID      string `json:"id"`
	Version uint64 `json:"version"`
	Digest  string `json:"digest"`
	Purpose string `json:"purpose"`
}

type PluginGenerationResourceBudget struct {
	TimeoutMS   int64 `json:"timeout_ms"`
	MemoryBytes int64 `json:"memory_bytes"`
	Concurrency int   `json:"concurrency"`
	InputBytes  int64 `json:"input_bytes"`
	OutputBytes int64 `json:"output_bytes"`
	CPUMillis   int64 `json:"cpu_millis,omitempty"`
	Restarts    int   `json:"restarts,omitempty"`
}

type PluginGenerationTarget struct {
	Kind            string `json:"kind"`
	ID              string `json:"id"`
	ResourceGroupID string `json:"resource_group_id"`
	Version         uint64 `json:"version"`
}

type PluginGenerationFailurePolicy struct {
	OnError      string `json:"on_error"`
	OnBudget     string `json:"on_budget"`
	Restart      string `json:"restart"`
	CoreFallback string `json:"core_fallback"`
}

// AgentSnapshotMetadata carries database-owned values needed to finish a
// heartbeat response without consulting an AgentRow captured before the
// snapshot transaction. It is deliberately separate from the JSON snapshot.
type AgentSnapshotMetadata struct {
	Platform           string
	DesiredVersion     string
	DesiredRevision    int
	CurrentRevision    int
	LastApplyStatus    string
	OutboundProxyURL   string
	TrafficInterval    string
	TrafficBlocked     bool
	TrafficBlockReason string
}

type AgentHeartbeatSnapshot struct {
	Snapshot      Snapshot
	Metadata      AgentSnapshotMetadata `json:"-"`
	DownloadRelay *RelayListener        `json:"-"`
}

// AgentHeartbeatSnapshotOverlay runs inside the same stable read transaction
// as the base snapshot. It is used by the service layer to project pending
// certificate generations without creating a storage-to-service dependency.
type AgentHeartbeatSnapshotOverlay func(context.Context, *GormStore, string, Snapshot) (Snapshot, error)

// PKISecurityAcknowledgement is reported over the existing authenticated
// control channel. It never authenticates that channel; X-Agent-Token remains
// the control-plane credential while this value only advances PKI delivery
// state.
type PKISecurityAcknowledgement struct {
	FormatVersion       int                                    `json:"format_version,omitempty"`
	PKIDomainID         string                                 `json:"pki_domain_id"`
	PKIEpoch            int64                                  `json:"pki_epoch"`
	SecurityRevision    int64                                  `json:"security_revision"`
	Full                bool                                   `json:"full"`
	CertificateID       string                                 `json:"certificate_id,omitempty"`
	TrustGenerations    []int64                                `json:"trust_generations,omitempty"`
	ListenerCredentials []PKIListenerCredentialAcknowledgement `json:"listener_credentials,omitempty"`
}

type PKIListenerCredentialAcknowledgement struct {
	ListenerID    string `json:"listener_id"`
	IdentityID    string `json:"identity_id"`
	CertificateID string `json:"certificate_id"`
	CAGeneration  int64  `json:"ca_generation"`
}

// PKITrustRoot is public trust material only. Endpoint and listener private
// keys are deliberately absent from every control snapshot.
type PKITrustRoot struct {
	AuthorityID       string     `json:"authority_id"`
	Generation        int64      `json:"generation"`
	Status            string     `json:"status"`
	CertificatePEM    string     `json:"certificate_pem"`
	FingerprintSHA256 string     `json:"fingerprint_sha256"`
	NotBefore         time.Time  `json:"not_before"`
	NotAfter          time.Time  `json:"not_after"`
	RetireDeadline    *time.Time `json:"retire_deadline,omitempty"`
}

// PKISecuritySnapshot is carried by registration, heartbeat and revision
// responses on the existing control listener. Signature is base64 encoded by
// encoding/json; no endpoint private key is part of this contract.
type PKISecuritySnapshot struct {
	FormatVersion      int                        `json:"format_version,omitempty"`
	PKIDomainID        string                     `json:"pki_domain_id"`
	PKIEpoch           int64                      `json:"pki_epoch"`
	SecurityRevision   int64                      `json:"security_revision"`
	Full               bool                       `json:"full"`
	IssuedAt           time.Time                  `json:"issued_at"`
	TrustRoots         []PKITrustRoot             `json:"trust_roots"`
	RevokedIdentityIDs []string                   `json:"revoked_identity_ids"`
	RevokedSerials     []string                   `json:"revoked_serials"`
	SignerGeneration   int64                      `json:"signer_generation"`
	Signature          []byte                     `json:"signature"`
	LegacyProjection   *PKISecuritySnapshot       `json:"legacy_projection,omitempty"`
	MigrationProof     *PKISnapshotMigrationProof `json:"migration_proof,omitempty"`
}

// PKISnapshotMigrationProof authorizes the modern snapshot with the
// previously trusted legacy signer. It is never part of the legacy wire view.
type PKISnapshotMigrationProof struct {
	SignerGeneration int64  `json:"signer_generation"`
	Signature        []byte `json:"signature"`
}

// AgentProjections separates the persisted legacy projection from the
// canonical snapshot so strict older decoders receive exactly the old wire
// fields. A V2-only domain carries its snapshot in the V2 field alone.
func (snapshot PKISecuritySnapshot) AgentProjections() (legacy, v2 *PKISecuritySnapshot) {
	legacy = snapshot.LegacyProjection
	snapshot.LegacyProjection = nil
	if snapshot.FormatVersion == 0 {
		return &snapshot, nil
	}
	return legacy, &snapshot
}

// PKITunnelCredential is the public half of an enrolled relay identity. The
// matching private key is generated and retained by the owning agent.
type PKITunnelCredential struct {
	IdentityID           string    `json:"identity_id"`
	CertificateID        string    `json:"certificate_id"`
	Purpose              string    `json:"purpose"`
	CertificatePEM       string    `json:"certificate_pem"`
	PublicKeyFingerprint string    `json:"public_key_fingerprint_sha256"`
	AuthorityID          string    `json:"authority_id"`
	CAGeneration         int64     `json:"ca_generation"`
	NotBefore            time.Time `json:"not_before"`
	NotAfter             time.Time `json:"not_after"`
}

// FilterSupportedSnapshotResources removes resource kinds retired by the
// current runtime together with rules that still reference those resources.
// The returned snapshot does not share top-level slice storage with the input.
func FilterSupportedSnapshotResources(snapshot Snapshot) (Snapshot, bool) {
	filtered, changed := FilterSupportedSnapshotResourceGraph([]Snapshot{snapshot})
	return filtered[0], changed
}

// FilterSupportedSnapshotResourceGraph applies the supported-resource filter
// across snapshots that participate in the same operation. This removes
// cross-agent references to a retired shared resource as one atomic graph.
func FilterSupportedSnapshotResourceGraph(snapshots []Snapshot) ([]Snapshot, bool) {
	excludedRelayIDs := make(map[int]struct{})
	excludedEgressIDs := make(map[int]struct{})
	for _, snapshot := range snapshots {
		for _, listener := range snapshot.RelayListeners {
			if !snapshotRelayTransportSupported(listener.TransportMode) {
				excludedRelayIDs[listener.ID] = struct{}{}
			}
		}
		for _, profile := range snapshot.EgressProfiles {
			if !snapshotEgressProfileTypeSupported(profile.Type) {
				excludedEgressIDs[profile.ID] = struct{}{}
			}
		}
	}

	filtered := make([]Snapshot, len(snapshots))
	changed := false
	for i := range snapshots {
		var snapshotChanged bool
		filtered[i], snapshotChanged = filterSupportedSnapshotResources(snapshots[i], excludedRelayIDs, excludedEgressIDs)
		changed = changed || snapshotChanged
	}
	return filtered, changed
}

func filterSupportedSnapshotResources(snapshot Snapshot, excludedRelayIDs, excludedEgressIDs map[int]struct{}) (Snapshot, bool) {
	filtered := snapshot
	changed := false

	filtered.RelayListeners = nil
	if snapshot.RelayListeners != nil {
		filtered.RelayListeners = make([]RelayListener, 0, len(snapshot.RelayListeners))
	}
	for _, listener := range snapshot.RelayListeners {
		if snapshotRelayTransportSupported(listener.TransportMode) {
			filtered.RelayListeners = append(filtered.RelayListeners, listener)
			continue
		}
		changed = true
	}

	filtered.EgressProfiles = nil
	if snapshot.EgressProfiles != nil {
		filtered.EgressProfiles = make([]EgressProfile, 0, len(snapshot.EgressProfiles))
	}
	for _, profile := range snapshot.EgressProfiles {
		if snapshotEgressProfileTypeSupported(profile.Type) {
			filtered.EgressProfiles = append(filtered.EgressProfiles, profile)
			continue
		}
		changed = true
	}

	filtered.Rules = nil
	if snapshot.Rules != nil {
		filtered.Rules = make([]HTTPRule, 0, len(snapshot.Rules))
	}
	for _, rule := range snapshot.Rules {
		if typedSnapshotRuleReferencesExcludedResource(rule.RelayChain, rule.RelayLayers, rule.EgressProfileID, excludedRelayIDs, excludedEgressIDs) {
			changed = true
			continue
		}
		filtered.Rules = append(filtered.Rules, rule)
	}

	filtered.L4Rules = nil
	if snapshot.L4Rules != nil {
		filtered.L4Rules = make([]L4Rule, 0, len(snapshot.L4Rules))
	}
	for _, rule := range snapshot.L4Rules {
		if !snapshotL4RuleSupported(rule) || typedSnapshotRuleReferencesExcludedResource(rule.RelayChain, rule.RelayLayers, rule.EgressProfileID, excludedRelayIDs, excludedEgressIDs) {
			changed = true
			continue
		}
		filtered.L4Rules = append(filtered.L4Rules, rule)
	}
	retainedHTTP := make(map[string]struct{}, len(filtered.Rules))
	for _, rule := range filtered.Rules {
		retainedHTTP[strconv.Itoa(rule.ID)] = struct{}{}
	}
	retainedL4 := make(map[string]struct{}, len(filtered.L4Rules))
	for _, rule := range filtered.L4Rules {
		retainedL4[strconv.Itoa(rule.ID)] = struct{}{}
	}
	filtered.PluginDependencies = nil
	if snapshot.PluginDependencies != nil {
		filtered.PluginDependencies = make([]PluginDependencyEdge, 0, len(snapshot.PluginDependencies))
	}
	for _, edge := range snapshot.PluginDependencies {
		keep := false
		switch edge.Consumer.Kind {
		case PluginDependencyConsumerHTTPRule:
			_, keep = retainedHTTP[edge.Consumer.ID]
		case PluginDependencyConsumerL4Rule:
			_, keep = retainedL4[edge.Consumer.ID]
		}
		if !keep {
			changed = true
			continue
		}
		filtered.PluginDependencies = append(filtered.PluginDependencies, edge)
	}

	return filtered, changed
}

func snapshotRelayTransportSupported(transportMode string) bool {
	switch strings.ToLower(strings.TrimSpace(transportMode)) {
	case "", "tls_tcp", "quic":
		return true
	default:
		return false
	}
}

func snapshotEgressProfileTypeSupported(profileType string) bool {
	switch strings.ToLower(strings.TrimSpace(profileType)) {
	case "direct", "socks", "http":
		return true
	default:
		return false
	}
}

func snapshotL4RuleSupported(rule L4Rule) bool {
	protocol := strings.ToLower(strings.TrimSpace(rule.Protocol))
	if protocol != "" && protocol != "tcp" && protocol != "udp" {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(rule.ListenMode)) {
	case "", "tcp", "proxy":
		return true
	case "tls_sni":
		return protocol == "" || protocol == "tcp"
	default:
		return false
	}
}

func typedSnapshotRuleReferencesExcludedResource(
	relayChain []int,
	relayLayers [][]int,
	egressProfileID *int,
	excludedRelayIDs, excludedEgressIDs map[int]struct{},
) bool {
	if egressProfileID != nil {
		if _, excluded := excludedEgressIDs[*egressProfileID]; excluded {
			return true
		}
	}
	for _, listenerID := range relayChain {
		if _, excluded := excludedRelayIDs[listenerID]; excluded {
			return true
		}
	}
	for _, layer := range relayLayers {
		for _, listenerID := range layer {
			if _, excluded := excludedRelayIDs[listenerID]; excluded {
				return true
			}
		}
	}
	return false
}

type AgentConfig struct {
	OutboundProxyURL     string `json:"outbound_proxy_url,omitempty"`
	TrafficStatsInterval string `json:"traffic_stats_interval,omitempty"`
	TrafficStatsEnabled  *bool  `json:"-"`
	TrafficBlocked       bool   `json:"-"`
	TrafficBlockReason   string `json:"-"`
}

// DDNSConfig is the per-agent dynamic DNS extraction configuration. It is the
// wire contract dispatched to agents (via Snapshot) and persisted on AgentRow.
//
// SECURITY (R7): this struct MUST NOT carry any Cloudflare credential. CF
// tokens live only in the master process environment, are never persisted to
// the database, never included in backups, never exposed via AgentSummary, and
// never dispatched to agents. Only the domain plus per-family extraction
// strategy travel here.
type DDNSConfig struct {
	// Enabled is the per-agent master switch. It always serializes (no
	// omitempty) so an explicit off survives persist/dispatch round trips and
	// can be told apart from legacy rows that predate the field.
	Enabled bool       `json:"enabled"`
	Domain  string     `json:"domain,omitempty"`
	IPv4    DDNSFamily `json:"ipv4,omitempty"`
	IPv6    DDNSFamily `json:"ipv6,omitempty"`
}

// UnmarshalJSON derives Enabled for rows persisted before the switch existed:
// a config with no "enabled" key is treated as enabled when any family
// extraction was on, so upgrading never silently disables working DDNS. An
// explicit "enabled" key always wins.
func (c *DDNSConfig) UnmarshalJSON(data []byte) error {
	type wire DDNSConfig
	var decoded wire
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(data, &keys); err != nil {
		return err
	}
	if _, present := keys["enabled"]; !present {
		decoded.Enabled = decoded.IPv4.Enabled || decoded.IPv6.Enabled
	}
	*c = DDNSConfig(decoded)
	return nil
}

// DDNSFamily describes how one address family is extracted on the agent.
// Source is "public_api" (probe a public echo endpoint) or "interface" (read
// the address of the named network interface). IPv4 and IPv6 are independent.
type DDNSFamily struct {
	Enabled   bool   `json:"enabled"`
	Source    string `json:"source,omitempty"`
	Interface string `json:"interface,omitempty"`
}

// DdnsStatus is the runtime DDNS resolution state written by the master DDNS
// service (A/AAAA upsert result, backoff, last resolved IPs). It is runtime
// state only: persisted on AgentRow for display, but intentionally excluded
// from backups. Status is one of: ok | error | disabled | idle.
type DdnsStatus struct {
	Status            string `json:"status,omitempty"`
	LastError         string `json:"last_error,omitempty"`
	LastSuccessAtUnix int64  `json:"last_success_at_unix,omitempty"`
	NextRetryAtUnix   int64  `json:"next_retry_at_unix,omitempty"`
	RetryCount        int    `json:"retry_count,omitempty"`
	BackoffClass      string `json:"backoff_class,omitempty"`
	LastResolvedIPv4  string `json:"last_resolved_ipv4,omitempty"`
	LastResolvedIPv6  string `json:"last_resolved_ipv6,omitempty"`
}

type AgentSnapshotInput struct {
	DesiredVersion  string
	DesiredRevision int
	CurrentRevision int
	Platform        string
}

type RuntimeState struct {
	NodeID                    string                     `json:"node_id,omitempty"`
	CurrentRevision           int64                      `json:"current_revision,omitempty"`
	Status                    string                     `json:"status,omitempty"`
	LastApplyRevision         int64                      `json:"last_apply_revision,omitempty"`
	LastApplyStatus           string                     `json:"last_apply_status,omitempty"`
	LastApplyMessage          string                     `json:"last_apply_message,omitempty"`
	ManagedCertificateReports []ManagedCertificateReport `json:"managed_certificate_reports,omitempty"`
	PluginStatuses            []PluginRuntimeStatus      `json:"plugin_statuses,omitempty"`
	Metadata                  map[string]string          `json:"metadata,omitempty"`
}

// PluginRuntimeStatus is the Agent-reported, generation-fenced runtime view.
// Agent identity is supplied by the authenticated transport and is never
// accepted from this payload.
type PluginRuntimeStatus struct {
	InstanceID      string          `json:"instance_id"`
	PluginID        string          `json:"plugin_id"`
	OperationID     string          `json:"operation_id"`
	Revision        int64           `json:"revision"`
	GenerationID    string          `json:"generation_id"`
	PackageDigest   string          `json:"package_digest"`
	ArtifactDigest  string          `json:"artifact_digest"`
	ConfigVersion   uint64          `json:"config_version"`
	RuntimeKind     string          `json:"runtime_kind"`
	State           string          `json:"state"`
	Sequence        uint64          `json:"sequence"`
	ErrorCode       string          `json:"error_code,omitempty"`
	SafeDetail      string          `json:"safe_detail,omitempty"`
	Details         json.RawMessage `json:"details,omitempty"`
	Budget          json.RawMessage `json:"budget,omitempty"`
	SandboxProvider string          `json:"sandbox_provider,omitempty"`
	RestartCount    int             `json:"restart_count,omitempty"`
	CircuitOpen     bool            `json:"circuit_open,omitempty"`
}

type VersionPackage struct {
	URL      string `json:"url"`
	SHA256   string `json:"sha256"`
	Platform string `json:"platform,omitempty"`
	Filename string `json:"filename,omitempty"`
	Size     int64  `json:"size,omitempty"`
}

type HTTPHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type HTTPBackend = pluginsdk.HTTPBackend

type LoadBalancing struct {
	Strategy string `json:"strategy,omitempty"`
}

type PolicyRef struct {
	ID             string              `json:"id"`
	Overlay        json.RawMessage     `json:"overlay,omitempty"`
	OverlayFormat  string              `json:"overlay_format,omitempty"`
	LegacyPolicyID string              `json:"legacy_policy_id,omitempty"`
	StageModes     []PolicyModeBinding `json:"stage_modes,omitempty"`
}

type PolicyModeBinding struct {
	Stage    pluginsdk.PolicyStageIdentity    `json:"stage"`
	Snapshot pluginsdk.PolicySettingsSnapshot `json:"snapshot"`
}

type PolicyResourceBudget struct {
	TimeoutMS   int64 `json:"timeout_ms"`
	MemoryBytes int64 `json:"memory_bytes"`
	Concurrency int   `json:"concurrency"`
	InputBytes  int64 `json:"input_bytes"`
	OutputBytes int64 `json:"output_bytes"`
}

type PolicyFailurePolicy struct {
	OnError      string `json:"on_error"`
	OnBudget     string `json:"on_budget"`
	Restart      string `json:"restart"`
	CoreFallback string `json:"core_fallback"`
}

// PolicyArtifactSource is the durable, location-independent identity of a
// policy artifact. ArtifactPath remains an optional embedded-Agent execution
// hint and is empty for remotes.
type PolicyArtifactSource struct {
	ArtifactID      string `json:"artifact_id"`
	PackageIdentity string `json:"package_identity"`
	PackageDigest   string `json:"package_digest"`
	RelativePath    string `json:"relative_path"`
	SHA256          string `json:"sha256"`
	SizeBytes       int64  `json:"size_bytes"`
}

type PolicyStage struct {
	// Host-only identity translation for stored references to the retired plugin.
	legacyIPID     string
	pendingIPOwner string
	integratedWeb  bool
	// Disabled is retained in the catalog to preserve references. Snapshot
	// assembly removes disabled stages before artifacts reach the Agent.
	Disabled          bool                              `json:"disabled,omitempty"`
	PolicySettings    *pluginsdk.PolicySettingsSnapshot `json:"policy_settings,omitempty"`
	Automatic         bool                              `json:"-"`
	Kind              string                            `json:"kind"`
	PolicyID          string                            `json:"policy_id"`
	PluginID          string                            `json:"plugin_id"`
	PluginVersion     string                            `json:"plugin_version"`
	InstanceID        string                            `json:"instance_id"`
	PackageDigest     string                            `json:"package_digest"`
	ArtifactPath      string                            `json:"artifact_path"`
	ArtifactDigest    string                            `json:"artifact_digest"`
	ArtifactSource    PolicyArtifactSource              `json:"artifact_source"`
	SignatureVerified bool                              `json:"signature_verified"`
	SignerKeyID       string                            `json:"signer_key_id"`
	SignerFingerprint string                            `json:"signer_fingerprint"`
	ABI               string                            `json:"abi"`
	ExtensionPoints   []string                          `json:"extension_points"`
	DeclaredScopes    []string                          `json:"declared_scopes"`
	GrantedScopes     []string                          `json:"granted_scopes"`
	ResourceGroupID   string                            `json:"resource_group_id"`
	Config            json.RawMessage                   `json:"config,omitempty"`
	ResourceBudget    PolicyResourceBudget              `json:"resource_budget"`
	FailurePolicy     PolicyFailurePolicy               `json:"failure_policy"`
}

type PluginPolicy struct {
	ID       string        `json:"id"`
	Revision int64         `json:"revision"`
	Stages   []PolicyStage `json:"stages"`
}

type HTTPBasicAuthUser struct {
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash,omitempty"`
}

type HTTPBasicAuth struct {
	Enabled bool                `json:"enabled,omitempty"`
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
	Enabled          bool     `json:"enabled,omitempty"`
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
	HealthCheck *HealthCheck `json:"health_check,omitempty"`

	ID                   int                  `json:"id,omitempty"`
	AgentID              string               `json:"agent_id,omitempty"`
	FrontendURL          string               `json:"frontend_url"`
	BackendURL           string               `json:"-"`
	Backends             []HTTPBackend        `json:"backends,omitempty"`
	LoadBalancing        LoadBalancing        `json:"load_balancing,omitempty"`
	ProxyRedirect        bool                 `json:"proxy_redirect,omitempty"`
	RillightAcceleration bool                 `json:"rillight_acceleration,omitempty"`
	PassProxyHeaders     bool                 `json:"pass_proxy_headers,omitempty"`
	UserAgent            string               `json:"user_agent,omitempty"`
	CustomHeaders        []HTTPHeader         `json:"custom_headers,omitempty"`
	EgressProfileID      *int                 `json:"egress_profile_id,omitempty"`
	TrustedProxyRanges   []string             `json:"trusted_proxy_ranges,omitempty"`
	RelayChain           []int                `json:"-"`
	RelayLayers          [][]int              `json:"relay_layers,omitempty"`
	RelayObfs            bool                 `json:"relay_obfs,omitempty"`
	PolicyRef            *PolicyRef           `json:"policy_ref,omitempty"`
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
	Revision             int64                `json:"revision,omitempty"`
}

type L4Backend struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

type L4ProxyProtocolTuning struct {
	Decode       bool     `json:"decode,omitempty"`
	Send         bool     `json:"send,omitempty"`
	TrustedPeers []string `json:"trusted_peers,omitempty"`
}

type L4ProxyEntryAuth struct {
	Enabled  bool   `json:"enabled,omitempty"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
}

type L4IPACL struct {
	AllowCIDRs []string `json:"allow_cidrs,omitempty"`
	DenyCIDRs  []string `json:"deny_cidrs,omitempty"`
}

type L4Limits struct {
	MaxConnections     int `json:"max_connections,omitempty"`
	IdleTimeoutSeconds int `json:"idle_timeout_seconds,omitempty"`
}

type L4Tuning struct {
	ProxyProtocol L4ProxyProtocolTuning `json:"proxy_protocol,omitempty"`
	IPACL         *L4IPACL              `json:"ip_acl,omitempty"`
	Limits        *L4Limits             `json:"limits,omitempty"`
}

type L4Rule struct {
	HealthCheck *HealthCheck `json:"health_check,omitempty"`

	ID               int              `json:"id,omitempty"`
	AgentID          string           `json:"agent_id,omitempty"`
	Name             string           `json:"name,omitempty"`
	Protocol         string           `json:"protocol"`
	ListenHost       string           `json:"listen_host"`
	ListenPort       int              `json:"listen_port"`
	ListenPortEnd    int              `json:"listen_port_end,omitempty"`
	BackendPortMode  string           `json:"backend_port_mode,omitempty"`
	UpstreamHost     string           `json:"-"`
	UpstreamPort     int              `json:"-"`
	Backends         []L4Backend      `json:"backends,omitempty"`
	LoadBalancing    LoadBalancing    `json:"load_balancing,omitempty"`
	Tuning           L4Tuning         `json:"tuning,omitempty"`
	RelayChain       []int            `json:"-"`
	RelayLayers      [][]int          `json:"relay_layers,omitempty"`
	RelayObfs        bool             `json:"relay_obfs,omitempty"`
	ListenMode       string           `json:"listen_mode,omitempty"`
	SNIHosts         []string         `json:"sni_hosts,omitempty"`
	SNIDefault       bool             `json:"sni_default,omitempty"`
	EgressProfileID  *int             `json:"egress_profile_id,omitempty"`
	ProxyEntryAuth   L4ProxyEntryAuth `json:"proxy_entry_auth,omitempty"`
	PolicyRef        *PolicyRef       `json:"policy_ref,omitempty"`
	AccessLogEnabled *bool            `json:"access_log_enabled,omitempty"`
	Revision         int64            `json:"revision,omitempty"`
}

type RelayPin struct {
	Type  string `json:"type"`
	Value string `json:"value"`
}

type RelayListener struct {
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
	RelayAcceleration       bool       `json:"relay_acceleration,omitempty"`
	ObfsMode                string     `json:"obfs_mode"`
	PinSet                  []RelayPin `json:"pin_set"`
	TrustedCACertificateIDs []int      `json:"trusted_ca_certificate_ids"`
	AllowSelfSigned         bool       `json:"allow_self_signed"`
	PKIIdentityID           string     `json:"pki_identity_id,omitempty"`
	PKIIdentityState        string     `json:"pki_identity_state,omitempty"`
	PKICertificateID        string     `json:"pki_certificate_id,omitempty"`
	Tags                    []string   `json:"tags"`
	Revision                int64      `json:"revision"`
}

type EgressProfile struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Type        string `json:"type"`
	ProxyURL    string `json:"proxy_url,omitempty"`
	Enabled     bool   `json:"enabled"`
	Description string `json:"description,omitempty"`
	Revision    int64  `json:"revision"`
}

type ManagedCertificateBundle struct {
	ListenerBound bool   `json:"listener_bound,omitempty"`
	ID            int    `json:"id"`
	Domain        string `json:"domain"`
	Revision      int64  `json:"revision"`
	CertPEM       string `json:"cert_pem"`
	KeyPEM        string `json:"key_pem"`
}

type ManagedCertificateReport struct {
	ID              int                        `json:"id,omitempty"`
	Domain          string                     `json:"domain,omitempty"`
	Status          string                     `json:"status,omitempty"`
	LastIssueAt     string                     `json:"last_issue_at,omitempty"`
	LastError       string                     `json:"last_error,omitempty"`
	MaterialHash    string                     `json:"material_hash,omitempty"`
	NotAfter        string                     `json:"not_after,omitempty"`
	NextRetryAtUnix int64                      `json:"next_retry_at_unix,omitempty"`
	RetryCount      int                        `json:"retry_count,omitempty"`
	BackoffClass    string                     `json:"backoff_class,omitempty"`
	ACMEInfo        ManagedCertificateACMEInfo `json:"acme_info,omitempty"`
	UpdatedAt       string                     `json:"updated_at,omitempty"`
}

type ManagedCertificateACMEInfo struct {
	MainDomain string `json:"Main_Domain"`
	KeyLength  string `json:"KeyLength"`
	SANDomains string `json:"SAN_Domains"`
	Profile    string `json:"Profile"`
	CA         string `json:"CA"`
	Created    string `json:"Created"`
	Renew      string `json:"Renew"`
}

type ManagedCertificatePolicy struct {
	ID              int                        `json:"id"`
	Domain          string                     `json:"domain"`
	Enabled         bool                       `json:"enabled"`
	Scope           string                     `json:"scope"`
	IssuerMode      string                     `json:"issuer_mode"`
	Status          string                     `json:"status"`
	LastIssueAt     string                     `json:"last_issue_at"`
	LastError       string                     `json:"last_error"`
	ACMEInfo        ManagedCertificateACMEInfo `json:"acme_info"`
	Tags            []string                   `json:"tags"`
	Revision        int64                      `json:"revision"`
	Usage           string                     `json:"usage"`
	CertificateType string                     `json:"certificate_type"`
	SelfSigned      bool                       `json:"self_signed"`
}
