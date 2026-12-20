package pluginsdk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	EnvPluginHostEndpoint      = "NRE_PLUGIN_HOST_ENDPOINT"
	HeaderPluginHostCredential = "X-NRE-Plugin-Host-Credential"
	PluginHostCallPath         = "/nre.plugin.host.v1/call"
	PluginHostPayloadMaxBytes  = 1 << 20

	HostRuntimePluginCall       = "plugin.call"
	HostRuntimeHTTPRule         = "http.rule"
	HostRuntimeHTTPBackendOffer = "http.backend-offer"
	HostRuntimeL4Rule           = "l4.rule"
	HostRuntimeChannelReverse   = "channel.reverse"
	HostRuntimeEventEmit         = "event.emit"
	HostRuntimeInstanceConfig    = "instance.config"
	HostRuntimeEventList         = "event.list"
	HostRuntimePolicyStateManage = "policy.state.manage"
	HTTPBackendOfferCatalogKey   = "http.backend-offers"
)

type HostRuntimeCall struct {
	Operation   string          `json:"operation"`
	OperationID string          `json:"operation_id,omitempty"`
	Payload     json.RawMessage `json:"payload,omitempty"`
}

func (call HostRuntimeCall) Validate() error {
	if err := ValidatePolicyIdentity(call.Operation); err != nil {
		return fmt.Errorf("host runtime operation: %w", err)
	}
	if call.OperationID != "" {
		if err := ValidatePolicyIdentity(call.OperationID); err != nil {
			return fmt.Errorf("host runtime operation id: %w", err)
		}
	}
	if len(call.Payload) > PluginHostPayloadMaxBytes || (len(call.Payload) > 0 && !json.Valid(call.Payload)) {
		return errors.New("host runtime payload is invalid or exceeds the canonical bound")
	}
	return nil
}

type HostRuntimeResponse struct {
	Payload json.RawMessage `json:"payload,omitempty"`
	Error   *RuntimeError   `json:"error,omitempty"`
}

func (response HostRuntimeResponse) Validate() error {
	if len(response.Payload) > PluginHostPayloadMaxBytes || (len(response.Payload) > 0 && !json.Valid(response.Payload)) {
		return errors.New("host runtime response payload is invalid or exceeds the canonical bound")
	}
	if (len(response.Payload) == 0) == (response.Error == nil) {
		return errors.New("host runtime response must contain exactly one payload or error result")
	}
	if response.Error != nil {
		if err := response.Error.Validate(); err != nil {
			return err
		}
	}
	return nil
}

type HostRuntimeClient struct {
	client     *http.Client
	credential string
}

func NewHostRuntimeClientFromEnvironment() (*HostRuntimeClient, error) {
	return NewHostRuntimeClient(os.Getenv(EnvPluginHostEndpoint), os.Getenv("NRE_PLUGIN_COOKIE_FILE"))
}

func NewHostRuntimeClient(endpoint, cookieFile string) (*HostRuntimeClient, error) {
	endpoint = strings.TrimSpace(endpoint)
	if endpoint == "" {
		return nil, errors.New("plugin host runtime endpoint is unavailable")
	}
	network, address, ok := strings.Cut(endpoint, ":")
	if !ok || network != "unix" || strings.TrimSpace(address) == "" {
		return nil, errors.New("plugin host runtime endpoint is invalid")
	}
	credential, err := os.ReadFile(strings.TrimSpace(cookieFile))
	if err != nil || strings.TrimSpace(string(credential)) == "" {
		return nil, errors.New("plugin host runtime credential is unavailable")
	}
	transport := &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}}
	return &HostRuntimeClient{
		client:     &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		credential: strings.TrimSpace(string(credential)),
	}, nil
}

func (client *HostRuntimeClient) Call(ctx context.Context, call HostRuntimeCall, result any) error {
	if client == nil || client.client == nil || strings.TrimSpace(client.credential) == "" {
		return errors.New("plugin host runtime client is unavailable")
	}
	if err := call.Validate(); err != nil {
		return err
	}
	body, err := json.Marshal(call)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://plugin-host"+PluginHostCallPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(HeaderPluginHostCredential, client.credential)
	response, err := client.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	encoded, err := io.ReadAll(io.LimitReader(response.Body, PluginHostPayloadMaxBytes+4096))
	if err != nil {
		return err
	}
	if len(encoded) > PluginHostPayloadMaxBytes+2048 {
		return errors.New("plugin host runtime response exceeds the canonical bound")
	}
	// Admission rejection precedes the host's JSON dispatcher. Preserve its
	// retry semantics even when net/http emits a plain-text busy response.
	if response.StatusCode == http.StatusTooManyRequests {
		return &RuntimeError{Code: ErrorResourceExhausted, Message: "plugin host runtime admission is busy", Retryable: true}
	}
	var wire HostRuntimeResponse
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&wire); err != nil {
		return fmt.Errorf("decode plugin host runtime response: %w", err)
	}
	if err := ensureJSONDecoderEOF(decoder); err != nil {
		return fmt.Errorf("decode plugin host runtime response: %w", err)
	}
	if err := wire.Validate(); err != nil {
		return err
	}
	if wire.Error != nil {
		return wire.Error
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("plugin host runtime returned status %d", response.StatusCode)
	}
	if result == nil || len(wire.Payload) == 0 {
		return nil
	}
	decoder = json.NewDecoder(bytes.NewReader(wire.Payload))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(result); err != nil {
		return fmt.Errorf("decode plugin host runtime payload: %w", err)
	}
	return nil
}

func ensureJSONDecoderEOF(decoder *json.Decoder) error {
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
}

// PluginCallRequest is the opaque control-plane → Agent execution-face
// envelope. Hosts must forward Name and Payload without interpreting them.
type PluginCallRequest struct {
	AgentID string          `json:"agent_id"`
	Name    string          `json:"name"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

func (request PluginCallRequest) Validate() error {
	if err := ValidatePolicyIdentity(request.AgentID); err != nil {
		return fmt.Errorf("plugin.call agent id: %w", err)
	}
	if err := ValidatePolicyIdentity(request.Name); err != nil {
		return fmt.Errorf("plugin.call name: %w", err)
	}
	if len(request.Payload) > PluginHostPayloadMaxBytes || (len(request.Payload) > 0 && !json.Valid(request.Payload)) {
		return errors.New("plugin.call payload is invalid or exceeds the canonical bound")
	}
	return nil
}

// EncodePluginCallPayload encodes the opaque inner plugin.call payload.
func EncodePluginCallPayload(inner any) (json.RawMessage, error) {
	switch typed := inner.(type) {
	case nil:
		return nil, nil
	case json.RawMessage:
		return typed, nil
	case []byte:
		return typed, nil
	default:
		return json.Marshal(typed)
	}
}

// NewPluginCallRequest builds the canonical control-plane → Agent envelope.
func NewPluginCallRequest(agentID, name string, inner any) (PluginCallRequest, error) {
	payload, err := EncodePluginCallPayload(inner)
	if err != nil {
		return PluginCallRequest{}, err
	}
	request := PluginCallRequest{AgentID: agentID, Name: name, Payload: payload}
	if err := request.Validate(); err != nil {
		return PluginCallRequest{}, err
	}
	return request, nil
}

const (
	HTTPRuleActionCreate  = "create"
	HTTPRuleActionCutover = "cutover"
	HTTPRuleActionList    = "list"
	HTTPRuleActionDelete  = "delete"
)

// HTTPRuleRequest creates, lists, switches, or deletes a control-plane HTTP rule.
// Cutover with an empty RuleRef is an explicit error and must not rewrite
// other rules. Delete requires a legal RuleRef and does not accept domain or
// port. Create Domain accepts a hostname or an http(s) URL; the host
// normalizes by stripping a path and preserving the frontend scheme.
// Overlay is cutover-only: create, list, and delete must not carry it.
type HTTPRuleRequest struct {
	Action  string          `json:"action"`
	AgentID string          `json:"agent_id,omitempty"`
	Domain  string          `json:"domain,omitempty"`
	Port    int             `json:"port,omitempty"`
	RuleRef string          `json:"rule_ref,omitempty"`
	Overlay json.RawMessage `json:"overlay,omitempty"`
}

func (request HTTPRuleRequest) Validate() error {
	switch request.Action {
	case HTTPRuleActionCreate:
		if err := ValidatePolicyIdentity(request.AgentID); err != nil {
			return fmt.Errorf("http.rule agent id: %w", err)
		}
		if _, err := NormalizeHTTPRuleFrontend(request.Domain); err != nil {
			return errors.New("http.rule domain is invalid")
		}
		if request.Port <= 0 || request.Port > 65535 {
			return errors.New("http.rule port is invalid")
		}
		if strings.TrimSpace(request.RuleRef) != "" {
			return errors.New("http.rule create does not accept rule_ref")
		}
		if len(request.Overlay) > 0 {
			return errors.New("http.rule create does not accept overlay")
		}
		return nil
	case HTTPRuleActionCutover:
		if strings.TrimSpace(request.RuleRef) == "" {
			return errors.New("http.rule cutover rule_ref is required")
		}
		if err := ValidatePolicyIdentity(request.RuleRef); err != nil {
			return fmt.Errorf("http.rule rule_ref: %w", err)
		}
		if request.AgentID != "" {
			if err := ValidatePolicyIdentity(request.AgentID); err != nil {
				return fmt.Errorf("http.rule agent id: %w", err)
			}
		}
		if request.Domain != "" {
			if _, err := NormalizeHTTPRuleFrontend(request.Domain); err != nil {
				return errors.New("http.rule domain is invalid")
			}
		}
		if request.Port < 0 || request.Port > 65535 {
			return errors.New("http.rule port is invalid")
		}
		return validateHostRuntimeRawJSON("http.rule overlay", request.Overlay, false)
	case HTTPRuleActionDelete:
		if strings.TrimSpace(request.RuleRef) == "" {
			return errors.New("http.rule delete rule_ref is required")
		}
		if err := ValidatePolicyIdentity(request.RuleRef); err != nil {
			return fmt.Errorf("http.rule rule_ref: %w", err)
		}
		if request.AgentID != "" {
			if err := ValidatePolicyIdentity(request.AgentID); err != nil {
				return fmt.Errorf("http.rule agent id: %w", err)
			}
		}
		if request.Domain != "" || request.Port != 0 {
			return errors.New("http.rule delete does not accept domain or port")
		}
		if len(request.Overlay) > 0 {
			return errors.New("http.rule delete does not accept overlay")
		}
		return nil
	case HTTPRuleActionList:
		if err := ValidatePolicyIdentity(request.AgentID); err != nil {
			return fmt.Errorf("http.rule agent id: %w", err)
		}
		if request.Domain != "" || request.Port != 0 || strings.TrimSpace(request.RuleRef) != "" {
			return errors.New("http.rule list does not accept domain, port, or rule_ref")
		}
		if len(request.Overlay) > 0 {
			return errors.New("http.rule list does not accept overlay")
		}
		return nil
	default:
		return fmt.Errorf("http.rule action %q is unsupported", request.Action)
	}
}

// PolicyRef is the host-published HTTP rule policy attachment, including an
// optional overlay such as WAF observe/deny mode.
type PolicyRef struct {
	ID      string          `json:"id"`
	Overlay json.RawMessage `json:"overlay,omitempty"`
}

// HTTPRuleListItem is one host-owned HTTP rule as returned by http.rule list.
type HTTPRuleListItem struct {
	RuleRef     string     `json:"rule_ref"`
	FrontendURL string     `json:"frontend_url"`
	Backend     string     `json:"backend"`
	Enabled     bool       `json:"enabled"`
	PolicyRef   *PolicyRef `json:"policy_ref,omitempty"`
}

// HTTPRuleListResponse is the http.rule list payload.
type HTTPRuleListResponse struct {
	Rules []HTTPRuleListItem `json:"rules"`
}

// InstanceConfigRequest writes committed plugin instance configuration.
type InstanceConfigRequest struct {
	Config json.RawMessage `json:"config"`
}

func (request InstanceConfigRequest) Validate() error {
	return validateHostRuntimeRawJSON("instance.config", request.Config, true)
}

// InstanceConfigResponse reports whether instance configuration was stored.
type InstanceConfigResponse struct {
	Stored bool `json:"stored"`
}

// EventListRequest lists recent host policy/audit events for the calling plugin.
type EventListRequest struct {
	AgentID     string `json:"agent_id"`
	Code        string `json:"code,omitempty"`
	Path        string `json:"path,omitempty"`
	Disposition string `json:"disposition,omitempty"`
	Since       string `json:"since,omitempty"`
	Until       string `json:"until,omitempty"`
	Limit       int    `json:"limit,omitempty"`
	Cursor      string `json:"cursor,omitempty"`
}

func (request EventListRequest) Validate() error {
	if err := ValidatePolicyIdentity(request.AgentID); err != nil {
		return fmt.Errorf("event.list agent id: %w", err)
	}
	if request.Code != "" {
		if err := ValidatePolicyIdentity(request.Code); err != nil {
			return fmt.Errorf("event.list code: %w", err)
		}
	}
	if request.Path != "" {
		if len(request.Path) > 512 || strings.ContainsAny(request.Path, "\r\n\x00") {
			return errors.New("event.list path is invalid")
		}
	}
	if request.Disposition != "" {
		if err := ValidatePolicyIdentity(request.Disposition); err != nil {
			return fmt.Errorf("event.list disposition: %w", err)
		}
	}
	if request.Since != "" {
		if _, err := time.Parse(time.RFC3339Nano, request.Since); err != nil {
			return errors.New("event.list since must be RFC3339")
		}
	}
	if request.Until != "" {
		if _, err := time.Parse(time.RFC3339Nano, request.Until); err != nil {
			return errors.New("event.list until must be RFC3339")
		}
	}
	if request.Limit < 0 || request.Limit > 500 {
		return errors.New("event.list limit must be within 0..500")
	}
	if request.Cursor != "" {
		if len(request.Cursor) > 256 || request.Cursor != strings.TrimSpace(request.Cursor) || strings.ContainsAny(request.Cursor, " \t\r\n\x00") {
			return errors.New("event.list cursor is invalid")
		}
	}
	return nil
}

// PolicyEvent is one projected waf.rule_match (or similar) host policy/audit event.
type PolicyEvent struct {
	Context       *PolicyDiagnosticContext `json:"context,omitempty"`
	EventID       string                   `json:"event_id,omitempty"`
	SourceAddress string                   `json:"source_address,omitempty"`
	Site          string                   `json:"site,omitempty"`
	RuleID        string                   `json:"rule_id,omitempty"`
	RuleIDs       string                   `json:"rule_ids,omitempty"`
	Digest        string                   `json:"digest,omitempty"`
	Disposition   string                   `json:"disposition,omitempty"`
	Reason        string                   `json:"reason,omitempty"`
	Code          string                   `json:"code,omitempty"`
	Action        string                   `json:"action,omitempty"`
	CreatedAt     string                   `json:"created_at,omitempty"`
	Path          string                   `json:"path,omitempty"`
	Method        string                   `json:"method,omitempty"`
	Target        string                   `json:"target,omitempty"`
	Category      string                   `json:"category,omitempty"`
	Score         uint32                   `json:"score,omitempty"`
	MatchedSample string                   `json:"matched_sample,omitempty"`
	RequestID     string                   `json:"request_id,omitempty"`
	AgentID       string                   `json:"agent_id,omitempty"`
}

// EventListResponse is the event.list payload.
type EventListResponse struct {
	Events     []PolicyEvent `json:"events"`
	NextCursor string        `json:"next_cursor,omitempty"`
}

const (
	PolicyStateManageActionList   = "list"
	PolicyStateManageActionDelete = "delete"

	PolicyStateManageAllowedKeyPrefix = "waf:ban:"
	PolicyStateManageMaxListLimit     = 200
	PolicyStateManageMaxKeyBytes      = 256
	PolicyStateManageMaxValueBytes    = 4096
)

// PolicyStateManageRequest inspects or removes live bounded atomic-state keys
// owned by the calling plugin instance on one target Agent. Hosts must enforce
// instance-namespace isolation and only permit keys/prefixes starting with
// PolicyStateManageAllowedKeyPrefix ("waf:ban:").
type PolicyStateManageRequest struct {
	Action  string `json:"action"`
	AgentID string `json:"agent_id"`
	Prefix  string `json:"prefix,omitempty"`
	Key     string `json:"key,omitempty"`
	Limit   int    `json:"limit,omitempty"`
}

func (request PolicyStateManageRequest) Validate() error {
	if err := ValidatePolicyIdentity(request.AgentID); err != nil {
		return fmt.Errorf("policy.state.manage agent id: %w", err)
	}
	switch request.Action {
	case PolicyStateManageActionList:
		if err := validatePolicyStateManageKey(request.Prefix, true); err != nil {
			return fmt.Errorf("policy.state.manage list prefix: %w", err)
		}
		if request.Key != "" {
			return errors.New("policy.state.manage list does not accept key")
		}
		if request.Limit < 0 || request.Limit > PolicyStateManageMaxListLimit {
			return fmt.Errorf("policy.state.manage list limit must be within 0..%d", PolicyStateManageMaxListLimit)
		}
		return nil
	case PolicyStateManageActionDelete:
		if err := validatePolicyStateManageKey(request.Key, false); err != nil {
			return fmt.Errorf("policy.state.manage delete key: %w", err)
		}
		if request.Prefix != "" || request.Limit != 0 {
			return errors.New("policy.state.manage delete does not accept prefix or limit")
		}
		return nil
	default:
		return fmt.Errorf("policy.state.manage action %q is unsupported", request.Action)
	}
}

// PolicyStateEntry is one live atomic-state entry returned by policy.state.manage list.
type PolicyStateEntry struct {
	Key   string `json:"key"`
	Value []byte `json:"value,omitempty"`
	TTLMs uint64 `json:"ttl_ms"`
}

func (entry PolicyStateEntry) Validate() error {
	if err := validatePolicyStateManageKey(entry.Key, false); err != nil {
		return fmt.Errorf("policy.state.manage entry key: %w", err)
	}
	if len(entry.Value) > PolicyStateManageMaxValueBytes {
		return errors.New("policy.state.manage entry value exceeds the canonical bound")
	}
	return nil
}

// PolicyStateManageResponse is the policy.state.manage payload.
type PolicyStateManageResponse struct {
	Entries   []PolicyStateEntry `json:"entries,omitempty"`
	Truncated bool               `json:"truncated,omitempty"`
	Deleted   bool               `json:"deleted,omitempty"`
}

func (response PolicyStateManageResponse) Validate() error {
	if len(response.Entries) > PolicyStateManageMaxListLimit {
		return errors.New("policy.state.manage entries exceed the canonical bound")
	}
	for _, entry := range response.Entries {
		if err := entry.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (client *HostRuntimeClient) ManagePolicyState(ctx context.Context, request PolicyStateManageRequest) (PolicyStateManageResponse, error) {
	if err := request.Validate(); err != nil {
		return PolicyStateManageResponse{}, err
	}
	payload, err := json.Marshal(request)
	if err != nil {
		return PolicyStateManageResponse{}, err
	}
	var response PolicyStateManageResponse
	if err := client.Call(ctx, HostRuntimeCall{
		Operation: HostRuntimePolicyStateManage,
		Payload:   payload,
	}, &response); err != nil {
		return PolicyStateManageResponse{}, err
	}
	if err := response.Validate(); err != nil {
		return PolicyStateManageResponse{}, err
	}
	return response, nil
}

func validatePolicyStateManageKey(value string, allowBarePrefix bool) error {
	if value == "" || value != strings.TrimSpace(value) || len(value) > PolicyStateManageMaxKeyBytes || strings.ContainsAny(value, " \t\r\n\x00") {
		return errors.New("key is invalid")
	}
	if !strings.HasPrefix(value, PolicyStateManageAllowedKeyPrefix) {
		return fmt.Errorf("key must start with %q", PolicyStateManageAllowedKeyPrefix)
	}
	if !allowBarePrefix && len(value) == len(PolicyStateManageAllowedKeyPrefix) {
		return errors.New("key must include a suffix after the allowed prefix")
	}
	return nil
}

func validateHostRuntimeRawJSON(field string, raw json.RawMessage, required bool) error {
	if len(raw) == 0 {
		if required {
			return fmt.Errorf("%s is required", field)
		}
		return nil
	}
	if len(raw) > PluginHostPayloadMaxBytes || !json.Valid(raw) {
		return fmt.Errorf("%s is invalid or exceeds the canonical bound", field)
	}
	return nil
}

// NormalizeHTTPRuleFrontend accepts a hostname or an http(s) URL, strips any
// path/query/fragment, and returns a canonical frontend URL. A bare hostname
// becomes an http frontend; an https:// input keeps an HTTPS frontend.
func NormalizeHTTPRuleFrontend(domain string) (string, error) {
	if domain == "" || domain != strings.TrimSpace(domain) || strings.ContainsAny(domain, "\r\n\x00") {
		return "", errors.New("http.rule domain is invalid")
	}
	scheme := "http"
	host := domain
	lower := strings.ToLower(domain)
	switch {
	case strings.HasPrefix(lower, "https://"):
		scheme = "https"
		host = domain[len("https://"):]
	case strings.HasPrefix(lower, "http://"):
		scheme = "http"
		host = domain[len("http://"):]
	case strings.Contains(domain, "://"):
		return "", errors.New("http.rule domain is invalid")
	}
	if cut := strings.IndexAny(host, "/?#"); cut >= 0 {
		if cut == 0 {
			return "", errors.New("http.rule domain is invalid")
		}
		host = host[:cut]
	}
	host = strings.TrimSpace(host)
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " \r\n\x00/") {
		return "", errors.New("http.rule domain is invalid")
	}
	frontend := scheme + "://" + host
	parsed, err := url.Parse(frontend)
	if err != nil || parsed == nil || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("http.rule domain is invalid")
	}
	if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		return "", errors.New("http.rule domain is invalid")
	}
	return strings.ToLower(parsed.Scheme) + "://" + parsed.Host, nil
}

const (
	L4RuleActionCreate  = "create"
	L4RuleActionUpdate  = "update"
	L4RuleActionEnable  = "enable"
	L4RuleActionDisable = "disable"
	L4RuleActionDelete  = "delete"

	L4RuleProtocolTCP = "tcp"
	L4RuleProtocolUDP = "udp"

	L4RuleMaxIPACLCIDRs          = 64
	L4RuleMaxSNIHosts            = 64
	L4RuleMaxTrustedPeers        = 64
	L4RuleMaxConnectionsLimit    = 1000000
	L4RuleMaxIdleTimeoutSeconds  = 86400

	AgentCapabilityChannelReverseV2 = "channel.reverse.v2"
	AgentCapabilityL4RuleACLV1      = "l4.rule.acl.v1"
)

// L4RuleBackend is one host:port target of a host-managed L4 rule.
type L4RuleBackend struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

// L4RuleLoadBalancing selects the backend selection strategy.
type L4RuleLoadBalancing struct {
	Strategy string `json:"strategy"`
}

// L4RuleProxyProtocolTuning controls PROXY protocol decode/send behavior.
type L4RuleProxyProtocolTuning struct {
	Decode       bool     `json:"decode"`
	Send         bool     `json:"send"`
	TrustedPeers []string `json:"trusted_peers,omitempty"`
}

// L4RuleIPACL configures inline source IP allow/deny CIDR rules for an L4 rule.
// Deny rules take precedence over Allow rules; when AllowCIDRs is non-empty,
// only clients matching AllowCIDRs and not matching DenyCIDRs are admitted.
type L4RuleIPACL struct {
	AllowCIDRs []string `json:"allow_cidrs,omitempty"`
	DenyCIDRs  []string `json:"deny_cidrs,omitempty"`
}

// L4RuleLimits bounds per-rule concurrency and idle connection/session lifetime.
type L4RuleLimits struct {
	MaxConnections     int `json:"max_connections,omitempty"`
	IdleTimeoutSeconds int `json:"idle_timeout_seconds,omitempty"`
}

// L4RuleTuning carries optional per-rule behavior tuning.
type L4RuleTuning struct {
	ProxyProtocol L4RuleProxyProtocolTuning `json:"proxy_protocol"`
}

// L4RuleRequest drives the full lifecycle of a host-managed L4 rule. Create
// and update carry the rule specification; enable, disable, and delete
// address an existing rule by RuleRef only. The rule stays host-owned and is
// attributed to the calling plugin.
//
// Pointer-typed optional fields such as SNIHosts, SNIDefault, AccessLogEnabled,
// Tuning, IPACL, and Limits omit themselves when nil (preserving existing values
// on update and remaining wire-compatible with legacy hosts) while allowing
// explicit clears such as &[]string{}, &false, &L4RuleIPACL{}, or &L4RuleLimits{}.
type L4RuleRequest struct {
	Action           string               `json:"action"`
	AgentID          string               `json:"agent_id,omitempty"`
	Name             string               `json:"name,omitempty"`
	Protocol         string               `json:"protocol,omitempty"`
	ListenHost       string               `json:"listen_host,omitempty"`
	ListenPort       int                  `json:"listen_port,omitempty"`
	Backends         []L4RuleBackend      `json:"backends,omitempty"`
	LoadBalancing    *L4RuleLoadBalancing `json:"load_balancing,omitempty"`
	Tuning           *L4RuleTuning        `json:"tuning,omitempty"`
	RelayLayers      [][]int              `json:"relay_layers,omitempty"`
	RelayObfs        bool                 `json:"relay_obfs,omitempty"`
	ListenMode       string               `json:"listen_mode,omitempty"`
	SNIHosts         *[]string            `json:"sni_hosts,omitempty"`
	SNIDefault       *bool                `json:"sni_default,omitempty"`
	AccessLogEnabled *bool                `json:"access_log_enabled,omitempty"`
	IPACL            *L4RuleIPACL         `json:"ip_acl,omitempty"`
	Limits           *L4RuleLimits        `json:"limits,omitempty"`
	EgressProfileID  *int                 `json:"egress_profile_id,omitempty"`
	Enabled          *bool                `json:"enabled,omitempty"`
	Tags             []string             `json:"tags,omitempty"`
	RuleRef          string               `json:"rule_ref,omitempty"`
}

func (request L4RuleRequest) Validate() error {
	if err := validateL4RuleRef("l4.rule", request.Action, request.RuleRef); err != nil {
		return err
	}
	if request.AgentID != "" {
		if err := ValidatePolicyIdentity(request.AgentID); err != nil {
			return fmt.Errorf("l4.rule agent id: %w", err)
		}
	}
	switch request.Action {
	case L4RuleActionCreate:
		if request.AgentID == "" {
			return errors.New("l4.rule create agent id is required")
		}
		return request.validateSpec()
	case L4RuleActionUpdate:
		return request.validateSpec()
	case L4RuleActionEnable, L4RuleActionDisable, L4RuleActionDelete:
		return nil
	default:
		return fmt.Errorf("l4.rule action %q is unsupported", request.Action)
	}
}

func validateL4RuleRef(operation, action, ruleRef string) error {
	switch action {
	case L4RuleActionCreate:
		if strings.TrimSpace(ruleRef) != "" {
			return fmt.Errorf("%s create does not accept rule_ref", operation)
		}
		return nil
	case L4RuleActionUpdate, L4RuleActionEnable, L4RuleActionDisable, L4RuleActionDelete:
		if strings.TrimSpace(ruleRef) == "" {
			return fmt.Errorf("%s %s rule_ref is required", operation, action)
		}
		if err := ValidatePolicyIdentity(ruleRef); err != nil {
			return fmt.Errorf("%s rule_ref: %w", operation, err)
		}
		return nil
	default:
		return nil
	}
}

func (request L4RuleRequest) validateSpec() error {
	switch request.Protocol {
	case "":
		if request.Action == L4RuleActionCreate {
			return errors.New("l4.rule protocol is required")
		}
	case L4RuleProtocolTCP, L4RuleProtocolUDP:
	default:
		return fmt.Errorf("l4.rule protocol %q is unsupported", request.Protocol)
	}
	if request.ListenPort < 0 || request.ListenPort > 65535 {
		return errors.New("l4.rule listen port is invalid")
	}
	if request.Action == L4RuleActionCreate && request.ListenPort == 0 {
		return errors.New("l4.rule listen port is required")
	}
	if err := validateL4RuleEndpoint("l4.rule listen host", request.ListenHost, true); err != nil {
		return err
	}
	if err := validateL4RuleName(request.Name); err != nil {
		return err
	}
	for _, backend := range request.Backends {
		if err := validateL4RuleEndpoint("l4.rule backend host", backend.Host, false); err != nil {
			return err
		}
		if backend.Port <= 0 || backend.Port > 65535 {
			return errors.New("l4.rule backend port is invalid")
		}
	}
	if request.LoadBalancing != nil && request.LoadBalancing.Strategy != "" {
		if err := ValidatePolicyIdentity(request.LoadBalancing.Strategy); err != nil {
			return fmt.Errorf("l4.rule load balancing strategy: %w", err)
		}
	}
	if request.ListenMode != "" {
		if err := ValidatePolicyIdentity(request.ListenMode); err != nil {
			return fmt.Errorf("l4.rule listen mode: %w", err)
		}
	}
	if request.Tuning != nil {
		if err := validateCIDRList("l4.rule proxy_protocol trusted_peers", request.Tuning.ProxyProtocol.TrustedPeers, L4RuleMaxTrustedPeers); err != nil {
			return err
		}
	}
	hasActiveSNI := (request.SNIHosts != nil && len(*request.SNIHosts) > 0) || (request.SNIDefault != nil && *request.SNIDefault)
	if hasActiveSNI {
		if request.Protocol == L4RuleProtocolUDP {
			return errors.New("l4.rule sni requires tcp protocol")
		}
		if request.ListenMode != "" && !strings.EqualFold(request.ListenMode, "tls_sni") {
			return errors.New("l4.rule sni requires listen_mode tls_sni")
		}
	}
	if request.SNIHosts != nil {
		if len(*request.SNIHosts) > L4RuleMaxSNIHosts {
			return fmt.Errorf("l4.rule sni_hosts exceeds limit of %d", L4RuleMaxSNIHosts)
		}
		for _, host := range *request.SNIHosts {
			if err := validateL4SNIHost(host); err != nil {
				return err
			}
		}
	}
	if request.IPACL != nil {
		if err := validateCIDRList("l4.rule ip_acl allow_cidrs", request.IPACL.AllowCIDRs, L4RuleMaxIPACLCIDRs); err != nil {
			return err
		}
		if err := validateCIDRList("l4.rule ip_acl deny_cidrs", request.IPACL.DenyCIDRs, L4RuleMaxIPACLCIDRs); err != nil {
			return err
		}
	}
	if request.Limits != nil {
		if request.Limits.MaxConnections < 0 || request.Limits.MaxConnections > L4RuleMaxConnectionsLimit {
			return fmt.Errorf("l4.rule limits max_connections must be within 0..%d", L4RuleMaxConnectionsLimit)
		}
		if request.Limits.IdleTimeoutSeconds < 0 || request.Limits.IdleTimeoutSeconds > L4RuleMaxIdleTimeoutSeconds {
			return fmt.Errorf("l4.rule limits idle_timeout_seconds must be within 0..%d", L4RuleMaxIdleTimeoutSeconds)
		}
	}
	if request.EgressProfileID != nil && *request.EgressProfileID <= 0 {
		return errors.New("l4.rule egress profile id is invalid")
	}
	for _, layer := range request.RelayLayers {
		for _, hop := range layer {
			if hop <= 0 {
				return errors.New("l4.rule relay layer hop is invalid")
			}
		}
	}
	for _, tag := range request.Tags {
		if err := validateL4RuleTag(tag); err != nil {
			return err
		}
	}
	return nil
}

func validateL4RuleName(name string) error {
	if name == "" {
		return nil
	}
	if name != strings.TrimSpace(name) || len(name) > 128 || strings.ContainsAny(name, "\r\n\x00") {
		return errors.New("l4.rule name is invalid")
	}
	return nil
}

func validateL4RuleEndpoint(field, host string, optional bool) error {
	if host == "" {
		if optional {
			return nil
		}
		return fmt.Errorf("%s is required", field)
	}
	if host != strings.TrimSpace(host) || len(host) > 253 || strings.ContainsAny(host, "\r\n\x00 /") {
		return fmt.Errorf("%s is invalid", field)
	}
	return nil
}

func validateL4RuleTag(tag string) error {
	if tag == "" || tag != strings.TrimSpace(tag) || len(tag) > 128 || strings.ContainsAny(tag, "\r\n\x00") {
		return errors.New("l4.rule tag is invalid")
	}
	return nil
}

func validateCIDRList(field string, entries []string, limit int) error {
	if len(entries) > limit {
		return fmt.Errorf("%s exceeds limit of %d", field, limit)
	}
	for _, entry := range entries {
		if entry == "" || entry != strings.TrimSpace(entry) || strings.ContainsAny(entry, "\r\n\x00 \t") {
			return fmt.Errorf("%s entry %q is invalid", field, entry)
		}
		if _, err := netip.ParsePrefix(entry); err != nil {
			if _, addrErr := netip.ParseAddr(entry); addrErr != nil {
				return fmt.Errorf("%s entry %q must be a valid IP or CIDR", field, entry)
			}
		}
	}
	return nil
}

func validateL4SNIHost(raw string) error {
	if raw == "" || raw != strings.TrimSpace(raw) {
		return errors.New("l4.rule sni host is invalid")
	}
	host := strings.ToLower(strings.TrimSuffix(raw, "."))
	if host == "" || len(host) > 253 || strings.ContainsAny(host, " \t\r\n:/\x00") {
		return fmt.Errorf("l4.rule sni host %q is invalid", raw)
	}
	checkHost := host
	if strings.HasPrefix(host, "*.") {
		checkHost = host[2:]
		if checkHost == "" || strings.Contains(checkHost, "*") {
			return fmt.Errorf("l4.rule wildcard sni host %q is invalid", raw)
		}
	} else if strings.Contains(host, "*") {
		return fmt.Errorf("l4.rule wildcard sni host %q must start with '*.'", raw)
	}
	if net.ParseIP(checkHost) != nil {
		return fmt.Errorf("l4.rule sni host %q cannot be an IP address", raw)
	}
	for _, label := range strings.Split(checkHost, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return fmt.Errorf("l4.rule sni host %q is invalid", raw)
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return fmt.Errorf("l4.rule sni host %q is invalid", raw)
			}
		}
	}
	return nil
}

// L4RuleResponse reports the host-owned rule reference after a mutation.
type L4RuleResponse struct {
	RuleRef string `json:"rule_ref"`
	Enabled bool   `json:"enabled,omitempty"`
}

func (response L4RuleResponse) Validate() error {
	if err := ValidatePolicyIdentity(response.RuleRef); err != nil {
		return fmt.Errorf("l4.rule rule_ref: %w", err)
	}
	return nil
}

const (
	ChannelReverseActionEnsure   = "ensure"
	ChannelReverseActionStatus   = "status"
	ChannelReverseActionTeardown = "teardown"
	ChannelReverseActionProbe    = "probe"

	ChannelReverseStateOnline  = "online"
	ChannelReverseStateOffline = "offline"

	ChannelReverseLBStrategyFailover   = "failover"
	ChannelReverseLBStrategyRoundRobin = "round_robin"
	ChannelReverseMaxBackends          = 16
)

// ChannelReverseBackend is one exit-side delivery target for a reverse channel.
type ChannelReverseBackend struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

// ChannelReverseTelemetry reports sanitized live session traffic and RTT metrics.
type ChannelReverseTelemetry struct {
	ActiveConnections int64  `json:"active_connections"`
	BytesIn           int64  `json:"bytes_in"`
	BytesOut          int64  `json:"bytes_out"`
	RTTMS             int64  `json:"rtt_ms,omitempty"`
	LastActiveAt      string `json:"last_active_at,omitempty"`
}

// ChannelReverseBackendHealth reports the outcome of an active exit-side backend probe.
type ChannelReverseBackendHealth struct {
	Reachable     bool   `json:"reachable"`
	LatencyMS     int64  `json:"latency_ms,omitempty"`
	Error         string `json:"error,omitempty"`
	CheckedAt     string `json:"checked_at,omitempty"`
	ActiveBackend string `json:"active_backend,omitempty"`
	Supported     *bool  `json:"supported,omitempty"`
}

// ChannelReverseCapabilities reports which extended features the session's agents support.
type ChannelReverseCapabilities struct {
	Telemetry    bool `json:"telemetry"`
	Probe        bool `json:"probe"`
	MultiBackend bool `json:"multi_backend"`
}

// ChannelReverseRequest manages a host-mediated reverse channel session: the
// exit agent dials out to the entry agent and the host bridges accepted entry
// traffic back over the established channel. Ensure creates or re-attaches a
// session (idempotent on SessionRef), status reports connectivity, probe runs
// an active exit-side backend reachability check, and teardown releases it. An
// optional relay chain routes the channel through host relay listeners.
type ChannelReverseRequest struct {
	Action                string                  `json:"action"`
	SessionRef            string                  `json:"session_ref,omitempty"`
	EntryAgentID          string                  `json:"entry_agent_id,omitempty"`
	ExitAgentID           string                  `json:"exit_agent_id,omitempty"`
	Protocol              string                  `json:"protocol,omitempty"`
	BackendHost           string                  `json:"backend_host,omitempty"`
	BackendPort           int                     `json:"backend_port,omitempty"`
	Backends              []ChannelReverseBackend `json:"backends,omitempty"`
	LoadBalancingStrategy string                  `json:"load_balancing_strategy,omitempty"`
	RelayChain            []int                   `json:"relay_chain,omitempty"`
	IncludeTelemetry      bool                    `json:"include_telemetry,omitempty"`
}

func (request ChannelReverseRequest) Validate() error {
	switch request.Action {
	case ChannelReverseActionEnsure:
		if err := ValidatePolicyIdentity(request.EntryAgentID); err != nil {
			return fmt.Errorf("channel.reverse entry agent id: %w", err)
		}
		if err := ValidatePolicyIdentity(request.ExitAgentID); err != nil {
			return fmt.Errorf("channel.reverse exit agent id: %w", err)
		}
		switch request.Protocol {
		case L4RuleProtocolTCP, L4RuleProtocolUDP:
		default:
			return fmt.Errorf("channel.reverse protocol %q is unsupported", request.Protocol)
		}
		if len(request.Backends) > ChannelReverseMaxBackends {
			return fmt.Errorf("channel.reverse backends exceeds limit of %d", ChannelReverseMaxBackends)
		}
		if len(request.Backends) > 0 {
			for _, backend := range request.Backends {
				if err := validateL4RuleEndpoint("channel.reverse backend host", backend.Host, false); err != nil {
					return err
				}
				if backend.Port <= 0 || backend.Port > 65535 {
					return errors.New("channel.reverse backend port is invalid")
				}
			}
			if request.BackendHost != "" || request.BackendPort != 0 {
				if err := validateL4RuleEndpoint("channel.reverse backend host", request.BackendHost, false); err != nil {
					return err
				}
				if request.BackendPort <= 0 || request.BackendPort > 65535 {
					return errors.New("channel.reverse backend port is invalid")
				}
			}
		} else {
			if err := validateL4RuleEndpoint("channel.reverse backend host", request.BackendHost, false); err != nil {
				return err
			}
			if request.BackendPort <= 0 || request.BackendPort > 65535 {
				return errors.New("channel.reverse backend port is invalid")
			}
		}
		switch request.LoadBalancingStrategy {
		case "", ChannelReverseLBStrategyFailover, ChannelReverseLBStrategyRoundRobin:
		default:
			return fmt.Errorf("channel.reverse load balancing strategy %q is unsupported", request.LoadBalancingStrategy)
		}
		for _, hop := range request.RelayChain {
			if hop <= 0 {
				return errors.New("channel.reverse relay chain hop is invalid")
			}
		}
		if request.SessionRef != "" {
			if err := ValidatePolicyIdentity(request.SessionRef); err != nil {
				return fmt.Errorf("channel.reverse session_ref: %w", err)
			}
		}
		return nil
	case ChannelReverseActionStatus, ChannelReverseActionTeardown:
		if strings.TrimSpace(request.SessionRef) == "" {
			return fmt.Errorf("channel.reverse %s session_ref is required", request.Action)
		}
		if err := ValidatePolicyIdentity(request.SessionRef); err != nil {
			return fmt.Errorf("channel.reverse session_ref: %w", err)
		}
		return nil
	case ChannelReverseActionProbe:
		if strings.TrimSpace(request.SessionRef) == "" {
			return errors.New("channel.reverse probe session_ref is required")
		}
		if err := ValidatePolicyIdentity(request.SessionRef); err != nil {
			return fmt.Errorf("channel.reverse session_ref: %w", err)
		}
		switch request.Protocol {
		case "", L4RuleProtocolTCP, L4RuleProtocolUDP:
		default:
			return fmt.Errorf("channel.reverse protocol %q is unsupported", request.Protocol)
		}
		if len(request.Backends) > ChannelReverseMaxBackends {
			return fmt.Errorf("channel.reverse backends exceeds limit of %d", ChannelReverseMaxBackends)
		}
		for _, backend := range request.Backends {
			if err := validateL4RuleEndpoint("channel.reverse backend host", backend.Host, false); err != nil {
				return err
			}
			if backend.Port <= 0 || backend.Port > 65535 {
				return errors.New("channel.reverse backend port is invalid")
			}
		}
		if request.BackendHost != "" || request.BackendPort != 0 {
			if err := validateL4RuleEndpoint("channel.reverse backend host", request.BackendHost, false); err != nil {
				return err
			}
			if request.BackendPort <= 0 || request.BackendPort > 65535 {
				return errors.New("channel.reverse backend port is invalid")
			}
		}
		return nil
	default:
		return fmt.Errorf("channel.reverse action %q is unsupported", request.Action)
	}
}

// ChannelReverseResponse reports the session reference and its connectivity
// state. The bridge endpoint is the entry-agent loopback address an L4 rule
// backend may point at; it is assigned by the host on ensure.
// Telemetry, BackendHealth, and Capabilities are only populated when the caller
// requests them via IncludeTelemetry=true or Action="probe" to preserve strict
// compatibility with older plugins decoding responses with DisallowUnknownFields.
type ChannelReverseResponse struct {
	SessionRef    string                       `json:"session_ref"`
	State         string                       `json:"state"`
	BridgeHost    string                       `json:"bridge_host,omitempty"`
	BridgePort    int                          `json:"bridge_port,omitempty"`
	LastError     string                       `json:"last_error,omitempty"`
	Telemetry     *ChannelReverseTelemetry     `json:"telemetry,omitempty"`
	BackendHealth *ChannelReverseBackendHealth `json:"backend_health,omitempty"`
	Capabilities  *ChannelReverseCapabilities  `json:"capabilities,omitempty"`
}

func (response ChannelReverseResponse) Validate() error {
	if err := ValidatePolicyIdentity(response.SessionRef); err != nil {
		return fmt.Errorf("channel.reverse session_ref: %w", err)
	}
	switch response.State {
	case ChannelReverseStateOnline, ChannelReverseStateOffline:
	default:
		return fmt.Errorf("channel.reverse state %q is unsupported", response.State)
	}
	if response.BridgeHost != "" {
		if err := validateL4RuleEndpoint("channel.reverse bridge host", response.BridgeHost, false); err != nil {
			return err
		}
		if response.BridgePort <= 0 || response.BridgePort > 65535 {
			return errors.New("channel.reverse bridge port is invalid")
		}
	} else if response.BridgePort != 0 {
		return errors.New("channel.reverse bridge port requires a bridge host")
	}
	if len(response.LastError) > 512 || strings.ContainsAny(response.LastError, "\r\n\x00") {
		return errors.New("channel.reverse last error is not safe host text")
	}
	if response.Telemetry != nil {
		if response.Telemetry.ActiveConnections < 0 || response.Telemetry.BytesIn < 0 || response.Telemetry.BytesOut < 0 || response.Telemetry.RTTMS < 0 {
			return errors.New("channel.reverse telemetry counters must be non-negative")
		}
		if response.Telemetry.LastActiveAt != "" {
			if _, err := time.Parse(time.RFC3339Nano, response.Telemetry.LastActiveAt); err != nil {
				return errors.New("channel.reverse telemetry last_active_at must be RFC3339")
			}
		}
	}
	if response.BackendHealth != nil {
		if response.BackendHealth.LatencyMS < 0 {
			return errors.New("channel.reverse backend_health latency_ms must be non-negative")
		}
		if len(response.BackendHealth.Error) > 512 || strings.ContainsAny(response.BackendHealth.Error, "\r\n\x00") {
			return errors.New("channel.reverse backend_health error is not safe host text")
		}
		if len(response.BackendHealth.ActiveBackend) > 259 || strings.ContainsAny(response.BackendHealth.ActiveBackend, "\r\n\x00 ") {
			return errors.New("channel.reverse backend_health active_backend is invalid")
		}
		if response.BackendHealth.CheckedAt != "" {
			if _, err := time.Parse(time.RFC3339Nano, response.BackendHealth.CheckedAt); err != nil {
				return errors.New("channel.reverse backend_health checked_at must be RFC3339")
			}
		}
	}
	return nil
}
