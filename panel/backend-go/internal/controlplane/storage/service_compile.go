package storage

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ServiceRuntimeRows is the rule-equivalent runtime projection of services:
// the HTTP and L4 entries each Agent executes. The rows use the same shape as
// the rule-era tables so the existing snapshot pipeline (filtering, egress,
// certificates, policy composition) applies unchanged.
type ServiceRuntimeRows struct {
	HTTPRules []HTTPRuleRow
	L4Rules   []L4RuleRow
}

// ForAgent returns the rows whose entry runs on agentID.
func (rows ServiceRuntimeRows) ForAgent(agentID string) ServiceRuntimeRows {
	agentID = strings.TrimSpace(agentID)
	result := ServiceRuntimeRows{HTTPRules: []HTTPRuleRow{}, L4Rules: []L4RuleRow{}}
	for _, row := range rows.HTTPRules {
		if row.AgentID == agentID {
			result.HTTPRules = append(result.HTTPRules, row)
		}
	}
	for _, row := range rows.L4Rules {
		if row.AgentID == agentID {
			result.L4Rules = append(result.L4Rules, row)
		}
	}
	return result
}

// CompileServicesRows projects every service into runtime rows ordered by
// agent and entry ID. Two entries may not share an (agent, id) slot.
func CompileServicesRows(services []Service) (ServiceRuntimeRows, error) {
	result := ServiceRuntimeRows{HTTPRules: []HTTPRuleRow{}, L4Rules: []L4RuleRow{}}
	slots := map[string]int{}
	for _, service := range services {
		compiled, err := CompileServiceRows(service)
		if err != nil {
			return ServiceRuntimeRows{}, err
		}
		for _, row := range compiled.HTTPRules {
			if err := claimServiceRuntimeSlot(slots, row.AgentID, row.ID, service.ID); err != nil {
				return ServiceRuntimeRows{}, err
			}
			result.HTTPRules = append(result.HTTPRules, row)
		}
		for _, row := range compiled.L4Rules {
			if err := claimServiceRuntimeSlot(slots, row.AgentID, row.ID, service.ID); err != nil {
				return ServiceRuntimeRows{}, err
			}
			result.L4Rules = append(result.L4Rules, row)
		}
	}
	sort.SliceStable(result.HTTPRules, func(i, j int) bool {
		return runtimeRowLess(result.HTTPRules[i].AgentID, result.HTTPRules[i].ID, result.HTTPRules[j].AgentID, result.HTTPRules[j].ID)
	})
	sort.SliceStable(result.L4Rules, func(i, j int) bool {
		return runtimeRowLess(result.L4Rules[i].AgentID, result.L4Rules[i].ID, result.L4Rules[j].AgentID, result.L4Rules[j].ID)
	})
	return result, nil
}

func claimServiceRuntimeSlot(slots map[string]int, agentID string, id int, serviceID int) error {
	key := fmt.Sprintf("%s\x00%d", agentID, id)
	if owner, exists := slots[key]; exists {
		return fmt.Errorf("service %d entry %d on agent %q collides with service %d", serviceID, id, agentID, owner)
	}
	slots[key] = serviceID
	return nil
}

func runtimeRowLess(leftAgent string, leftID int, rightAgent string, rightID int) bool {
	if leftAgent != rightAgent {
		return leftAgent < rightAgent
	}
	return leftID < rightID
}

// CompileServiceRows projects one service. A deleting service has no runtime
// entry. During a cutover the target entry and the previous entry are both
// emitted (they run on their own agents with their own entry IDs).
func CompileServiceRows(service Service) (ServiceRuntimeRows, error) {
	result := ServiceRuntimeRows{HTTPRules: []HTTPRuleRow{}, L4Rules: []L4RuleRow{}}
	if serviceDeleting(service) {
		return result, nil
	}
	if err := appendCompiledServiceEntry(&result, service, service.ID, service.State.SecondaryEntryID, service.EntryToken, service.Revision); err != nil {
		return ServiceRuntimeRows{}, err
	}
	if previous := servicePreviousEntry(service); previous != nil {
		config := previous.Config
		if strings.TrimSpace(config.Kind) == "" {
			config.Kind = service.Kind
		}
		// The previous entry belongs to the same service: disabling the
		// service disables both entries, enabling it restores the previous
		// entry's own setting.
		config.Enabled = config.Enabled && service.Enabled
		entryID := previous.EntryID
		if entryID <= 0 {
			entryID = service.ID
		}
		if strings.TrimSpace(config.EntryAgentID) == strings.TrimSpace(service.EntryAgentID) &&
			(entryID == service.ID ||
				(service.State.SecondaryEntryID > 0 && entryID == service.State.SecondaryEntryID) ||
				(previous.SecondaryEntryID > 0 && (previous.SecondaryEntryID == service.ID || previous.SecondaryEntryID == service.State.SecondaryEntryID))) {
			return ServiceRuntimeRows{}, fmt.Errorf("service %d previous entry reuses the current entry slot on agent %q", service.ID, service.EntryAgentID)
		}
		if err := appendCompiledServiceEntry(&result, config, entryID, previous.SecondaryEntryID, previous.EntryToken, previous.Revision); err != nil {
			return ServiceRuntimeRows{}, fmt.Errorf("service %d previous entry: %w", service.ID, err)
		}
	}
	return result, nil
}

func appendCompiledServiceEntry(result *ServiceRuntimeRows, config Service, entryID int, secondaryEntryID int, entryToken string, revision int) error {
	if entryID <= 0 {
		return fmt.Errorf("service entry id must be positive")
	}
	if strings.TrimSpace(config.EntryAgentID) == "" {
		return fmt.Errorf("service %d has no entry agent", entryID)
	}
	switch strings.TrimSpace(config.Kind) {
	case ServiceKindWeb:
		result.HTTPRules = append(result.HTTPRules, compileServiceHTTPRuleRow(config, entryID, entryToken, revision))
	case ServiceKindPort:
		if strings.EqualFold(strings.TrimSpace(config.Entry.Protocol), ServiceProtocolTCPUDP) {
			if secondaryEntryID <= 0 || secondaryEntryID == entryID {
				return fmt.Errorf("service %d tcp_udp entry requires a distinct positive secondary_entry_id", entryID)
			}
			result.L4Rules = append(result.L4Rules,
				compileServiceL4RuleRowWithProtocol(config, entryID, entryToken, revision, ServiceProtocolTCP),
				compileServiceL4RuleRowWithProtocol(config, secondaryEntryID, entryToken, revision, ServiceProtocolUDP),
			)
			return nil
		}
		result.L4Rules = append(result.L4Rules, compileServiceL4RuleRowWithProtocol(config, entryID, entryToken, revision, ""))
	default:
		return fmt.Errorf("service %d has unsupported kind %q", entryID, config.Kind)
	}
	return nil
}

func serviceDeleting(service Service) bool {
	return service.State.Deletion != nil && service.State.Deletion.Pending
}

func servicePreviousEntry(service Service) *ServiceCutoverEntry {
	if service.State.Cutover == nil {
		return nil
	}
	return service.State.Cutover.Previous
}

// ServiceRelayLayers resolves the runtime relay layers of a service: none for
// direct paths, the stored layers (or the managed listener) for relay paths,
// and the stored layers for custom and planned auto paths.
func ServiceRelayLayers(service Service) [][]int {
	routing := service.Routing
	switch strings.TrimSpace(routing.PathMode) {
	case ServicePathDirect:
		return [][]int{}
	case ServicePathRelay:
		if len(routing.RelayLayers) == 0 && routing.ManagedListenerID > 0 {
			return [][]int{{routing.ManagedListenerID}}
		}
	}
	return cloneServiceIntLayers(routing.RelayLayers)
}

// ServiceEntryAgentIDs lists the agents that run an entry of the service:
// the entry agent and, during a cutover, the previous entry agent.
func ServiceEntryAgentIDs(service Service) []string {
	ids := make([]string, 0, 2)
	if serviceDeleting(service) {
		return ids
	}
	if agentID := strings.TrimSpace(service.EntryAgentID); agentID != "" {
		ids = append(ids, agentID)
	}
	if previous := servicePreviousEntry(service); previous != nil {
		if agentID := strings.TrimSpace(previous.Config.EntryAgentID); agentID != "" && agentID != strings.TrimSpace(service.EntryAgentID) {
			ids = append(ids, agentID)
		}
	}
	return ids
}

// ServiceRuntimeEntryIDs lists every ID a service occupies in the shared
// rule/service ID pool: the service ID, its secondary entry ID (for tcp_udp),
// and distinct previous cutover entry IDs.
func ServiceRuntimeEntryIDs(service Service) []int {
	ids := []int{}
	seen := map[int]struct{}{}
	add := func(id int) {
		if id <= 0 {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	add(service.ID)
	add(service.State.SecondaryEntryID)
	if previous := servicePreviousEntry(service); previous != nil {
		add(previous.EntryID)
		add(previous.SecondaryEntryID)
	}
	return ids
}

func compileServiceHTTPRuleRow(service Service, entryID int, entryToken string, revision int) HTTPRuleRow {
	options := service.Options
	backends := make([]HTTPBackend, 0, len(service.Backends))
	for _, backend := range service.Backends {
		backends = append(backends, HTTPBackend{Kind: backend.Kind, URL: backend.URL, PluginProvider: backend.PluginProvider})
	}
	return HTTPRuleRow{
		HealthCheck:            options.HealthCheck,
		ID:                     entryID,
		AgentID:                strings.TrimSpace(service.EntryAgentID),
		EntryToken:             entryToken,
		FrontendURL:            service.Entry.FrontendURL,
		BackendsJSON:           marshalServiceJSON(backends, "[]"),
		LoadBalancingJSON:      marshalServiceJSON(service.LoadBalancing, `{"strategy":"adaptive"}`),
		Enabled:                service.Enabled,
		TagsJSON:               marshalServiceJSON(nonNilStrings(service.Tags), "[]"),
		ProxyRedirect:          options.ProxyRedirect,
		RillightAcceleration:   options.RillightAcceleration,
		RelayChainJSON:         "[]",
		RelayLayersJSON:        marshalServiceJSON(ServiceRelayLayers(service), "[]"),
		RelayObfs:              service.Routing.RelayObfs,
		PassProxyHeaders:       options.PassProxyHeaders,
		UserAgent:              options.UserAgent,
		CustomHeadersJSON:      marshalServiceJSON(nonNilHeaders(options.CustomHeaders), "[]"),
		EgressProfileID:        copyOptionalPositiveInt(service.EgressProfileID),
		TrustedProxyRangesJSON: marshalServiceJSON(nonNilStrings(options.TrustedProxyRanges), "[]"),
		PolicyRefJSON:          marshalOptionalServiceJSON(service.PolicyRef),
		RedirectHTTPToHTTPS:    service.Entry.RedirectHTTPToHTTPS,
		RedirectHTTPStatus:     service.Entry.RedirectHTTPStatus,
		HTTP3Enabled:           copyOptionalBool(service.Entry.HTTP3Enabled),
		BasicAuthJSON:          marshalOptionalServiceJSON(options.BasicAuth),
		ResponseHeadersJSON:    marshalServiceJSON(nonNilResponseHeaders(options.ResponseHeaders), "[]"),
		SecurityHeadersJSON:    marshalOptionalServiceJSON(options.SecurityHeaders),
		CORSJSON:               marshalOptionalServiceJSON(options.CORS),
		UpstreamTLSJSON:        marshalOptionalServiceJSON(options.UpstreamTLS),
		TimeoutsJSON:           marshalOptionalServiceJSON(options.Timeouts),
		AccessLogEnabled:       copyOptionalBool(service.AccessLogEnabled),
		Revision:               revision,
	}
}

func compileServiceL4RuleRow(service Service, entryID int, entryToken string, revision int) L4RuleRow {
	return compileServiceL4RuleRowWithProtocol(service, entryID, entryToken, revision, "")
}

func compileServiceL4RuleRowWithProtocol(service Service, entryID int, entryToken string, revision int, protocolOverride string) L4RuleRow {
	entry := service.Entry
	protocol := strings.TrimSpace(entry.Protocol)
	if protocolOverride != "" {
		protocol = protocolOverride
	}
	backends := make([]L4Backend, 0, len(service.Backends))
	for _, backend := range service.Backends {
		backends = append(backends, L4Backend{Host: backend.Host, Port: backend.Port})
	}
	tuning := L4Tuning{}
	if service.Options.Tuning != nil {
		tuning = *service.Options.Tuning
	}
	relayObfs := service.Routing.RelayObfs
	if strings.EqualFold(protocol, ServiceProtocolUDP) {
		tuning.ProxyProtocol = L4ProxyProtocolTuning{}
		relayObfs = false
	}
	auth := L4ProxyEntryAuth{}
	if entry.ProxyEntryAuth != nil {
		auth = *entry.ProxyEntryAuth
	}
	health := service.Options.HealthCheck
	if protocol == ServiceProtocolUDP {
		health = nil
	}
	return L4RuleRow{
		HealthCheck:        health,
		ID:                 entryID,
		AgentID:            strings.TrimSpace(service.EntryAgentID),
		EntryToken:         entryToken,
		Name:               service.Name,
		Protocol:           protocol,
		ListenHost:         entry.ListenHost,
		ListenPort:         entry.ListenPort,
		ListenPortEnd:      entry.ListenPortEnd,
		BackendPortMode:    entry.BackendPortMode,
		BackendsJSON:       marshalServiceJSON(backends, "[]"),
		LoadBalancingJSON:  marshalServiceJSON(service.LoadBalancing, `{"strategy":"adaptive"}`),
		TuningJSON:         marshalServiceJSON(tuning, "{}"),
		RelayChainJSON:     "[]",
		RelayLayersJSON:    marshalServiceJSON(ServiceRelayLayers(service), "[]"),
		RelayObfs:          relayObfs,
		ListenMode:         entry.ListenMode,
		SNIHostsJSON:       marshalServiceJSON(nonNilStrings(entry.SNIHosts), "[]"),
		SNIDefault:         entry.SNIDefault,
		EgressProfileID:    copyOptionalPositiveInt(service.EgressProfileID),
		ProxyEntryAuthJSON: marshalServiceJSON(auth, "{}"),
		PolicyRefJSON:      marshalOptionalServiceJSON(service.PolicyRef),
		AccessLogEnabled:   copyOptionalBool(service.AccessLogEnabled),
		Enabled:            service.Enabled,
		TagsJSON:           marshalServiceJSON(nonNilStrings(service.Tags), "[]"),
		Revision:           revision,
	}
}

func marshalServiceJSON(value any, fallback string) string {
	data, err := json.Marshal(value)
	if err != nil {
		return fallback
	}
	return string(data)
}

func marshalOptionalServiceJSON[T any](value *T) string {
	if value == nil {
		return ""
	}
	return marshalServiceJSON(value, "")
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func nonNilHeaders(values []HTTPHeader) []HTTPHeader {
	if values == nil {
		return []HTTPHeader{}
	}
	return values
}

func nonNilResponseHeaders(values []HTTPResponseHeader) []HTTPResponseHeader {
	if values == nil {
		return []HTTPResponseHeader{}
	}
	return values
}

func cloneServiceIntLayers(layers [][]int) [][]int {
	cloned := make([][]int, 0, len(layers))
	for _, layer := range layers {
		cloned = append(cloned, append([]int(nil), layer...))
	}
	return cloned
}
