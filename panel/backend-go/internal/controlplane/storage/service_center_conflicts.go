package storage

import (
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"
)

// serviceCenterEntryConflicts reports runtime entries of added that collide
// with existing services or relay listeners on the same agent: the same HTTP
// frontend binding (scheme, host, port, path), overlapping L4 listen ports of
// the same protocol (tls_sni entries only collide on a shared SNI host or
// two defaults), and L4 TCP ports already used by a relay listener. Such
// entries would make the agent reject its next snapshot, so the guarded
// increment records them as report warnings.
func serviceCenterEntryConflicts(existing, added []Service, listeners []RelayListenerRow) []ServiceMigrationIssue {
	existingRows, err := CompileServicesRows(existing)
	if err != nil {
		return nil
	}
	issues := []ServiceMigrationIssue{}
	for _, service := range added {
		rows, err := CompileServiceRows(service)
		if err != nil {
			continue
		}
		for _, row := range rows.HTTPRules {
			binding, ok := serviceCenterHTTPBinding(row.FrontendURL)
			if !ok {
				continue
			}
			for _, other := range existingRows.HTTPRules {
				if other.AgentID != row.AgentID || other.ID == row.ID {
					continue
				}
				if otherBinding, ok := serviceCenterHTTPBinding(other.FrontendURL); ok && otherBinding == binding {
					issues = append(issues, ServiceMigrationIssue{
						ServiceID: service.ID, Source: fmt.Sprintf("http_rule %s:%d", row.AgentID, row.ID),
						Reason: fmt.Sprintf("frontend %s on agent %s conflicts with service entry %d", row.FrontendURL, row.AgentID, other.ID),
					})
				}
			}
		}
		for _, row := range rows.L4Rules {
			for _, other := range existingRows.L4Rules {
				if other.AgentID != row.AgentID || other.ID == row.ID || !serviceCenterL4Conflict(row, other) {
					continue
				}
				issues = append(issues, ServiceMigrationIssue{
					ServiceID: service.ID, Source: fmt.Sprintf("l4_rule %s:%d", row.AgentID, row.ID),
					Reason: fmt.Sprintf("%s listen port %s on agent %s conflicts with service entry %d", row.Protocol, serviceCenterPortSpec(row), row.AgentID, other.ID),
				})
			}
			if !strings.EqualFold(strings.TrimSpace(row.Protocol), "udp") {
				low, high := serviceCenterL4Ports(row)
				for _, listener := range listeners {
					if listener.AgentID != row.AgentID || listener.ListenPort < low || listener.ListenPort > high {
						continue
					}
					issues = append(issues, ServiceMigrationIssue{
						ServiceID: service.ID, Source: fmt.Sprintf("l4_rule %s:%d", row.AgentID, row.ID),
						Reason: fmt.Sprintf("tcp listen port %d on agent %s is used by relay listener %d", listener.ListenPort, row.AgentID, listener.ID),
					})
				}
			}
		}
	}
	sort.SliceStable(issues, func(i, j int) bool {
		if issues[i].ServiceID != issues[j].ServiceID {
			return issues[i].ServiceID < issues[j].ServiceID
		}
		return issues[i].Reason < issues[j].Reason
	})
	return issues
}

func serviceCenterHTTPBinding(frontendURL string) (string, bool) {
	parsed, err := url.Parse(strings.TrimSpace(frontendURL))
	if err != nil || parsed.Hostname() == "" {
		return "", false
	}
	scheme := strings.ToLower(parsed.Scheme)
	port := parsed.Port()
	if port == "" {
		switch scheme {
		case "https":
			port = "443"
		default:
			port = "80"
		}
	}
	path := strings.TrimRight(parsed.EscapedPath(), "/")
	return strings.ToLower(parsed.Hostname()) + "|" + port + "|" + path, true
}

func serviceCenterL4Ports(row L4RuleRow) (int, int) {
	low, high := row.ListenPort, row.ListenPortEnd
	if high < low {
		high = low
	}
	return low, high
}

func serviceCenterPortSpec(row L4RuleRow) string {
	low, high := serviceCenterL4Ports(row)
	if high > low {
		return strconv.Itoa(low) + "-" + strconv.Itoa(high)
	}
	return strconv.Itoa(low)
}

func serviceCenterL4Conflict(left, right L4RuleRow) bool {
	if !strings.EqualFold(strings.TrimSpace(left.Protocol), strings.TrimSpace(right.Protocol)) {
		return false
	}
	leftLow, leftHigh := serviceCenterL4Ports(left)
	rightLow, rightHigh := serviceCenterL4Ports(right)
	if leftHigh < rightLow || rightHigh < leftLow {
		return false
	}
	if !serviceCenterListenHostsOverlap(left.ListenHost, right.ListenHost) {
		return false
	}
	leftSNI := strings.EqualFold(left.ListenMode, "tls_sni")
	rightSNI := strings.EqualFold(right.ListenMode, "tls_sni")
	if leftSNI && rightSNI {
		if left.SNIDefault && right.SNIDefault {
			return true
		}
		hosts := map[string]struct{}{}
		for _, host := range parseStringSlice(left.SNIHostsJSON) {
			hosts[strings.ToLower(strings.TrimSpace(host))] = struct{}{}
		}
		for _, host := range parseStringSlice(right.SNIHostsJSON) {
			if _, shared := hosts[strings.ToLower(strings.TrimSpace(host))]; shared {
				return true
			}
		}
		return false
	}
	return true
}

func serviceCenterListenHostsOverlap(left, right string) bool {
	normalize := func(host string) string {
		host = strings.Trim(strings.TrimSpace(host), "[]")
		if host == "" {
			return "0.0.0.0"
		}
		return strings.ToLower(host)
	}
	left, right = normalize(left), normalize(right)
	wildcard := func(host string) bool {
		ip := net.ParseIP(host)
		return ip != nil && ip.IsUnspecified()
	}
	return left == right || wildcard(left) || wildcard(right)
}
