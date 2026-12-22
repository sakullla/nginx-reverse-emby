package model

import (
	"encoding/json"
	"fmt"
	"strconv"
)

// Snapshot protocol v2. The control plane publishes services[] (one entry per
// runtime HTTP or L4 entry of a service) with schema_version=2 instead of the
// rule-era rules/l4_rules arrays. The agent projects the entries into its
// internal HTTPRule/L4Rule model at decode time, so runtime modules keep
// consuming Snapshot.Rules and Snapshot.L4Rules.
const (
	SnapshotSchemaVersionServices = 2
	// ServiceSnapshotCapability tells the control plane that this agent
	// decodes v2 snapshots. Agents without it receive no new configuration.
	ServiceSnapshotCapability = "service_snapshot_v2"

	ServiceEntryKindHTTP = "http"
	ServiceEntryKindL4   = "l4"
)

// ServiceEntry is one runtime entry of a service in a v2 snapshot.
type ServiceEntry struct {
	HealthCheck *HealthCheck `json:"health_check,omitempty"`

	ID       int              `json:"id"`
	Kind     string           `json:"kind"`
	AgentID  string           `json:"agent_id,omitempty"`
	Revision int64            `json:"revision,omitempty"`
	Enabled  bool             `json:"enabled"`
	Tags     []string         `json:"tags,omitempty"`
	HTTP     *HTTPServiceSpec `json:"http,omitempty"`
	L4       *L4ServiceSpec   `json:"l4,omitempty"`
}

// HTTPServiceSpec is the HTTP runtime field set of a service entry. It mirrors
// HTTPRule without identity and rule-era legacy fields.
type HTTPServiceSpec struct {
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

// L4ServiceSpec is the L4 runtime field set of a service entry. It mirrors
// L4Rule without identity and rule-era legacy fields.
type L4ServiceSpec struct {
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

// ProjectServiceEntries converts v2 service entries into the internal rule
// model: HTTP entries become HTTPRules and L4 entries become L4Rules, in entry
// order. Both results are non-nil.
func ProjectServiceEntries(entries []ServiceEntry) ([]HTTPRule, []L4Rule, error) {
	rules := make([]HTTPRule, 0, len(entries))
	l4Rules := make([]L4Rule, 0, len(entries))
	// Entry IDs come from the shared service/rule ID pool; uniqueness is
	// enforced per kind so historical HTTP and L4 rows sharing a number decode.
	seen := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		if entry.ID <= 0 {
			return nil, nil, fmt.Errorf("service entry id must be positive")
		}
		key := entry.Kind + ":" + strconv.Itoa(entry.ID)
		if _, duplicate := seen[key]; duplicate {
			return nil, nil, fmt.Errorf("service entry %s %d is duplicated", entry.Kind, entry.ID)
		}
		seen[key] = struct{}{}
		tags := append([]string(nil), entry.Tags...)
		switch entry.Kind {
		case ServiceEntryKindHTTP:
			if entry.HTTP == nil || entry.L4 != nil {
				return nil, nil, fmt.Errorf("service entry %d of kind http must carry only an http spec", entry.ID)
			}
			spec := entry.HTTP
			rules = append(rules, HTTPRule{
				HealthCheck: entry.HealthCheck, ID: entry.ID, AgentID: entry.AgentID, Revision: entry.Revision, Enabled: entry.Enabled, Tags: tags,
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
				return nil, nil, fmt.Errorf("service entry %d of kind l4 must carry only an l4 spec", entry.ID)
			}
			spec := entry.L4
			l4Rules = append(l4Rules, L4Rule{
				HealthCheck: entry.HealthCheck, ID: entry.ID, AgentID: entry.AgentID, Revision: entry.Revision, Enabled: entry.Enabled, Tags: tags,
				Name: spec.Name, Protocol: spec.Protocol, ListenHost: spec.ListenHost, ListenPort: spec.ListenPort,
				ListenPortEnd: spec.ListenPortEnd, BackendPortMode: spec.BackendPortMode, Backends: spec.Backends,
				LoadBalancing: spec.LoadBalancing, Tuning: spec.Tuning, RelayLayers: spec.RelayLayers,
				RelayObfs: spec.RelayObfs, ListenMode: spec.ListenMode, SNIHosts: spec.SNIHosts,
				SNIDefault: spec.SNIDefault, EgressProfileID: spec.EgressProfileID, ProxyEntryAuth: spec.ProxyEntryAuth,
				PolicyRef: spec.PolicyRef, AccessLogEnabled: spec.AccessLogEnabled,
			})
		default:
			return nil, nil, fmt.Errorf("service entry %d has unsupported kind %q", entry.ID, entry.Kind)
		}
	}
	return rules, l4Rules, nil
}

// ServiceEntriesFromRules converts the internal rule model back to v2 service
// entries (HTTP entries first). It is the inverse of ProjectServiceEntries and
// is used to persist a v2 snapshot in its wire form. The result is never nil.
func ServiceEntriesFromRules(rules []HTTPRule, l4Rules []L4Rule) []ServiceEntry {
	entries := make([]ServiceEntry, 0, len(rules)+len(l4Rules))
	for _, rule := range rules {
		entries = append(entries, ServiceEntry{
			HealthCheck: rule.HealthCheck, ID: rule.ID, Kind: ServiceEntryKindHTTP, AgentID: rule.AgentID, Revision: rule.Revision,
			Enabled: rule.Enabled, Tags: append([]string(nil), rule.Tags...),
			HTTP: &HTTPServiceSpec{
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
		entries = append(entries, ServiceEntry{
			HealthCheck: rule.HealthCheck, ID: rule.ID, Kind: ServiceEntryKindL4, AgentID: rule.AgentID, Revision: rule.Revision,
			Enabled: rule.Enabled, Tags: append([]string(nil), rule.Tags...),
			L4: &L4ServiceSpec{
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

type snapshotAlias Snapshot

// snapshotV2Wire hides the embedded rule-era arrays: the shallower rules and
// l4_rules fields dominate the embedded ones and are always omitted.
type snapshotV2Wire struct {
	snapshotAlias
	Rules         json.RawMessage `json:"rules,omitempty"`
	L4Rules       json.RawMessage `json:"l4_rules,omitempty"`
	SchemaVersion int             `json:"schema_version"`
	Services      []ServiceEntry  `json:"services"`
}

// MarshalJSON keeps the wire schema a snapshot was decoded with, so persisted
// and hand-over snapshots round-trip through UnmarshalJSON. A v2 snapshot
// whose rule arrays are both absent (a partial heartbeat) omits services.
func (s Snapshot) MarshalJSON() ([]byte, error) {
	if s.SchemaVersion < SnapshotSchemaVersionServices {
		return json.Marshal(snapshotAlias(s))
	}
	wire := snapshotV2Wire{snapshotAlias: snapshotAlias(s), SchemaVersion: SnapshotSchemaVersionServices}
	if s.Rules != nil || s.L4Rules != nil {
		wire.Services = ServiceEntriesFromRules(s.Rules, s.L4Rules)
	}
	return json.Marshal(wire)
}

func (s *Snapshot) UnmarshalJSON(data []byte) error {
	var decoded snapshotAlias
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}

	*s = Snapshot(decoded)
	_, s.agentConfigPresent = fields["agent_config"]
	s.SchemaVersion = 0
	version := 0
	if raw, ok := fields["schema_version"]; ok {
		if err := json.Unmarshal(raw, &version); err != nil {
			return fmt.Errorf("decode snapshot schema_version: %w", err)
		}
	}
	_, hasServices := fields["services"]
	if version == 0 && !hasServices {
		// Rule-era (v1) payload from a control plane that predates services.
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
	s.SchemaVersion = version
	s.Rules, s.L4Rules = nil, nil
	var entries []ServiceEntry
	if raw := fields["services"]; len(raw) > 0 {
		if err := json.Unmarshal(raw, &entries); err != nil {
			return fmt.Errorf("decode snapshot services: %w", err)
		}
	}
	if entries == nil {
		// services absent or null: a partial payload that keeps the previous
		// rule set when merged.
		return nil
	}
	rules, l4Rules, err := ProjectServiceEntries(entries)
	if err != nil {
		return err
	}
	s.Rules, s.L4Rules = rules, l4Rules
	return nil
}
