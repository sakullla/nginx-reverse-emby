package l4

import (
	"fmt"
	"net"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

const MaxL4PortRangeCount = 1000

type Rule = model.L4Rule

func ValidateRule(rule Rule) error {
	protocol := strings.ToLower(strings.TrimSpace(rule.Protocol))
	if protocol == "" {
		protocol = "tcp"
	}
	if protocol != "tcp" && protocol != "udp" {
		return fmt.Errorf("unsupported protocol %q", rule.Protocol)
	}

	if strings.TrimSpace(rule.ListenHost) == "" {
		return fmt.Errorf("listen_host is required")
	}
	if rule.ListenPort < 0 || rule.ListenPort > 65535 {
		return fmt.Errorf("listen_port must be between 0 and 65535")
	}

	listenMode := strings.ToLower(strings.TrimSpace(rule.ListenMode))
	if listenMode == "" {
		listenMode = "tcp"
	}
	if listenMode != "tcp" && listenMode != "proxy" && listenMode != "tls_sni" {
		return fmt.Errorf("listen_mode must be tcp, proxy, or tls_sni")
	}
	if listenMode == "tls_sni" && protocol != "tcp" {
		return fmt.Errorf("listen_mode=tls_sni requires protocol tcp")
	}

	portEnd := rule.ListenPortEnd
	if portEnd < 0 || portEnd > 65535 {
		return fmt.Errorf("listen_port_end must be between 0 and 65535")
	}
	if portEnd == rule.ListenPort {
		portEnd = 0
	}
	if portEnd > 0 {
		if rule.ListenPort < 1 {
			return fmt.Errorf("listen_port must be between 1 and 65535 when listen_port_end is set")
		}
		if portEnd < rule.ListenPort {
			return fmt.Errorf("listen_port_end must be greater than or equal to listen_port")
		}
		if portEnd-rule.ListenPort+1 > MaxL4PortRangeCount {
			return fmt.Errorf("listen port range cannot exceed %d ports", MaxL4PortRangeCount)
		}
		if listenMode == "proxy" {
			return fmt.Errorf("listen_mode=proxy does not support port ranges")
		}
		if listenMode == "tls_sni" {
			return fmt.Errorf("listen_mode=tls_sni does not support port ranges")
		}
	}

	backendPortMode := strings.ToLower(strings.TrimSpace(rule.BackendPortMode))
	switch backendPortMode {
	case "", "offset", "fixed":
	default:
		return fmt.Errorf("backend_port_mode must be offset or fixed")
	}

	if isProxyEntryRule(rule) {
		if protocol != "tcp" && protocol != "udp" {
			return fmt.Errorf("listen_mode=proxy requires protocol tcp or udp")
		}
		if err := validateL4RuleTuning(rule.Tuning); err != nil {
			return err
		}
		return validateProxyEntryRule(rule)
	}
	if err := validateL4RuleTuning(rule.Tuning); err != nil {
		return err
	}
	if isTLSSNIRule(rule) {
		if len(rule.SNIHosts) == 0 && !rule.SNIDefault {
			return fmt.Errorf("listen_mode=tls_sni requires at least one sni_hosts entry or sni_default")
		}
		for _, host := range rule.SNIHosts {
			if _, err := normalizeL4SNIHost(host); err != nil {
				return err
			}
		}
	}

	backends := rule.Backends
	if len(backends) == 0 {
		return fmt.Errorf("at least one backend is required")
	}
	span := 0
	if portEnd > rule.ListenPort {
		span = portEnd - rule.ListenPort
	}
	effectivePortMode := backendPortMode
	if span > 0 && effectivePortMode == "" {
		effectivePortMode = "offset"
	}
	for _, backend := range backends {
		if strings.TrimSpace(backend.Host) == "" {
			return fmt.Errorf("backend host is required")
		}
		if backend.Port < 1 || backend.Port > 65535 {
			return fmt.Errorf("backend port must be between 1 and 65535")
		}
		if span > 0 && effectivePortMode == "offset" && backend.Port+span > 65535 {
			return fmt.Errorf("offset backend port %d+%d exceeds 65535", backend.Port, span)
		}
	}
	return nil
}

func validateProxyEntryRule(rule Rule) error {
	protocol := strings.ToLower(strings.TrimSpace(rule.Protocol))
	if protocol != "tcp" && protocol != "udp" {
		return fmt.Errorf("listen_mode=proxy requires protocol tcp or udp")
	}
	return nil
}

func isProxyEntryRule(rule Rule) bool {
	listenMode := strings.ToLower(strings.TrimSpace(rule.ListenMode))
	return listenMode == "proxy"
}

func isTLSSNIRule(rule Rule) bool {
	protocol := strings.ToLower(strings.TrimSpace(rule.Protocol))
	if protocol == "" {
		protocol = "tcp"
	}
	return protocol == "tcp" && strings.EqualFold(strings.TrimSpace(rule.ListenMode), "tls_sni")
}

func l4RuleEffectivePortEnd(rule model.L4Rule) int {
	if rule.ListenPortEnd > rule.ListenPort {
		return rule.ListenPortEnd
	}
	return rule.ListenPort
}

func expandL4RulePort(rule model.L4Rule, port int) model.L4Rule {
	expanded := rule
	offset := port - rule.ListenPort
	expanded.ListenPort = port
	expanded.ListenPortEnd = 0
	if offset > 0 && !strings.EqualFold(strings.TrimSpace(rule.BackendPortMode), "fixed") {
		backends := make([]model.L4Backend, len(rule.Backends))
		for i, backend := range rule.Backends {
			backends[i] = model.L4Backend{
				Host: backend.Host,
				Port: backend.Port + offset,
			}
		}
		expanded.Backends = backends
	} else if len(rule.Backends) > 0 {
		expanded.Backends = append([]model.L4Backend(nil), rule.Backends...)
	}
	return expanded
}

func expandL4RulePorts(rule model.L4Rule) []model.L4Rule {
	endPort := l4RuleEffectivePortEnd(rule)
	if endPort <= rule.ListenPort {
		return []model.L4Rule{expandL4RulePort(rule, rule.ListenPort)}
	}
	count := endPort - rule.ListenPort + 1
	expanded := make([]model.L4Rule, 0, count)
	for port := rule.ListenPort; port <= endPort; port++ {
		expanded = append(expanded, expandL4RulePort(rule, port))
	}
	return expanded
}

func normalizeL4SNIHost(raw string) (string, error) {
	host := strings.ToLower(strings.TrimSpace(raw))
	host = strings.TrimSuffix(host, ".")
	if host == "" {
		return "", fmt.Errorf("sni_hosts contains an empty hostname")
	}
	if len(host) > 253 || strings.ContainsAny(host, " \t\r\n:/") {
		return "", fmt.Errorf("invalid sni hostname %q", raw)
	}
	checkHost := host
	if strings.HasPrefix(host, "*.") {
		checkHost = host[2:]
		if checkHost == "" || strings.Contains(checkHost, "*") {
			return "", fmt.Errorf("invalid wildcard sni hostname %q", raw)
		}
	} else if strings.Contains(host, "*") {
		return "", fmt.Errorf("wildcard sni hostname must start with '*.' (%q)", raw)
	}
	if net.ParseIP(checkHost) != nil {
		return "", fmt.Errorf("sni hostname cannot be an IP address (%q)", raw)
	}
	labels := strings.Split(checkHost, ".")
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return "", fmt.Errorf("invalid sni hostname %q", raw)
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return "", fmt.Errorf("invalid sni hostname %q", raw)
			}
		}
	}
	return host, nil
}

func validateL4RuleConflicts(rules []model.L4Rule) error {
	type listenerOwner struct {
		sni      bool
		exactSNI map[string]int
		hasDef   bool
		ruleID   int
	}
	owners := make(map[string]*listenerOwner)
	for idx, rule := range rules {
		// Ephemeral port 0 is used only in unit tests to let the OS pick distinct ports.
		if rule.ListenPort == 0 && rule.ListenPortEnd == 0 {
			continue
		}
		ruleSNI := isTLSSNIRule(rule)
		for _, expanded := range expandL4RulePorts(rule) {
			key := l4BindingKey(expanded)
			owner, exists := owners[key]
			if !exists {
				owner = &listenerOwner{
					sni:      ruleSNI,
					exactSNI: make(map[string]int),
					ruleID:   rule.ID,
				}
				owners[key] = owner
			} else if !owner.sni || !ruleSNI {
				return fmt.Errorf("l4 listen binding %s conflicts with another rule", key)
			}
			if ruleSNI {
				if rule.SNIDefault {
					if owner.hasDef {
						return fmt.Errorf("l4 tls_sni binding %s has duplicate sni_default rule", key)
					}
					owner.hasDef = true
				}
				for _, rawHost := range rule.SNIHosts {
					host, err := normalizeL4SNIHost(rawHost)
					if err != nil {
						return err
					}
					if prevIdx, dup := owner.exactSNI[host]; dup && prevIdx != idx {
						return fmt.Errorf("l4 tls_sni binding %s has conflicting sni host %q", key, host)
					}
					owner.exactSNI[host] = idx
				}
			}
		}
	}
	return nil
}
