package servicespec

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"path"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// CheckConflicts verifies that candidate can run beside the other services and
// the relay listeners of its entry agents. It applies the rule-era checks on
// the compiled runtime entries of each agent:
//   - web: one frontend binding (scheme://host:port/path) per agent, including
//     the synthesized http:80 redirect binding, and no https listener on port
//     80 beside an http→https redirect;
//   - port: no overlapping protocol/host/port ranges, except tls_sni entries on
//     the same host and port whose SNI routes do not overlap;
//   - every enabled UDP proxy entry needs an enabled same-host, same-port TCP
//     proxy entry on its agent;
//   - enabled entries may not claim a port already claimed by another entry
//     type or by an enabled relay listener (snapshot listener claims).
//
// others may include the stored version of candidate; it is ignored by ID.
func CheckConflicts(candidate storage.Service, others []storage.Service, listeners []storage.RelayListenerRow) error {
	maxID := candidate.ID
	for _, id := range storage.ServiceRuntimeEntryIDs(candidate) {
		if id > maxID {
			maxID = id
		}
	}
	remaining := make([]storage.Service, 0, len(others))
	for _, service := range others {
		if service.ID != candidate.ID {
			for _, id := range storage.ServiceRuntimeEntryIDs(service) {
				if id > maxID {
					maxID = id
				}
			}
			remaining = append(remaining, service)
		}
	}
	candidate = ensureSyntheticSecondaryID(candidate, &maxID)
	for index := range remaining {
		remaining[index] = ensureSyntheticSecondaryID(remaining[index], &maxID)
	}
	candidateRows, err := storage.CompileServiceRows(candidate)
	if err != nil {
		return &ValidationError{Fields: []FieldError{{Field: "service", Message: err.Error()}}}
	}
	otherRows, err := storage.CompileServicesRows(remaining)
	if err != nil {
		return fmt.Errorf("compile existing services: %w", err)
	}
	owners := entryOwners(remaining, otherRows)
	ownerOf := func(agentID string, id int) int {
		if owner, ok := owners[entryKey(agentID, id)]; ok {
			return owner
		}
		return id
	}

	for _, row := range candidateRows.HTTPRules {
		if err := checkHTTPBinding(row, otherRows.HTTPRules, ownerOf); err != nil {
			return err
		}
	}
	for _, row := range candidateRows.L4Rules {
		if err := checkL4Listen(row, otherRows.L4Rules, ownerOf); err != nil {
			return err
		}
	}
	for _, agentID := range storage.ServiceEntryAgentIDs(candidate) {
		otherAgentRows := otherRows.ForAgent(agentID)
		candidateAgentRows := candidateRows.ForAgent(agentID)
		combined := append(append([]storage.L4RuleRow(nil), otherAgentRows.L4Rules...), candidateAgentRows.L4Rules...)
		if err := checkUDPProxyPairs(agentID, combined, ownerOf); err != nil {
			return err
		}
		if err := checkListenerClaims(agentID, candidateAgentRows, otherAgentRows, listeners, ownerOf); err != nil {
			return err
		}
	}
	return nil
}

// ValidateUDPProxyPairs checks every agent of services for UDP proxy entries
// that lost their TCP proxy partner (for example after a delete or disable).
func ValidateUDPProxyPairs(services []storage.Service) error {
	rows, err := storage.CompileServicesRows(services)
	if err != nil {
		return err
	}
	owners := entryOwners(services, rows)
	ownerOf := func(agentID string, id int) int {
		if owner, ok := owners[entryKey(agentID, id)]; ok {
			return owner
		}
		return id
	}
	agents := map[string]struct{}{}
	for _, row := range rows.L4Rules {
		agents[row.AgentID] = struct{}{}
	}
	for agentID := range agents {
		if err := checkUDPProxyPairs(agentID, rows.ForAgent(agentID).L4Rules, ownerOf); err != nil {
			return err
		}
	}
	return nil
}

func entryKey(agentID string, id int) string {
	return agentID + "\x00" + strconv.Itoa(id)
}

func entryOwners(services []storage.Service, rows storage.ServiceRuntimeRows) map[string]int {
	owners := make(map[string]int, len(rows.HTTPRules)+len(rows.L4Rules))
	for _, service := range services {
		if service.State.Deletion != nil && service.State.Deletion.Pending {
			continue
		}
		if agentID := strings.TrimSpace(service.EntryAgentID); agentID != "" {
			if service.ID > 0 {
				owners[entryKey(agentID, service.ID)] = service.ID
			}
			if strings.TrimSpace(service.Kind) == storage.ServiceKindPort &&
				strings.EqualFold(strings.TrimSpace(service.Entry.Protocol), storage.ServiceProtocolTCPUDP) &&
				service.State.SecondaryEntryID > 0 {
				owners[entryKey(agentID, service.State.SecondaryEntryID)] = service.ID
			}
		}
		if cutover := service.State.Cutover; cutover != nil && cutover.Previous != nil {
			prev := cutover.Previous
			if agentID := strings.TrimSpace(prev.Config.EntryAgentID); agentID != "" {
				entryID := prev.EntryID
				if entryID <= 0 {
					entryID = service.ID
				}
				if entryID > 0 {
					owners[entryKey(agentID, entryID)] = service.ID
				}
				kind := strings.TrimSpace(prev.Config.Kind)
				if kind == "" {
					kind = strings.TrimSpace(service.Kind)
				}
				if kind == storage.ServiceKindPort &&
					strings.EqualFold(strings.TrimSpace(prev.Config.Entry.Protocol), storage.ServiceProtocolTCPUDP) &&
					prev.SecondaryEntryID > 0 {
					owners[entryKey(agentID, prev.SecondaryEntryID)] = service.ID
				}
			}
		}
	}
	return owners
}

func checkHTTPBinding(candidate storage.HTTPRuleRow, others []storage.HTTPRuleRow, ownerOf func(string, int) int) error {
	identities := httpBindingIdentities(candidate)
	candidateHTTPSPort80 := isHTTPSPort80(candidate.FrontendURL)
	for _, other := range others {
		if other.AgentID != candidate.AgentID {
			continue
		}
		otherIdentities := httpBindingIdentities(other)
		for identity, candidateRedirect := range identities {
			otherRedirect, exists := otherIdentities[identity]
			if !exists {
				continue
			}
			message := fmt.Sprintf("frontend_url conflicts with existing service #%d", ownerOf(other.AgentID, other.ID))
			field := "entry.frontend_url"
			if candidateRedirect || otherRedirect {
				message = fmt.Sprintf("redirect_http_to_https conflicts with existing service #%d on port 80", ownerOf(other.AgentID, other.ID))
				if candidateRedirect {
					field = "entry.redirect_http_to_https"
				}
			}
			return &ConflictError{Field: field, AgentID: candidate.AgentID, ServiceID: ownerOf(other.AgentID, other.ID), Message: message}
		}
		if candidateHTTPSPort80 && other.RedirectHTTPToHTTPS {
			return &ConflictError{Field: "entry.frontend_url", AgentID: candidate.AgentID, ServiceID: ownerOf(other.AgentID, other.ID), Message: fmt.Sprintf("https listener on port 80 conflicts with redirect_http_to_https of service #%d", ownerOf(other.AgentID, other.ID))}
		}
		if candidate.RedirectHTTPToHTTPS && isHTTPSPort80(other.FrontendURL) {
			return &ConflictError{Field: "entry.redirect_http_to_https", AgentID: candidate.AgentID, ServiceID: ownerOf(other.AgentID, other.ID), Message: fmt.Sprintf("redirect_http_to_https conflicts with https listener on port 80: service #%d", ownerOf(other.AgentID, other.ID))}
		}
	}
	return nil
}

// httpBindingIdentities returns the frontend binding and, when enabled, the
// synthesized http:80 redirect binding (value true).
func httpBindingIdentities(row storage.HTTPRuleRow) map[string]bool {
	identities := map[string]bool{}
	parsed, err := url.Parse(strings.TrimSpace(row.FrontendURL))
	if err != nil || parsed == nil {
		return identities
	}
	scheme := strings.ToLower(strings.TrimSpace(parsed.Scheme))
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if scheme == "" || host == "" {
		return identities
	}
	port := parsed.Port()
	if port == "" {
		switch scheme {
		case "https":
			port = "443"
		case "http":
			port = "80"
		default:
			return identities
		}
	}
	identities[scheme+"://"+host+":"+port+frontendPath(parsed.Path)] = false
	if row.RedirectHTTPToHTTPS && scheme == "https" {
		identities["http://"+host+":80"+frontendPath(parsed.Path)] = true
	}
	return identities
}

func frontendPath(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return "/"
	}
	cleaned := path.Clean(raw)
	if !strings.HasPrefix(cleaned, "/") {
		cleaned = "/" + cleaned
	}
	return cleaned
}

func isHTTPSPort80(frontendURL string) bool {
	parsed, err := url.Parse(strings.TrimSpace(frontendURL))
	return err == nil && parsed != nil && strings.EqualFold(parsed.Scheme, "https") && parsed.Port() == "80"
}

func checkL4Listen(candidate storage.L4RuleRow, others []storage.L4RuleRow, ownerOf func(string, int) int) error {
	for _, other := range others {
		if other.AgentID != candidate.AgentID || !l4ListenConflicts(other, candidate) {
			continue
		}
		owner := ownerOf(other.AgentID, other.ID)
		spec := formatListenSpec(listenHost(candidate), candidate.ListenPort, candidate.ListenPortEnd)
		if isTLSSNI(other) && isTLSSNI(candidate) && normalizeListenHost(listenHost(other)) == normalizeListenHost(listenHost(candidate)) {
			return &ConflictError{Field: "entry.sni_hosts", AgentID: candidate.AgentID, ServiceID: owner, Message: fmt.Sprintf("tls_sni listen %s:%s has conflicting SNI route with service #%d", protocolOf(candidate), spec, owner)}
		}
		return &ConflictError{Field: "entry.listen_port", AgentID: candidate.AgentID, ServiceID: owner, Message: fmt.Sprintf("listen %s:%s conflicts with service #%d", protocolOf(candidate), spec, owner)}
	}
	return nil
}

func checkUDPProxyPairs(agentID string, rows []storage.L4RuleRow, ownerOf func(string, int) int) error {
	for _, row := range rows {
		if !row.Enabled || !isUDPProxy(row) {
			continue
		}
		paired := false
		for _, other := range rows {
			if other.Enabled && isTCPProxy(other) && listenHost(other) == listenHost(row) && other.ListenPort == row.ListenPort {
				paired = true
				break
			}
		}
		if !paired {
			owner := ownerOf(agentID, row.ID)
			return &ConflictError{Field: "entry.protocol", AgentID: agentID, ServiceID: owner, Message: fmt.Sprintf("udp proxy entry of service #%d requires a same-port TCP SOCKS5 proxy entry on the same agent", owner)}
		}
	}
	return nil
}

func l4ListenConflicts(left, right storage.L4RuleRow) bool {
	if !strings.EqualFold(protocolOf(left), protocolOf(right)) {
		return false
	}
	leftHost := normalizeListenHost(listenHost(left))
	rightHost := normalizeListenHost(listenHost(right))
	if !hostsOverlap(leftHost, rightHost) {
		return false
	}
	leftStart, leftEnd := portBounds(left.ListenPort, left.ListenPortEnd)
	rightStart, rightEnd := portBounds(right.ListenPort, right.ListenPortEnd)
	if leftStart > rightEnd || rightStart > leftEnd {
		return false
	}
	if isTLSSNI(left) && isTLSSNI(right) && leftHost == rightHost {
		return sniRoutesConflict(parseStrings(left.SNIHostsJSON), left.SNIDefault, parseStrings(right.SNIHostsJSON), right.SNIDefault)
	}
	return true
}

type listenerClaim struct {
	network    string
	host       string
	portStart  int
	portEnd    int
	owner      string
	serviceID  int
	field      string
	tlsSNI     bool
	sniHosts   []string
	sniDefault bool
}

// checkListenerClaims mirrors the snapshot publish check for the candidate's
// enabled entries: HTTP ingress per scheme, L4 entries and relay listeners
// may not share a network/host/port.
func checkListenerClaims(agentID string, candidate, others storage.ServiceRuntimeRows, listeners []storage.RelayListenerRow, ownerOf func(string, int) int) error {
	candidateClaims := runtimeClaims(candidate, ownerOf)
	otherClaims := runtimeClaims(others, ownerOf)
	for _, listener := range listeners {
		if strings.TrimSpace(listener.AgentID) != agentID || !listener.Enabled {
			continue
		}
		network := "tcp"
		if strings.EqualFold(strings.TrimSpace(listener.TransportMode), "quic") {
			network = "udp"
		}
		hosts := parseStrings(listener.BindHostsJSON)
		if len(hosts) == 0 {
			hosts = []string{listener.ListenHost}
		}
		for _, host := range hosts {
			otherClaims = append(otherClaims, listenerClaim{network: network, host: host, portStart: listener.ListenPort, portEnd: listener.ListenPort, owner: fmt.Sprintf("relay listener %d", listener.ID)})
		}
	}
	for _, claim := range candidateClaims {
		for _, other := range otherClaims {
			if claim.owner == other.owner || claim.network != other.network {
				continue
			}
			if claim.portStart > other.portEnd || other.portStart > claim.portEnd {
				continue
			}
			left, right := normalizeListenHost(claim.host), normalizeListenHost(other.host)
			if !hostsOverlap(left, right) {
				continue
			}
			if claim.tlsSNI && other.tlsSNI && left == right && claim.portStart == claim.portEnd && other.portStart == other.portEnd && claim.portStart == other.portStart &&
				!sniRoutesConflict(claim.sniHosts, claim.sniDefault, other.sniHosts, other.sniDefault) {
				continue
			}
			return &ConflictError{Field: claim.field, AgentID: agentID, ServiceID: other.serviceID, Message: fmt.Sprintf("%s conflicts with %s on %s %s", claim.owner, other.owner, claim.network, formatListenSpec(left, claim.portStart, claim.portEnd))}
		}
	}
	return nil
}

func runtimeClaims(rows storage.ServiceRuntimeRows, ownerOf func(string, int) int) []listenerClaim {
	claims := []listenerClaim{}
	for _, row := range rows.HTTPRules {
		if !row.Enabled {
			continue
		}
		parsed, err := url.Parse(strings.TrimSpace(row.FrontendURL))
		if err != nil || parsed.Host == "" {
			continue
		}
		scheme := strings.ToLower(parsed.Scheme)
		port, err := strconv.Atoi(parsed.Port())
		if err != nil {
			switch scheme {
			case "http":
				port = 80
			case "https":
				port = 443
			default:
				continue
			}
		}
		claims = append(claims, listenerClaim{network: "tcp", host: "0.0.0.0", portStart: port, portEnd: port, owner: "HTTP " + scheme + " ingress", serviceID: ownerOf(row.AgentID, row.ID), field: "entry.frontend_url"})
	}
	for _, row := range rows.L4Rules {
		if !row.Enabled {
			continue
		}
		start, end := portBounds(row.ListenPort, row.ListenPortEnd)
		owner := ownerOf(row.AgentID, row.ID)
		claims = append(claims, listenerClaim{
			network: strings.ToLower(protocolOf(row)), host: listenHost(row), portStart: start, portEnd: end,
			owner: fmt.Sprintf("service #%d", owner), serviceID: owner, field: "entry.listen_port",
			tlsSNI: isTLSSNI(row), sniHosts: parseStrings(row.SNIHostsJSON), sniDefault: row.SNIDefault,
		})
	}
	return claims
}

func sniRoutesConflict(leftHosts []string, leftDefault bool, rightHosts []string, rightDefault bool) bool {
	if leftDefault && rightDefault {
		return true
	}
	if len(leftHosts) == 0 || len(rightHosts) == 0 {
		return false
	}
	seen := map[string]struct{}{}
	for _, host := range leftHosts {
		seen[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))] = struct{}{}
	}
	for _, host := range rightHosts {
		if _, ok := seen[strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))]; ok {
			return true
		}
	}
	return false
}

func protocolOf(row storage.L4RuleRow) string {
	protocol := strings.ToLower(strings.TrimSpace(row.Protocol))
	if protocol == "" {
		return "tcp"
	}
	return protocol
}

func listenModeOf(row storage.L4RuleRow) string {
	mode := strings.ToLower(strings.TrimSpace(row.ListenMode))
	if mode == "" {
		return "tcp"
	}
	return mode
}

func isTLSSNI(row storage.L4RuleRow) bool {
	return listenModeOf(row) == "tls_sni" && protocolOf(row) == "tcp"
}

func isUDPProxy(row storage.L4RuleRow) bool {
	return listenModeOf(row) == "proxy" && protocolOf(row) == "udp"
}

func isTCPProxy(row storage.L4RuleRow) bool {
	return listenModeOf(row) == "proxy" && protocolOf(row) == "tcp"
}

func listenHost(row storage.L4RuleRow) string {
	return strings.TrimSpace(row.ListenHost)
}

func portBounds(start, end int) (int, int) {
	if end <= start {
		end = start
	}
	return start, end
}

func normalizeListenHost(host string) string {
	host = strings.TrimSpace(strings.Trim(host, "[]"))
	if host == "" || host == "*" {
		return "0.0.0.0"
	}
	if parsed := net.ParseIP(host); parsed != nil {
		return parsed.String()
	}
	return strings.ToLower(host)
}

func hostsOverlap(left, right string) bool {
	if left == right {
		return true
	}
	return left == "0.0.0.0" || left == "::" || right == "0.0.0.0" || right == "::"
}

func formatListenSpec(host string, port, portEnd int) string {
	if portEnd > port {
		return fmt.Sprintf("%s:%d-%d", host, port, portEnd)
	}
	return fmt.Sprintf("%s:%d", host, port)
}

func parseStrings(raw string) []string {
	var values []string
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &values); err != nil {
		return nil
	}
	return values
}

// ensureSyntheticSecondaryID assigns a temporary non-colliding secondary slot
// ID to an unallocated tcp_udp service (for example during dry-run conflict
// checks) so CompileServiceRows emits both TCP and UDP entries.
func ensureSyntheticSecondaryID(service storage.Service, maxID *int) storage.Service {
	if service.Kind == storage.ServiceKindPort &&
		strings.EqualFold(strings.TrimSpace(service.Entry.Protocol), storage.ServiceProtocolTCPUDP) &&
		service.State.SecondaryEntryID <= 0 {
		*maxID++
		service.State.SecondaryEntryID = *maxID
	}
	if cutover := service.State.Cutover; cutover != nil && cutover.Previous != nil &&
		cutover.Previous.Config.Kind == storage.ServiceKindPort &&
		strings.EqualFold(strings.TrimSpace(cutover.Previous.Config.Entry.Protocol), storage.ServiceProtocolTCPUDP) &&
		cutover.Previous.SecondaryEntryID <= 0 {
		copied := *cutover
		prev := *cutover.Previous
		*maxID++
		prev.SecondaryEntryID = *maxID
		copied.Previous = &prev
		service.State.Cutover = &copied
	}
	return service
}
