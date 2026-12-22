package model

import "encoding/json"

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

	ID              int    `json:"id,omitempty"`
	AgentID         string `json:"agent_id,omitempty"`
	Name            string `json:"name,omitempty"`
	Protocol        string `json:"protocol"`
	ListenHost      string `json:"listen_host"`
	ListenPort      int    `json:"listen_port"`
	ListenPortEnd   int    `json:"listen_port_end,omitempty"`
	BackendPortMode string `json:"backend_port_mode,omitempty"`
	// UpstreamHost is retained only to ignore legacy payloads; runtime uses Backends.
	UpstreamHost string `json:"upstream_host"`
	// UpstreamPort is retained only to ignore legacy payloads; runtime uses Backends.
	UpstreamPort  int           `json:"upstream_port"`
	Backends      []L4Backend   `json:"backends,omitempty"`
	LoadBalancing LoadBalancing `json:"load_balancing,omitempty"`
	Tuning        L4Tuning      `json:"tuning,omitempty"`
	// RelayChain is retained only to ignore legacy payloads; runtime uses RelayLayers.
	RelayChain       []int            `json:"relay_chain,omitempty"`
	RelayLayers      [][]int          `json:"relay_layers,omitempty"`
	RelayObfs        bool             `json:"relay_obfs,omitempty"`
	ListenMode       string           `json:"listen_mode,omitempty"`
	SNIHosts         []string         `json:"sni_hosts,omitempty"`
	SNIDefault       bool             `json:"sni_default,omitempty"`
	EgressProfileID  *int             `json:"egress_profile_id,omitempty"`
	ProxyEntryAuth   L4ProxyEntryAuth `json:"proxy_entry_auth,omitempty"`
	PolicyRef        *PolicyRef       `json:"policy_ref,omitempty"`
	AccessLogEnabled *bool            `json:"access_log_enabled,omitempty"`
	Enabled          bool             `json:"enabled"`
	Tags             []string         `json:"tags,omitempty"`
	Revision         int64            `json:"revision,omitempty"`
}

func (r *L4Rule) UnmarshalJSON(data []byte) error {
	// Older masters runtime-filtered rules but omitted enabled from the persisted payload.
	type wire L4Rule
	decoded := wire{Enabled: true}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*r = L4Rule(decoded)
	return nil
}
