package mcpserver

import (
	"net"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

var serviceActions = []string{Read, Logs, Diagnose, Preview, Create, Update, Enable, Disable, Retry, Cutover, Restore, Delete}
var operations = []string{NodeRetry, CertificateCreate, CertificateUpdate, CertificateRenew, AlertSend, AlertMute, TelegramSync}
var actions = slices.Concat(serviceActions, operations)

func IsOperationsAction(action string) bool { return slices.Contains(operations, action) }

func (g *Grant) normalize(now time.Time) error {
	g.Name = strings.TrimSpace(g.Name)
	if !plain(g.Name, 128) || g.ExpiresAt != nil && !g.ExpiresAt.After(now) {
		return ErrInvalid
	}
	if g.RequestsPerMinute == 0 {
		g.RequestsPerMinute = 60
	}
	if g.MaxDiagnostics == 0 {
		g.MaxDiagnostics = 2
	}
	if g.RequestsPerMinute < 1 || g.RequestsPerMinute > 6000 || g.MaxDiagnostics < 1 || g.MaxDiagnostics > 16 {
		return ErrInvalid
	}
	if g.ResourceScope != "" {
		if !g.dynamicTargets() || len(g.Actions) == 0 ||
			len(g.ResourceGroups)+len(g.Domains)+len(g.Ports)+len(g.Destinations) > 0 {
			return ErrInvalid
		}
		if len(g.ServiceIDs) > 0 && slices.Contains(g.Actions, Create) {
			return ErrInvalid
		}
	} else if len(g.Actions) == 0 {
		g.Actions = []string{Read}
	}
	if !subset(g.Actions, actions) || g.ResourceScope == "" && len(g.ServiceIDs)+len(g.ResourceGroups) == 0 {
		return ErrInvalid
	}
	global := slices.ContainsFunc(g.Actions, IsOperationsAction)
	if global && g.ResourceScope != ResourceScopeAll {
		return ErrInvalid
	}
	if (global || slices.Contains(g.Actions, Delete)) && (!slices.Contains(g.Actions, Read) || !slices.Contains(g.Actions, Preview)) {
		return ErrInvalid
	}
	for _, id := range g.ServiceIDs {
		if id < 1 {
			return ErrInvalid
		}
	}
	for _, ids := range [][]string{g.AgentIDs, g.ResourceGroups} {
		for _, id := range ids {
			if !plain(id, 128) || id == "*" {
				return ErrInvalid
			}
		}
	}
	for _, d := range g.Domains {
		if !domain(strings.TrimPrefix(d, "*.")) {
			return ErrInvalid
		}
	}
	for _, p := range g.Ports {
		if _, _, ok := portRange(p); !ok {
			return ErrInvalid
		}
	}
	for _, d := range g.Destinations {
		host, ports, err := net.SplitHostPort(d)
		_, _, ok := portRange(ports)
		_, prefixErr := netip.ParsePrefix(host)
		if err != nil || !ok || (!domain(host) && !literalIP(host) && prefixErr != nil) {
			return ErrInvalid
		}
	}
	if g.ResourceScope == "" && slices.Contains(g.Actions, Create) && (len(g.AgentIDs) == 0 || len(g.ResourceGroups) == 0 ||
		len(g.Destinations) == 0 || len(g.Domains)+len(g.Ports) == 0) {
		return ErrInvalid
	}
	return nil
}

func (g Grant) dynamicTargets() bool {
	selected := len(g.ServiceIDs)+len(g.AgentIDs) > 0
	return g.ResourceScope == ResourceScopeAll && !selected || g.ResourceScope == ResourceScopeSelected && selected
}

func plain(s string, max int) bool {
	return s != "" && strings.TrimSpace(s) == s && len(s) <= max && strings.IndexFunc(s, unicode.IsControl) < 0
}

func subset[T comparable](values, allowed []T) bool {
	for _, v := range values {
		if !slices.Contains(allowed, v) {
			return false
		}
	}
	return true
}

// Scope edits cannot broaden access. For the two optional intersecting
// filters an empty slice removes a restriction, so it needs special handling.
func (g Grant) narrows(old Grant) bool {
	if g.ResourceScope != "" || old.ResourceScope != "" {
		if !g.dynamicTargets() || !old.dynamicTargets() {
			return false
		}
	} else if !subset(g.AgentIDs, old.AgentIDs) {
		return false
	}
	return subset(g.Actions, old.Actions) &&
		(len(old.ServiceIDs) == 0 || len(g.ServiceIDs) > 0 && subset(g.ServiceIDs, old.ServiceIDs)) &&
		(len(old.ResourceGroups) == 0 || len(g.ResourceGroups) > 0 && subset(g.ResourceGroups, old.ResourceGroups)) &&
		// A grant without a group cannot start creating in a new group.
		(!slices.Contains(g.Actions, Create) || subset(g.ResourceGroups, old.ResourceGroups)) &&
		(len(old.AgentIDs) == 0 || len(g.AgentIDs) > 0 && subset(g.AgentIDs, old.AgentIDs)) &&
		subset(g.Domains, old.Domains) &&
		subset(g.Ports, old.Ports) && subset(g.Destinations, old.Destinations) &&
		g.RequestsPerMinute <= old.RequestsPerMinute && g.MaxDiagnostics <= old.MaxDiagnostics &&
		(old.ExpiresAt == nil || g.ExpiresAt != nil && !g.ExpiresAt.After(*old.ExpiresAt))
}

func domain(host string) bool {
	if len(host) > 253 || literalIP(host) {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if r != '-' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
				return false
			}
		}
	}
	return true
}

func literalIP(host string) bool {
	ip, err := netip.ParseAddr(host)
	return err == nil && ip.Zone() == ""
}

func portRange(s string) (int, int, bool) {
	left, right, span := strings.Cut(s, "-")
	if !span {
		right = left
	}
	from, e1 := strconv.Atoi(left)
	to, e2 := strconv.Atoi(right)
	return from, to, e1 == nil && e2 == nil && from > 0 && to >= from && to <= 65535 && strconv.Itoa(from) == left && strconv.Itoa(to) == right
}

func (c Client) AllowsPorts(first, last int) bool {
	if last == 0 {
		last = first
	}
	if first < 1 || last < first || last > 65535 {
		return false
	}
	if c.dynamicTargets() {
		return true
	}
	for _, entry := range c.Ports {
		lo, hi, ok := portRange(entry)
		if ok && first >= lo && last >= first && last <= hi {
			return true
		}
	}
	return false
}

func (c Client) AllowsDomain(host string) bool {
	host = strings.ToLower(host)
	if c.dynamicTargets() {
		return domain(host) || literalIP(host)
	}
	if !domain(host) {
		return false
	}
	for _, d := range c.Domains {
		d = strings.ToLower(d)
		if host == d || strings.HasPrefix(d, "*.") && strings.HasSuffix(host, d[1:]) {
			return true
		}
	}
	return false
}

// AllowsDestination matches an exact hostname or literal IP against a
// host:port-range or CIDR:port-range grant. No DNS or network I/O occurs.
// Domain adapters must enforce the same bounds on actual checked targets
// and disallow implicit redirects, too.
func (c Client) AllowsDestination(host string, port int) bool {
	if port < 1 || port > 65535 || !domain(host) && !literalIP(host) {
		return false
	}
	if c.dynamicTargets() {
		return true
	}
	ip, _ := netip.ParseAddr(host)
	for _, rule := range c.Destinations {
		name, span, err := net.SplitHostPort(rule)
		lo, hi, ok := portRange(span)
		if err != nil || !ok || port < lo || port > hi {
			continue
		}
		if strings.EqualFold(name, host) {
			return true
		}
		if p, err := netip.ParsePrefix(name); err == nil && ip.IsValid() && p.Contains(ip) {
			return true
		}
	}
	return false
}

func checkedURL(raw string) (*url.URL, int, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || u.Hostname() == "" || u.Opaque != "" ||
		u.Scheme != "https" && u.Scheme != "http" || strings.ContainsAny(raw, "?#\\") || strings.HasSuffix(u.Host, ":") {
		return nil, 0, false
	}
	port := 80
	if u.Scheme == "https" {
		port = 443
	}
	if u.Port() != "" {
		port, err = strconv.Atoi(u.Port())
		if err != nil || port <= 0 || port > 65535 {
			return nil, 0, false
		}
	}
	return u, port, true
}

func (c Client) AllowsFrontend(raw string) bool {
	u, port, ok := checkedURL(raw)
	return ok && c.AllowsDomain(u.Hostname()) && (port == 80 || port == 443 || c.AllowsPorts(port, port))
}

func (c Client) AllowsTarget(t Target) bool {
	if t.URL != "" {
		u, port, ok := checkedURL(t.URL)
		return ok && t.Host == "" && t.Port == 0 && c.AllowsDestination(u.Hostname(), port)
	}
	return c.AllowsDestination(t.Host, t.Port)
}

// Validate the requested subset before the backend reads or probes anything.
// Authorize must separately check existing and derived fields of the service.
func (c Client) permitsTool(tool, action string) bool {
	if action == Delete && (!c.Allows(Read) || !c.Allows(Preview)) {
		return false
	}
	switch tool {
	case "alert_channels_list", "alert_mute_get", "telegram_bots_list", "telegram_bot_test":
		if c.ResourceScope != ResourceScopeAll {
			return false
		}
	}
	if tool == "ops_preview" || IsOperationsAction(action) {
		if c.ResourceScope != ResourceScopeAll || !c.Allows(Read) || !c.Allows(Preview) || !slices.ContainsFunc(c.Actions, IsOperationsAction) {
			return false
		}
	}
	if c.Allows(action) {
		return true
	}
	if tool == "operation_get" {
		for _, a := range c.Actions {
			switch a {
			case Create, Update, Enable, Disable, Retry, Cutover, Restore:
				return true
			}
		}
	}
	return false
}

func (c Client) permitInput(call Call) error {
	if call.Operation == "service_delete" && !c.permitsTool(call.Operation, Delete) {
		return ErrForbidden
	}
	if call.Tool == "ops_preview" && !c.Allows(catalog[call.Operation].action) {
		return ErrForbidden
	}
	if !c.permitsTool(call.Tool, call.Action) ||
		(c.ResourceScope != "" || call.ReceiptAction != Create) && call.ServiceID > 0 && len(c.ServiceIDs) > 0 && !slices.Contains(c.ServiceIDs, call.ServiceID) {
		return ErrForbidden
	}
	cfg := call.Config
	if cfg == nil {
		return nil
	}
	if cfg.EntryAgentID != "" && !c.AllowsAgent(cfg.EntryAgentID) ||
		cfg.ServiceAgentID != "" && !c.AllowsAgent(cfg.ServiceAgentID) {
		return ErrForbidden
	}
	tool := call.Tool
	if tool == "service_preview" {
		tool = call.Operation
	}
	if tool == "service_create" && (cfg.EntryAgentID == "" ||
		len(cfg.Backends) == 0 || cfg.Kind != "web" && cfg.Kind != "port" ||
		cfg.Kind == "web" && cfg.FrontendURL == "" || cfg.Kind == "port" && (cfg.ListenPort == 0 || cfg.Protocol == "")) {
		return ErrInvalid
	}
	if tool == "service_update" && (cfg.EntryAgentID != "" || cfg.CutoverMode != "" || cfg.Kind != "") {
		return ErrForbidden
	}
	if cfg.FrontendURL != "" {
		u, p, ok := checkedURL(cfg.FrontendURL)
		if !ok || !c.AllowsDomain(u.Hostname()) || (p != 80 && p != 443 && !c.AllowsPorts(p, p)) {
			return ErrForbidden
		}
	}
	if (cfg.ListenPort != 0 || cfg.ListenPortEnd != 0) && !c.AllowsPorts(cfg.ListenPort, cfg.ListenPortEnd) {
		return ErrForbidden
	}
	for _, target := range cfg.Backends {
		if !c.AllowsTarget(target) {
			return ErrForbidden
		}
	}
	return nil
}
