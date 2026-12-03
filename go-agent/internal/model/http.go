package model

import (
	"encoding/json"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type HTTPHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type HTTPBackend = pluginsdk.HTTPBackend

type LoadBalancing struct {
	Strategy string `json:"strategy,omitempty"`
}

type HTTPRule struct {
	ID          int    `json:"id,omitempty"`
	AgentID     string `json:"agent_id,omitempty"`
	FrontendURL string `json:"frontend_url"`
	// BackendURL is retained only to ignore legacy payloads; runtime uses Backends.
	BackendURL           string        `json:"backend_url"`
	Backends             []HTTPBackend `json:"backends,omitempty"`
	LoadBalancing        LoadBalancing `json:"load_balancing,omitempty"`
	ProxyRedirect        bool          `json:"proxy_redirect,omitempty"`
	RillightAcceleration bool          `json:"rillight_acceleration,omitempty"`
	PassProxyHeaders     bool          `json:"pass_proxy_headers,omitempty"`
	UserAgent            string        `json:"user_agent,omitempty"`
	CustomHeaders        []HTTPHeader  `json:"custom_headers,omitempty"`
	EgressProfileID      *int          `json:"egress_profile_id,omitempty"`
	// TrustedProxyRanges is the explicit physical-peer allowlist allowed to
	// contribute X-Forwarded-For source metadata to policy evaluation.
	TrustedProxyRanges []string `json:"trusted_proxy_ranges,omitempty"`
	// RelayChain is retained only to ignore legacy payloads; runtime uses RelayLayers.
	RelayChain  []int      `json:"relay_chain,omitempty"`
	RelayLayers [][]int    `json:"relay_layers,omitempty"`
	RelayObfs   bool       `json:"relay_obfs,omitempty"`
	PolicyRef   *PolicyRef `json:"policy_ref,omitempty"`
	Enabled     bool       `json:"enabled"`
	Tags        []string   `json:"tags,omitempty"`
	Revision    int64      `json:"revision,omitempty"`
}

func (r *HTTPRule) UnmarshalJSON(data []byte) error {
	// Older masters runtime-filtered rules but omitted enabled from the persisted payload.
	type wire HTTPRule
	decoded := wire{Enabled: true}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*r = HTTPRule(decoded)
	return nil
}

type HTTPListener struct {
	Rules []HTTPRule `json:"rules,omitempty"`
}
