package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Listener plan actions.
const (
	ServiceListenerReuseDedicated = "reuse_dedicated"
	ServiceListenerReuseShared    = "reuse_shared"
	ServiceListenerCreate         = "create"
	ServiceListenerExplicit       = "explicit"
)

// Certificate plan actions.
const (
	ServiceCertificateReuse = "reuse"
	ServiceCertificateIssue = "issue"
)

const (
	serviceProbePurposeBackend = "backend"
	serviceProbePurposeHop     = "listener"

	serviceAddressLoopback    = "loopback"
	serviceAddressLinkLocal   = "link_local"
	serviceAddressPrivate     = "private"
	serviceAddressUnspecified = "unspecified"
	serviceAddressPublic      = "public"
)

// ServicePreview is the dry-run answer: field errors, or the plan the write
// would execute.
type ServicePreview struct {
	Version   string                   `json:"version,omitempty"`
	PlanToken string                   `json:"plan_token,omitempty"`
	Impact    *ServiceImpact           `json:"impact,omitempty"`
	Valid     bool                     `json:"valid"`
	Errors    []servicespec.FieldError `json:"errors"`
	Plan      *ServicePlan             `json:"plan,omitempty"`
}

// ServicePlan explains what a write does: normalized service, forwarding
// path, relay listener, certificate and entry cutover.
type ServicePlan struct {
	Service     storage.Service         `json:"service"`
	Path        ServicePathPlan         `json:"path"`
	Listener    *ServiceListenerPlan    `json:"listener,omitempty"`
	Certificate *ServiceCertificatePlan `json:"certificate,omitempty"`
	Cutover     *ServiceCutoverPlan     `json:"cutover,omitempty"`
	Probes      []storage.ServiceProbe  `json:"probes"`
	Warnings    []string                `json:"warnings"`
}

// ServicePathPlan is the chosen forwarding path. Determined is false when
// the automatic choice lacked evidence (UDP, untested probes); the default
// direct path is then used and the reason says what to check.
type ServicePathPlan struct {
	Requested      string `json:"requested"`
	Mode           string `json:"mode"`
	Determined     bool   `json:"determined"`
	Reason         string `json:"reason,omitempty"`
	Summary        string `json:"summary"`
	EntryAgentID   string `json:"entry_agent_id"`
	ServiceAgentID string `json:"service_agent_id"`
	// DialAgentID is the node that opens the connection to the backend.
	DialAgentID string `json:"dial_agent_id"`
}

// ServiceListenerPlan is the relay listener a relay path uses. Shared
// listeners are referenced as they are and never modified.
type ServiceListenerPlan struct {
	Action        string `json:"action"`
	ListenerID    int    `json:"listener_id,omitempty"`
	AgentID       string `json:"agent_id"`
	Name          string `json:"name,omitempty"`
	ListenPort    int    `json:"listen_port,omitempty"`
	PublicHost    string `json:"public_host,omitempty"`
	TLSMode       string `json:"tls_mode,omitempty"`
	TransportMode string `json:"transport_mode,omitempty"`
	Shared        bool   `json:"shared"`
}

func (p *ServiceListenerPlan) needsCreate() bool {
	return p != nil && p.Action == ServiceListenerCreate && p.ListenerID == 0
}

// ServiceCertificatePlan is how an https entry gets its certificate.
type ServiceCertificatePlan struct {
	Action        string `json:"action"`
	Domain        string `json:"domain"`
	CertificateID int    `json:"certificate_id,omitempty"`
	IssuerMode    string `json:"issuer_mode,omitempty"`
	State         string `json:"state,omitempty"`
}

// ServiceCutoverPlan describes an entry change: same node changes apply in
// one revision; a node move keeps the old entry until the new one is live.
type ServiceCutoverPlan struct {
	Mode        string `json:"mode"`
	FromAgentID string `json:"from_agent_id"`
	ToAgentID   string `json:"to_agent_id"`
	SameNode    bool   `json:"same_node"`
}

type planRequest struct {
	input       ServiceInput
	previous    *storage.Service
	id          int
	secondaryID int
	dryRun      bool
	retry       bool
}

type servicePlan struct {
	action      string
	inputDigest string
	service     storage.Service
	previous    *storage.Service
	path        ServicePathPlan
	listener    *ServiceListenerPlan
	certificate *ServiceCertificatePlan
	cutover     *ServiceCutoverPlan
	warnings    []string
	force       bool
	// recheck re-validates references and entry conflicts on fresh facts in
	// the commit phase (planning runs without the commit lock).
	recheck bool
}

func (p *servicePlan) public() *ServicePlan {
	if p == nil {
		return nil
	}
	probes := append([]storage.ServiceProbe(nil), p.service.State.Probes...)
	if probes == nil {
		probes = []storage.ServiceProbe{}
	}
	warnings := append([]string(nil), p.warnings...)
	if warnings == nil {
		warnings = []string{}
	}
	return &ServicePlan{
		Service: redactService(p.service), Path: p.path, Listener: p.listener, Certificate: p.certificate,
		Cutover: p.cutover, Probes: probes, Warnings: warnings,
	}
}

// plan validates the input against the store and computes everything the
// write needs. It never writes; probes are read-only agent tasks.
func (s *ServiceService) plan(ctx context.Context, facts *serviceFacts, req planRequest) (*servicePlan, error) {
	candidate, err := s.buildCandidate(req)
	if err != nil {
		return nil, err
	}
	normalized, err := servicespec.Normalize(candidate, req.previous)
	if err != nil {
		return nil, err
	}
	normalized.ID = req.id
	normalized.State = candidate.State
	if normalized.Kind == storage.ServiceKindPort && strings.EqualFold(normalized.Entry.Protocol, storage.ServiceProtocolTCPUDP) {
		switch {
		case req.secondaryID > 0 && req.secondaryID != normalized.ID:
			normalized.State.SecondaryEntryID = req.secondaryID
		case req.previous != nil && req.previous.State.SecondaryEntryID > 0 && req.previous.State.SecondaryEntryID != normalized.ID:
			normalized.State.SecondaryEntryID = req.previous.State.SecondaryEntryID
		case req.dryRun:
			maxID := facts.maxRuntimeID()
			if normalized.ID > maxID {
				maxID = normalized.ID
			}
			normalized.State.SecondaryEntryID = maxID + 1
		}
	} else {
		normalized.State.SecondaryEntryID = 0
	}
	if !req.dryRun {
		if err := checkServiceRuntimeIDsAvailable(facts, normalized.ID, normalized.State.SecondaryEntryID, req.previous); err != nil {
			return nil, err
		}
	}
	normalized.EntryToken = candidate.EntryToken
	normalized.ConfigVersion = candidate.ConfigVersion
	normalized.Revision = candidate.Revision
	normalized.CreatedAt = candidate.CreatedAt
	if normalized.Routing.PathMode == storage.ServicePathAuto {
		// auto layers are always derived; stale input layers are ignored.
		normalized.Routing.RelayLayers = nil
	}
	if id := normalized.Routing.ManagedListenerID; id > 0 {
		if _, found := facts.listener(id); !found {
			normalized.Routing.ManagedListenerID = 0
		}
	}
	previous := req.previous
	// Bind the original credentials, including values omitted from the public
	// impact. Passwords may generate a different salted hash at commit time.
	plan := &servicePlan{previous: previous, recheck: true, inputDigest: serviceDigest(req.input)}
	if req.retry {
		plan.action = "retry"
	}

	// The caller must be allowed to use the nodes before any node is asked to
	// do anything for this request: path planning dispatches probe tasks to
	// the entry and service nodes.
	if err := s.authorizePlanAgents(ctx, normalized); err != nil {
		return nil, err
	}

	fields := &serviceFieldErrors{}
	if previous != nil && previous.Kind != normalized.Kind {
		fields.add("kind", "kind cannot be changed; create a new service instead")
	}
	if err := servicespec.ValidateReferences(normalized, servicespec.Catalog{
		AgentIDs: facts.agentIDs, RelayListeners: facts.listenerRows, EgressProfiles: facts.egressProfiles,
	}); err != nil {
		return nil, err
	}
	s.checkAgentsOnline(facts, previous, normalized, fields)
	if normalized.Options.HealthCheck != nil && (normalized.Enabled || previous == nil || previous.Options.HealthCheck == nil) {
		if !serviceHealthSupported(normalized, facts) {
			fields.add("options.health_check", "entry agent must support %s; upgrade the agent first", storage.HealthCheckCapability)
		}
	}
	if err := fields.err(); err != nil {
		return nil, err
	}

	if err := s.planCutover(facts, req, &normalized, plan); err != nil {
		return nil, err
	}
	if err := s.planPath(ctx, facts, req, &normalized, plan); err != nil {
		return nil, err
	}
	if err := s.admitService(ctx, facts, &normalized, previous, plan); err != nil {
		return nil, err
	}
	if err := servicespec.CheckConflicts(normalized, facts.services, facts.listenerRows); err != nil {
		return nil, err
	}
	if err := s.planCertificate(ctx, facts, &normalized, plan); err != nil {
		return nil, err
	}
	plan.service = normalized
	plan.warnings = append(plan.warnings, s.agentWarnings(facts, normalized)...)
	return plan, nil
}

// authorizePlanAgents authorizes the entry and service nodes of a planned
// service for the caller.
func (s *ServiceService) authorizePlanAgents(ctx context.Context, service storage.Service) error {
	agents := []string{}
	for _, agentID := range []string{service.EntryAgentID, service.ServiceAgentID} {
		if agentID = strings.TrimSpace(agentID); agentID != "" {
			agents = append(agents, agentID)
		}
	}
	for _, agentID := range uniqueAgentIDs(agents) {
		if err := authorizeReferencedResource(ctx, s.store, "agent", agentID); err != nil {
			return err
		}
	}
	return nil
}

// buildCandidate turns input into a service, carrying control-plane owned
// values from the stored service.
func (s *ServiceService) buildCandidate(req planRequest) (storage.Service, error) {
	input := req.input
	previous := req.previous
	candidate := storage.Service{
		ID: req.id, Kind: input.Kind, Name: input.Name, EntryAgentID: input.EntryAgentID,
		ServiceAgentID: input.ServiceAgentID, Enabled: true, Tags: append([]string(nil), input.Tags...),
		Entry: input.Entry, Backends: append([]storage.ServiceBackend(nil), input.Backends...),
		LoadBalancing: input.LoadBalancing, Routing: input.Routing, Options: input.Options.ServiceOptions,
		PolicyRef: input.PolicyRef, EgressProfileID: input.EgressProfileID, AccessLogEnabled: input.AccessLogEnabled,
	}
	defaults := servicespec.NewWebOptions()
	candidate.Options.ProxyRedirect = defaults.ProxyRedirect
	candidate.Options.PassProxyHeaders = defaults.PassProxyHeaders
	candidate.Routing.ManagedListenerID = 0
	var previousAuth *storage.HTTPBasicAuth
	if previous != nil {
		candidate.Enabled = previous.Enabled
		candidate.EntryToken = previous.EntryToken
		candidate.ConfigVersion = previous.ConfigVersion
		candidate.Revision = previous.Revision
		candidate.CreatedAt = previous.CreatedAt
		candidate.State = cloneService(*previous).State
		candidate.Routing.ManagedListenerID = previous.Routing.ManagedListenerID
		candidate.Options.ProxyRedirect = previous.Options.ProxyRedirect
		candidate.Options.PassProxyHeaders = previous.Options.PassProxyHeaders
		previousAuth = previous.Options.BasicAuth
	}
	if input.Enabled != nil {
		candidate.Enabled = *input.Enabled
	}
	if input.Options.ProxyRedirect != nil {
		candidate.Options.ProxyRedirect = *input.Options.ProxyRedirect
	}
	if input.Options.PassProxyHeaders != nil {
		candidate.Options.PassProxyHeaders = *input.Options.PassProxyHeaders
	}
	candidate.Options.BasicAuth = nil
	if input.Options.BasicAuth != nil {
		auth, err := servicespec.BasicAuthFromInput(input.Options.BasicAuth, previousAuth)
		if err != nil {
			return storage.Service{}, err
		}
		candidate.Options.BasicAuth = auth
	}
	candidate.State.Deletion = nil
	return candidate, nil
}

func (s *ServiceService) checkAgentsOnline(facts *serviceFacts, previous *storage.Service, service storage.Service, fields *serviceFieldErrors) {
	check := func(field, agentID, previousID string) {
		agentID = strings.TrimSpace(agentID)
		if agentID == "" || (previous != nil && agentID == strings.TrimSpace(previousID)) {
			return
		}
		agent, ok := facts.agent(agentID)
		if ok && serviceAgentOffline(agent) {
			fields.add(field, "agent %q is offline; choose an online node or bring it back first", agentID)
		}
	}
	previousEntry, previousService := "", ""
	if previous != nil {
		previousEntry, previousService = previous.EntryAgentID, previous.ServiceAgentID
	}
	check("entry_agent_id", service.EntryAgentID, previousEntry)
	if service.ServiceAgentID != service.EntryAgentID {
		check("service_agent_id", service.ServiceAgentID, previousService)
	}
}

func (s *ServiceService) agentWarnings(facts *serviceFacts, service storage.Service) []string {
	warnings := []string{}
	for _, agentID := range serviceRuntimeAgents(service, facts) {
		agent, ok := facts.agent(agentID)
		if !ok {
			continue
		}
		if reason := serviceAgentBlockReason(agent); reason != "" {
			warnings = append(warnings, fmt.Sprintf("node %s needs an agent upgrade; the change takes effect after the upgrade", agentID))
		} else if serviceAgentOffline(agent) {
			warnings = append(warnings, fmt.Sprintf("node %s is offline; the change takes effect when it reconnects", agentID))
		}
	}
	return warnings
}

// planCutover starts a cutover when the entry moves to another node.
func (s *ServiceService) planCutover(facts *serviceFacts, req planRequest, service *storage.Service, plan *servicePlan) error {
	previous := req.previous
	if previous == nil {
		service.State.Cutover = nil
		return nil
	}
	moved := strings.TrimSpace(previous.EntryAgentID) != strings.TrimSpace(service.EntryAgentID)
	inProgress := previous.State.Cutover != nil && previous.State.Cutover.Previous != nil
	if inProgress {
		if moved {
			return newConflictError("service %d is moving its entry; complete or cancel the cutover first", previous.ID)
		}
		if service.State.Cutover != nil {
			// The update re-publishes the new entry; an earlier failure is
			// observed again from the nodes.
			service.State.Cutover.LastError = ""
		}
		plan.cutover = &ServiceCutoverPlan{Mode: previous.State.Cutover.Mode, FromAgentID: previous.State.Cutover.Previous.Config.EntryAgentID, ToAgentID: service.EntryAgentID}
		return nil
	}
	entryChanged := moved || !serviceEntryEqual(previous.Entry, service.Entry)
	if !entryChanged {
		return nil
	}
	if !moved {
		plan.cutover = &ServiceCutoverPlan{Mode: "atomic", FromAgentID: previous.EntryAgentID, ToAgentID: service.EntryAgentID, SameNode: true}
		return nil
	}
	mode := strings.ToLower(strings.TrimSpace(req.input.CutoverMode))
	switch mode {
	case "":
		mode = storage.ServiceCutoverReplace
	case storage.ServiceCutoverReplace, storage.ServiceCutoverParallel:
	default:
		return &servicespec.ValidationError{Fields: []servicespec.FieldError{{Field: "cutover_mode", Message: "cutover_mode must be replace or parallel"}}}
	}
	plan.cutover = &ServiceCutoverPlan{Mode: mode, FromAgentID: previous.EntryAgentID, ToAgentID: service.EntryAgentID}
	if !previous.Enabled || previous.Revision <= 0 || serviceIsDeleting(*previous) {
		// The old entry is not serving: there is nothing to keep alive.
		return nil
	}
	old := cloneService(*previous)
	old.State = storage.ServiceState{}
	service.State.Cutover = &storage.ServiceCutover{
		Mode: mode, Phase: storage.ServiceCutoverPhaseWaiting, StartedAt: s.timestamp(),
		Previous: &storage.ServiceCutoverEntry{
			EntryID:          previous.ID,
			SecondaryEntryID: previous.State.SecondaryEntryID,
			EntryToken:       previous.EntryToken,
			Revision:         previous.Revision,
			Config:           old,
		},
	}
	return nil
}

func serviceEntryEqual(left, right storage.ServiceEntryPoint) bool {
	leftJSON, _ := json.Marshal(left)
	rightJSON, _ := json.Marshal(right)
	return string(leftJSON) == string(rightJSON)
}

// planPath resolves the forwarding path. The path is only decided on create,
// on changes of path inputs and on retry; otherwise the stored decision
// (layers, managed listener, probes) is kept.
func (s *ServiceService) planPath(ctx context.Context, facts *serviceFacts, req planRequest, service *storage.Service, plan *servicePlan) error {
	requested := service.Routing.PathMode
	serviceAgent := strings.TrimSpace(service.ServiceAgentID)
	if serviceAgent == "" {
		serviceAgent = service.EntryAgentID
	}
	path := ServicePathPlan{Requested: requested, EntryAgentID: service.EntryAgentID, ServiceAgentID: serviceAgent, DialAgentID: service.EntryAgentID, Determined: true}
	previous := req.previous
	if previous != nil && !req.retry && !servicePathInputsChanged(*previous, *service, req.input) {
		service.Routing.RelayLayers = cloneServiceLayers(previous.Routing.RelayLayers)
		service.Routing.ManagedListenerID = previous.Routing.ManagedListenerID
		service.State.Probes = previous.State.Probes
		path.Mode = serviceResolvedPathMode(*service)
		if path.Mode == storage.ServicePathRelay {
			path.DialAgentID = serviceAgent
		}
		path.Summary = s.pathSummary(facts, *service, path.Mode)
		observed := serviceObservedPath(*service, facts)
		path.Determined, path.Reason = observed.Determined, observed.Reason
		plan.path = path
		service.State.PathSummary = path.Summary
		return nil
	}

	service.State.Probes = []storage.ServiceProbe{}
	switch requested {
	case storage.ServicePathDirect:
		service.Routing.RelayLayers = nil
		service.Routing.ManagedListenerID = 0
		path.Mode = storage.ServicePathDirect
	case storage.ServicePathCustom:
		path.Mode = storage.ServicePathCustom
		path.DialAgentID = ""
	case storage.ServicePathRelay:
		if previous != nil && previous.Routing.ManagedListenerID > 0 && len(service.Routing.RelayLayers) == 1 &&
			len(service.Routing.RelayLayers[0]) == 1 && service.Routing.RelayLayers[0][0] == previous.Routing.ManagedListenerID {
			// The stored managed listener echoed back by a client is derived
			// state, not an explicit choice; plan it again.
			service.Routing.RelayLayers = nil
		}
		if serviceAgent == service.EntryAgentID && len(service.Routing.RelayLayers) == 0 {
			return &servicespec.ValidationError{Fields: []servicespec.FieldError{{Field: "service_agent_id", Message: "path_mode=relay needs a service-side node different from the entry node"}}}
		}
		path.Mode = storage.ServicePathRelay
		path.DialAgentID = serviceAgent
	default:
		decision := s.decideAutoPath(ctx, facts, *service, serviceAgent)
		service.State.Probes = decision.probes
		path.Mode = decision.mode
		path.Determined = decision.determined
		path.Reason = decision.reason
		if decision.mode == storage.ServicePathRelay {
			path.DialAgentID = serviceAgent
		} else {
			service.Routing.RelayLayers = nil
			service.Routing.ManagedListenerID = 0
		}
	}
	if path.Mode == storage.ServicePathRelay {
		listener, err := s.planListener(ctx, facts, service, previous, serviceAgent)
		if err != nil {
			return err
		}
		plan.listener = listener
		if listener.ListenerID > 0 {
			service.Routing.RelayLayers = [][]int{{listener.ListenerID}}
		} else {
			service.Routing.RelayLayers = nil
		}
		if listener.Action == ServiceListenerReuseDedicated || listener.Action == ServiceListenerCreate {
			service.Routing.ManagedListenerID = listener.ListenerID
		} else {
			service.Routing.ManagedListenerID = 0
		}
	}
	path.Summary = s.pathSummary(facts, *service, path.Mode)
	service.State.PathSummary = path.Summary
	plan.path = path
	return nil
}

// servicePathInputsChanged reports changes that require deciding the path
// again.
func servicePathInputsChanged(previous, next storage.Service, input ServiceInput) bool {
	if previous.Kind != next.Kind || previous.EntryAgentID != next.EntryAgentID || previous.ServiceAgentID != next.ServiceAgentID {
		return true
	}
	if previous.Routing.PathMode != next.Routing.PathMode || previous.Routing.RelayListenPort != next.Routing.RelayListenPort ||
		previous.Routing.RelayPublicHost != next.Routing.RelayPublicHost {
		return true
	}
	if previous.Entry.Protocol != next.Entry.Protocol || previous.Entry.ListenMode != next.Entry.ListenMode {
		return true
	}
	leftBackends, _ := json.Marshal(previous.Backends)
	rightBackends, _ := json.Marshal(next.Backends)
	if string(leftBackends) != string(rightBackends) {
		return true
	}
	switch next.Routing.PathMode {
	case storage.ServicePathCustom, storage.ServicePathRelay:
		if len(input.Routing.RelayLayers) > 0 {
			leftLayers, _ := json.Marshal(previous.Routing.RelayLayers)
			rightLayers, _ := json.Marshal(next.Routing.RelayLayers)
			return string(leftLayers) != string(rightLayers)
		}
	}
	return false
}

func serviceResolvedPathMode(service storage.Service) string {
	switch service.Routing.PathMode {
	case storage.ServicePathCustom:
		return storage.ServicePathCustom
	case storage.ServicePathDirect:
		return storage.ServicePathDirect
	}
	if len(storage.ServiceRelayLayers(service)) > 0 {
		return storage.ServicePathRelay
	}
	return storage.ServicePathDirect
}

func (s *ServiceService) pathSummary(facts *serviceFacts, service storage.Service, mode string) string {
	backend := serviceBackendLabel(service)
	entry := serviceAgentLabel(facts, service.EntryAgentID)
	switch mode {
	case storage.ServicePathRelay:
		serviceAgent := service.ServiceAgentID
		for _, listenerID := range serviceListenerIDs(service) {
			if row, ok := facts.listener(listenerID); ok {
				serviceAgent = row.AgentID
				break
			}
		}
		return entry + " → " + serviceAgentLabel(facts, serviceAgent) + " → " + backend
	case storage.ServicePathCustom:
		return fmt.Sprintf("%s → relay (%d layers) → %s", entry, len(service.Routing.RelayLayers), backend)
	default:
		return entry + " → " + backend
	}
}

func serviceAgentLabel(facts *serviceFacts, agentID string) string {
	if facts != nil {
		if agent, ok := facts.agent(agentID); ok && strings.TrimSpace(agent.Name) != "" && agent.Name != agentID {
			return agent.Name + " (" + agentID + ")"
		}
	}
	return agentID
}

func serviceBackendLabel(service storage.Service) string {
	if service.Kind == storage.ServiceKindPort && service.Entry.ListenMode == "proxy" {
		return "proxy egress"
	}
	labels := []string{}
	for _, backend := range service.Backends {
		switch {
		case backend.URL != "":
			labels = append(labels, backend.URL)
		case backend.PluginProvider != nil:
			labels = append(labels, "plugin:"+backend.PluginProvider.ProviderID)
		case backend.Host != "":
			labels = append(labels, net.JoinHostPort(backend.Host, strconv.Itoa(backend.Port)))
		}
	}
	if len(labels) == 0 {
		return "backend"
	}
	if len(labels) > 1 {
		return labels[0] + fmt.Sprintf(" (+%d)", len(labels)-1)
	}
	return labels[0]
}

type servicePathDecision struct {
	mode       string
	determined bool
	reason     string
	probes     []storage.ServiceProbe
}

// decideAutoPath generalizes the access-service path rule to web and port
// services:
//   - same entry and service node: direct;
//   - loopback/private/link-local backends (or a proxy entry) are addresses
//     of the service-side node: relay through it, never the entry's own
//     localhost;
//   - public backends: probe from the entry node (http for web, tcp connect
//     for port/TCP); reachable → direct; unreachable but reachable from the
//     service node → relay;
//   - UDP cannot be probed: direct by default, marked undetermined.
func (s *ServiceService) decideAutoPath(ctx context.Context, facts *serviceFacts, service storage.Service, serviceAgent string) servicePathDecision {
	entryAgent := service.EntryAgentID
	if serviceAgent == entryAgent {
		return servicePathDecision{mode: storage.ServicePathDirect, determined: true, reason: "the entry node is the service-side node and dials the backend itself"}
	}
	target := serviceProbeTargetFor(service)
	if target.proxy {
		return servicePathDecision{mode: storage.ServicePathRelay, determined: true, reason: "proxy entry traffic leaves through the service-side node"}
	}
	if target.constrained {
		return servicePathDecision{mode: storage.ServicePathRelay, determined: true, reason: "the backend is a local or private address of the service-side node, so the entry node relays through it"}
	}
	if target.plugin {
		return servicePathDecision{mode: storage.ServicePathDirect, determined: true, reason: "plugin backends run on the entry node"}
	}
	if target.udp {
		return servicePathDecision{mode: storage.ServicePathDirect, determined: false, reason: "UDP reachability cannot be probed automatically; direct is used by default, choose relay if the entry node cannot reach the backend"}
	}
	probes := []storage.ServiceProbe{}
	entryProbe := s.runProbe(ctx, facts, entryAgent, target)
	probes = append(probes, entryProbe)
	switch {
	case serviceProbeReachable(entryProbe.Status):
		return servicePathDecision{mode: storage.ServicePathDirect, determined: true, reason: "the entry node reaches the backend", probes: probes}
	case entryProbe.Status != "network_error":
		return servicePathDecision{mode: storage.ServicePathDirect, determined: false, reason: "the entry node probe gave no answer; direct is used until a retry proves otherwise", probes: probes}
	}
	serviceProbe := s.runProbe(ctx, facts, serviceAgent, target)
	probes = append(probes, serviceProbe)
	switch {
	case serviceProbeReachable(serviceProbe.Status):
		return servicePathDecision{mode: storage.ServicePathRelay, determined: true, reason: "the entry node cannot reach the backend but the service-side node can", probes: probes}
	case serviceProbe.Status == "network_error":
		return servicePathDecision{mode: storage.ServicePathDirect, determined: false, reason: "neither the entry node nor the service-side node reaches the backend", probes: probes}
	default:
		return servicePathDecision{mode: storage.ServicePathDirect, determined: false, reason: "the service-side node probe gave no answer; the path cannot be decided yet", probes: probes}
	}
}

type serviceProbeTarget struct {
	target      string
	mode        string
	constrained bool
	plugin      bool
	proxy       bool
	udp         bool
}

func serviceProbeTargetFor(service storage.Service) serviceProbeTarget {
	result := serviceProbeTarget{}
	if service.Kind == storage.ServiceKindPort {
		if service.Entry.ListenMode == "proxy" {
			result.proxy = true
			return result
		}
		result.udp = service.Entry.Protocol == "udp"
		result.mode = "tcp"
		for _, backend := range service.Backends {
			if serviceAddressConstrained(serviceAddressClass(backend.Host)) {
				result.constrained = true
			}
			if result.target == "" {
				result.target = net.JoinHostPort(backend.Host, strconv.Itoa(backend.Port))
			}
		}
		return result
	}
	result.mode = "http"
	for _, backend := range service.Backends {
		if backend.PluginProvider != nil || strings.TrimSpace(backend.URL) == "" {
			result.plugin = true
			continue
		}
		parsed, err := url.Parse(backend.URL)
		if err != nil || parsed == nil {
			continue
		}
		if serviceAddressConstrained(serviceAddressClass(parsed.Hostname())) {
			result.constrained = true
		}
		if result.target == "" {
			result.target = backend.URL
		}
	}
	if result.target != "" {
		result.plugin = false
	}
	return result
}

func (s *ServiceService) runProbe(ctx context.Context, facts *serviceFacts, agentID string, target serviceProbeTarget) storage.ServiceProbe {
	fact := storage.ServiceProbe{
		AgentID: agentID, Target: target.target, Mode: target.mode, Purpose: serviceProbePurposeBackend,
		Status: "untested", CheckedAt: s.now().UTC().Format(time.RFC3339Nano),
	}
	if agent, ok := facts.agent(agentID); ok && serviceAgentOffline(agent) {
		fact.Error = "node is offline"
		return fact
	}
	if offline, _ := ctx.Value(serviceOfflinePreviewKey{}).(bool); offline {
		fact.Error = "network probe requires separate authorization"
		return fact
	}
	if s.probes == nil {
		fact.Error = "probe task was not dispatched"
		return fact
	}
	payload := map[string]any{"target_url": target.target}
	if target.mode == "tcp" {
		payload["mode"] = "tcp"
	}
	result, taskID, err := s.probes.Probe(ctx, agentID, payload)
	fact.TaskID = taskID
	if err != nil {
		fact.Error = err.Error()
		return fact
	}
	if result == nil {
		fact.Error = "probe did not finish in time"
		return fact
	}
	return mergeServiceProbe(fact, result)
}

func mergeServiceProbe(base storage.ServiceProbe, result map[string]any) storage.ServiceProbe {
	if checked, _ := result["checked_at"].(string); checked != "" {
		base.CheckedAt = checked
	}
	status, _ := result["status"].(string)
	switch status {
	case "connected", "http_status", "network_error", "untested":
		base.Status = status
	default:
		base.Status = "untested"
	}
	base.HTTPStatusCode = 0
	if base.Status == "http_status" {
		base.HTTPStatusCode = serviceInt(result["http_status_code"])
	}
	base.LatencyMs = int64(serviceInt(result["latency_ms"]))
	if id := serviceInt(result["relay_listener_id"]); id > 0 {
		base.RelayListenerID = id
		base.HasListener = true
	}
	base.Error = ""
	if !serviceProbeReachable(base.Status) {
		if message, _ := result["error"].(string); message != "" {
			base.Error = message
		}
	}
	base.TaskID = ""
	return base
}

func serviceProbeReachable(status string) bool {
	return status == "connected" || status == "http_status"
}

func serviceAddressClass(host string) string {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if strings.EqualFold(host, "localhost") {
		return serviceAddressLoopback
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return serviceAddressPublic
	}
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	switch {
	case ip.IsLoopback():
		return serviceAddressLoopback
	case ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast():
		return serviceAddressLinkLocal
	case ip.IsPrivate():
		return serviceAddressPrivate
	case ip.IsUnspecified():
		return serviceAddressUnspecified
	default:
		return serviceAddressPublic
	}
}

func serviceAddressConstrained(class string) bool {
	return class != serviceAddressPublic
}

func serviceDialableHost(host string) bool {
	host = strings.Trim(strings.TrimSpace(host), "[]")
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		return false
	}
	return true
}

// planListener chooses the relay listener of a relay path: the service's own
// listener, then a matching shared one (referenced, never modified), else a
// new service-<id> listener on the service-side node.
func (s *ServiceService) planListener(ctx context.Context, facts *serviceFacts, service *storage.Service, previous *storage.Service, serviceAgent string) (*ServiceListenerPlan, error) {
	if layers := service.Routing.RelayLayers; len(layers) == 1 && len(layers[0]) == 1 && service.Routing.PathMode == storage.ServicePathRelay {
		listenerID := layers[0][0]
		row, _ := facts.listener(listenerID)
		if strings.TrimSpace(service.ServiceAgentID) != "" && strings.TrimSpace(row.AgentID) != serviceAgent {
			return nil, &servicespec.ValidationError{Fields: []servicespec.FieldError{{Field: "routing.relay_layers", Message: fmt.Sprintf("relay listener %d is not on the service-side node %s; use path_mode=custom for other listeners", listenerID, serviceAgent)}}}
		}
		action := ServiceListenerExplicit
		if row.ManagedByServiceID != nil && *row.ManagedByServiceID == service.ID {
			action = ServiceListenerReuseDedicated
		} else if row.ManagedByServiceID != nil {
			// Permission to reference the listener does not imply access
			// to the service whose ID appears in its generated name.
			if alias := relayListenerFromRow(row).NameWithoutOwner(); alias != row.Name {
				owner, found := facts.service(*row.ManagedByServiceID)
				kind, key := serviceEntryResourceKey(owner)
				if !found || authorizeReferencedResource(ctx, s.store, kind, key) != nil {
					row.Name = alias
				}
			}
		}
		return &ServiceListenerPlan{Action: action, ListenerID: listenerID, AgentID: row.AgentID, Name: row.Name, ListenPort: row.ListenPort, PublicHost: row.PublicHost, Shared: action == ServiceListenerExplicit}, nil
	}
	if s.relays == nil {
		return nil, fmt.Errorf("%w: relay listener service is unavailable", ErrInvalidArgument)
	}
	security, err := s.relays.AccessRelaySecurity(ctx)
	if err != nil {
		return nil, err
	}
	if !security.Ready {
		reason := strings.TrimSpace(security.Reason)
		if reason == "" {
			reason = "internal PKI is not ready for the current relay security mode"
		}
		return nil, &servicespec.ValidationError{Fields: []servicespec.FieldError{{Field: "routing.path_mode", Message: "relay is not available: " + reason}}}
	}
	transport := security.Transport
	if transport == "" {
		transport = "tls_tcp"
	}
	listeners, err := s.relays.List(ctx, serviceAgent)
	if err != nil {
		return nil, err
	}
	owners := map[int]int{}
	for _, row := range facts.listenerRows {
		if row.ManagedByServiceID != nil {
			owners[row.ID] = *row.ManagedByServiceID
		}
	}
	port := service.Routing.RelayListenPort
	host := strings.TrimSpace(service.Routing.RelayPublicHost)
	matches := func(listener RelayListener) bool {
		if !listener.Enabled || strings.TrimSpace(listener.AgentID) != serviceAgent {
			return false
		}
		if listener.TransportMode != transport || listener.TLSMode != security.Mode || !serviceDialableHost(listener.PublicHost) {
			return false
		}
		if port > 0 && listener.ListenPort != port && listener.PublicPort != port {
			return false
		}
		return host == "" || strings.EqualFold(listener.PublicHost, host)
	}
	dedicated := map[int]struct{}{}
	if previous != nil && previous.Routing.ManagedListenerID > 0 {
		dedicated[previous.Routing.ManagedListenerID] = struct{}{}
	}
	for listenerID, owner := range owners {
		if owner == service.ID {
			dedicated[listenerID] = struct{}{}
		}
	}
	for _, listener := range listeners {
		if _, own := dedicated[listener.ID]; own && matches(listener) {
			return serviceListenerPlanFrom(ServiceListenerReuseDedicated, listener, false), nil
		}
	}
	for _, listener := range listeners {
		if _, own := dedicated[listener.ID]; own {
			continue
		}
		if owner, managed := owners[listener.ID]; managed && owner != service.ID {
			continue
		}
		if matches(listener) {
			if authorizeReferencedResource(ctx, s.store, "relay_listener", fmt.Sprintf("%s:%d", strings.TrimSpace(listener.AgentID), listener.ID)) != nil {
				// Shared listeners the caller may not use are never reused.
				continue
			}
			return serviceListenerPlanFrom(ServiceListenerReuseShared, listener, true), nil
		}
	}

	fields := &serviceFieldErrors{}
	if port <= 0 {
		fields.add("routing.relay_listen_port", "a port is required to create the relay listener on node %s; existing shared listeners are not modified", serviceAgent)
	}
	if host == "" {
		if agent, ok := facts.agent(serviceAgent); ok {
			for _, candidate := range []string{agent.LastSeenIPv4, agent.LastSeenIP} {
				if serviceDialableHost(candidate) && !serviceAddressConstrained(serviceAddressClass(candidate)) {
					host = strings.TrimSpace(candidate)
					break
				}
			}
		}
	}
	if !serviceDialableHost(host) {
		fields.add("routing.relay_public_host", "a public host the entry node can dial is required for the relay listener on node %s", serviceAgent)
	}
	if port > 0 {
		for _, listener := range listeners {
			if listener.ListenPort == port {
				fields.add("routing.relay_listen_port", "port %d is already used by relay listener #%d on node %s", port, listener.ID, serviceAgent)
				break
			}
		}
		if owner := servicePortClaimedOnAgent(facts.servicesExcept(service.ID), serviceAgent, port); owner > 0 {
			fields.add("routing.relay_listen_port", "port %d is already used by service #%d on node %s", port, owner, serviceAgent)
		}
	}
	if err := fields.err(); err != nil {
		return nil, err
	}
	return &ServiceListenerPlan{
		Action: ServiceListenerCreate, AgentID: serviceAgent, Name: serviceListenerName(service.ID),
		ListenPort: port, PublicHost: host, TLSMode: security.Mode, TransportMode: transport,
	}, nil
}

func serviceListenerPlanFrom(action string, listener RelayListener, shared bool) *ServiceListenerPlan {
	return &ServiceListenerPlan{
		Action: action, ListenerID: listener.ID, AgentID: listener.AgentID, Name: listener.Name,
		ListenPort: listener.ListenPort, PublicHost: listener.PublicHost, TLSMode: listener.TLSMode,
		TransportMode: listener.TransportMode, Shared: shared,
	}
}

// servicePortClaimedOnAgent returns the service whose enabled TCP entry on
// agentID listens on port.
func servicePortClaimedOnAgent(services []storage.Service, agentID string, port int) int {
	for _, service := range services {
		rows, err := storage.CompileServiceRows(service)
		if err != nil {
			continue
		}
		rows = rows.ForAgent(agentID)
		for _, row := range rows.L4Rules {
			if !row.Enabled || !strings.EqualFold(row.Protocol, "tcp") {
				continue
			}
			end := row.ListenPortEnd
			if end < row.ListenPort {
				end = row.ListenPort
			}
			if port >= row.ListenPort && port <= end {
				return service.ID
			}
		}
		for _, row := range rows.HTTPRules {
			if !row.Enabled {
				continue
			}
			parsed, err := url.Parse(row.FrontendURL)
			if err != nil || parsed == nil {
				continue
			}
			frontendPort := parsed.Port()
			if frontendPort == "" {
				frontendPort = "80"
				if strings.EqualFold(parsed.Scheme, "https") {
					frontendPort = "443"
				}
			}
			if frontendPort == strconv.Itoa(port) {
				return service.ID
			}
		}
	}
	return 0
}

// ensurePlannedListener creates the planned service-managed listener through
// the relay listener service and points the service at it.
func (s *ServiceService) ensurePlannedListener(ctx context.Context, plan *servicePlan, service *storage.Service) (*RelayListener, error) {
	if !plan.listener.needsCreate() {
		return nil, nil
	}
	listenerPlan := plan.listener
	name := listenerPlan.Name
	port := listenerPlan.ListenPort
	host := listenerPlan.PublicHost
	enabled := true
	mode := listenerPlan.TLSMode
	transport := listenerPlan.TransportMode
	created, err := s.relays.Create(withoutMutationIdempotency(ctx), listenerPlan.AgentID, RelayListenerInput{
		Name: &name, ListenPort: &port, PublicPort: &port, PublicHost: &host,
		Enabled: &enabled, TLSMode: &mode, TransportMode: &transport,
	})
	if err != nil {
		return nil, err
	}
	listenerPlan.ListenerID = created.ID
	service.Routing.RelayLayers = [][]int{{created.ID}}
	service.Routing.ManagedListenerID = created.ID
	return &created, nil
}

type serviceCertificatePlannerWithRows interface {
	PlanCertificateWithRows(context.Context, string, string, []storage.ManagedCertificateRow) (ServiceCertificatePlan, error)
}

// planCertificate prepares https: reuse a matching certificate or plan its
// issuance. Failure is a field error; the entry is never downgraded.
func (s *ServiceService) planCertificate(ctx context.Context, facts *serviceFacts, service *storage.Service, plan *servicePlan) error {
	if service.Kind != storage.ServiceKindWeb {
		return nil
	}
	parsed, err := url.Parse(service.Entry.FrontendURL)
	if err != nil || parsed == nil || !strings.EqualFold(parsed.Scheme, "https") {
		return nil
	}
	if s.certPlans == nil {
		plan.certificate = &ServiceCertificatePlan{Action: ServiceCertificateIssue, Domain: parsed.Hostname(), State: "pending"}
		return nil
	}
	var certificate ServiceCertificatePlan
	if withRows, ok := s.certPlans.(serviceCertificatePlannerWithRows); ok && facts != nil && facts.certsLoaded {
		certificate, err = withRows.PlanCertificateWithRows(ctx, service.EntryAgentID, service.Entry.FrontendURL, facts.certificates)
	} else {
		certificate, err = s.certPlans.PlanCertificate(ctx, service.EntryAgentID, service.Entry.FrontendURL)
	}
	if err != nil {
		return &servicespec.ValidationError{Fields: []servicespec.FieldError{{
			Field:   "entry.frontend_url",
			Message: "HTTPS certificate cannot be prepared (the service stays https and is not downgraded): " + err.Error(),
		}}}
	}
	plan.certificate = &certificate
	return nil
}

// ruleCertificatePlanner plans certificates with the managed certificate
// rules https rules used (match priority, issuer selection by capability
// and DNS readiness).
type ruleCertificatePlanner struct {
	cfg                   config.Config
	store                 ruleStore
	dnsTokenProviderReady func() bool
	dnsCredential         func(context.Context, string) (DNSCredential, error)
}

func (p ruleCertificatePlanner) PlanCertificate(ctx context.Context, agentID, frontendURL string) (ServiceCertificatePlan, error) {
	scheme, _, ok := parseRuleFrontendTarget(frontendURL)
	if !ok || scheme != "https" {
		return ServiceCertificatePlan{}, fmt.Errorf("frontend_url is not https")
	}
	rows, err := p.store.ListManagedCertificates(ctx)
	if err != nil {
		return ServiceCertificatePlan{}, err
	}
	return p.PlanCertificateWithRows(ctx, agentID, frontendURL, rows)
}

func (p ruleCertificatePlanner) PlanCertificateWithRows(ctx context.Context, agentID, frontendURL string, rows []storage.ManagedCertificateRow) (ServiceCertificatePlan, error) {
	scheme, host, ok := parseRuleFrontendTarget(frontendURL)
	if !ok || scheme != "https" {
		return ServiceCertificatePlan{}, fmt.Errorf("frontend_url is not https")
	}
	scope := "domain"
	if isIPAddress(host) {
		scope = "ip"
	}
	if cert, _, found := findBestManagedCertificateForHost(rows, agentID, host, scope); found {
		return ServiceCertificatePlan{Action: ServiceCertificateReuse, Domain: host, CertificateID: cert.ID, IssuerMode: cert.IssuerMode, State: cert.Status}, nil
	}
	helper := &ruleService{cfg: p.cfg, store: p.store, dnsTokenProviderReady: p.dnsTokenProviderReady, dnsCredential: p.dnsCredential}
	mode, err := helper.chooseAutoManagedCertificateIssuerMode(ctx, agentID, host, scope)
	if err != nil {
		return ServiceCertificatePlan{}, err
	}
	return ServiceCertificatePlan{Action: ServiceCertificateIssue, Domain: host, IssuerMode: mode, State: "pending"}, nil
}

// serviceFieldErrors collects field errors in planning.
type serviceFieldErrors struct {
	fields []servicespec.FieldError
}

func (e *serviceFieldErrors) add(field, format string, args ...any) {
	e.fields = append(e.fields, servicespec.FieldError{Field: field, Message: fmt.Sprintf(format, args...)})
}

func (e *serviceFieldErrors) err() error {
	if len(e.fields) == 0 {
		return nil
	}
	return &servicespec.ValidationError{Fields: e.fields}
}

func cloneServiceLayers(layers [][]int) [][]int {
	if layers == nil {
		return nil
	}
	cloned := make([][]int, 0, len(layers))
	for _, layer := range layers {
		cloned = append(cloned, append([]int(nil), layer...))
	}
	return cloned
}

func serviceInt(value any) int {
	switch typed := value.(type) {
	case int:
		return typed
	case int32:
		return int(typed)
	case int64:
		return int(typed)
	case float64:
		return int(typed)
	case json.Number:
		parsed, _ := typed.Int64()
		return int(parsed)
	case string:
		parsed, _ := strconv.Atoi(strings.TrimSpace(typed))
		return parsed
	default:
		return 0
	}
}
