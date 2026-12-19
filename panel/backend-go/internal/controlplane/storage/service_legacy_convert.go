package storage

import (
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// ServiceMigrationReportVersion is the schema version of ServiceMigrationReport.
const ServiceMigrationReportVersion = 1

const legacyAccessServiceTagPrefix = "nre-access-service:"

// LegacyServiceInput is the rule-era data converted into services.
type LegacyServiceInput struct {
	HTTPRules      []HTTPRuleRow
	L4Rules        []L4RuleRow
	AccessServices []AccessServiceRow
	RelayListeners []RelayListenerRow
}

// LegacyServiceConversion is the result of ConvertLegacyServices.
// ListenerOwnership maps relay listener IDs to the service that owns them
// (relay_listeners.managed_by_service_id).
type LegacyServiceConversion struct {
	Services          []Service
	ListenerOwnership map[int]int
	Report            ServiceMigrationReport
}

// ServiceMigrationReport documents a rule-era → service conversion. It is
// persisted by the startup migration and returned by v1 backup imports.
type ServiceMigrationReport struct {
	Version          int                          `json:"version"`
	HTTPRules        int                          `json:"http_rules"`
	L4Rules          int                          `json:"l4_rules"`
	AccessServices   int                          `json:"access_services"`
	Services         int                          `json:"services"`
	WebServices      int                          `json:"web_services"`
	PortServices     int                          `json:"port_services"`
	Converted        []ServiceMigrationItem       `json:"converted"`
	Merged           []ServiceMigrationMerge      `json:"merged"`
	ManagedListeners []ServiceMigrationListener   `json:"managed_listeners"`
	Reassigned       []ServiceMigrationReassigned `json:"reassigned"`
	Unmapped         []ServiceMigrationIssue      `json:"unmapped"`
	Skipped          []ServiceMigrationIssue      `json:"skipped"`
	Warnings         []ServiceMigrationIssue      `json:"warnings"`
}

// ServiceMigrationItem records one converted service and its source rule.
type ServiceMigrationItem struct {
	ServiceID       int    `json:"service_id"`
	Kind            string `json:"kind"`
	Name            string `json:"name"`
	EntryAgentID    string `json:"entry_agent_id"`
	SourceKind      string `json:"source_kind"`
	SourceAgentID   string `json:"source_agent_id"`
	SourceID        int    `json:"source_id"`
	AccessServiceID string `json:"access_service_id,omitempty"`
	PreviousEntryID int    `json:"previous_entry_id,omitempty"`
	PathMode        string `json:"path_mode"`
}

// ServiceMigrationMerge records an access service folded into a service.
type ServiceMigrationMerge struct {
	AccessServiceID   string `json:"access_service_id"`
	Name              string `json:"name"`
	ServiceID         int    `json:"service_id"`
	RuleIDs           []int  `json:"rule_ids"`
	PreviousEntryID   int    `json:"previous_entry_id,omitempty"`
	Cutover           bool   `json:"cutover,omitempty"`
	ManagedListenerID int    `json:"managed_listener_id,omitempty"`
}

type ServiceMigrationListener struct {
	ListenerID int `json:"listener_id"`
	ServiceID  int `json:"service_id"`
}

type ServiceMigrationReassigned struct {
	SourceKind    string `json:"source_kind"`
	SourceAgentID string `json:"source_agent_id"`
	SourceID      int    `json:"source_id"`
	ServiceID     int    `json:"service_id"`
	Reason        string `json:"reason"`
}

// ServiceMigrationIssue describes data that could not be represented
// (Unmapped: preserved verbatim in options.legacy_unmapped), source objects
// that produced no service (Skipped), or kept-but-notable data (Warnings).
type ServiceMigrationIssue struct {
	ServiceID int             `json:"service_id,omitempty"`
	Source    string          `json:"source"`
	Field     string          `json:"field,omitempty"`
	Value     json.RawMessage `json:"value,omitempty"`
	Reason    string          `json:"reason"`
}

type legacyRuleKey struct {
	agentID string
	id      int
}

type legacyAccessPlan struct {
	row      AccessServiceRow
	primary  *HTTPRuleRow
	previous *HTTPRuleRow
}

// ConvertLegacyServices converts rule-era rows into services. It is a pure
// function: every HTTP rule becomes a web service and every L4 rule a port
// service with the original ID, agent and runtime fields; access services are
// folded into the service of their rule (an in-flight entry cutover becomes a
// replace cutover whose previous entry keeps its own rule ID). Values the
// service model cannot express are kept verbatim in options.legacy_unmapped
// and listed in the report; nothing is dropped silently.
func ConvertLegacyServices(input LegacyServiceInput) LegacyServiceConversion {
	httpRows := append([]HTTPRuleRow(nil), input.HTTPRules...)
	l4Rows := append([]L4RuleRow(nil), input.L4Rules...)
	sort.SliceStable(httpRows, func(i, j int) bool {
		return runtimeRowLess(httpRows[i].AgentID, httpRows[i].ID, httpRows[j].AgentID, httpRows[j].ID)
	})
	sort.SliceStable(l4Rows, func(i, j int) bool {
		return runtimeRowLess(l4Rows[i].AgentID, l4Rows[i].ID, l4Rows[j].AgentID, l4Rows[j].ID)
	})
	accessRows := append([]AccessServiceRow(nil), input.AccessServices...)
	sort.SliceStable(accessRows, func(i, j int) bool {
		if accessRows[i].CreatedAt != accessRows[j].CreatedAt {
			return accessRows[i].CreatedAt < accessRows[j].CreatedAt
		}
		return accessRows[i].ID < accessRows[j].ID
	})
	listeners := make(map[int]RelayListenerRow, len(input.RelayListeners))
	for _, listener := range input.RelayListeners {
		listeners[listener.ID] = listener
	}

	report := ServiceMigrationReport{
		Version:          ServiceMigrationReportVersion,
		HTTPRules:        len(httpRows),
		L4Rules:          len(l4Rows),
		AccessServices:   len(accessRows),
		Converted:        []ServiceMigrationItem{},
		Merged:           []ServiceMigrationMerge{},
		ManagedListeners: []ServiceMigrationListener{},
		Reassigned:       []ServiceMigrationReassigned{},
		Unmapped:         []ServiceMigrationIssue{},
		Skipped:          []ServiceMigrationIssue{},
		Warnings:         []ServiceMigrationIssue{},
	}

	httpByKey := make(map[legacyRuleKey]*HTTPRuleRow, len(httpRows))
	for index := range httpRows {
		row := &httpRows[index]
		httpByKey[legacyRuleKey{strings.TrimSpace(row.AgentID), row.ID}] = row
	}

	claimed := map[legacyRuleKey]string{}
	primaryPlans := map[legacyRuleKey]*legacyAccessPlan{}
	previousRules := map[legacyRuleKey]struct{}{}
	for _, access := range accessRows {
		source := "access_service " + access.ID
		if access.DeletionPending {
			report.Skipped = append(report.Skipped, ServiceMigrationIssue{Source: source, Reason: "access service deletion was pending; its remaining rules are migrated as standalone services"})
			continue
		}
		lookup := func(agentID string, id int, role string) *HTTPRuleRow {
			if id <= 0 {
				return nil
			}
			key := legacyRuleKey{strings.TrimSpace(agentID), id}
			row, found := httpByKey[key]
			if !found {
				report.Warnings = append(report.Warnings, ServiceMigrationIssue{Source: source, Field: role, Value: mustRawJSON(fmt.Sprintf("%s#%d", agentID, id)), Reason: "referenced HTTP rule does not exist"})
				return nil
			}
			if owner, taken := claimed[key]; taken {
				report.Warnings = append(report.Warnings, ServiceMigrationIssue{Source: source, Field: role, Value: mustRawJSON(fmt.Sprintf("%s#%d", agentID, id)), Reason: "HTTP rule already belongs to access service " + owner})
				return nil
			}
			return row
		}
		current := lookup(access.RuleAgentID, access.RuleID, "rule")
		pending := lookup(access.PendingRuleAgentID, access.PendingRuleID, "pending_rule")
		if current == nil && pending == nil {
			report.Skipped = append(report.Skipped, ServiceMigrationIssue{Source: source, Reason: "access service has no existing rule; nothing was published"})
			continue
		}
		plan := &legacyAccessPlan{row: access, primary: current}
		if pending != nil {
			plan.primary = pending
			plan.previous = current
		}
		primaryKey := legacyRuleKey{strings.TrimSpace(plan.primary.AgentID), plan.primary.ID}
		claimed[primaryKey] = access.ID
		primaryPlans[primaryKey] = plan
		if plan.previous != nil {
			previousKey := legacyRuleKey{strings.TrimSpace(plan.previous.AgentID), plan.previous.ID}
			claimed[previousKey] = access.ID
			previousRules[previousKey] = struct{}{}
		}
	}

	builder := legacyServiceBuilder{listeners: listeners}
	services := make([]Service, 0, len(httpRows)+len(l4Rows))
	items := make([]ServiceMigrationItem, 0, len(httpRows)+len(l4Rows))
	for index := range httpRows {
		row := httpRows[index]
		key := legacyRuleKey{strings.TrimSpace(row.AgentID), row.ID}
		if _, isPrevious := previousRules[key]; isPrevious {
			continue
		}
		builder.index = len(services)
		service := builder.webService(row)
		item := ServiceMigrationItem{SourceKind: "http_rule", SourceAgentID: row.AgentID, SourceID: row.ID}
		if plan := primaryPlans[key]; plan != nil {
			builder.mergeAccessService(&service, plan, &item)
		}
		services = append(services, service)
		items = append(items, item)
	}
	for _, row := range l4Rows {
		builder.index = len(services)
		services = append(services, builder.portService(row))
		items = append(items, ServiceMigrationItem{SourceKind: "l4_rule", SourceAgentID: row.AgentID, SourceID: row.ID})
	}

	// Rule IDs come from one pool, so collisions only exist in damaged data.
	// Keep the first owner of an ID and move later ones to fresh IDs.
	maxID := 0
	for _, service := range services {
		for _, id := range ServiceRuntimeEntryIDs(service) {
			maxID = max(maxID, id)
		}
	}
	used := map[int]struct{}{}
	for index := range services {
		for _, id := range ServiceRuntimeEntryIDs(services[index]) {
			if _, taken := used[id]; !taken {
				used[id] = struct{}{}
				continue
			}
			maxID++
			if id == services[index].ID {
				services[index].ID = maxID
			} else if previous := servicePreviousEntry(services[index]); previous != nil {
				previous.EntryID = maxID
			}
			used[maxID] = struct{}{}
			report.Reassigned = append(report.Reassigned, ServiceMigrationReassigned{
				SourceKind: items[index].SourceKind, SourceAgentID: items[index].SourceAgentID, SourceID: id, ServiceID: maxID,
				Reason: fmt.Sprintf("ID %d is already used by another converted entry", id),
			})
		}
	}

	ownership := map[int]int{}
	for index := range services {
		service := services[index]
		item := items[index]
		item.ServiceID = service.ID
		item.Kind = service.Kind
		item.Name = service.Name
		item.EntryAgentID = service.EntryAgentID
		item.PathMode = service.Routing.PathMode
		if previous := servicePreviousEntry(service); previous != nil {
			item.PreviousEntryID = previous.EntryID
		}
		items[index] = item
		if service.Kind == ServiceKindWeb {
			report.WebServices++
		} else {
			report.PortServices++
		}
		if listenerID := service.Routing.ManagedListenerID; listenerID > 0 {
			if owner, taken := ownership[listenerID]; taken {
				report.Warnings = append(report.Warnings, ServiceMigrationIssue{ServiceID: service.ID, Source: fmt.Sprintf("relay_listener %d", listenerID), Reason: fmt.Sprintf("listener is already managed by service %d", owner)})
				services[index].Routing.ManagedListenerID = 0
				continue
			}
			ownership[listenerID] = service.ID
			report.ManagedListeners = append(report.ManagedListeners, ServiceMigrationListener{ListenerID: listenerID, ServiceID: service.ID})
		}
	}
	for _, issue := range builder.issues {
		issue.issue.ServiceID = services[issue.index].ID
		switch issue.list {
		case legacyIssueUnmapped:
			report.Unmapped = append(report.Unmapped, issue.issue)
		default:
			report.Warnings = append(report.Warnings, issue.issue)
		}
	}
	for _, merge := range builder.merges {
		merge.merge.ServiceID = services[merge.index].ID
		merge.merge.RuleIDs[0] = items[merge.index].SourceID
		report.Merged = append(report.Merged, merge.merge)
	}
	report.Converted = items
	report.Services = len(services)
	sort.Slice(report.ManagedListeners, func(i, j int) bool {
		return report.ManagedListeners[i].ListenerID < report.ManagedListeners[j].ListenerID
	})
	return LegacyServiceConversion{Services: services, ListenerOwnership: ownership, Report: report}
}

const (
	legacyIssueUnmapped = "unmapped"
	legacyIssueWarning  = "warning"
)

type legacyServiceIssue struct {
	index int
	list  string
	issue ServiceMigrationIssue
}

type legacyServiceMerge struct {
	index int
	merge ServiceMigrationMerge
}

// legacyServiceBuilder builds services in order; index is the position of the
// service being built so issues can be attached to its final (possibly
// reassigned) ID.
type legacyServiceBuilder struct {
	listeners map[int]RelayListenerRow
	index     int
	issues    []legacyServiceIssue
	merges    []legacyServiceMerge
}

func (b *legacyServiceBuilder) warn(source, field string, value json.RawMessage, reason string) {
	b.issues = append(b.issues, legacyServiceIssue{index: b.index, list: legacyIssueWarning, issue: ServiceMigrationIssue{Source: source, Field: field, Value: value, Reason: reason}})
}

func (b *legacyServiceBuilder) webService(row HTTPRuleRow) Service {
	source := fmt.Sprintf("http_rule %s#%d", row.AgentID, row.ID)
	service := Service{
		ID:           row.ID,
		Kind:         ServiceKindWeb,
		Name:         legacyWebServiceName(row.FrontendURL, row.ID),
		EntryAgentID: strings.TrimSpace(row.AgentID),
		Enabled:      row.Enabled,
		Tags:         parseStringSlice(row.TagsJSON),
		Entry: ServiceEntryPoint{
			FrontendURL:         row.FrontendURL,
			RedirectHTTPToHTTPS: row.RedirectHTTPToHTTPS,
			RedirectHTTPStatus:  row.RedirectHTTPStatus,
			HTTP3Enabled:        copyOptionalBool(row.HTTP3Enabled),
		},
		Backends:      []ServiceBackend{},
		LoadBalancing: parseLoadBalancingStrategy(row.LoadBalancingJSON),
		Options: ServiceOptions{
			CustomHeaders:        parseHTTPHeaders(row.CustomHeadersJSON),
			BasicAuth:            parseHTTPBasicAuth(row.BasicAuthJSON),
			ResponseHeaders:      parseHTTPResponseHeaders(row.ResponseHeadersJSON),
			SecurityHeaders:      parseHTTPSecurityHeaders(row.SecurityHeadersJSON),
			CORS:                 parseHTTPCORSConfig(row.CORSJSON),
			UpstreamTLS:          parseHTTPUpstreamTLS(row.UpstreamTLSJSON),
			Timeouts:             parseHTTPTimeouts(row.TimeoutsJSON),
			PassProxyHeaders:     row.PassProxyHeaders,
			UserAgent:            row.UserAgent,
			TrustedProxyRanges:   parseStringSlice(row.TrustedProxyRangesJSON),
			RillightAcceleration: row.RillightAcceleration,
			ProxyRedirect:        row.ProxyRedirect,
		},
		EgressProfileID:  copyOptionalPositiveInt(row.EgressProfileID),
		AccessLogEnabled: copyOptionalBool(row.AccessLogEnabled),
		EntryToken:       row.EntryToken,
		Revision:         row.Revision,
		State: ServiceState{Legacy: &ServiceLegacyOrigin{
			RuleKind: "http_rule", RuleAgentID: strings.TrimSpace(row.AgentID), RuleID: row.ID,
		}},
	}
	for _, backend := range parseHTTPBackendsForIntent(row.BackendsJSON) {
		service.Backends = append(service.Backends, ServiceBackend{Kind: backend.Kind, URL: backend.URL, PluginProvider: backend.PluginProvider})
	}
	layers := parseIntLayers(row.RelayLayersJSON)
	service.Routing = b.legacyRouting(layers, row.RelayObfs)
	service.PolicyRef = b.policyRef(&service, source, row.PolicyRefJSON)

	b.checkJSONColumns(&service, source, []legacyJSONColumn{
		{"backends", row.BackendsJSON, &[]HTTPBackend{}},
		{"load_balancing", row.LoadBalancingJSON, &LoadBalancing{}},
		{"tags", row.TagsJSON, &[]string{}},
		{"relay_layers", row.RelayLayersJSON, &[][]int{}},
		{"custom_headers", row.CustomHeadersJSON, &[]HTTPHeader{}},
		{"trusted_proxy_ranges", row.TrustedProxyRangesJSON, &[]string{}},
		{"basic_auth", row.BasicAuthJSON, &HTTPBasicAuth{}},
		{"response_headers", row.ResponseHeadersJSON, &[]HTTPResponseHeader{}},
		{"security_headers", row.SecurityHeadersJSON, &HTTPSecurityHeaders{}},
		{"cors", row.CORSJSON, &HTTPCORSConfig{}},
		{"upstream_tls", row.UpstreamTLSJSON, &HTTPUpstreamTLS{}},
		{"timeouts", row.TimeoutsJSON, &HTTPTimeouts{}},
	})
	if backendURL := strings.TrimSpace(row.BackendURL); backendURL != "" {
		b.addUnmapped(&service, source, "backend_url", mustRawJSON(backendURL), "legacy backend_url is not part of the service model; backends[] is authoritative")
	}
	if chain := parseIntSlice(row.RelayChainJSON); len(chain) > 0 {
		b.addUnmapped(&service, source, "relay_chain", mustRawJSON(chain), "legacy relay_chain is not part of the service model; relay_layers is authoritative")
	}
	b.checkListenerReferences(&service, source, layers)
	return service
}

func (b *legacyServiceBuilder) portService(row L4RuleRow) Service {
	source := fmt.Sprintf("l4_rule %s#%d", row.AgentID, row.ID)
	entry := ServiceEntryPoint{
		Protocol:        row.Protocol,
		ListenHost:      row.ListenHost,
		ListenPort:      row.ListenPort,
		ListenPortEnd:   row.ListenPortEnd,
		ListenMode:      row.ListenMode,
		SNIHosts:        parseStringSlice(row.SNIHostsJSON),
		SNIDefault:      row.SNIDefault,
		BackendPortMode: row.BackendPortMode,
	}
	if len(entry.SNIHosts) == 0 {
		entry.SNIHosts = nil
	}
	if auth := parseL4ProxyEntryAuth(row.ProxyEntryAuthJSON); auth != (L4ProxyEntryAuth{}) {
		entry.ProxyEntryAuth = &auth
	}
	service := Service{
		ID:               row.ID,
		Kind:             ServiceKindPort,
		Name:             row.Name,
		EntryAgentID:     strings.TrimSpace(row.AgentID),
		Enabled:          row.Enabled,
		Tags:             parseStringSlice(row.TagsJSON),
		Entry:            entry,
		Backends:         []ServiceBackend{},
		LoadBalancing:    parseLoadBalancingStrategy(row.LoadBalancingJSON),
		EgressProfileID:  copyOptionalPositiveInt(row.EgressProfileID),
		AccessLogEnabled: copyOptionalBool(row.AccessLogEnabled),
		EntryToken:       row.EntryToken,
		Revision:         row.Revision,
		State: ServiceState{Legacy: &ServiceLegacyOrigin{
			RuleKind: "l4_rule", RuleAgentID: strings.TrimSpace(row.AgentID), RuleID: row.ID,
		}},
	}
	for _, backend := range parseL4BackendsForIntent(row.BackendsJSON) {
		service.Backends = append(service.Backends, ServiceBackend{Host: backend.Host, Port: backend.Port})
	}
	if tuning := parseL4Tuning(row.TuningJSON); !l4TuningEmpty(tuning) {
		service.Options.Tuning = &tuning
	}
	layers := parseIntLayers(row.RelayLayersJSON)
	service.Routing = b.legacyRouting(layers, row.RelayObfs)
	service.PolicyRef = b.policyRef(&service, source, row.PolicyRefJSON)

	b.checkJSONColumns(&service, source, []legacyJSONColumn{
		{"backends", row.BackendsJSON, &[]L4Backend{}},
		{"load_balancing", row.LoadBalancingJSON, &LoadBalancing{}},
		{"tags", row.TagsJSON, &[]string{}},
		{"relay_layers", row.RelayLayersJSON, &[][]int{}},
		{"tuning", row.TuningJSON, &L4Tuning{}},
		{"sni_hosts", row.SNIHostsJSON, &[]string{}},
		{"proxy_entry_auth", row.ProxyEntryAuthJSON, &L4ProxyEntryAuth{}},
	})
	if host := strings.TrimSpace(row.UpstreamHost); host != "" || row.UpstreamPort != 0 {
		b.addUnmapped(&service, source, "upstream", mustRawJSON(map[string]any{"host": host, "port": row.UpstreamPort}), "legacy upstream_host/upstream_port are not part of the service model; backends[] is authoritative")
	}
	if chain := parseIntSlice(row.RelayChainJSON); len(chain) > 0 {
		b.addUnmapped(&service, source, "relay_chain", mustRawJSON(chain), "legacy relay_chain is not part of the service model; relay_layers is authoritative")
	}
	if !isSyncL4RuleRowValid(row) {
		b.warn(source, "", nil, "rule was not deployable before migration (unsupported protocol, listen mode, port or backends); kept verbatim and still not deployed")
	}
	b.checkListenerReferences(&service, source, layers)
	return service
}

func l4TuningEmpty(tuning L4Tuning) bool {
	proxy := tuning.ProxyProtocol
	hasProxy := proxy.Decode || proxy.Send || len(proxy.TrustedPeers) > 0
	hasACL := tuning.IPACL != nil && (len(tuning.IPACL.AllowCIDRs) > 0 || len(tuning.IPACL.DenyCIDRs) > 0)
	hasLimits := tuning.Limits != nil && (tuning.Limits.MaxConnections > 0 || tuning.Limits.IdleTimeoutSeconds > 0)
	return !hasProxy && !hasACL && !hasLimits
}

// legacyRouting infers the path mode without changing behavior: no relay
// layers is direct; anything else is custom until an access service proves a
// single managed hop (mergeAccessService). Migration never selects auto.
func (b *legacyServiceBuilder) legacyRouting(layers [][]int, relayObfs bool) ServiceRouting {
	routing := ServiceRouting{PathMode: ServicePathDirect, RelayObfs: relayObfs}
	if len(layers) > 0 {
		routing.PathMode = ServicePathCustom
		routing.RelayLayers = layers
	}
	return routing
}

func (b *legacyServiceBuilder) policyRef(service *Service, source string, raw string) *PolicyRef {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	ref := parsePolicyRef(raw)
	if ref != nil && ValidatePluginPolicyIdentity(ref.ID) != nil {
		b.addUnmapped(service, source, "policy_ref", mustRawJSON(raw), "persisted policy_ref is malformed; it stays fail-closed (the Agent rejects the entry) until it is replaced")
	}
	return ref
}

type legacyJSONColumn struct {
	name   string
	raw    string
	target any
}

func (b *legacyServiceBuilder) checkJSONColumns(service *Service, source string, columns []legacyJSONColumn) {
	for _, column := range columns {
		raw := strings.TrimSpace(column.raw)
		if raw == "" || raw == "null" {
			continue
		}
		if err := json.Unmarshal([]byte(raw), column.target); err != nil {
			b.addUnmapped(service, source, column.name, mustRawJSON(raw), "column is not valid JSON for its type; the runtime already ignored it")
		}
	}
}

func (b *legacyServiceBuilder) checkListenerReferences(service *Service, source string, layers [][]int) {
	missing := []int{}
	for _, layer := range layers {
		for _, listenerID := range layer {
			if _, found := b.listeners[listenerID]; !found {
				missing = append(missing, listenerID)
			}
		}
	}
	if len(missing) > 0 {
		b.addUnmapped(service, source, "missing_relay_listeners", mustRawJSON(missing), "relay_layers reference listeners that do not exist; layers are kept verbatim")
	}
}

func (b *legacyServiceBuilder) addUnmapped(service *Service, source, field string, value json.RawMessage, reason string) {
	if service.Options.LegacyUnmapped == nil {
		service.Options.LegacyUnmapped = map[string]json.RawMessage{}
	}
	service.Options.LegacyUnmapped[field] = value
	b.issues = append(b.issues, legacyServiceIssue{index: b.index, list: legacyIssueUnmapped, issue: ServiceMigrationIssue{Source: source, Field: field, Value: value, Reason: reason}})
}

func (b *legacyServiceBuilder) mergeAccessService(service *Service, plan *legacyAccessPlan, item *ServiceMigrationItem) {
	access := plan.row
	if name := strings.TrimSpace(access.Name); name != "" {
		service.Name = name
	}
	service.ServiceAgentID = strings.TrimSpace(access.ServiceAgentID)
	service.Tags = stripLegacyAccessTag(service.Tags, access.ID)
	service.Routing.RelayListenPort = access.RelayListenPort
	service.Routing.RelayPublicHost = strings.TrimSpace(access.RelayPublicHost)
	if layers := service.Routing.RelayLayers; len(layers) == 1 && len(layers[0]) == 1 {
		service.Routing.PathMode = ServicePathRelay
	}
	merge := ServiceMigrationMerge{AccessServiceID: access.ID, Name: service.Name, ServiceID: service.ID, RuleIDs: []int{service.ID}}
	if listenerID := access.DedicatedListenerID; listenerID > 0 {
		if listener, found := b.listeners[listenerID]; found && (strings.TrimSpace(access.DedicatedListenerAgentID) == "" || strings.TrimSpace(listener.AgentID) == strings.TrimSpace(access.DedicatedListenerAgentID)) {
			service.Routing.ManagedListenerID = listenerID
			merge.ManagedListenerID = listenerID
		} else {
			b.warn("access_service "+access.ID, "dedicated_listener_id", mustRawJSON(listenerID), "dedicated relay listener does not exist; ownership was not migrated")
		}
	}
	service.State.PathSummary = access.PathSummary
	service.State.LastError = access.LastError
	service.State.Probes = decodeLegacyAccessProbes(access.ProbeJSON)
	service.State.ClientCheck = decodeLegacyClientConfirmation(access.ClientConfirmJSON)
	service.State.Legacy.AccessServiceID = access.ID
	service.CreatedAt = access.CreatedAt
	service.UpdatedAt = access.UpdatedAt
	if plan.previous != nil {
		previous := b.webService(*plan.previous)
		previous.Tags = stripLegacyAccessTag(previous.Tags, access.ID)
		previous.Name = service.Name
		previous.ServiceAgentID = service.ServiceAgentID
		previous.State = ServiceState{}
		previous.EntryToken = ""
		service.State.Cutover = &ServiceCutover{
			Mode:  ServiceCutoverReplace,
			Phase: legacyCutoverPhase(access.SwitchPhase),
			Previous: &ServiceCutoverEntry{
				EntryID:    plan.previous.ID,
				EntryToken: plan.previous.EntryToken,
				Revision:   plan.previous.Revision,
				Config:     previous,
			},
		}
		merge.RuleIDs = append(merge.RuleIDs, plan.previous.ID)
		merge.PreviousEntryID = plan.previous.ID
		merge.Cutover = true
	} else if access.PendingRuleID > 0 && access.RuleID <= 0 && access.RetiredRevision > 0 {
		b.warn("access_service "+access.ID, "", nil, "old entry retirement was already submitted; the new entry is migrated as the service")
	}
	b.merges = append(b.merges, legacyServiceMerge{index: b.index, merge: merge})
	item.AccessServiceID = access.ID
}

func legacyCutoverPhase(phase string) string {
	switch strings.TrimSpace(phase) {
	case "准备新入口":
		return ServiceCutoverPhasePreparing
	case "退役旧入口":
		return ServiceCutoverPhaseRetiring
	default:
		return ServiceCutoverPhaseWaiting
	}
}

func stripLegacyAccessTag(tags []string, accessServiceID string) []string {
	want := legacyAccessServiceTagPrefix + accessServiceID
	filtered := make([]string, 0, len(tags))
	for _, tag := range tags {
		if tag == want {
			continue
		}
		filtered = append(filtered, tag)
	}
	return filtered
}

func decodeLegacyAccessProbes(raw string) []ServiceProbe {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var probes []ServiceProbe
	if err := json.Unmarshal([]byte(raw), &probes); err != nil || len(probes) == 0 {
		return nil
	}
	for index := range probes {
		if probes[index].Mode == "" {
			probes[index].Mode = "http"
		}
	}
	return probes
}

func decodeLegacyClientConfirmation(raw string) *ServiceClientCheck {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "null" {
		return nil
	}
	var check ServiceClientCheck
	if err := json.Unmarshal([]byte(raw), &check); err != nil {
		return nil
	}
	if !check.Confirmed && check.ConfirmedAt == "" && check.Note == "" {
		return nil
	}
	return &check
}

func legacyWebServiceName(frontendURL string, id int) string {
	if parsed, err := url.Parse(strings.TrimSpace(frontendURL)); err == nil && parsed.Host != "" {
		name := parsed.Host
		if path := strings.TrimRight(parsed.EscapedPath(), "/"); path != "" {
			name += path
		}
		return name
	}
	return fmt.Sprintf("web-%d", id)
}

func mustRawJSON(value any) json.RawMessage {
	data, err := json.Marshal(value)
	if err != nil {
		return json.RawMessage(`null`)
	}
	return data
}
