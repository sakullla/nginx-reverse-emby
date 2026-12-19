package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

var ErrInvalidArgument = errors.New("invalid argument")
var ErrRuleNotFound = errors.New("rule not found")
var ErrL4Unsupported = errors.New("agent does not support L4 rules")
var ErrL4ACLUnsupported = fmt.Errorf("%w: target agent does not support l4.rule.acl.v1", ErrL4Unsupported)

const (
	redactedProxyPassword    = "xxxxx"
	maxL4PortRangeCount      = 1000
	maxL4IPACLCIDRs          = 64
	maxL4ConnectionsLimit    = 1000000
	maxL4IdleTimeoutSeconds  = 86400
	l4RuleACLV1Capability    = "l4.rule.acl.v1"
	channelReverseV2Cap      = "channel.reverse.v2"
)

type L4Backend struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

type L4LoadBalancing struct {
	Strategy string `json:"strategy"`
}

type L4ProxyProtocolTuning struct {
	Decode       bool     `json:"decode"`
	Send         bool     `json:"send"`
	TrustedPeers []string `json:"trusted_peers,omitempty"`
}

type L4ProxyEntryAuth struct {
	Enabled  bool   `json:"enabled"`
	Username string `json:"username"`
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
	ProxyProtocol L4ProxyProtocolTuning `json:"proxy_protocol"`
	IPACL         *L4IPACL              `json:"ip_acl,omitempty"`
	Limits        *L4Limits             `json:"limits,omitempty"`
}

type L4Rule struct {
	ID              int             `json:"id"`
	AgentID         string          `json:"agent_id"`
	AgentName       string          `json:"agent_name,omitempty"`
	Name            string          `json:"name"`
	Protocol        string          `json:"protocol"`
	ListenHost      string          `json:"listen_host"`
	ListenPort      int             `json:"listen_port"`
	ListenPortEnd   int             `json:"listen_port_end,omitempty"`
	BackendPortMode string          `json:"backend_port_mode,omitempty"`
	UpstreamHost    string          `json:"-"`
	UpstreamPort    int             `json:"-"`
	Backends        []L4Backend     `json:"backends"`
	LoadBalancing   L4LoadBalancing `json:"load_balancing"`
	Tuning          L4Tuning        `json:"tuning"`
	RelayChain      []int           `json:"-"`
	RelayLayers     [][]int         `json:"relay_layers"`
	RelayObfs       bool            `json:"relay_obfs"`
	ListenMode      string          `json:"listen_mode"`
	SNIHosts        []string        `json:"sni_hosts,omitempty"`
	SNIDefault      bool            `json:"sni_default,omitempty"`

	EgressProfileID *int `json:"egress_profile_id,omitempty"`

	ProxyEntryAuth   L4ProxyEntryAuth   `json:"proxy_entry_auth"`
	PolicyRef        *storage.PolicyRef `json:"policy_ref,omitempty"`
	AccessLogEnabled *bool              `json:"access_log_enabled,omitempty"`
	Enabled          bool               `json:"enabled"`
	Tags             []string           `json:"tags"`
	Revision         int                `json:"revision"`
}

type L4RuleInput struct {
	ID              *int             `json:"id,omitempty"`
	Name            *string          `json:"name,omitempty"`
	Protocol        *string          `json:"protocol,omitempty"`
	ListenHost      *string          `json:"listen_host,omitempty"`
	ListenPort      *int             `json:"listen_port,omitempty"`
	ListenPortEnd   *int             `json:"listen_port_end,omitempty"`
	BackendPortMode *string          `json:"backend_port_mode,omitempty"`
	UpstreamHost    *string          `json:"upstream_host,omitempty"`
	UpstreamPort    *int             `json:"upstream_port,omitempty"`
	Backends        *[]L4Backend     `json:"backends,omitempty"`
	LoadBalancing   *L4LoadBalancing `json:"load_balancing,omitempty"`
	Tuning          *L4Tuning        `json:"tuning,omitempty"`
	RelayChain      *[]int           `json:"relay_chain,omitempty"`
	RelayLayers     *[][]int         `json:"relay_layers,omitempty"`
	RelayObfs       *bool            `json:"relay_obfs,omitempty"`
	ListenMode      *string          `json:"listen_mode,omitempty"`
	SNIHosts        *[]string        `json:"sni_hosts,omitempty"`
	SNIDefault      *bool            `json:"sni_default,omitempty"`

	EgressProfileID *int `json:"egress_profile_id,omitempty"`

	ProxyEntryAuth   *L4ProxyEntryAuth  `json:"proxy_entry_auth,omitempty"`
	PolicyRef        *storage.PolicyRef `json:"policy_ref,omitempty"`
	AccessLogEnabled OptionalBool       `json:"access_log_enabled,omitempty"`
	Enabled          *bool              `json:"enabled,omitempty"`
	Tags             *[]string          `json:"tags,omitempty"`
}

func normalizeL4RuleInput(input L4RuleInput, fallback L4Rule, suggestedID int) (L4Rule, error) {
	protocol := strings.ToLower(defaultString(pointerString(input.Protocol), fallback.Protocol))
	if protocol == "" {
		protocol = "tcp"
	}
	if protocol != "tcp" && protocol != "udp" {
		return L4Rule{}, fmt.Errorf("%w: protocol must be tcp or udp", ErrInvalidArgument)
	}

	listenMode := strings.ToLower(strings.TrimSpace(defaultString(pointerString(input.ListenMode), fallback.ListenMode)))
	if listenMode == "" {
		listenMode = "tcp"
	}
	if listenMode != "tcp" && listenMode != "proxy" && listenMode != "tls_sni" {
		return L4Rule{}, fmt.Errorf("%w: listen_mode must be tcp, proxy, or tls_sni", ErrInvalidArgument)
	}
	if listenMode == "proxy" && protocol != "tcp" && protocol != "udp" {
		return L4Rule{}, fmt.Errorf("%w: listen_mode=proxy requires protocol tcp or udp", ErrInvalidArgument)
	}
	if listenMode == "tls_sni" && protocol != "tcp" {
		return L4Rule{}, fmt.Errorf("%w: listen_mode=tls_sni requires protocol tcp", ErrInvalidArgument)
	}

	listenHost := defaultString(pointerString(input.ListenHost), fallback.ListenHost)
	if listenHost == "" {
		listenHost = "0.0.0.0"
	}

	listenPort := fallback.ListenPort
	if input.ListenPort != nil {
		listenPort = *input.ListenPort
	}
	if listenPort < 0 || listenPort > 65535 {
		return L4Rule{}, fmt.Errorf("%w: listen_port must be a valid port", ErrInvalidArgument)
	}
	listenPortEnd := fallback.ListenPortEnd
	if input.ListenPortEnd != nil {
		listenPortEnd = *input.ListenPortEnd
	}
	if listenPortEnd < 0 || listenPortEnd > 65535 {
		return L4Rule{}, fmt.Errorf("%w: listen_port_end must be between 0 and 65535", ErrInvalidArgument)
	}
	if listenPortEnd == listenPort {
		listenPortEnd = 0
	}
	if listenPortEnd > 0 {
		if listenPort == 0 {
			return L4Rule{}, fmt.Errorf("%w: listen_port must be a valid port when listen_port_end is set", ErrInvalidArgument)
		}
		if listenPortEnd < listenPort {
			return L4Rule{}, fmt.Errorf("%w: listen_port_end must be greater than or equal to listen_port", ErrInvalidArgument)
		}
		if listenPortEnd-listenPort+1 > maxL4PortRangeCount {
			return L4Rule{}, fmt.Errorf("%w: listen port range cannot exceed %d ports", ErrInvalidArgument, maxL4PortRangeCount)
		}
		if listenMode == "proxy" {
			return L4Rule{}, fmt.Errorf("%w: listen_mode=proxy does not support port ranges", ErrInvalidArgument)
		}
		if listenMode == "tls_sni" {
			return L4Rule{}, fmt.Errorf("%w: listen_mode=tls_sni does not support port ranges", ErrInvalidArgument)
		}
	}

	backendPortMode := strings.ToLower(strings.TrimSpace(fallback.BackendPortMode))
	if input.BackendPortMode != nil {
		backendPortMode = strings.ToLower(strings.TrimSpace(*input.BackendPortMode))
	}
	switch backendPortMode {
	case "", "offset", "fixed":
	default:
		return L4Rule{}, fmt.Errorf("%w: backend_port_mode must be offset or fixed", ErrInvalidArgument)
	}
	if listenPortEnd == 0 {
		backendPortMode = ""
	} else if backendPortMode == "" {
		backendPortMode = "offset"
	}
	egressProfileID, egressProfileErr := normalizeEgressProfileIDInput(input.EgressProfileID, fallback.EgressProfileID)
	if egressProfileErr != nil {
		return L4Rule{}, egressProfileErr
	}

	id := fallback.ID
	if input.ID != nil && *input.ID > 0 {
		id = *input.ID
	}
	if id <= 0 {
		id = suggestedID
	}

	var backends []L4Backend
	var upstreamHost string
	var upstreamPort int
	var err error

	loadBalancing := normalizeL4LoadBalancingInput(input.LoadBalancing, fallback.LoadBalancing)
	tuning := normalizeL4TuningInput(protocol, input.Tuning, fallback.Tuning)
	tuning.ProxyProtocol.TrustedPeers, err = normalizeTrustedPeerRanges(tuning.ProxyProtocol.TrustedPeers)
	if err != nil {
		return L4Rule{}, err
	}
	if tuning.IPACL != nil {
		allowCIDRs, aclErr := normalizeTrustedPeerRanges(tuning.IPACL.AllowCIDRs)
		if aclErr != nil {
			return L4Rule{}, fmt.Errorf("%w: ip_acl.allow_cidrs: %v", ErrInvalidArgument, aclErr)
		}
		if len(allowCIDRs) > maxL4IPACLCIDRs {
			return L4Rule{}, fmt.Errorf("%w: ip_acl.allow_cidrs exceeds limit of %d", ErrInvalidArgument, maxL4IPACLCIDRs)
		}
		denyCIDRs, aclErr := normalizeTrustedPeerRanges(tuning.IPACL.DenyCIDRs)
		if aclErr != nil {
			return L4Rule{}, fmt.Errorf("%w: ip_acl.deny_cidrs: %v", ErrInvalidArgument, aclErr)
		}
		if len(denyCIDRs) > maxL4IPACLCIDRs {
			return L4Rule{}, fmt.Errorf("%w: ip_acl.deny_cidrs exceeds limit of %d", ErrInvalidArgument, maxL4IPACLCIDRs)
		}
		if len(allowCIDRs) == 0 && len(denyCIDRs) == 0 {
			tuning.IPACL = nil
		} else {
			tuning.IPACL = &L4IPACL{AllowCIDRs: allowCIDRs, DenyCIDRs: denyCIDRs}
		}
	}
	if tuning.Limits != nil {
		if tuning.Limits.MaxConnections < 0 || tuning.Limits.MaxConnections > maxL4ConnectionsLimit {
			return L4Rule{}, fmt.Errorf("%w: limits.max_connections must be between 0 and %d", ErrInvalidArgument, maxL4ConnectionsLimit)
		}
		if tuning.Limits.IdleTimeoutSeconds < 0 || tuning.Limits.IdleTimeoutSeconds > maxL4IdleTimeoutSeconds {
			return L4Rule{}, fmt.Errorf("%w: limits.idle_timeout_seconds must be between 0 and %d", ErrInvalidArgument, maxL4IdleTimeoutSeconds)
		}
		if tuning.Limits.MaxConnections == 0 && tuning.Limits.IdleTimeoutSeconds == 0 {
			tuning.Limits = nil
		}
	}
	policyRef, err := normalizeRulePolicyRef(input.PolicyRef, fallback.PolicyRef)
	if err != nil {
		return L4Rule{}, err
	}

	relayChain := []int{}
	relayLayers := cloneIntLayers(fallback.RelayLayers)
	if input.RelayLayers != nil {
		relayLayers, err = normalizeRelayLayersInput(*input.RelayLayers, protocol)
		if err != nil {
			return L4Rule{}, err
		}
	} else if input.RelayChain != nil {
		return L4Rule{}, fmt.Errorf("%w: relay_chain is legacy; use relay_layers", ErrInvalidArgument)
	}
	proxyEntryAuth := fallback.ProxyEntryAuth
	if input.ProxyEntryAuth != nil {
		proxyEntryAuth = normalizeL4ProxyEntryAuthUpdate(*input.ProxyEntryAuth, fallback.ProxyEntryAuth)
	}
	if listenMode != "proxy" {
		proxyEntryAuth = L4ProxyEntryAuth{}
	}
	proxyEntryMode := listenMode == "proxy"
	if listenPort == 0 {
		return L4Rule{}, fmt.Errorf("%w: listen_port must be a valid port", ErrInvalidArgument)
	}
	backends, upstreamHost, upstreamPort, err = normalizeL4BackendsInput(input, fallback, proxyEntryMode)
	if err != nil {
		if !proxyEntryMode {
			return L4Rule{}, err
		}
		backends = []L4Backend{}
		upstreamHost = ""
		upstreamPort = 0
	}
	if proxyEntryMode {
		backends = []L4Backend{}
		upstreamHost = ""
		upstreamPort = 0
	}
	if listenPortEnd > listenPort && backendPortMode == "offset" {
		span := listenPortEnd - listenPort
		for _, backend := range backends {
			if backend.Port+span > 65535 {
				return L4Rule{}, fmt.Errorf("%w: offset backend port %d+%d exceeds 65535", ErrInvalidArgument, backend.Port, span)
			}
		}
	}
	var sniHosts []string
	var sniDefault bool
	if listenMode == "tls_sni" {
		rawSNIHosts := fallback.SNIHosts
		if input.SNIHosts != nil {
			rawSNIHosts = *input.SNIHosts
		}
		sniHosts, err = normalizeL4SNIHosts(rawSNIHosts)
		if err != nil {
			return L4Rule{}, err
		}
		sniDefault = fallback.SNIDefault
		if input.SNIDefault != nil {
			sniDefault = *input.SNIDefault
		}
		if len(sniHosts) == 0 && !sniDefault {
			return L4Rule{}, fmt.Errorf("%w: listen_mode=tls_sni requires at least one sni_hosts entry or sni_default", ErrInvalidArgument)
		}
	}
	relayObfs := false
	if fallback.ID > 0 {
		relayObfs = fallback.RelayObfs
	}
	if input.RelayObfs != nil {
		relayObfs = *input.RelayObfs
	}
	if relayObfs && protocol != "tcp" {
		relayObfs = false
	}
	if relayObfs && len(relayChain) == 0 && len(relayLayers) == 0 {
		relayObfs = false
	}

	tags := append([]string(nil), fallback.Tags...)
	if input.Tags != nil {
		tags = normalizeTags(*input.Tags)
	}

	enabled := true
	if fallback.ID > 0 {
		enabled = fallback.Enabled
	}
	if input.Enabled != nil {
		enabled = *input.Enabled
	}

	name := strings.TrimSpace(pointerString(input.Name))
	if name == "" {
		name = strings.TrimSpace(fallback.Name)
	}
	if name == "" {
		if listenPortEnd > listenPort {
			name = fmt.Sprintf("%s %d-%d", strings.ToUpper(protocol), listenPort, listenPortEnd)
		} else {
			name = fmt.Sprintf("%s %d", strings.ToUpper(protocol), listenPort)
		}
	}

	accessLogEnabled := copyOptionalBoolValue(fallback.AccessLogEnabled)
	if input.AccessLogEnabled.Set || input.AccessLogEnabled.Value != nil {
		accessLogEnabled = copyOptionalBoolValue(input.AccessLogEnabled.Value)
	}

	return L4Rule{
		ID:               id,
		AgentID:          fallback.AgentID,
		Name:             name,
		Protocol:         protocol,
		ListenHost:       listenHost,
		ListenPort:       listenPort,
		ListenPortEnd:    listenPortEnd,
		BackendPortMode:  backendPortMode,
		UpstreamHost:     upstreamHost,
		UpstreamPort:     upstreamPort,
		Backends:         backends,
		LoadBalancing:    loadBalancing,
		Tuning:           tuning,
		RelayChain:       relayChain,
		RelayLayers:      relayLayers,
		RelayObfs:        relayObfs,
		ListenMode:       listenMode,
		SNIHosts:         sniHosts,
		SNIDefault:       sniDefault,
		EgressProfileID:  egressProfileID,
		ProxyEntryAuth:   proxyEntryAuth,
		PolicyRef:        policyRef,
		AccessLogEnabled: accessLogEnabled,
		Enabled:          enabled,
		Tags:             tags,
		Revision:         fallback.Revision,
	}, nil
}

type l4EgressProfileValidationStore interface {
	egressProfileCapabilityStore
	egressProfileLookupStore
}

func validateL4EgressProfileReferenceForStore(ctx context.Context, cfg config.Config, store l4EgressProfileValidationStore, rule L4Rule) error {
	if rule.EgressProfileID == nil {
		return nil
	}
	if err := authorizeReferencedResource(ctx, store, "egress_profile", strconv.Itoa(*rule.EgressProfileID)); err != nil {
		return err
	}
	profile, err := getEnabledEgressProfile(ctx, store, *rule.EgressProfileID)
	if err != nil {
		return err
	}
	if !egressProfileSupportsL4(profile) {
		return fmt.Errorf("%w: egress profile %d does not support L4 rules", ErrInvalidArgument, profile.ID)
	}
	if strings.EqualFold(rule.Protocol, "udp") && strings.EqualFold(profile.Type, "http") {
		return fmt.Errorf("%w: UDP rules cannot use HTTP egress profiles", ErrInvalidArgument)
	}
	if err := ensureEgressProfileExecutorsSupportCapability(ctx, cfg, store, rule.AgentID, rule.RelayLayers); err != nil {
		return err
	}
	return nil
}

func stringSlicesEqual(a []string, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func normalizeL4BackendsInput(input L4RuleInput, fallback L4Rule, allowEmpty bool) ([]L4Backend, string, int, error) {
	if input.Backends != nil {
		backends := normalizeL4BackendList(*input.Backends)
		if len(backends) == 0 {
			if allowEmpty {
				return []L4Backend{}, "", 0, nil
			}
			return nil, "", 0, fmt.Errorf("%w: at least one valid backend is required", ErrInvalidArgument)
		}
		return backends, "", 0, nil
	}

	if input.UpstreamHost != nil || input.UpstreamPort != nil {
		return nil, "", 0, fmt.Errorf("%w: upstream_host/upstream_port are legacy; use backends", ErrInvalidArgument)
	}

	if len(fallback.Backends) > 0 {
		backends := normalizeL4BackendList(fallback.Backends)
		if len(backends) == 0 {
			if allowEmpty {
				return []L4Backend{}, "", 0, nil
			}
			return nil, "", 0, fmt.Errorf("%w: at least one valid backend is required", ErrInvalidArgument)
		}
		return backends, "", 0, nil
	}

	if allowEmpty {
		return []L4Backend{}, "", 0, nil
	}
	return nil, "", 0, fmt.Errorf("%w: at least one valid backend is required", ErrInvalidArgument)
}

func normalizeL4BackendList(backends []L4Backend) []L4Backend {
	normalized := make([]L4Backend, 0, len(backends))
	for _, backend := range backends {
		host := strings.TrimSpace(backend.Host)
		if host == "" || backend.Port < 1 || backend.Port > 65535 {
			continue
		}
		normalized = append(normalized, L4Backend{Host: host, Port: backend.Port})
	}
	return normalized
}

func normalizeL4LoadBalancingInput(input *L4LoadBalancing, fallback L4LoadBalancing) L4LoadBalancing {
	strategy := fallback.Strategy
	if input != nil {
		strategy = input.Strategy
	}
	strategy = strings.ToLower(strings.TrimSpace(strategy))
	switch strategy {
	case "round_robin", "random", "adaptive":
		// keep explicit strategies
	default:
		strategy = "adaptive"
	}
	return L4LoadBalancing{Strategy: strategy}
}

func normalizeL4TuningInput(protocol string, input *L4Tuning, fallback L4Tuning) L4Tuning {
	tuning := cloneServiceL4Tuning(fallback)
	if input != nil {
		tuning = cloneServiceL4Tuning(*input)
	}
	if protocol == "udp" {
		tuning.ProxyProtocol = L4ProxyProtocolTuning{}
	}
	return tuning
}

func cloneServiceL4Tuning(tuning L4Tuning) L4Tuning {
	out := L4Tuning{
		ProxyProtocol: L4ProxyProtocolTuning{
			Decode:       tuning.ProxyProtocol.Decode,
			Send:         tuning.ProxyProtocol.Send,
			TrustedPeers: append([]string(nil), tuning.ProxyProtocol.TrustedPeers...),
		},
	}
	if tuning.IPACL != nil {
		out.IPACL = &L4IPACL{
			AllowCIDRs: append([]string(nil), tuning.IPACL.AllowCIDRs...),
			DenyCIDRs:  append([]string(nil), tuning.IPACL.DenyCIDRs...),
		}
	}
	if tuning.Limits != nil {
		copyLimits := *tuning.Limits
		out.Limits = &copyLimits
	}
	return out
}

func l4RuleUsesACLOrLimits(rule L4Rule) bool {
	if rule.Tuning.IPACL != nil && (len(rule.Tuning.IPACL.AllowCIDRs) > 0 || len(rule.Tuning.IPACL.DenyCIDRs) > 0) {
		return true
	}
	if rule.Tuning.Limits != nil && (rule.Tuning.Limits.MaxConnections > 0 || rule.Tuning.Limits.IdleTimeoutSeconds > 0) {
		return true
	}
	return false
}

func normalizeL4ProxyEntryAuth(auth L4ProxyEntryAuth) L4ProxyEntryAuth {
	return L4ProxyEntryAuth{
		Enabled:  auth.Enabled,
		Username: strings.TrimSpace(auth.Username),
		Password: auth.Password,
	}
}

func normalizeL4ProxyEntryAuthUpdate(auth L4ProxyEntryAuth, fallback L4ProxyEntryAuth) L4ProxyEntryAuth {
	normalized := normalizeL4ProxyEntryAuth(auth)
	if normalized.Enabled && normalized.Password == "" && fallback.Password != "" {
		normalized.Password = fallback.Password
	}
	return normalized
}

func normalizeProxyURLUpdate(raw string, fallback string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if !hasRedactedProxyPassword(trimmed) {
		return trimmed, nil
	}
	if trimmed == redactProxyURLPassword(fallback) {
		return strings.TrimSpace(fallback), nil
	}
	return "", fmt.Errorf("%w: proxy URL password is redacted; re-enter the password before saving changes", ErrInvalidArgument)
}

func hasRedactedProxyPassword(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.User == nil {
		return false
	}
	password, ok := parsed.User.Password()
	return ok && password == redactedProxyPassword
}

func redactProxyURLPassword(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.User == nil {
		return strings.TrimSpace(raw)
	}
	password, ok := parsed.User.Password()
	if !ok || password == "" {
		return strings.TrimSpace(raw)
	}
	parsed.User = url.UserPassword(parsed.User.Username(), redactedProxyPassword)
	return parsed.String()
}

func validateProxyURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("parse proxy URL: %w", err)
	}
	if parsed.Scheme == "" {
		return fmt.Errorf("proxy URL missing scheme")
	}
	if parsed.Host == "" {
		return fmt.Errorf("proxy URL missing host")
	}
	switch strings.ToLower(parsed.Scheme) {
	case "socks", "socks4", "socks4a", "socks5", "socks5h", "http":
	default:
		return fmt.Errorf("unsupported proxy URL scheme %q", parsed.Scheme)
	}
	host, port, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		return fmt.Errorf("proxy URL must include host and port: %w", err)
	}
	if host == "" {
		return fmt.Errorf("proxy URL missing host")
	}
	if port == "" {
		return fmt.Errorf("proxy URL missing port")
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return fmt.Errorf("proxy URL port must be numeric: %w", err)
	}
	if n < 1 || n > 65535 {
		return fmt.Errorf("proxy URL port out of range")
	}
	return nil
}

func normalizeTags(values []string) []string {
	normalized := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed != "" {
			normalized = append(normalized, trimmed)
		}
	}
	return normalized
}

func ensureUniqueL4Listen(rules []L4Rule, next L4Rule, excludeID int) error {
	if next.Enabled && isUDPProxyEntryRule(next) && !hasSamePortTCPProxyEntry(rules, next, excludeID) {
		return fmt.Errorf("%w: udp proxy entry requires a same-port TCP SOCKS5 proxy entry on the same agent", ErrInvalidArgument)
	}

	nextListenHost := normalizeSnapshotListenHost(effectiveL4ListenHost(next))
	nextListenSpec := formatL4ListenSpec(effectiveL4ListenHost(next), next.ListenPort, next.ListenPortEnd)
	for _, rule := range rules {
		if rule.ID == excludeID {
			continue
		}
		if l4ListenConflicts(rule, next) {
			if isTLSSNIL4Rule(rule) && isTLSSNIL4Rule(next) && normalizeSnapshotListenHost(effectiveL4ListenHost(rule)) == nextListenHost {
				return newConflictError(
					"tls_sni listen %s:%s has conflicting SNI route with rule #%d",
					next.Protocol,
					nextListenSpec,
					rule.ID,
				)
			}
			return newConflictError(
				"listen %s:%s conflicts with rule #%d",
				next.Protocol,
				nextListenSpec,
				rule.ID,
			)
		}
	}
	return nil
}

func validateL4RuleSet(rules []L4Rule) error {
	for _, rule := range rules {
		if !rule.Enabled {
			continue
		}
		if !isUDPProxyEntryRule(rule) {
			continue
		}
		if !hasSamePortTCPProxyEntry(rules, rule, rule.ID) {
			return fmt.Errorf("%w: udp proxy entry requires a same-port TCP SOCKS5 proxy entry on the same agent", ErrInvalidArgument)
		}
	}
	return nil
}

func isUDPProxyEntryRule(rule L4Rule) bool {
	return strings.EqualFold(strings.TrimSpace(rule.ListenMode), "proxy") &&
		strings.EqualFold(strings.TrimSpace(rule.Protocol), "udp")
}

func isTCPProxyControlRule(rule L4Rule) bool {
	return strings.EqualFold(strings.TrimSpace(rule.ListenMode), "proxy") &&
		strings.EqualFold(strings.TrimSpace(rule.Protocol), "tcp")
}

func isTLSSNIL4Rule(rule L4Rule) bool {
	return strings.EqualFold(strings.TrimSpace(rule.ListenMode), "tls_sni") &&
		strings.EqualFold(strings.TrimSpace(rule.Protocol), "tcp")
}

func l4RulePortBounds(rule L4Rule) (int, int) {
	start := rule.ListenPort
	end := rule.ListenPortEnd
	if end <= start {
		end = start
	}
	return start, end
}

func l4RulePortCount(rule L4Rule) int {
	start, end := l4RulePortBounds(rule)
	if start <= 0 || end < start {
		return 1
	}
	return end - start + 1
}

func formatL4ListenSpec(host string, port int, portEnd int) string {
	if portEnd > port {
		return fmt.Sprintf("%s:%d-%d", host, port, portEnd)
	}
	return fmt.Sprintf("%s:%d", host, port)
}

func normalizeL4SNIHosts(hosts []string) ([]string, error) {
	if len(hosts) == 0 {
		return nil, nil
	}
	normalized := make([]string, 0, len(hosts))
	seen := make(map[string]struct{}, len(hosts))
	for _, raw := range hosts {
		host, err := normalizeL4SNIHost(raw)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[host]; dup {
			continue
		}
		seen[host] = struct{}{}
		normalized = append(normalized, host)
	}
	return normalized, nil
}

func normalizeL4SNIHost(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return "", fmt.Errorf("%w: sni_hosts contains an empty hostname", ErrInvalidArgument)
	}
	if len(host) > 253 || strings.ContainsAny(host, " \t\r\n:/") {
		return "", fmt.Errorf("%w: invalid sni hostname %q", ErrInvalidArgument, raw)
	}
	checkHost := host
	if strings.HasPrefix(host, "*.") {
		checkHost = host[2:]
		if checkHost == "" || strings.Contains(checkHost, "*") {
			return "", fmt.Errorf("%w: invalid wildcard sni hostname %q", ErrInvalidArgument, raw)
		}
	} else if strings.Contains(host, "*") {
		return "", fmt.Errorf("%w: wildcard sni hostname must start with '*.' (%q)", ErrInvalidArgument, raw)
	}
	if net.ParseIP(checkHost) != nil {
		return "", fmt.Errorf("%w: sni hostname cannot be an IP address (%q)", ErrInvalidArgument, raw)
	}
	labels := strings.Split(checkHost, ".")
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("%w: invalid sni hostname %q", ErrInvalidArgument, raw)
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return "", fmt.Errorf("%w: invalid sni hostname %q", ErrInvalidArgument, raw)
			}
		}
	}
	return host, nil
}

func l4SNIRoutesConflict(a L4Rule, b L4Rule) bool {
	if a.SNIDefault && b.SNIDefault {
		return true
	}
	if len(a.SNIHosts) == 0 || len(b.SNIHosts) == 0 {
		return false
	}
	seen := make(map[string]struct{}, len(a.SNIHosts))
	for _, host := range a.SNIHosts {
		seen[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))] = struct{}{}
	}
	for _, host := range b.SNIHosts {
		if _, ok := seen[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))]; ok {
			return true
		}
	}
	return false
}

func hasSamePortTCPProxyEntry(rules []L4Rule, next L4Rule, excludeID int) bool {
	for _, rule := range rules {
		if rule.ID == excludeID {
			continue
		}
		if !rule.Enabled || !isTCPProxyControlRule(rule) {
			continue
		}
		if effectiveL4ListenHost(rule) == effectiveL4ListenHost(next) && rule.ListenPort == next.ListenPort {
			return true
		}
	}
	return false
}

func l4ListenConflicts(rule L4Rule, next L4Rule) bool {
	if !strings.EqualFold(strings.TrimSpace(rule.Protocol), strings.TrimSpace(next.Protocol)) {
		return false
	}
	ruleHost := normalizeSnapshotListenHost(effectiveL4ListenHost(rule))
	nextHost := normalizeSnapshotListenHost(effectiveL4ListenHost(next))
	if !snapshotHostsOverlap(ruleHost, nextHost) {
		return false
	}
	rStart, rEnd := l4RulePortBounds(rule)
	nStart, nEnd := l4RulePortBounds(next)
	if rStart > nEnd || nStart > rEnd {
		return false
	}
	if isTLSSNIL4Rule(rule) && isTLSSNIL4Rule(next) && ruleHost == nextHost {
		return l4SNIRoutesConflict(rule, next)
	}
	return true
}

func effectiveL4ListenHost(rule L4Rule) string {
	return strings.TrimSpace(rule.ListenHost)
}

func effectiveL4ListenStack(L4Rule) string {
	return "host"
}

func l4RuleFromRow(row storage.L4RuleRow) L4Rule {
	listenMode := strings.ToLower(strings.TrimSpace(defaultString(row.ListenMode, "tcp")))
	if listenMode == "" {
		listenMode = "tcp"
	}
	proxyEntryAuth := parseL4ProxyEntryAuth(row.ProxyEntryAuthJSON)
	if listenMode != "proxy" {
		proxyEntryAuth = L4ProxyEntryAuth{}
	}

	listenPortEnd := row.ListenPortEnd
	if listenPortEnd <= row.ListenPort {
		listenPortEnd = 0
	}
	backendPortMode := strings.ToLower(strings.TrimSpace(row.BackendPortMode))
	if listenPortEnd == 0 {
		backendPortMode = ""
	}
	var sniHosts []string
	var sniDefault bool
	if listenMode == "tls_sni" {
		sniHosts = parseStringArray(row.SNIHostsJSON)
		sniDefault = row.SNIDefault
	}

	rule := L4Rule{
		ID:              row.ID,
		AgentID:         row.AgentID,
		Name:            row.Name,
		Protocol:        defaultString(row.Protocol, "tcp"),
		ListenHost:      defaultString(row.ListenHost, "0.0.0.0"),
		ListenPort:      row.ListenPort,
		ListenPortEnd:   listenPortEnd,
		BackendPortMode: backendPortMode,
		UpstreamHost:    "",
		UpstreamPort:    0,
		LoadBalancing:   L4LoadBalancing{Strategy: "adaptive"},
		Tuning:          L4Tuning{ProxyProtocol: L4ProxyProtocolTuning{}},
		RelayChain:      []int{},
		RelayLayers:     [][]int{},
		RelayObfs:       row.RelayObfs,
		ListenMode:      listenMode,
		SNIHosts:        sniHosts,
		SNIDefault:      sniDefault,

		EgressProfileID: normalizeOptionalPositiveInt(row.EgressProfileID),

		ProxyEntryAuth:   proxyEntryAuth,
		PolicyRef:        parseRulePolicyRef(row.PolicyRefJSON),
		AccessLogEnabled: copyOptionalBoolValue(row.AccessLogEnabled),
		Enabled:          row.Enabled,
		Tags:             parseStringArray(row.TagsJSON),
		Revision:         row.Revision,
	}

	if backends := parseL4Backends(row.BackendsJSON); len(backends) > 0 {
		rule.Backends = backends
	}

	if lb := parseL4LoadBalancing(row.LoadBalancingJSON); lb.Strategy != "" {
		rule.LoadBalancing = lb
	}
	rule.Tuning = parseL4Tuning(row.TuningJSON)
	rule.RelayChain = []int{}
	rule.RelayLayers = parseIntLayers(row.RelayLayersJSON)
	return rule
}

func l4RulesFromRows(rows []storage.L4RuleRow) []L4Rule {
	rules := make([]L4Rule, 0, len(rows))
	for _, row := range rows {
		if !l4RuleRowSupported(row) {
			continue
		}
		rules = append(rules, l4RuleFromRow(row))
	}
	return rules
}

func l4RuleRowSupported(row storage.L4RuleRow) bool {
	protocol := strings.ToLower(strings.TrimSpace(defaultString(row.Protocol, "tcp")))
	switch strings.ToLower(strings.TrimSpace(defaultString(row.ListenMode, "tcp"))) {
	case "tcp", "proxy":
		return true
	case "tls_sni":
		return protocol == "" || protocol == "tcp"
	default:
		return false
	}
}

func l4RuleToRow(rule L4Rule) storage.L4RuleRow {
	sniHosts := rule.SNIHosts
	if sniHosts == nil {
		sniHosts = []string{}
	}
	return storage.L4RuleRow{
		ID:                rule.ID,
		AgentID:           rule.AgentID,
		Name:              rule.Name,
		Protocol:          rule.Protocol,
		ListenHost:        rule.ListenHost,
		ListenPort:        rule.ListenPort,
		ListenPortEnd:     rule.ListenPortEnd,
		BackendPortMode:   rule.BackendPortMode,
		UpstreamHost:      "",
		UpstreamPort:      0,
		BackendsJSON:      marshalJSON(rule.Backends, "[]"),
		LoadBalancingJSON: marshalJSON(rule.LoadBalancing, `{"strategy":"adaptive"}`),
		TuningJSON:        marshalJSON(rule.Tuning, `{"proxy_protocol":{"decode":false,"send":false}}`),
		RelayChainJSON:    "[]",
		RelayLayersJSON:   marshalJSON(rule.RelayLayers, "[]"),
		RelayObfs:         rule.RelayObfs,
		ListenMode:        defaultString(rule.ListenMode, "tcp"),
		SNIHostsJSON:      marshalJSON(sniHosts, "[]"),
		SNIDefault:        rule.SNIDefault,

		EgressProfileID: normalizeOptionalPositiveInt(rule.EgressProfileID),

		ProxyEntryAuthJSON: marshalJSON(rule.ProxyEntryAuth, "{}"),
		PolicyRefJSON:      marshalJSON(rule.PolicyRef, ""),
		AccessLogEnabled:   copyOptionalBoolValue(rule.AccessLogEnabled),
		Enabled:            rule.Enabled,
		TagsJSON:           marshalJSON(rule.Tags, "[]"),
		Revision:           rule.Revision,
	}
}

func parseL4Backends(raw string) []L4Backend {
	var backends []L4Backend
	if err := json.Unmarshal([]byte(defaultString(raw, "[]")), &backends); err != nil {
		return []L4Backend{}
	}
	return normalizeL4BackendList(backends)
}

func parseL4LoadBalancing(raw string) L4LoadBalancing {
	var lb L4LoadBalancing
	if err := json.Unmarshal([]byte(defaultString(raw, "{}")), &lb); err != nil {
		return L4LoadBalancing{Strategy: "adaptive"}
	}
	return normalizeL4LoadBalancingInput(&lb, L4LoadBalancing{Strategy: "adaptive"})
}

func parseL4Tuning(raw string) L4Tuning {
	var tuning L4Tuning
	if err := json.Unmarshal([]byte(defaultString(raw, "{}")), &tuning); err != nil {
		return L4Tuning{ProxyProtocol: L4ProxyProtocolTuning{}}
	}
	return tuning
}

func parseL4ProxyEntryAuth(raw string) L4ProxyEntryAuth {
	var auth L4ProxyEntryAuth
	if strings.TrimSpace(raw) == "" {
		return auth
	}
	if err := json.Unmarshal([]byte(raw), &auth); err != nil {
		return L4ProxyEntryAuth{}
	}
	return normalizeL4ProxyEntryAuth(auth)
}

func marshalJSON(value any, fallback string) string {
	data, err := json.Marshal(value)
	if err != nil {
		return fallback
	}
	return string(data)
}

func pointerString(value *string) string {
	if value == nil {
		return ""
	}
	return strings.TrimSpace(*value)
}
