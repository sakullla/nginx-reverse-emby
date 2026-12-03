package storage

import (
	"net"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"

	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type httpPolicyListener struct {
	scheme string
	port   int
}

type httpPolicyRoute struct {
	listener httpPolicyListener
	host     string
	path     string
}

func filterUnauthorizedHTTPPolicyRoutes(rules []HTTPRule, catalog *agentPluginPolicyCatalog) []HTTPRule {
	var withheld map[httpPolicyListener][]httpPolicyRoute
	allowed := rules[:0]
	for _, rule := range rules {
		if catalog.allowsEntry(sdk.PolicyEntryHTTP, rule.PolicyRef) {
			allowed = append(allowed, rule)
			continue
		}
		if route, ok := parseHTTPPolicyRoute(rule.FrontendURL); ok {
			if withheld == nil {
				withheld = make(map[httpPolicyListener][]httpPolicyRoute)
			}
			withheld[route.listener] = append(withheld[route.listener], route)
		}
	}
	if len(withheld) == 0 {
		return allowed
	}
	return slices.DeleteFunc(allowed, func(rule HTTPRule) bool {
		route, ok := parseHTTPPolicyRoute(rule.FrontendURL)
		if !ok {
			return false
		}
		for _, blocked := range withheld[route.listener] {
			if route.canServeWithheldHTTPPath(blocked) {
				return true
			}
		}
		return false
	})
}

func parseHTTPPolicyRoute(raw string) (httpPolicyRoute, bool) {
	frontend, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return httpPolicyRoute{}, false
	}
	var port int
	switch frontend.Scheme {
	case "http":
		port = 80
	case "https":
		port = 443
	default:
		return httpPolicyRoute{}, false
	}
	if explicitPort := frontend.Port(); explicitPort != "" {
		port, err = strconv.Atoi(explicitPort)
		if err != nil || port < 0 || port > 65535 {
			return httpPolicyRoute{}, false
		}
	}
	// The Agent derives its route key from URL.Host using SplitHostPort.
	host := strings.TrimSpace(frontend.Host)
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	if host == "" {
		return httpPolicyRoute{}, false
	}
	// Match the Agent's clean, decoded and case-sensitive HTTP path.
	frontendPath := "/"
	if strings.TrimSpace(frontend.Path) != "" {
		frontendPath = path.Clean(frontend.Path)
		if !strings.HasPrefix(frontendPath, "/") {
			frontendPath = "/" + frontendPath
		}
	}
	return httpPolicyRoute{
		listener: httpPolicyListener{scheme: frontend.Scheme, port: port}, host: host, path: frontendPath,
	}, true
}

func (route httpPolicyRoute) canServeWithheldHTTPPath(blocked httpPolicyRoute) bool {
	if route.host == blocked.host {
		// The Agent selects the longest path within one host. A longer
		// candidate already served its requests while both routes existed.
		return matchesHTTPPolicyPrefix(blocked.path, route.path)
	}
	if !overlappingHTTPPolicyHosts(route.host, blocked.host) {
		return false
	}
	// Host selection precedes the path match. A route on another matching
	// host can take over a subpath even if it has a longer path than the
	// withheld route. TLS SNI can differ from the HTTP Host on the listener.
	return matchesHTTPPolicyPrefix(blocked.path, route.path) || matchesHTTPPolicyPrefix(route.path, blocked.path)
}

func matchesHTTPPolicyPrefix(requestPath, prefix string) bool {
	return prefix == "/" || requestPath == prefix || strings.HasPrefix(requestPath, prefix+"/")
}

func overlappingHTTPPolicyHosts(left, right string) bool {
	if left == "localhost" && net.ParseIP(right).IsLoopback() || right == "localhost" && net.ParseIP(left).IsLoopback() {
		return true
	}
	// The Agent accepts literal wildcard names. Apply conservative overlap
	// for configured wildcard/exact pairs using the same wildcard domain
	// scope as HTTPS certificate selection.
	return left == "*" || right == "*" || isWildcardSnapshotManagedCertificateMatch(left, right) || isWildcardSnapshotManagedCertificateMatch(right, left)
}
