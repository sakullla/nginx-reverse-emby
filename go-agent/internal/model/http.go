package model

import (
	"encoding/json"

	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type HTTPHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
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

type HTTPBackend = pluginsdk.HTTPBackend

type LoadBalancing struct {
	Strategy string `json:"strategy,omitempty"`
}

type HTTPRule struct {
	HealthCheck *HealthCheck `json:"health_check,omitempty"`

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
	RelayChain          []int                `json:"relay_chain,omitempty"`
	RelayLayers         [][]int              `json:"relay_layers,omitempty"`
	RelayObfs           bool                 `json:"relay_obfs,omitempty"`
	PolicyRef           *PolicyRef           `json:"policy_ref,omitempty"`
	RedirectHTTPToHTTPS bool                 `json:"redirect_http_to_https,omitempty"`
	RedirectHTTPStatus  int                  `json:"redirect_http_status,omitempty"`
	HTTP3Enabled        *bool                `json:"http3_enabled,omitempty"`
	BasicAuth           *HTTPBasicAuth       `json:"basic_auth,omitempty"`
	ResponseHeaders     []HTTPResponseHeader `json:"response_headers,omitempty"`
	SecurityHeaders     *HTTPSecurityHeaders `json:"security_headers,omitempty"`
	CORS                *HTTPCORSConfig      `json:"cors,omitempty"`
	UpstreamTLS         *HTTPUpstreamTLS     `json:"upstream_tls,omitempty"`
	Timeouts            *HTTPTimeouts        `json:"timeouts,omitempty"`
	AccessLogEnabled    *bool                `json:"access_log_enabled,omitempty"`
	Enabled             bool                 `json:"enabled"`
	Tags                []string             `json:"tags,omitempty"`
	Revision            int64                `json:"revision,omitempty"`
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
