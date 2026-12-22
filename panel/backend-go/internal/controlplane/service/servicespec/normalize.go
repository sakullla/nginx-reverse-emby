package servicespec

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
	"golang.org/x/crypto/bcrypt"
)

// Limits carried over unchanged from rule-era validation.
const (
	MaxPortRangeCount         = 1000
	MaxRelayLayerPaths        = 32
	MaxPolicyOverlayBytes     = 128 << 10
	MaxHTTPTimeoutMs          = 3600000
	MaxBasicAuthPasswordBytes = 72
	MaxServiceNameRunes       = 128
)

// DefaultPassProxyHeaders mirrors the rule-era PROXY_PASS_PROXY_HEADERS
// default used for new web services.
func DefaultPassProxyHeaders() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("PROXY_PASS_PROXY_HEADERS"))) {
	case "0", "false", "no", "off":
		return false
	default:
		return true
	}
}

// NewWebOptions returns the advanced-option defaults of a new web service
// (proxy_redirect on, pass_proxy_headers from the environment).
func NewWebOptions() storage.ServiceOptions {
	return storage.ServiceOptions{ProxyRedirect: true, PassProxyHeaders: DefaultPassProxyHeaders()}
}

// Normalize canonicalizes a complete service definition and validates every
// field constraint that does not need store state. previous is the stored
// service on update (nil on create); it lets unchanged Host-owned values
// (policy overlay metadata) and omitted secrets (proxy entry password) carry
// over exactly as rule updates did. State, EntryToken, Revision and timestamps
// are passed through untouched.
func Normalize(service storage.Service, previous *storage.Service) (storage.Service, error) {
	errs := &fieldErrors{}
	out := service
	out.Kind = strings.ToLower(strings.TrimSpace(service.Kind))
	out.EntryAgentID = strings.TrimSpace(service.EntryAgentID)
	out.ServiceAgentID = strings.TrimSpace(service.ServiceAgentID)
	out.Name = strings.TrimSpace(service.Name)
	out.Tags = normalizeTags(service.Tags)
	if out.EntryAgentID == "" {
		errs.add("entry_agent_id", "entry agent is required")
	}
	if utf8.RuneCountInString(out.Name) > MaxServiceNameRunes {
		errs.add("name", "name must be at most %d characters", MaxServiceNameRunes)
	}
	if strings.ContainsAny(out.Name, "\r\n\t") {
		errs.add("name", "name must not contain control characters")
	}
	var previousRef *storage.PolicyRef
	var previousEntry *storage.ServiceEntryPoint
	if previous != nil {
		previousRef = previous.PolicyRef
		previousEntry = &previous.Entry
	}

	switch out.Kind {
	case storage.ServiceKindWeb:
		normalizeWeb(&out, errs)
	case storage.ServiceKindPort:
		normalizePort(&out, previousEntry, errs)
	default:
		errs.add("kind", "kind must be web or port")
	}
	if p := service.Options.HealthCheck; p != nil {
		policy := *p
		out.Options.HealthCheck = &policy
		protocol := "http"
		if out.Kind == storage.ServiceKindPort {
			protocol = out.Entry.Protocol
			if protocol == storage.ServiceProtocolTCPUDP {
				protocol = storage.ServiceProtocolTCP
			}
			if out.Entry.ListenMode == "proxy" || out.Entry.ListenPortEnd > out.Entry.ListenPort && out.Entry.BackendPortMode != "fixed" {
				errs.add("options.health_check", "TCP monitoring requires fixed destination ports")
			}
		}
		for _, b := range out.Backends {
			if b.PluginProvider != nil {
				errs.add("options.health_check", "monitoring requires fixed backend targets")
				break
			}
		}
		if err := policy.Validate(protocol, len(out.Backends)); err != nil {
			errs.add("options.health_check", "%s", err.Error())
		}
	}
	out.LoadBalancing = normalizeLoadBalancing(service.LoadBalancing)
	normalizeRouting(&out, errs)

	policyRef, err := normalizePolicyRef(service.PolicyRef, previousRef)
	if err != nil {
		errs.add("policy_ref", "%s", err.Error())
	}
	out.PolicyRef = policyRef
	if service.EgressProfileID != nil {
		switch {
		case *service.EgressProfileID < 0:
			errs.add("egress_profile_id", "egress_profile_id must be non-negative")
		case *service.EgressProfileID == 0:
			out.EgressProfileID = nil
		default:
			id := *service.EgressProfileID
			out.EgressProfileID = &id
		}
	}
	if service.AccessLogEnabled != nil {
		value := *service.AccessLogEnabled
		out.AccessLogEnabled = &value
	}
	if out.Name == "" && out.Kind == storage.ServiceKindPort {
		out.Name = defaultPortServiceName(out.Entry)
	}
	if out.Name == "" && out.Kind == storage.ServiceKindWeb {
		out.Name = defaultWebServiceName(out.Entry.FrontendURL)
	}
	if err := errs.err(); err != nil {
		return storage.Service{}, err
	}
	return out, nil
}

func normalizeWeb(service *storage.Service, errs *fieldErrors) {
	entry := service.Entry
	frontendURL := strings.TrimSpace(entry.FrontendURL)
	scheme, port := "", ""
	if !isValidHTTPURL(frontendURL) {
		errs.add("entry.frontend_url", "frontend_url must be a valid http/https URL")
	} else {
		parsed, _ := url.Parse(frontendURL)
		scheme = strings.ToLower(parsed.Scheme)
		port = parsed.Port()
	}
	normalized := storage.ServiceEntryPoint{FrontendURL: frontendURL}

	redirectStatus := entry.RedirectHTTPStatus
	if entry.RedirectHTTPToHTTPS {
		switch {
		case scheme != "" && scheme != "https":
			errs.add("entry.redirect_http_to_https", "redirect_http_to_https is only supported for https frontend_url")
		case port == "80":
			errs.add("entry.redirect_http_to_https", "redirect_http_to_https cannot be enabled when https frontend_url listens on port 80")
		}
		if redirectStatus == 0 {
			redirectStatus = 301
		}
		if redirectStatus != 301 && redirectStatus != 308 {
			errs.add("entry.redirect_http_status", "redirect_http_status must be 301 or 308")
		}
		normalized.RedirectHTTPToHTTPS = true
		normalized.RedirectHTTPStatus = redirectStatus
	} else if redirectStatus != 0 && redirectStatus != 301 && redirectStatus != 308 {
		errs.add("entry.redirect_http_status", "redirect_http_status must be 301 or 308")
	}
	if entry.HTTP3Enabled != nil {
		if scheme != "https" {
			if *entry.HTTP3Enabled {
				errs.add("entry.http3_enabled", "http3_enabled is only supported for https frontend_url")
			}
		} else {
			value := *entry.HTTP3Enabled
			normalized.HTTP3Enabled = &value
		}
	}
	service.Entry = normalized

	backends := make([]storage.ServiceBackend, 0, len(service.Backends))
	sdkBackends := make([]pluginsdk.HTTPBackend, 0, len(service.Backends))
	for index, backend := range service.Backends {
		field := fmt.Sprintf("backends[%d]", index)
		kind := strings.TrimSpace(backend.Kind)
		if strings.TrimSpace(backend.Host) != "" || backend.Port != 0 {
			errs.add(field, "web backends use url or plugin_provider, not host/port")
			continue
		}
		if (kind == "" || kind == pluginsdk.HTTPBackendKindURL) && backend.PluginProvider == nil {
			backendURL := strings.TrimSpace(backend.URL)
			if backendURL == "" {
				continue
			}
			if !isValidHTTPURL(backendURL) {
				errs.add(field+".url", "backend url must be a valid http/https URL")
				continue
			}
			backends = append(backends, storage.ServiceBackend{URL: backendURL})
			sdkBackends = append(sdkBackends, pluginsdk.HTTPBackend{URL: backendURL})
			continue
		}
		normalizedBackend := storage.ServiceBackend{Kind: kind, URL: strings.TrimSpace(backend.URL)}
		if backend.PluginProvider != nil {
			provider := *backend.PluginProvider
			provider.InstanceID = strings.TrimSpace(provider.InstanceID)
			provider.ProviderID = strings.TrimSpace(provider.ProviderID)
			normalizedBackend.PluginProvider = &provider
		}
		backends = append(backends, normalizedBackend)
		sdkBackends = append(sdkBackends, pluginsdk.HTTPBackend{Kind: normalizedBackend.Kind, URL: normalizedBackend.URL, PluginProvider: normalizedBackend.PluginProvider})
	}
	if len(backends) == 0 {
		errs.add("backends", "backends must contain at least one valid http/https URL or plugin provider")
	} else if err := pluginsdk.ValidateHTTPBackends(sdkBackends); err != nil {
		errs.add("backends", "%s", err.Error())
	}
	service.Backends = backends

	options := service.Options
	normalizedOptions := storage.ServiceOptions{
		CustomHeaders:        normalizeCustomHeaders(options.CustomHeaders),
		PassProxyHeaders:     options.PassProxyHeaders,
		UserAgent:            strings.TrimSpace(options.UserAgent),
		RillightAcceleration: options.RillightAcceleration,
		ProxyRedirect:        options.ProxyRedirect,
		LegacyUnmapped:       options.LegacyUnmapped,
	}
	var err error
	if normalizedOptions.BasicAuth, err = normalizeStoredBasicAuth(options.BasicAuth); err != nil {
		errs.add("options.basic_auth", "%s", err.Error())
	}
	if normalizedOptions.ResponseHeaders, err = normalizeResponseHeaders(options.ResponseHeaders); err != nil {
		errs.add("options.response_headers", "%s", err.Error())
	}
	if normalizedOptions.SecurityHeaders, err = normalizeSecurityHeaders(options.SecurityHeaders); err != nil {
		errs.add("options.security_headers", "%s", err.Error())
	}
	if normalizedOptions.CORS, err = normalizeCORS(options.CORS); err != nil {
		errs.add("options.cors", "%s", err.Error())
	}
	if normalizedOptions.UpstreamTLS, err = normalizeUpstreamTLS(options.UpstreamTLS); err != nil {
		errs.add("options.upstream_tls", "%s", err.Error())
	}
	if normalizedOptions.Timeouts, err = normalizeTimeouts(options.Timeouts); err != nil {
		errs.add("options.timeouts", "%s", err.Error())
	}
	if options.TrustedProxyRanges != nil {
		if normalizedOptions.TrustedProxyRanges, err = NormalizeTrustedRanges(options.TrustedProxyRanges); err != nil {
			errs.add("options.trusted_proxy_ranges", "%s", err.Error())
		}
	}
	service.Options = normalizedOptions
}

func normalizePort(service *storage.Service, previous *storage.ServiceEntryPoint, errs *fieldErrors) {
	entry := service.Entry
	protocol := strings.ToLower(strings.TrimSpace(entry.Protocol))
	if protocol == "" {
		protocol = storage.ServiceProtocolTCP
	}
	if protocol != storage.ServiceProtocolTCP && protocol != storage.ServiceProtocolUDP && protocol != storage.ServiceProtocolTCPUDP {
		errs.add("entry.protocol", "protocol must be tcp, udp, or tcp_udp")
	}
	listenMode := strings.ToLower(strings.TrimSpace(entry.ListenMode))
	if listenMode == "" {
		listenMode = "tcp"
	}
	switch listenMode {
	case "tcp":
	case "proxy":
		if protocol == storage.ServiceProtocolTCPUDP {
			errs.add("entry.protocol", "listen_mode=proxy does not support protocol tcp_udp")
		}
	case "tls_sni":
		if protocol != storage.ServiceProtocolTCP {
			errs.add("entry.listen_mode", "listen_mode=tls_sni requires protocol tcp")
		}
	default:
		errs.add("entry.listen_mode", "listen_mode must be tcp, proxy, or tls_sni")
	}
	listenHost := strings.TrimSpace(entry.ListenHost)
	if listenHost == "" {
		listenHost = "0.0.0.0"
	}
	listenPort := entry.ListenPort
	if listenPort < 1 || listenPort > 65535 {
		errs.add("entry.listen_port", "listen_port must be a valid port")
	}
	listenPortEnd := entry.ListenPortEnd
	if listenPortEnd < 0 || listenPortEnd > 65535 {
		errs.add("entry.listen_port_end", "listen_port_end must be between 0 and 65535")
		listenPortEnd = 0
	}
	if listenPortEnd == listenPort {
		listenPortEnd = 0
	}
	if listenPortEnd > 0 {
		switch {
		case listenPortEnd < listenPort:
			errs.add("entry.listen_port_end", "listen_port_end must be greater than or equal to listen_port")
		case listenPortEnd-listenPort+1 > MaxPortRangeCount:
			errs.add("entry.listen_port_end", "listen port range cannot exceed %d ports", MaxPortRangeCount)
		}
		if listenMode == "proxy" {
			errs.add("entry.listen_port_end", "listen_mode=proxy does not support port ranges")
		}
		if listenMode == "tls_sni" {
			errs.add("entry.listen_port_end", "listen_mode=tls_sni does not support port ranges")
		}
	}
	backendPortMode := strings.ToLower(strings.TrimSpace(entry.BackendPortMode))
	switch backendPortMode {
	case "", "offset", "fixed":
	default:
		errs.add("entry.backend_port_mode", "backend_port_mode must be offset or fixed")
	}
	if listenPortEnd == 0 {
		backendPortMode = ""
	} else if backendPortMode == "" {
		backendPortMode = "offset"
	}

	normalized := storage.ServiceEntryPoint{
		Protocol:        protocol,
		ListenHost:      listenHost,
		ListenPort:      listenPort,
		ListenPortEnd:   listenPortEnd,
		ListenMode:      listenMode,
		BackendPortMode: backendPortMode,
	}
	if listenMode == "tls_sni" {
		hosts, err := NormalizeSNIHosts(entry.SNIHosts)
		if err != nil {
			errs.add("entry.sni_hosts", "%s", err.Error())
		}
		normalized.SNIHosts = hosts
		normalized.SNIDefault = entry.SNIDefault
		if len(hosts) == 0 && !entry.SNIDefault && err == nil {
			errs.add("entry.sni_hosts", "listen_mode=tls_sni requires at least one sni_hosts entry or sni_default")
		}
	}
	if listenMode == "proxy" && entry.ProxyEntryAuth != nil {
		auth := storage.L4ProxyEntryAuth{
			Enabled:  entry.ProxyEntryAuth.Enabled,
			Username: strings.TrimSpace(entry.ProxyEntryAuth.Username),
			Password: entry.ProxyEntryAuth.Password,
		}
		if auth.Enabled && auth.Password == "" && previous != nil && previous.ProxyEntryAuth != nil {
			auth.Password = previous.ProxyEntryAuth.Password
		}
		if auth != (storage.L4ProxyEntryAuth{}) {
			normalized.ProxyEntryAuth = &auth
		}
	}
	service.Entry = normalized

	backends := make([]storage.ServiceBackend, 0, len(service.Backends))
	for index, backend := range service.Backends {
		field := fmt.Sprintf("backends[%d]", index)
		if strings.TrimSpace(backend.URL) != "" || strings.TrimSpace(backend.Kind) != "" || backend.PluginProvider != nil {
			errs.add(field, "port backends use host and port, not url or plugin_provider")
			continue
		}
		host := strings.TrimSpace(backend.Host)
		if host == "" && backend.Port == 0 {
			continue
		}
		if host == "" {
			errs.add(field+".host", "backend host is required")
			continue
		}
		if strings.ContainsAny(host, " \t\r\n/") {
			errs.add(field+".host", "backend host must be a hostname or IP address")
			continue
		}
		if backend.Port < 1 || backend.Port > 65535 {
			errs.add(field+".port", "backend port must be between 1 and 65535")
			continue
		}
		backends = append(backends, storage.ServiceBackend{Host: host, Port: backend.Port})
	}
	if listenMode == "proxy" {
		backends = []storage.ServiceBackend{}
	} else if len(backends) == 0 {
		errs.add("backends", "at least one valid backend is required")
	}
	if listenPortEnd > listenPort && backendPortMode == "offset" {
		span := listenPortEnd - listenPort
		for index, backend := range backends {
			if backend.Port+span > 65535 {
				errs.add(fmt.Sprintf("backends[%d].port", index), "offset backend port %d+%d exceeds 65535", backend.Port, span)
			}
		}
	}
	service.Backends = backends

	options := storage.ServiceOptions{LegacyUnmapped: service.Options.LegacyUnmapped}
	if tuning := service.Options.Tuning; tuning != nil {
		normalizedTuning := storage.L4Tuning{}
		if protocol != "udp" {
			normalizedTuning.ProxyProtocol = storage.L4ProxyProtocolTuning{
				Decode: tuning.ProxyProtocol.Decode,
				Send:   tuning.ProxyProtocol.Send,
			}
			if tuning.ProxyProtocol.TrustedPeers != nil {
				peers, err := NormalizeTrustedRanges(tuning.ProxyProtocol.TrustedPeers)
				if err != nil {
					errs.add("options.tuning.proxy_protocol.trusted_peers", "%s", err.Error())
				}
				normalizedTuning.ProxyProtocol.TrustedPeers = peers
			}
		}
		if tuning.IPACL != nil {
			allow, allowErr := NormalizeTrustedRanges(tuning.IPACL.AllowCIDRs)
			if allowErr != nil {
				errs.add("options.tuning.ip_acl.allow_cidrs", "%s", allowErr.Error())
			} else if len(allow) > 64 {
				errs.add("options.tuning.ip_acl.allow_cidrs", "allow_cidrs cannot exceed 64 entries")
			}
			deny, denyErr := NormalizeTrustedRanges(tuning.IPACL.DenyCIDRs)
			if denyErr != nil {
				errs.add("options.tuning.ip_acl.deny_cidrs", "%s", denyErr.Error())
			} else if len(deny) > 64 {
				errs.add("options.tuning.ip_acl.deny_cidrs", "deny_cidrs cannot exceed 64 entries")
			}
			if len(allow) > 0 || len(deny) > 0 {
				normalizedTuning.IPACL = &storage.L4IPACL{AllowCIDRs: allow, DenyCIDRs: deny}
			}
		}
		if tuning.Limits != nil {
			if tuning.Limits.MaxConnections < 0 || tuning.Limits.MaxConnections > 1000000 {
				errs.add("options.tuning.limits.max_connections", "max_connections must be between 0 and 1000000")
			}
			if tuning.Limits.IdleTimeoutSeconds < 0 || tuning.Limits.IdleTimeoutSeconds > 86400 {
				errs.add("options.tuning.limits.idle_timeout_seconds", "idle_timeout_seconds must be between 0 and 86400")
			}
			if tuning.Limits.MaxConnections > 0 || tuning.Limits.IdleTimeoutSeconds > 0 {
				limitsCopy := *tuning.Limits
				normalizedTuning.Limits = &limitsCopy
			}
		}
		if normalizedTuning.ProxyProtocol.Decode || normalizedTuning.ProxyProtocol.Send || len(normalizedTuning.ProxyProtocol.TrustedPeers) > 0 ||
			normalizedTuning.IPACL != nil || normalizedTuning.Limits != nil {
			options.Tuning = &normalizedTuning
		}
	}
	service.Options = options
}

func normalizeRouting(service *storage.Service, errs *fieldErrors) {
	routing := service.Routing
	mode := strings.ToLower(strings.TrimSpace(routing.PathMode))
	if mode == "" {
		mode = storage.ServicePathAuto
	}
	normalized := storage.ServiceRouting{
		PathMode:          mode,
		RelayObfs:         routing.RelayObfs,
		ManagedListenerID: routing.ManagedListenerID,
		RelayListenPort:   routing.RelayListenPort,
		RelayPublicHost:   strings.TrimSpace(routing.RelayPublicHost),
	}
	layers, err := NormalizeRelayLayers(routing.RelayLayers)
	if err != nil {
		errs.add("routing.relay_layers", "%s", err.Error())
	}
	switch mode {
	case storage.ServicePathDirect:
		layers = nil
	case storage.ServicePathRelay:
		if len(layers) > 1 || (len(layers) == 1 && len(layers[0]) != 1) {
			errs.add("routing.relay_layers", "path_mode=relay uses one service-side listener; use path_mode=custom for multi-hop relay_layers")
		}
	case storage.ServicePathCustom:
		if len(layers) == 0 && err == nil {
			errs.add("routing.relay_layers", "path_mode=custom requires relay_layers")
		}
	case storage.ServicePathAuto:
	default:
		errs.add("routing.path_mode", "path_mode must be auto, direct, relay, or custom")
	}
	if len(layers) > 0 {
		normalized.RelayLayers = layers
	}
	if normalized.ManagedListenerID < 0 {
		errs.add("routing.managed_listener_id", "managed_listener_id must be non-negative")
		normalized.ManagedListenerID = 0
	}
	if normalized.RelayListenPort < 0 || normalized.RelayListenPort > 65535 {
		errs.add("routing.relay_listen_port", "relay_listen_port must be between 0 and 65535")
	}
	if strings.ContainsAny(normalized.RelayPublicHost, " \t\r\n/") {
		errs.add("routing.relay_public_host", "relay_public_host must be a hostname or IP address")
	}
	service.Routing = normalized
	if len(storage.ServiceRelayLayers(*service)) == 0 {
		service.Routing.RelayObfs = false
	}
	if service.Kind == storage.ServiceKindPort && service.Entry.Protocol == storage.ServiceProtocolUDP {
		service.Routing.RelayObfs = false
	}
}

// NormalizeRelayLayers validates relay layers: positive listener IDs, no
// duplicates within or across layers, at most MaxRelayLayerPaths expanded
// paths. Empty layers are dropped.
func NormalizeRelayLayers(layers [][]int) ([][]int, error) {
	normalized := make([][]int, 0, len(layers))
	seenAcross := map[int]struct{}{}
	for _, layer := range layers {
		seen := map[int]struct{}{}
		normalizedLayer := make([]int, 0, len(layer))
		for _, listenerID := range layer {
			if listenerID <= 0 {
				return nil, fmt.Errorf("relay_layers entries must be positive integer listener IDs")
			}
			if _, duplicate := seen[listenerID]; duplicate {
				return nil, fmt.Errorf("relay_layers entries must not contain duplicates")
			}
			seen[listenerID] = struct{}{}
			normalizedLayer = append(normalizedLayer, listenerID)
		}
		if len(normalizedLayer) == 0 {
			continue
		}
		for _, listenerID := range normalizedLayer {
			if _, duplicate := seenAcross[listenerID]; duplicate {
				return nil, fmt.Errorf("relay_layers entries must not repeat listener IDs across layers")
			}
			seenAcross[listenerID] = struct{}{}
		}
		normalized = append(normalized, normalizedLayer)
	}
	if relayLayerPathCountExceeds(normalized, MaxRelayLayerPaths) {
		return nil, fmt.Errorf("relay_layers expand to more than %d relay paths", MaxRelayLayerPaths)
	}
	return normalized, nil
}

func relayLayerPathCountExceeds(layers [][]int, maxPaths int) bool {
	if len(layers) == 0 {
		return false
	}
	paths := 1
	for _, layer := range layers {
		if len(layer) == 0 {
			continue
		}
		if paths > maxPaths/len(layer) {
			return true
		}
		paths *= len(layer)
	}
	return paths > maxPaths
}

func normalizeLoadBalancing(value storage.LoadBalancing) storage.LoadBalancing {
	switch strategy := strings.ToLower(strings.TrimSpace(value.Strategy)); strategy {
	case "round_robin", "random", "adaptive":
		return storage.LoadBalancing{Strategy: strategy}
	default:
		return storage.LoadBalancing{Strategy: "adaptive"}
	}
}

func normalizeTags(values []string) []string {
	tags := make([]string, 0, len(values))
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			tags = append(tags, trimmed)
		}
	}
	return tags
}

func normalizeCustomHeaders(values []storage.HTTPHeader) []storage.HTTPHeader {
	if len(values) == 0 {
		return nil
	}
	headers := make([]storage.HTTPHeader, 0, len(values))
	for _, value := range values {
		name := strings.TrimSpace(value.Name)
		if name == "" {
			continue
		}
		headers = append(headers, storage.HTTPHeader{Name: name, Value: value.Value})
	}
	if len(headers) == 0 {
		return nil
	}
	return headers
}

func normalizeResponseHeaders(headers []storage.HTTPResponseHeader) ([]storage.HTTPResponseHeader, error) {
	if len(headers) == 0 {
		return nil, nil
	}
	normalized := make([]storage.HTTPResponseHeader, 0, len(headers))
	for _, header := range headers {
		name := strings.TrimSpace(header.Name)
		if !isValidHTTPHeaderName(name) {
			return nil, fmt.Errorf("response_headers name %q is invalid", header.Name)
		}
		if strings.ContainsAny(header.Value, "\r\n") {
			return nil, fmt.Errorf("response_headers value for %q must not contain CR or LF", name)
		}
		operation := strings.ToLower(strings.TrimSpace(header.Operation))
		switch operation {
		case "", "set":
			operation = "set"
		case "add":
		case "delete", "del", "remove":
			operation = "delete"
		default:
			return nil, fmt.Errorf("response_headers operation %q must be set, add, or delete", header.Operation)
		}
		value := strings.TrimSpace(header.Value)
		if operation == "delete" {
			value = ""
		}
		normalized = append(normalized, storage.HTTPResponseHeader{Name: name, Value: value, Operation: operation})
	}
	return normalized, nil
}

var allowedReferrerPolicies = map[string]struct{}{
	"no-referrer": {}, "no-referrer-when-downgrade": {}, "origin": {}, "origin-when-cross-origin": {},
	"same-origin": {}, "strict-origin": {}, "strict-origin-when-cross-origin": {}, "unsafe-url": {},
}

func normalizeSecurityHeaders(headers *storage.HTTPSecurityHeaders) (*storage.HTTPSecurityHeaders, error) {
	if headers == nil {
		return nil, nil
	}
	if headers.HSTSMaxAge < 0 {
		return nil, fmt.Errorf("security_headers hsts_max_age must be >= 0")
	}
	frameOptions := strings.ToUpper(strings.TrimSpace(headers.XFrameOptions))
	if frameOptions != "" && frameOptions != "DENY" && frameOptions != "SAMEORIGIN" {
		return nil, fmt.Errorf("security_headers x_frame_options must be DENY or SAMEORIGIN")
	}
	referrerPolicy := strings.ToLower(strings.TrimSpace(headers.ReferrerPolicy))
	if referrerPolicy != "" {
		if _, ok := allowedReferrerPolicies[referrerPolicy]; !ok {
			return nil, fmt.Errorf("security_headers referrer_policy %q is invalid", headers.ReferrerPolicy)
		}
	}
	if !headers.HSTS && frameOptions == "" && referrerPolicy == "" {
		return nil, nil
	}
	maxAge := headers.HSTSMaxAge
	if headers.HSTS && maxAge == 0 {
		maxAge = 31536000
	}
	return &storage.HTTPSecurityHeaders{
		HSTS:                  headers.HSTS,
		HSTSMaxAge:            maxAge,
		HSTSIncludeSubDomains: headers.HSTS && headers.HSTSIncludeSubDomains,
		HSTSPreload:           headers.HSTS && headers.HSTSPreload,
		XFrameOptions:         frameOptions,
		ReferrerPolicy:        referrerPolicy,
	}, nil
}

func normalizeCORSList(items []string, field string) ([]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	values := make([]string, 0, len(items))
	seen := map[string]struct{}{}
	for _, raw := range items {
		if strings.ContainsAny(raw, "\r\n") {
			return nil, fmt.Errorf("cors %s must not contain CR or LF", field)
		}
		value := strings.TrimSpace(raw)
		if value == "" {
			continue
		}
		if _, duplicate := seen[value]; duplicate {
			continue
		}
		seen[value] = struct{}{}
		values = append(values, value)
	}
	return values, nil
}

func normalizeCORS(cors *storage.HTTPCORSConfig) (*storage.HTTPCORSConfig, error) {
	if cors == nil {
		return nil, nil
	}
	origins, err := normalizeCORSList(cors.AllowOrigins, "allow_origins")
	if err != nil {
		return nil, err
	}
	methods, err := normalizeCORSList(cors.AllowMethods, "allow_methods")
	if err != nil {
		return nil, err
	}
	headers, err := normalizeCORSList(cors.AllowHeaders, "allow_headers")
	if err != nil {
		return nil, err
	}
	expose, err := normalizeCORSList(cors.ExposeHeaders, "expose_headers")
	if err != nil {
		return nil, err
	}
	if cors.MaxAge < 0 {
		return nil, fmt.Errorf("cors max_age must be >= 0")
	}
	if cors.Enabled && cors.AllowCredentials {
		for _, origin := range origins {
			if origin == "*" {
				return nil, fmt.Errorf("cors allow_credentials cannot be combined with wildcard \"*\" origin")
			}
		}
	}
	if !cors.Enabled && len(origins) == 0 && len(methods) == 0 && len(headers) == 0 && len(expose) == 0 {
		return nil, nil
	}
	return &storage.HTTPCORSConfig{
		Enabled: cors.Enabled, AllowOrigins: origins, AllowMethods: methods, AllowHeaders: headers,
		ExposeHeaders: expose, AllowCredentials: cors.AllowCredentials, MaxAge: cors.MaxAge,
	}, nil
}

func normalizeUpstreamTLS(value *storage.HTTPUpstreamTLS) (*storage.HTTPUpstreamTLS, error) {
	if value == nil {
		return nil, nil
	}
	serverName := strings.TrimSpace(value.ServerName)
	if serverName != "" && strings.ContainsAny(serverName, " \t\r\n/:") {
		return nil, fmt.Errorf("upstream_tls server_name %q must be a hostname without scheme, path, or port", value.ServerName)
	}
	if !value.InsecureSkipVerify && serverName == "" {
		return nil, nil
	}
	return &storage.HTTPUpstreamTLS{InsecureSkipVerify: value.InsecureSkipVerify, ServerName: serverName}, nil
}

func normalizeTimeouts(value *storage.HTTPTimeouts) (*storage.HTTPTimeouts, error) {
	if value == nil {
		return nil, nil
	}
	for _, field := range []struct {
		name  string
		value int
	}{
		{"dial_ms", value.DialMs},
		{"tls_handshake_ms", value.TLSHandshakeMs},
		{"response_header_ms", value.ResponseHeaderMs},
	} {
		if field.value < 0 || field.value > MaxHTTPTimeoutMs {
			return nil, fmt.Errorf("timeouts %s must be between 0 and %d", field.name, MaxHTTPTimeoutMs)
		}
	}
	if value.DialMs == 0 && value.TLSHandshakeMs == 0 && value.ResponseHeaderMs == 0 {
		return nil, nil
	}
	copied := *value
	return &copied, nil
}

// NormalizeTrustedRanges canonicalizes CIDRs or IPs (an IP becomes a host
// prefix), dropping duplicates and sorting the result.
func NormalizeTrustedRanges(values []string) ([]string, error) {
	if values == nil {
		return nil, nil
	}
	normalized := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, raw := range values {
		value := strings.TrimSpace(raw)
		if value == "" {
			return nil, fmt.Errorf("trusted peer range is empty")
		}
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			address, addressErr := netip.ParseAddr(value)
			if addressErr != nil {
				return nil, fmt.Errorf("trusted peer range %q is invalid", raw)
			}
			address = address.Unmap()
			prefix = netip.PrefixFrom(address, address.BitLen())
		}
		canonical := prefix.Masked().String()
		if _, duplicate := seen[canonical]; duplicate {
			continue
		}
		seen[canonical] = struct{}{}
		normalized = append(normalized, canonical)
	}
	sort.Strings(normalized)
	return normalized, nil
}

// BasicAuthUserInput is a basic auth user as submitted by a client: a
// plaintext password, or an empty password to keep the stored hash.
type BasicAuthUserInput struct {
	Username string `json:"username"`
	Password string `json:"password,omitempty"`
}

type BasicAuthInput struct {
	Enabled bool                 `json:"enabled"`
	Realm   string               `json:"realm,omitempty"`
	Users   []BasicAuthUserInput `json:"users,omitempty"`
}

// BasicAuthFromInput hashes submitted passwords (bcrypt) and keeps stored
// hashes for users submitted without a password.
func BasicAuthFromInput(input *BasicAuthInput, previous *storage.HTTPBasicAuth) (*storage.HTTPBasicAuth, error) {
	if input == nil {
		if previous == nil {
			return nil, nil
		}
		copied := *previous
		copied.Users = append([]storage.HTTPBasicAuthUser(nil), previous.Users...)
		return &copied, nil
	}
	existing := map[string]string{}
	if previous != nil {
		for _, user := range previous.Users {
			if user.Username != "" && user.PasswordHash != "" {
				existing[user.Username] = user.PasswordHash
			}
		}
	}
	users := make([]storage.HTTPBasicAuthUser, 0, len(input.Users))
	for _, user := range input.Users {
		username := strings.TrimSpace(user.Username)
		hash := ""
		switch {
		case user.Password != "":
			if len([]byte(user.Password)) > MaxBasicAuthPasswordBytes {
				return nil, &ValidationError{Fields: []FieldError{{Field: "options.basic_auth", Message: fmt.Sprintf("basic_auth password for %q exceeds %d-byte bcrypt limit", username, MaxBasicAuthPasswordBytes)}}}
			}
			generated, err := bcrypt.GenerateFromPassword([]byte(user.Password), bcrypt.DefaultCost)
			if err != nil {
				return nil, fmt.Errorf("hash basic_auth password: %w", err)
			}
			hash = string(generated)
		case existing[username] != "":
			hash = existing[username]
		default:
			return nil, &ValidationError{Fields: []FieldError{{Field: "options.basic_auth", Message: fmt.Sprintf("basic_auth user %q requires a password", username)}}}
		}
		users = append(users, storage.HTTPBasicAuthUser{Username: username, PasswordHash: hash})
	}
	auth, err := normalizeStoredBasicAuth(&storage.HTTPBasicAuth{Enabled: input.Enabled, Realm: input.Realm, Users: users})
	if err != nil {
		return nil, &ValidationError{Fields: []FieldError{{Field: "options.basic_auth", Message: err.Error()}}}
	}
	return auth, nil
}

// normalizeStoredBasicAuth validates basic auth in its stored form (bcrypt
// hashes), as the rule-era backup import did.
func normalizeStoredBasicAuth(auth *storage.HTTPBasicAuth) (*storage.HTTPBasicAuth, error) {
	if auth == nil {
		return nil, nil
	}
	realm := strings.TrimSpace(auth.Realm)
	if strings.ContainsAny(realm, "\r\n") {
		return nil, fmt.Errorf("basic_auth realm must not contain CR or LF")
	}
	seen := map[string]struct{}{}
	users := make([]storage.HTTPBasicAuthUser, 0, len(auth.Users))
	for _, user := range auth.Users {
		username := strings.TrimSpace(user.Username)
		if username == "" {
			return nil, fmt.Errorf("basic_auth username is required")
		}
		if strings.ContainsAny(username, ":\r\n") {
			return nil, fmt.Errorf("basic_auth username %q contains invalid characters", username)
		}
		if _, duplicate := seen[username]; duplicate {
			return nil, fmt.Errorf("duplicate basic_auth username %q", username)
		}
		seen[username] = struct{}{}
		hash := strings.TrimSpace(user.PasswordHash)
		if hash == "" {
			return nil, fmt.Errorf("basic_auth user %q requires a password", username)
		}
		if _, err := bcrypt.Cost([]byte(hash)); err != nil {
			return nil, fmt.Errorf("basic_auth user %q has an invalid password hash", username)
		}
		users = append(users, storage.HTTPBasicAuthUser{Username: username, PasswordHash: hash})
	}
	if auth.Enabled && len(users) == 0 {
		return nil, fmt.Errorf("basic_auth requires at least one user when enabled")
	}
	if auth.Enabled && realm == "" {
		realm = "Restricted"
	}
	if !auth.Enabled && len(users) == 0 && realm == "" {
		return nil, nil
	}
	return &storage.HTTPBasicAuth{Enabled: auth.Enabled, Realm: realm, Users: users}, nil
}

// normalizePolicyRef applies the rule-era policy_ref input rules. An
// attachment equal to the stored one is kept as is because the Host may have
// filled overlay_format/legacy_policy_id on it.
func normalizePolicyRef(ref, previous *storage.PolicyRef) (*storage.PolicyRef, error) {
	if ref == nil {
		return nil, nil
	}
	if previous != nil && policyRefsEqual(ref, previous) {
		return storage.ClonePolicyRef(ref), nil
	}
	if len(ref.StageModes) > 0 {
		return nil, fmt.Errorf("policy stage modes are Host-owned")
	}
	id := strings.TrimSpace(ref.ID)
	overlay := bytes.TrimSpace(ref.Overlay)
	if id == "" {
		if len(overlay) != 0 && string(overlay) != "null" {
			return nil, fmt.Errorf("policy_ref id is required with an overlay")
		}
		return nil, nil
	}
	if err := pluginsdk.ValidatePolicyIdentity(ref.ID); err != nil {
		return nil, fmt.Errorf("policy_ref id is not canonical")
	}
	if len(ref.Overlay) != 0 && (len(ref.Overlay) > MaxPolicyOverlayBytes || !json.Valid(ref.Overlay)) {
		return nil, fmt.Errorf("policy_ref overlay is invalid or exceeds %d bytes", MaxPolicyOverlayBytes)
	}
	if ref.OverlayFormat != "" || ref.LegacyPolicyID != "" {
		return nil, fmt.Errorf("policy overlay metadata is Host-owned")
	}
	return &storage.PolicyRef{ID: id, Overlay: append(json.RawMessage(nil), ref.Overlay...)}, nil
}

func policyRefsEqual(left, right *storage.PolicyRef) bool {
	leftJSON, leftErr := json.Marshal(left)
	rightJSON, rightErr := json.Marshal(right)
	return leftErr == nil && rightErr == nil && bytes.Equal(leftJSON, rightJSON)
}

// NormalizeSNIHosts canonicalizes tls_sni hostnames: lowercase, no trailing
// dot, no IPs, wildcards only as a leading "*.", labels of 1..63 LDH
// characters and at most 253 characters overall. Duplicates are dropped.
func NormalizeSNIHosts(hosts []string) ([]string, error) {
	if len(hosts) == 0 {
		return nil, nil
	}
	normalized := make([]string, 0, len(hosts))
	seen := map[string]struct{}{}
	for _, raw := range hosts {
		host, err := normalizeSNIHost(raw)
		if err != nil {
			return nil, err
		}
		if _, duplicate := seen[host]; duplicate {
			continue
		}
		seen[host] = struct{}{}
		normalized = append(normalized, host)
	}
	return normalized, nil
}

func normalizeSNIHost(raw string) (string, error) {
	host := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	if host == "" {
		return "", fmt.Errorf("sni_hosts contains an empty hostname")
	}
	if len(host) > 253 || strings.ContainsAny(host, " \t\r\n:/") {
		return "", fmt.Errorf("invalid sni hostname %q", raw)
	}
	check := host
	if strings.HasPrefix(host, "*.") {
		check = host[2:]
		if check == "" || strings.Contains(check, "*") {
			return "", fmt.Errorf("invalid wildcard sni hostname %q", raw)
		}
	} else if strings.Contains(host, "*") {
		return "", fmt.Errorf("wildcard sni hostname must start with '*.' (%q)", raw)
	}
	if net.ParseIP(check) != nil {
		return "", fmt.Errorf("sni hostname cannot be an IP address (%q)", raw)
	}
	for _, label := range strings.Split(check, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("invalid sni hostname %q", raw)
		}
		for index := 0; index < len(label); index++ {
			c := label[index]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return "", fmt.Errorf("invalid sni hostname %q", raw)
			}
		}
	}
	return host, nil
}

func isValidHTTPHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for index := 0; index < len(name); index++ {
		c := name[index]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		switch c {
		case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
			continue
		default:
			return false
		}
	}
	return true
}

func isValidHTTPURL(raw string) bool {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed == nil || parsed.Host == "" {
		return false
	}
	switch strings.ToLower(parsed.Scheme) {
	case "http", "https":
		return true
	default:
		return false
	}
}

func defaultPortServiceName(entry storage.ServiceEntryPoint) string {
	protocol := strings.ToUpper(entry.Protocol)
	if strings.EqualFold(entry.Protocol, storage.ServiceProtocolTCPUDP) {
		protocol = "TCP+UDP"
	}
	if entry.ListenPortEnd > entry.ListenPort {
		return fmt.Sprintf("%s %d-%d", protocol, entry.ListenPort, entry.ListenPortEnd)
	}
	return fmt.Sprintf("%s %d", protocol, entry.ListenPort)
}

func defaultWebServiceName(frontendURL string) string {
	parsed, err := url.Parse(frontendURL)
	if err != nil || parsed.Host == "" {
		return ""
	}
	name := parsed.Host
	if path := strings.TrimRight(parsed.EscapedPath(), "/"); path != "" {
		name += path
	}
	return name
}
