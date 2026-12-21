package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	servicePreflightDNSTimeout     = 3 * time.Second
	servicePreflightMinTimeoutMs   = 1000
	servicePreflightMaxTimeoutMs   = 15000
)

type serviceDNSResolver interface {
	LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error)
	LookupCNAME(ctx context.Context, host string) (string, error)
}

type defaultServiceDNSResolver struct{}

func (defaultServiceDNSResolver) LookupIPAddr(ctx context.Context, host string) ([]net.IPAddr, error) {
	return net.DefaultResolver.LookupIPAddr(ctx, host)
}

func (defaultServiceDNSResolver) LookupCNAME(ctx context.Context, host string) (string, error) {
	return net.DefaultResolver.LookupCNAME(ctx, host)
}

// ServicePreflightInput requests on-demand form preflight checks (backend
// reachability probe and/or domain DNS resolution verification). Preflight
// never writes state and never blocks saving.
type ServicePreflightInput struct {
	Kind           string                    `json:"kind"`
	EntryAgentID   string                    `json:"entry_agent_id"`
	ServiceAgentID string                    `json:"service_agent_id,omitempty"`
	Entry          storage.ServiceEntryPoint `json:"entry"`
	Backends       []storage.ServiceBackend  `json:"backends"`
	Routing        storage.ServiceRouting    `json:"routing"`
	CheckBackend   *bool                     `json:"check_backend,omitempty"`
	CheckDNS       *bool                     `json:"check_dns,omitempty"`
	TimeoutMs      int                       `json:"timeout_ms,omitempty"`
}

// ServicePreflightResult summarizes non-blocking preflight check outcomes.
type ServicePreflightResult struct {
	EntryAgentID       string                         `json:"entry_agent_id"`
	EntryAgentName     string                         `json:"entry_agent_name,omitempty"`
	EntryAgentPlatform string                         `json:"entry_agent_platform,omitempty"`
	ServiceAgentID     string                         `json:"service_agent_id,omitempty"`
	ServiceAgentName   string                         `json:"service_agent_name,omitempty"`
	FirewallCommand    string                         `json:"firewall_command,omitempty"`
	Backend            *ServicePreflightBackendResult `json:"backend,omitempty"`
	DNS                *ServicePreflightDNSResult     `json:"dns,omitempty"`
	Blocking           bool                           `json:"blocking"`
	CheckedAt          string                         `json:"checked_at"`
}

// ServicePreflightBackendResult reports immediate backend reachability from
// the target agent node.
type ServicePreflightBackendResult struct {
	Checked        bool   `json:"checked"`
	AgentID        string `json:"agent_id"`
	AgentName      string `json:"agent_name,omitempty"`
	Mode           string `json:"mode"`
	Target         string `json:"target,omitempty"`
	Reachable      bool   `json:"reachable"`
	Status         string `json:"status"`
	ReasonCode     string `json:"reason_code,omitempty"`
	HTTPStatusCode int    `json:"http_status_code,omitempty"`
	LatencyMs      int64  `json:"latency_ms,omitempty"`
	TLSWarning     string `json:"tls_warning,omitempty"`
	Error          string `json:"error,omitempty"`
	Message        string `json:"message,omitempty"`
}

// ServicePreflightDNSResult reports bounded DNS resolution comparison against
// the entry node's known addresses without fabricating any IP.
type ServicePreflightDNSResult struct {
	Checked        bool     `json:"checked"`
	Domain         string   `json:"domain,omitempty"`
	Status         string   `json:"status"`
	ResolvedIPs    []string `json:"resolved_ips"`
	CNAME          string   `json:"cname,omitempty"`
	ExpectedIPs    []string `json:"expected_ips"`
	ExpectedHost   string   `json:"expected_host,omitempty"`
	SuggestedType  string   `json:"suggested_type,omitempty"`
	SuggestedValue string   `json:"suggested_value,omitempty"`
	Message        string   `json:"message,omitempty"`
	Error          string   `json:"error,omitempty"`
}

// Preflight runs on-demand backend reachability probing and/or bounded domain
// DNS checks for a draft service configuration. It never modifies store state
// and never blocks saving.
func (s *ServiceService) Preflight(ctx context.Context, input ServicePreflightInput) (ServicePreflightResult, error) {
	kind := strings.ToLower(strings.TrimSpace(input.Kind))
	if kind != storage.ServiceKindWeb && kind != storage.ServiceKindPort {
		return ServicePreflightResult{}, &servicespec.ValidationError{Fields: []servicespec.FieldError{
			{Field: "kind", Message: "kind must be web or port"},
		}}
	}
	entryAgentID := strings.TrimSpace(input.EntryAgentID)
	serviceAgentID := strings.TrimSpace(input.ServiceAgentID)
	if entryAgentID == "" {
		return ServicePreflightResult{}, &servicespec.ValidationError{Fields: []servicespec.FieldError{
			{Field: "entry_agent_id", Message: "entry agent is required"},
		}}
	}
	if err := s.authorizePlanAgents(ctx, storage.Service{EntryAgentID: entryAgentID, ServiceAgentID: serviceAgentID}); err != nil {
		return ServicePreflightResult{}, err
	}

	facts, err := s.loadFacts(ctx)
	if err != nil {
		return ServicePreflightResult{}, err
	}
	entryAgent, found := facts.agent(entryAgentID)
	if !found {
		return ServicePreflightResult{}, &servicespec.ValidationError{Fields: []servicespec.FieldError{
			{Field: "entry_agent_id", Message: fmt.Sprintf("agent %q does not exist", entryAgentID)},
		}}
	}
	var serviceAgent AgentSummary
	if serviceAgentID != "" {
		var ok bool
		serviceAgent, ok = facts.agent(serviceAgentID)
		if !ok {
			return ServicePreflightResult{}, &servicespec.ValidationError{Fields: []servicespec.FieldError{
				{Field: "service_agent_id", Message: fmt.Sprintf("agent %q does not exist", serviceAgentID)},
			}}
		}
	} else {
		serviceAgent = entryAgent
		serviceAgentID = entryAgentID
	}

	result := ServicePreflightResult{
		EntryAgentID:       entryAgentID,
		EntryAgentName:     entryAgent.Name,
		EntryAgentPlatform: strings.TrimSpace(entryAgent.Platform),
		ServiceAgentID:     serviceAgentID,
		ServiceAgentName:   serviceAgent.Name,
		Blocking:           false,
		CheckedAt:          s.now().UTC().Format(time.RFC3339),
	}

	draftView := ServiceView{
		Service: storage.Service{
			Kind:         kind,
			EntryAgentID: entryAgentID,
			Entry:        input.Entry,
		},
		EntryAgentPlatform: result.EntryAgentPlatform,
	}
	result.FirewallCommand = BuildServiceFirewallCommand(draftView)

	timeout := serviceProbeTimeout
	if input.TimeoutMs > 0 {
		clamped := input.TimeoutMs
		if clamped < servicePreflightMinTimeoutMs {
			clamped = servicePreflightMinTimeoutMs
		}
		if clamped > servicePreflightMaxTimeoutMs {
			clamped = servicePreflightMaxTimeoutMs
		}
		timeout = time.Duration(clamped) * time.Millisecond
	}

	checkBackend := false
	checkDNS := false
	if input.CheckBackend == nil && input.CheckDNS == nil {
		checkBackend = len(input.Backends) > 0 || (kind == storage.ServiceKindPort && strings.EqualFold(strings.TrimSpace(input.Entry.ListenMode), "proxy"))
		checkDNS = kind == storage.ServiceKindWeb && strings.TrimSpace(input.Entry.FrontendURL) != ""
	} else {
		if input.CheckBackend != nil {
			checkBackend = *input.CheckBackend
		}
		if input.CheckDNS != nil {
			checkDNS = *input.CheckDNS
		}
	}

	if checkBackend {
		probeCtx, cancel := context.WithTimeout(ctx, timeout)
		result.Backend = s.preflightBackend(probeCtx, facts, kind, entryAgentID, serviceAgentID, input)
		cancel()
	}
	if checkDNS {
		dnsTimeout := servicePreflightDNSTimeout
		if timeout < dnsTimeout {
			dnsTimeout = timeout
		}
		dnsCtx, cancel := context.WithTimeout(ctx, dnsTimeout)
		result.DNS = s.preflightDNS(dnsCtx, entryAgent, input.Entry.FrontendURL)
		cancel()
	}

	return result, nil
}

func (s *ServiceService) preflightBackend(
	ctx context.Context,
	facts *serviceFacts,
	kind string,
	entryAgentID string,
	serviceAgentID string,
	input ServicePreflightInput,
) *ServicePreflightBackendResult {
	probeAgentID := serviceAgentID
	if strings.EqualFold(strings.TrimSpace(input.Routing.PathMode), storage.ServicePathDirect) {
		probeAgentID = entryAgentID
	}
	if probeAgentID == "" {
		probeAgentID = entryAgentID
	}
	probeAgent, _ := facts.agent(probeAgentID)

	res := &ServicePreflightBackendResult{
		Checked:   true,
		AgentID:   probeAgentID,
		AgentName: probeAgent.Name,
	}

	if kind == storage.ServiceKindPort {
		listenMode := strings.ToLower(strings.TrimSpace(input.Entry.ListenMode))
		if listenMode == "proxy" {
			res.Mode = "proxy"
			res.Status = "unsupported"
			res.ReasonCode = "proxy_mode"
			res.Message = "Proxy entry forwards dynamically to client-requested destinations and has no fixed backend to probe."
			return res
		}
		protocol := strings.ToLower(strings.TrimSpace(input.Entry.Protocol))
		if protocol == "" {
			protocol = storage.ServiceProtocolTCP
		}
		var host string
		var port int
		for _, backend := range input.Backends {
			if strings.TrimSpace(backend.Host) != "" || backend.Port != 0 {
				host = strings.TrimSpace(backend.Host)
				port = backend.Port
				break
			}
		}
		if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			host = strings.TrimSpace(host[1 : len(host)-1])
		}
		if host == "" || port < 1 || port > 65535 || strings.ContainsAny(host, " \t\r\n/[]") {
			res.Mode = protocol
			res.Status = "untested"
			res.ReasonCode = "invalid_target"
			res.Message = "Provide a valid backend host and port before running a reachability test."
			return res
		}
		target := net.JoinHostPort(host, strconv.Itoa(port))
		res.Target = target
		if protocol == storage.ServiceProtocolUDP {
			res.Mode = "udp"
			res.Status = "unsupported"
			res.ReasonCode = "udp_connectionless"
			res.Message = "UDP is connectionless and cannot verify application liveness with a handshake; target host and port format are valid."
			return res
		}
		res.Mode = "tcp"
		probe := s.runProbe(ctx, facts, probeAgentID, serviceProbeTarget{target: target, mode: "tcp"})
		fillPreflightBackendFromProbe(res, probe, probeAgent)
		if protocol == storage.ServiceProtocolTCPUDP {
			if res.Message != "" {
				res.Message += " (TCP side probed; UDP is connectionless.)"
			} else {
				res.Message = "TCP side probed; UDP is connectionless."
			}
		}
		return res
	}

	// Web service backend probe.
	var backendURL string
	hasPlugin := false
	for _, backend := range input.Backends {
		if backend.PluginProvider != nil || strings.EqualFold(strings.TrimSpace(backend.Kind), "plugin_provider") {
			hasPlugin = true
			continue
		}
		if u := strings.TrimSpace(backend.URL); u != "" {
			backendURL = u
			break
		}
	}
	if backendURL == "" {
		if hasPlugin {
			res.Mode = "plugin"
			res.Status = "unsupported"
			res.ReasonCode = "plugin_backend"
			res.Message = "Plugin provider backend runs inside the agent plugin runtime and does not require a network probe."
			return res
		}
		res.Mode = "http"
		res.Status = "untested"
		res.ReasonCode = "invalid_target"
		res.Message = "Provide a valid http:// or https:// backend URL before running a reachability test."
		return res
	}
	parsed, err := url.Parse(backendURL)
	if err != nil || parsed == nil || parsed.Host == "" || (strings.ToLower(parsed.Scheme) != "http" && strings.ToLower(parsed.Scheme) != "https") {
		res.Mode = "http"
		res.Target = backendURL
		res.Status = "untested"
		res.ReasonCode = "invalid_target"
		res.Message = "Backend URL must be a valid http:// or https:// address."
		return res
	}
	res.Mode = "http"
	res.Target = backendURL
	probe := s.runProbe(ctx, facts, probeAgentID, serviceProbeTarget{target: backendURL, mode: "http"})
	fillPreflightBackendFromProbe(res, probe, probeAgent)
	return res
}

func fillPreflightBackendFromProbe(res *ServicePreflightBackendResult, probe storage.ServiceProbe, agent AgentSummary) {
	res.LatencyMs = probe.LatencyMs
	res.HTTPStatusCode = probe.HTTPStatusCode
	if serviceProbeReachable(probe.Status) {
		res.Reachable = true
		res.Status = "reachable"
		if probe.HTTPStatusCode > 0 {
			res.Message = fmt.Sprintf("Backend responded with HTTP %d in %dms.", probe.HTTPStatusCode, probe.LatencyMs)
		} else {
			res.Message = fmt.Sprintf("Backend accepted connection in %dms.", probe.LatencyMs)
		}
		return
	}
	res.Reachable = false
	res.Error = strings.TrimSpace(probe.Error)
	if serviceAgentOffline(agent) {
		res.Status = "untested"
		res.ReasonCode = "agent_offline"
		res.Message = "Target node is offline; cannot probe backend reachability right now."
		return
	}
	reasonCode, tlsWarn, humanMsg := classifyBackendProbeError(probe.Status, probe.Error)
	res.ReasonCode = reasonCode
	res.TLSWarning = tlsWarn
	res.Message = humanMsg
	if probe.Status == "network_error" {
		res.Status = "unreachable"
	} else {
		res.Status = "untested"
	}
}

func classifyBackendProbeError(status, rawErr string) (code string, tlsWarning string, message string) {
	lower := strings.ToLower(strings.TrimSpace(rawErr))
	switch {
	case strings.Contains(lower, "connection refused") || strings.Contains(lower, "actively refused") || strings.Contains(lower, "econnrefused"):
		return "connection_refused", "", "Connection refused by backend host/port; confirm the backend service is listening."
	case strings.Contains(lower, "timeout") || strings.Contains(lower, "timed out") || strings.Contains(lower, "deadline exceeded") || strings.Contains(lower, "did not finish in time"):
		return "timeout", "", "Probe timed out waiting for the backend to respond."
	case strings.Contains(lower, "no such host") || strings.Contains(lower, "lookup ") || strings.Contains(lower, "name resolution") || strings.Contains(lower, "temporary failure in name resolution"):
		return "dns_failed", "", "Target node could not resolve the backend hostname."
	case strings.Contains(lower, "x509") || strings.Contains(lower, "certificate") || strings.Contains(lower, "tls:") || strings.Contains(lower, "tls handshake"):
		return "tls_error", strings.TrimSpace(rawErr), "TLS verification or handshake failed when connecting to the backend; check upstream TLS settings or certificate."
	case strings.Contains(lower, "probe task was not dispatched") || strings.Contains(lower, "session unavailable") || strings.Contains(lower, "not connected"):
		return "probe_unavailable", "", "Probe could not be dispatched to the target node right now."
	case status == "network_error":
		return "unreachable", "", "Target node could not reach the backend address."
	default:
		return "probe_unavailable", "", "Probe did not return a conclusive result."
	}
}

func (s *ServiceService) preflightDNS(ctx context.Context, entryAgent AgentSummary, rawFrontendURL string) *ServicePreflightDNSResult {
	res := &ServicePreflightDNSResult{
		Checked:     true,
		ResolvedIPs: []string{},
		ExpectedIPs: []string{},
	}
	host := extractPreflightHost(rawFrontendURL)
	if host == "" {
		res.Status = "invalid_domain"
		res.Message = "Enter a valid website URL or domain name before checking DNS."
		return res
	}
	res.Domain = host
	if net.ParseIP(host) != nil {
		res.Status = "ip_literal"
		res.ResolvedIPs = []string{host}
		res.Message = "Frontend address is an IP literal; DNS resolution is not required."
		return res
	}

	expectedIPs, expectedHost := collectAgentExpectedAddresses(entryAgent)
	res.ExpectedIPs = expectedIPs
	res.ExpectedHost = expectedHost

	resolver := s.dnsResolver
	if resolver == nil {
		resolver = defaultServiceDNSResolver{}
	}

	ipAddrs, ipErr := resolver.LookupIPAddr(ctx, host)
	if cname, cnameErr := resolver.LookupCNAME(ctx, host); cnameErr == nil {
		cleaned := strings.TrimSuffix(strings.TrimSpace(cname), ".")
		if cleaned != "" && !strings.EqualFold(cleaned, host) {
			res.CNAME = cleaned
		}
	}

	seenIPs := map[string]struct{}{}
	for _, addr := range ipAddrs {
		if addr.IP == nil {
			continue
		}
		canonical := addr.IP.String()
		if _, dup := seenIPs[canonical]; dup {
			continue
		}
		seenIPs[canonical] = struct{}{}
		res.ResolvedIPs = append(res.ResolvedIPs, canonical)
	}

	setSuggestedRecord := func() {
		if expectedHost != "" {
			res.SuggestedType = "CNAME"
			res.SuggestedValue = expectedHost
			return
		}
		if len(expectedIPs) > 0 {
			parsed := net.ParseIP(expectedIPs[0])
			if parsed != nil && parsed.To4() == nil {
				res.SuggestedType = "AAAA"
			} else {
				res.SuggestedType = "A"
			}
			res.SuggestedValue = expectedIPs[0]
		}
	}

	if ipErr != nil && len(res.ResolvedIPs) == 0 {
		res.Error = ipErr.Error()
		if errors.Is(ipErr, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
			res.Status = "timeout"
			res.Message = "DNS lookup timed out; you can retry or continue saving without waiting."
			setSuggestedRecord()
			return res
		}
		res.Status = "unresolved"
		setSuggestedRecord()
		if res.SuggestedValue != "" {
			res.Message = fmt.Sprintf("Domain %s does not resolve yet; point a %s record to %s.", host, res.SuggestedType, res.SuggestedValue)
		} else {
			res.Message = fmt.Sprintf("Domain %s does not resolve yet, and the entry node has no reported public IP; check your entry server's public IP and create a DNS A/AAAA record.", host)
		}
		return res
	}

	if len(expectedIPs) == 0 && expectedHost == "" {
		res.Status = "entry_ip_unknown"
		res.Message = fmt.Sprintf("Domain %s resolves to %s, but the entry node has no reported address to compare against. Confirm it matches your entry server's public IP.", host, strings.Join(res.ResolvedIPs, ", "))
		return res
	}

	if dnsMatchesExpected(res.ResolvedIPs, res.CNAME, expectedIPs, expectedHost) {
		res.Status = "matched"
		res.Message = fmt.Sprintf("Domain %s resolves to the entry node address.", host)
		return res
	}

	res.Status = "mismatch"
	setSuggestedRecord()
	if res.SuggestedValue != "" {
		res.Message = fmt.Sprintf("Domain %s currently resolves to %s, which does not match entry node address %s.", host, strings.Join(res.ResolvedIPs, ", "), res.SuggestedValue)
	} else {
		res.Message = fmt.Sprintf("Domain %s currently resolves to %s, which does not match the entry node.", host, strings.Join(res.ResolvedIPs, ", "))
	}
	return res
}

func extractPreflightHost(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	candidate := trimmed
	if !strings.Contains(candidate, "://") {
		candidate = "https://" + candidate
	}
	parsed, err := url.Parse(candidate)
	if err != nil || parsed == nil {
		return ""
	}
	host := strings.TrimSuffix(strings.Trim(strings.TrimSpace(parsed.Hostname()), "[]"), ".")
	if host == "" || strings.ContainsAny(host, " \t\r\n/") {
		return ""
	}
	return strings.ToLower(host)
}

func collectAgentExpectedAddresses(agent AgentSummary) ([]string, string) {
	expectedIPs := []string{}
	seen := map[string]struct{}{}
	addIP := func(raw string) {
		trimmed := strings.Trim(strings.TrimSpace(raw), "[]")
		if trimmed == "" {
			return
		}
		parsed := net.ParseIP(trimmed)
		if parsed == nil || parsed.IsUnspecified() || parsed.IsLoopback() {
			return
		}
		canonical := parsed.String()
		if _, dup := seen[canonical]; dup {
			return
		}
		seen[canonical] = struct{}{}
		expectedIPs = append(expectedIPs, canonical)
	}

	addIP(agent.LastSeenIPv4)
	addIP(agent.LastSeenIPv6)
	addIP(agent.LastSeenIP)
	if rawURL := strings.TrimSpace(agent.AgentURL); rawURL != "" {
		if parsed, err := url.Parse(rawURL); err == nil && parsed != nil {
			addIP(parsed.Hostname())
		}
	}

	expectedHost := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(agent.DdnsDomain)), ".")
	if expectedHost != "" && net.ParseIP(expectedHost) != nil {
		addIP(expectedHost)
		expectedHost = ""
	}
	return expectedIPs, expectedHost
}

func dnsMatchesExpected(resolvedIPs []string, cname string, expectedIPs []string, expectedHost string) bool {
	if expectedHost != "" && cname != "" && strings.EqualFold(strings.TrimSuffix(cname, "."), strings.TrimSuffix(expectedHost, ".")) {
		return true
	}
	for _, resolved := range resolvedIPs {
		rip := net.ParseIP(resolved)
		if rip == nil {
			continue
		}
		for _, expected := range expectedIPs {
			eip := net.ParseIP(expected)
			if eip != nil && rip.Equal(eip) {
				return true
			}
		}
	}
	return false
}
