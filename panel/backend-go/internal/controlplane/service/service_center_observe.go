package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Node roles in ServiceNodeState.
const (
	ServiceNodeRoleEntry         = "entry"
	ServiceNodeRolePreviousEntry = "previous_entry"
	ServiceNodeRoleRelay         = "relay"
	ServiceNodeRoleRetiring      = "retiring"
	ServiceNodeRoleDeleting      = "deleting"
)

// Node application states.
const (
	ServiceNodeApplied = "applied"
	ServiceNodePending = "pending"
	ServiceNodeFailed  = "failed"
	ServiceNodeBlocked = "blocked"
	ServiceNodeOffline = "offline"
	ServiceNodeMissing = "missing"
)

// Check kinds and states in ServiceCheck.
const (
	ServiceCheckApply               = "apply"
	ServiceCheckCertificate         = "certificate"
	ServiceCheckCertificateIssuance = "certificate_issuance"
	ServiceCheckProbe               = "probe"
	ServiceCheckPath                = "path"
	ServiceCheckCutover             = "cutover"
	ServiceCheckClient              = "client_check"

	ServiceCheckOK       = "ok"
	ServiceCheckPending  = "pending"
	ServiceCheckFailed   = "failed"
	ServiceCheckBlocked  = "blocked"
	ServiceCheckUntested = "untested"
)

const (
	// serviceHighLatencyThresholdMs marks observed RTT above which weak-network
	// guidance is surfaced to operators.
	serviceHighLatencyThresholdMs int64 = 150
)

// ServiceView is a service with its observed state: overall status, per-node
// application, checks (each with location and time) and the cutover,
// deletion and client check progress.
type ServiceView struct {
	storage.Service
	// Previous relay agents still serve the old entry during a cutover,
	// but their revisions do not gate readiness of the new path.
	previousRelayAgents []string
	Health              *ServiceHealth                   `json:"health,omitempty"`
	Version             string                           `json:"version,omitempty"`
	Issues              []ServiceIssue                   `json:"issues"`
	Status              string                           `json:"status"`
	StatusReason        string                           `json:"status_reason,omitempty"`
	EntryAgentPlatform  string                           `json:"entry_agent_platform,omitempty"`
	ObservedRTTMs       *int64                           `json:"observed_rtt_ms,omitempty"`
	PerformanceHint     *ServicePerformanceHint          `json:"performance_hint,omitempty"`
	ListenError         *ServiceListenError              `json:"listen_error,omitempty"`
	Remediations        []ServiceRemediation             `json:"remediations,omitempty"`
	Path                ServicePathView                  `json:"path"`
	Nodes               []ServiceNodeState               `json:"nodes"`
	Checks              []ServiceCheck                   `json:"checks"`
	Certificate         *storage.ServiceCertificateState `json:"certificate,omitempty"`
	Cutover             *ServiceCutoverView              `json:"cutover,omitempty"`
	Deletion            *storage.ServiceDeletion         `json:"deletion,omitempty"`
	ClientCheck         *ServiceClientCheckView          `json:"client_check,omitempty"`
}

type ServicePathView struct {
	Requested         string                  `json:"requested"`
	Mode              string                  `json:"mode"`
	TransportMode     string                  `json:"transport_mode,omitempty"`
	RelayAcceleration bool                    `json:"relay_acceleration,omitempty"`
	ObservedRTTMs     *int64                  `json:"observed_rtt_ms,omitempty"`
	PerformanceHint   *ServicePerformanceHint `json:"performance_hint,omitempty"`
	Summary           string                  `json:"summary"`
	Determined        bool                    `json:"determined"`
	Reason            string                  `json:"reason,omitempty"`
}

type ServicePerformanceHint struct {
	Code            string `json:"code"`
	Severity        string `json:"severity"`
	ObservedRTTMs   int64  `json:"observed_rtt_ms,omitempty"`
	RecommendedMode string `json:"recommended_mode,omitempty"`
	ListenerID      int    `json:"listener_id,omitempty"`
	ListenerAgentID string `json:"listener_agent_id,omitempty"`
	Message         string `json:"message"`
}

type ServiceListenError struct {
	Code       string `json:"code"`
	Platform   string `json:"platform,omitempty"`
	Port       int    `json:"port,omitempty"`
	AgentID    string `json:"agent_id,omitempty"`
	RawMessage string `json:"raw_message,omitempty"`
	Summary    string `json:"summary"`
	Command    string `json:"command,omitempty"`
}

type ServiceRemediation struct {
	ID          string         `json:"id"`
	Action      string         `json:"action"`
	Priority    string         `json:"priority"`
	Title       string         `json:"title"`
	Description string         `json:"description,omitempty"`
	Command     string         `json:"command,omitempty"`
	TargetField string         `json:"target_field,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
}

// ServiceNodeState is the application state of the service on one node.
type ServiceNodeState struct {
	AgentID          string   `json:"agent_id"`
	Name             string   `json:"name,omitempty"`
	Platform         string   `json:"platform,omitempty"`
	Roles            []string `json:"roles"`
	RequiredRevision int      `json:"required_revision"`
	// CurrentRevision is the last reported running configuration. The legacy
	// AppliedRevision also records failed attempts and may be newer.
	CurrentRevision int                 `json:"current_revision,omitempty"`
	AppliedRevision int                 `json:"applied_revision"`
	State           string              `json:"state"`
	Online          bool                `json:"online"`
	Blocked         string              `json:"blocked,omitempty"`
	Message         string              `json:"message,omitempty"`
	ListenError     *ServiceListenError `json:"listen_error,omitempty"`
}

// ServiceCheck is one observed fact. Stale marks historical evidence,
// including expired checks and observations from a different configuration.
type ServiceCheck struct {
	Kind              string `json:"kind"`
	CertificateID     int    `json:"certificate_id,omitempty"`
	AgentID           string `json:"agent_id,omitempty"`
	Target            string `json:"target,omitempty"`
	Status            string `json:"status"`
	Message           string `json:"message,omitempty"`
	CheckedAt         string `json:"checked_at,omitempty"`
	Stale             bool   `json:"stale,omitempty"`
	Mode              string `json:"mode,omitempty"`
	HTTPStatusCode    int    `json:"http_status_code,omitempty"`
	PublishedRevision int    `json:"published_revision,omitempty"`
	ReasonCode        string `json:"reason_code,omitempty"`
}

type ServiceCutoverView struct {
	Mode               string `json:"mode"`
	Phase              string `json:"phase"`
	FromAgentID        string `json:"from_agent_id,omitempty"`
	ToAgentID          string `json:"to_agent_id"`
	NewEntryReady      bool   `json:"new_entry_ready"`
	OldEntryServing    bool   `json:"old_entry_serving"`
	AwaitingCompletion bool   `json:"awaiting_completion"`
	LastError          string `json:"last_error,omitempty"`
	StartedAt          string `json:"started_at,omitempty"`
}

type ServiceClientCheckView struct {
	Confirmed   bool   `json:"confirmed"`
	ConfirmedAt string `json:"confirmed_at,omitempty"`
	Note        string `json:"note,omitempty"`
	// Stale is set when a configuration change invalidated an earlier
	// confirmation.
	Stale bool `json:"stale"`
}

// refresh advances the orchestration state machine of one service from the
// observed node state: deletion completion, automatic retirement of the old
// entry (replace), retirement completion. It reports gone when the row was
// removed.
func (s *ServiceService) refresh(ctx context.Context, service storage.Service, facts *serviceFacts) (storage.Service, bool, error) {
	// These advances are control-plane decisions, not the reader's writes.
	ctx = serviceSystemContext(ctx)
	if serviceIsDeleting(service) {
		if !serviceRevisionsApplied(facts, service.State.Deletion.RequiredRevision) {
			return service, false, nil
		}
		if err := s.store.DeleteService(ctx, service.ID); err != nil {
			return service, false, err
		}
		s.invalidate()
		facts.remove(service.ID)
		return service, true, nil
	}
	cutover := service.State.Cutover
	if cutover == nil {
		return service, false, nil
	}
	if cutover.Previous == nil {
		if !serviceRevisionsApplied(facts, cutover.RequiredRevision) {
			return service, false, nil
		}
		next := cloneService(service)
		next.State.Cutover = nil
		next.UpdatedAt = s.timestamp()
		saved, _, gone, err := s.saveObservedState(ctx, facts, next, service)
		if err != nil {
			return service, false, err
		}
		return saved, gone, nil
	}
	ready, failure := s.newEntryReady(service, facts)
	if failure != "" {
		if cutover.LastError != failure {
			next := cloneService(service)
			next.State.Cutover.LastError = failure
			saved, _, gone, err := s.saveObservedState(ctx, facts, next, service)
			if err != nil {
				return service, false, err
			}
			return saved, gone, nil
		}
		return service, false, nil
	}
	if cutover.LastError != "" {
		// The new entry recovered (no node reports a failure any more): the
		// earlier failure no longer describes the cutover.
		next := cloneService(service)
		next.State.Cutover.LastError = ""
		saved, written, gone, err := s.saveObservedState(ctx, facts, next, service)
		if err != nil {
			return service, false, err
		}
		if !written {
			// Another write changed the row: advance from it next time.
			return saved, gone, nil
		}
		service = saved
		cutover = saved.State.Cutover
	}
	if !ready || cutover.Mode != storage.ServiceCutoverReplace {
		return service, false, nil
	}
	retired, _, err := s.retirePrevious(ctx, facts, service, "service.cutover.retire")
	if err != nil {
		// The old entry keeps serving; the failure stays visible and the next
		// observation or a retry tries again.
		next := cloneService(service)
		next.State.Cutover.LastError = "old entry retirement failed: " + err.Error()
		saved, _, gone, saveErr := s.saveObservedState(ctx, facts, next, service)
		if saveErr != nil {
			return service, false, saveErr
		}
		return saved, gone, nil
	}
	return retired, false, nil
}

// saveObservedState writes a state-only change the control plane made while
// observing (lock held), guarded against writers that do not take the
// service lock (policy rewrites, the rule-shaped writer, agent deletion). On
// a concurrent change nothing is written: it returns the stored row, or gone
// when the row was deleted, and the next observation advances from it. A
// row a cascade deleted is never written back.
func (s *ServiceService) saveObservedState(ctx context.Context, facts *serviceFacts, next, expected storage.Service) (storage.Service, bool, bool, error) {
	err := s.saveServiceIfCurrent(ctx, next, expected)
	if err == nil {
		s.invalidate()
		facts.replace(next)
		return next, true, false, nil
	}
	if !errors.Is(err, ErrConflict) {
		return expected, false, false, err
	}
	fresh, found, getErr := s.store.GetService(ctx, expected.ID)
	if getErr != nil {
		return expected, false, false, getErr
	}
	if !found {
		facts.remove(expected.ID)
		return expected, false, true, nil
	}
	facts.replace(fresh)
	return fresh, false, false, nil
}

// A cutover is visible to service operators who may not have access to its
// certificate. Keep issuer details on the separately authorized certificate.
const entryCertificateFailure = "certificate for the new entry failed"

// PublicCutoverMessage also handles persisted state and mutation receipts
// written when the issuer's diagnostic was appended to the service error.
func PublicCutoverMessage(message string) string {
	const incomplete = "cutover incomplete: "
	switch {
	case strings.HasPrefix(message, entryCertificateFailure+":"):
		return entryCertificateFailure
	case strings.HasPrefix(message, incomplete+entryCertificateFailure+":"):
		return incomplete + entryCertificateFailure
	default:
		return message
	}
}

// newEntryReady reports whether the current (new) entry is live: entry and
// relay nodes applied it and an https certificate is ready. failure explains
// a node that failed to apply it.
func (s *ServiceService) newEntryReady(service storage.Service, facts *serviceFacts) (bool, string) {
	required := map[string]int{service.EntryAgentID: service.Revision}
	for _, listenerID := range storage.ServiceRelayLayers(service) {
		for _, id := range listenerID {
			if row, ok := facts.listener(id); ok {
				if row.Revision > required[row.AgentID] {
					required[row.AgentID] = row.Revision
				}
			}
		}
	}
	ready := true
	agentIDs := make([]string, 0, len(required))
	for agentID := range required {
		agentIDs = append(agentIDs, agentID)
	}
	sort.Strings(agentIDs)
	for _, agentID := range agentIDs {
		node := serviceNode(facts, agentID, required[agentID])
		switch node.State {
		case ServiceNodeApplied:
		case ServiceNodeFailed, ServiceNodeMissing:
			return false, fmt.Sprintf("new entry did not take effect on node %s: %s", agentID, node.Message)
		default:
			ready = false
		}
	}
	if !ready {
		return false, ""
	}
	if cert := s.serviceCertificateState(service, facts); cert != nil && cert.State != "ready" {
		if cert.State == "error" {
			return false, entryCertificateFailure
		}
		return false, ""
	}
	return true, ""
}

func serviceRevisionsApplied(facts *serviceFacts, required map[string]int) bool {
	for agentID, revision := range required {
		if serviceNode(facts, agentID, revision).State != ServiceNodeApplied {
			return false
		}
	}
	return true
}

// serviceNode evaluates one node against the revision it must apply.
func serviceNode(facts *serviceFacts, agentID string, required int) ServiceNodeState {
	node := ServiceNodeState{AgentID: agentID, RequiredRevision: required, Roles: []string{}}
	agent, ok := facts.agent(agentID)
	if !ok {
		node.State = ServiceNodeMissing
		node.Message = "node does not exist"
		return node
	}
	node.Name = agent.Name
	node.Platform = strings.TrimSpace(agent.Platform)
	node.CurrentRevision = max(0, agent.CurrentRevision)
	node.AppliedRevision = agent.LastApplyRevision
	node.Online = !serviceAgentOffline(agent)
	node.Blocked = serviceAgentBlockReason(agent)
	status := strings.ToLower(strings.TrimSpace(agent.LastApplyStatus))
	switch {
	case required <= 0 || serviceRevisionApplied(agent, required):
		node.State = ServiceNodeApplied
	case agent.LastApplyRevision >= required && (status == "failed" || status == "error"):
		node.State = ServiceNodeFailed
		node.Message = strings.TrimSpace(agent.LastApplyMessage)
		if node.Message == "" {
			node.Message = "apply failed"
		}
	case node.Blocked != "":
		node.State = ServiceNodeBlocked
		node.Message = "node needs an agent upgrade before it can receive service configuration"
	case !node.Online:
		node.State = ServiceNodeOffline
		node.Message = "node is offline; the change is delivered when it reconnects"
	default:
		node.State = ServiceNodePending
	}
	return node
}

func serviceRevisionApplied(agent AgentSummary, revision int) bool {
	if revision <= 0 {
		return true
	}
	// A newer push can fail while this service continues running on the
	// previous revision. A failure of the required revision itself still
	// needs the report-only check below.
	if agent.CurrentRevision >= revision && agent.LastApplyRevision > revision {
		return true
	}
	status := strings.ToLower(strings.TrimSpace(agent.LastApplyStatus))
	if status != "success" && status != "applied" &&
		!agentReportOnlyFailure(agent.LastApplyMessage, agent.CurrentRevision, agent.LastApplyRevision) {
		return false
	}
	return agent.LastApplyRevision > 0 && revision <= agent.LastApplyRevision
}

func serviceAgentOffline(agent AgentSummary) bool {
	if agent.IsLocal {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(agent.Status), "offline")
}

// serviceAgentBlockReason is "needs_upgrade" for a remote agent that cannot
// decode service snapshots (ADR-5); the local agent ships with the panel.
func serviceAgentBlockReason(agent AgentSummary) string {
	if agent.IsLocal {
		return ""
	}
	for _, capability := range agent.Capabilities {
		if strings.EqualFold(strings.TrimSpace(capability), serviceSnapshotV2Capability) {
			return ""
		}
	}
	return "needs_upgrade"
}

// serviceRequiredNodes lists the nodes and revisions the service needs.
func serviceRequiredNodes(service storage.Service, facts *serviceFacts) []ServiceNodeState {
	type requirement struct {
		revision int
		roles    []string
	}
	required := map[string]*requirement{}
	add := func(agentID string, revision int, role string) {
		agentID = strings.TrimSpace(agentID)
		if agentID == "" {
			return
		}
		entry := required[agentID]
		if entry == nil {
			entry = &requirement{}
			required[agentID] = entry
		}
		if revision > entry.revision {
			entry.revision = revision
		}
		if !containsString(entry.roles, role) {
			entry.roles = append(entry.roles, role)
		}
	}
	if serviceIsDeleting(service) {
		for agentID, revision := range service.State.Deletion.RequiredRevision {
			add(agentID, revision, ServiceNodeRoleDeleting)
		}
	} else {
		add(service.EntryAgentID, service.Revision, ServiceNodeRoleEntry)
		for _, layer := range storage.ServiceRelayLayers(service) {
			for _, id := range layer {
				if row, ok := facts.listener(id); ok {
					add(row.AgentID, row.Revision, ServiceNodeRoleRelay)
				}
			}
		}
		if cutover := service.State.Cutover; cutover != nil {
			if cutover.Previous != nil {
				add(cutover.Previous.Config.EntryAgentID, cutover.Previous.Revision, ServiceNodeRolePreviousEntry)
			} else {
				for agentID, revision := range cutover.RequiredRevision {
					add(agentID, revision, ServiceNodeRoleRetiring)
				}
			}
		}
	}
	agentIDs := make([]string, 0, len(required))
	for agentID := range required {
		agentIDs = append(agentIDs, agentID)
	}
	sort.Strings(agentIDs)
	nodes := make([]ServiceNodeState, 0, len(agentIDs))
	entryPort := servicePrimaryListenPort(service)
	for _, agentID := range agentIDs {
		node := serviceNode(facts, agentID, required[agentID].revision)
		node.Roles = required[agentID].roles
		if node.State == ServiceNodeFailed && node.Message != "" {
			port := 0
			if containsString(node.Roles, ServiceNodeRoleEntry) {
				port = entryPort
			}
			node.ListenError = ClassifyServiceListenError(node.AgentID, node.Platform, node.Message, port)
		}
		nodes = append(nodes, node)
	}
	return nodes
}

// The node reports the currently installed leaf. A separate failure to
// renew that leaf at the control plane does not imply an HTTPS outage.
type serviceCertificateObservation struct {
	storage.ServiceCertificateState
	failed *ManagedCertificate
}

// Master issuance belongs to the policy, even when the agent still reports
// a working leaf. Local challenges belong to this particular entry agent.
func failedCertificateIssuance(cert ManagedCertificate, agentID string) *ManagedCertificate {
	if cert.IssuerMode == "local_http01" {
		cert = overlayManagedCertificateForAgent(cert, agentID)
	}
	if !strings.EqualFold(strings.TrimSpace(cert.Status), "error") {
		return nil
	}
	cert.LastError = defaultString(cert.LastError, "certificate issuance failed")
	return &cert
}

func (s *ServiceService) serviceCertificateState(service storage.Service, facts *serviceFacts) *serviceCertificateObservation {
	if service.Kind != storage.ServiceKindWeb || !facts.certsLoaded {
		return nil
	}
	host, ok := serviceHTTPSHost(service.Entry.FrontendURL)
	if !ok {
		return nil
	}
	index := facts.certificateHosts()
	choice := index.selectEntry(service, host, facts.agents[service.EntryAgentID].CurrentRevision)
	state := &serviceCertificateObservation{}
	if choice.planned >= 0 {
		state.failed = failedCertificateIssuance(index.certs[choice.planned], service.EntryAgentID)
	}
	if choice.selected < 0 {
		state.State, state.Domain = "pending", host
		if failed := state.failed; failed != nil && !choice.ambiguous {
			state.State, state.Domain, state.CertificateID, state.LastError = "error", failed.Domain, failed.ID, failed.LastError
		}
		return state
	}
	cert := index.certs[choice.selected]
	if state.failed == nil && choice.planned != choice.selected {
		state.failed = failedCertificateIssuance(cert, service.EntryAgentID)
	}
	cert = overlayManagedCertificateForAgent(cert, service.EntryAgentID)
	state.ServiceCertificateState = storage.ServiceCertificateState{CertificateID: cert.ID, Domain: cert.Domain, NotAfter: cert.NotAfter, CheckedAt: cert.LastIssueAt}
	if report, ok := cert.AgentReports[service.EntryAgentID]; ok {
		state.CheckedAt = coalesceString(report.UpdatedAt, state.CheckedAt)
	}
	switch strings.ToLower(strings.TrimSpace(cert.Status)) {
	case "active":
		state.State = "ready"
		if expires, ok := parseCertificateTime(cert.NotAfter); ok && !expires.After(s.observationTime(facts)) {
			state.State = "error"
			state.LastError = "certificate expired at " + cert.NotAfter
		}
	case "error":
		state.State = "error"
		state.LastError = cert.LastError
		if state.failed != nil && state.failed.ID == cert.ID {
			state.LastError = coalesceString(state.LastError, state.failed.LastError)
		}
	case "issuing":
		state.State = "issuing"
	default:
		state.State = "pending"
	}
	if state.State == "error" && state.failed == nil {
		cert.LastError = state.LastError
		state.failed = &cert
	}
	return state
}

// serviceObservedPath explains the stored path decision, including whether
// the automatic choice had enough evidence.
func serviceObservedPath(service storage.Service, facts *serviceFacts) ServicePathView {
	mode := serviceResolvedPathMode(service)
	view := ServicePathView{Requested: service.Routing.PathMode, Mode: mode, Summary: service.State.PathSummary, Determined: true}
	if view.Summary == "" {
		view.Summary = (&ServiceService{}).pathSummary(facts, service, mode)
	}
	transportMode, relayAcceleration, primaryListener := servicePathTransportMeta(service, facts, mode)
	view.TransportMode = transportMode
	view.RelayAcceleration = relayAcceleration
	observedRTT := serviceObservedRTTMs(service)
	view.ObservedRTTMs = observedRTT
	view.PerformanceHint = servicePerformanceHintFor(mode, transportMode, relayAcceleration, observedRTT, primaryListener)
	if service.Routing.PathMode != storage.ServicePathAuto {
		return view
	}
	serviceAgent := strings.TrimSpace(service.ServiceAgentID)
	if serviceAgent == "" || serviceAgent == service.EntryAgentID {
		return view
	}
	target := serviceProbeTargetFor(service)
	if target.proxy || target.constrained || target.plugin {
		return view
	}
	if target.udp {
		view.Determined = false
		view.Reason = "UDP reachability cannot be probed automatically; direct is used by default"
		return view
	}
	entryProbe := latestServiceProbe(service.State.Probes, service.EntryAgentID)
	if mode == storage.ServicePathDirect && entryProbe != nil && serviceProbeReachable(entryProbe.Status) {
		return view
	}
	if mode == storage.ServicePathRelay {
		if probe := latestServiceProbe(service.State.Probes, serviceAgent); probe != nil && serviceProbeReachable(probe.Status) {
			return view
		}
	}
	view.Determined = false
	view.Reason = "probe evidence is insufficient; retry to probe again or choose the path manually"
	return view
}

func servicePathTransportMeta(service storage.Service, facts *serviceFacts, mode string) (string, bool, *storage.RelayListenerRow) {
	if mode == storage.ServicePathDirect {
		return "direct", false, nil
	}
	seenModes := map[string]struct{}{}
	accelerated := false
	var primary *storage.RelayListenerRow
	if facts != nil {
		for _, layer := range storage.ServiceRelayLayers(service) {
			for _, id := range layer {
				row, ok := facts.listener(id)
				if !ok {
					continue
				}
				if primary == nil {
					copied := row
					primary = &copied
				}
				tm := strings.ToLower(strings.TrimSpace(row.TransportMode))
				if tm == "" {
					tm = "tls_tcp"
				}
				seenModes[tm] = struct{}{}
				if row.RelayAcceleration {
					accelerated = true
				}
			}
		}
	}
	switch len(seenModes) {
	case 0:
		return "tls_tcp", accelerated, primary
	case 1:
		for tm := range seenModes {
			return tm, accelerated, primary
		}
	}
	return "mixed", accelerated, primary
}

func serviceObservedRTTMs(service storage.Service) *int64 {
	for index := len(service.State.Probes) - 1; index >= 0; index-- {
		probe := service.State.Probes[index]
		if probe.LatencyMs <= 0 || !serviceProbeReachable(probe.Status) || probe.PublishedRevision != service.Revision {
			continue
		}
		return &probe.LatencyMs
	}
	return nil
}

func servicePerformanceHintFor(mode, transportMode string, relayAcceleration bool, observedRTT *int64, primaryListener *storage.RelayListenerRow) *ServicePerformanceHint {
	if observedRTT == nil || *observedRTT < serviceHighLatencyThresholdMs {
		return nil
	}
	rtt := *observedRTT
	hint := &ServicePerformanceHint{ObservedRTTMs: rtt}
	if primaryListener != nil {
		hint.ListenerID = primaryListener.ID
		hint.ListenerAgentID = strings.TrimSpace(primaryListener.AgentID)
	}
	if mode == storage.ServicePathRelay || mode == storage.ServicePathCustom {
		if transportMode == "tls_tcp" && !relayAcceleration {
			hint.Code = "relay_tcp_weak_network"
			hint.Severity = "warning"
			hint.RecommendedMode = "quic"
			hint.Message = fmt.Sprintf("High latency (%dms) observed over TLS-TCP relay; switching the relay listener to QUIC or enabling multi-channel relay acceleration can improve weak-network stability.", rtt)
			return hint
		}
		if !relayAcceleration {
			hint.Code = "high_latency_relay"
			hint.Severity = "info"
			hint.RecommendedMode = "relay_acceleration"
			hint.Message = fmt.Sprintf("High latency (%dms) observed on relay path; enabling multi-channel relay acceleration can improve throughput under packet loss.", rtt)
			return hint
		}
		hint.Code = "high_latency_relay"
		hint.Severity = "info"
		hint.Message = fmt.Sprintf("High latency (%dms) observed on relay path.", rtt)
		return hint
	}
	hint.Code = "high_latency_direct"
	hint.Severity = "info"
	hint.Message = fmt.Sprintf("High backend latency (%dms) observed on direct path.", rtt)
	return hint
}

func latestServiceProbe(probes []storage.ServiceProbe, agentID string) *storage.ServiceProbe {
	var found *storage.ServiceProbe
	for index := range probes {
		if probes[index].AgentID == agentID && probes[index].Purpose == serviceProbePurposeBackend && probes[index].CheckedAt != "" {
			found = &probes[index]
		}
	}
	return found
}

// present builds the observed view of a service.
func (s *ServiceService) present(service storage.Service, facts *serviceFacts) ServiceView {
	view := ServiceView{Service: redactService(service), Version: service.ConfigVersion, Checks: []ServiceCheck{}}
	if facts != nil {
		if entryAgent, ok := facts.agent(service.EntryAgentID); ok {
			view.EntryAgentPlatform = strings.TrimSpace(entryAgent.Platform)
		}
	}
	var probeChecks []ServiceCheck
	if len(service.State.Probes) > 0 {
		// Filter the local copy only. The underlying observations remain
		// available in view.State and the stored routing decision is unchanged.
		probeChecks, service.State.Probes = serviceProbeObservations(service, facts, s.observationTime(facts))
	}
	view.Path = serviceObservedPath(service, facts)
	view.ObservedRTTMs = view.Path.ObservedRTTMs
	view.PerformanceHint = view.Path.PerformanceHint
	view.Nodes = serviceRequiredNodes(service, facts)
	if service.Enabled && !serviceIsDeleting(service) && !serviceHealthSupported(service, facts) {
		for i := range view.Nodes {
			node := &view.Nodes[i]
			if node.AgentID == service.EntryAgentID && node.Online {
				node.State, node.Blocked, node.Message = ServiceNodeBlocked, storage.AgentConfigBlockedNeedsUpgrade, "upgrade the entry agent to use backend health checks"
			}
		}
	}
	for _, node := range view.Nodes {
		if node.ListenError != nil {
			if view.ListenError == nil || containsString(node.Roles, ServiceNodeRoleEntry) {
				copied := *node.ListenError
				view.ListenError = &copied
			}
		}
	}
	certificate := s.serviceCertificateState(service, facts)
	if certificate != nil {
		view.Certificate = &certificate.ServiceCertificateState
	}
	if serviceIsDeleting(service) {
		deletion := *service.State.Deletion
		view.Deletion = &deletion
	}
	for _, node := range view.Nodes {
		check := ServiceCheck{Kind: ServiceCheckApply, AgentID: node.AgentID, Target: fmt.Sprintf("revision %d", node.RequiredRevision), Message: node.Message}
		switch node.State {
		case ServiceNodeApplied:
			check.Status = ServiceCheckOK
		case ServiceNodeFailed, ServiceNodeMissing:
			check.Status = ServiceCheckFailed
		case ServiceNodeBlocked, ServiceNodeOffline:
			check.Status = ServiceCheckBlocked
		default:
			check.Status = ServiceCheckPending
		}
		view.Checks = append(view.Checks, check)
	}
	if cert := view.Certificate; cert != nil {
		check := ServiceCheck{Kind: ServiceCheckCertificate, CertificateID: cert.CertificateID, AgentID: service.EntryAgentID, Target: cert.Domain, CheckedAt: cert.CheckedAt, Message: cert.LastError}
		switch cert.State {
		case "ready":
			check.Status = ServiceCheckOK
			if cert.NotAfter != "" {
				check.Message = "valid until " + cert.NotAfter
			}
		case "error":
			check.Status = ServiceCheckFailed
		default:
			check.Status = ServiceCheckPending
			check.Message = "certificate is " + cert.State
		}
		view.Checks = append(view.Checks, check)
		if failed := certificate.failed; failed != nil && (failed.ID != cert.CertificateID || failed.LastError != cert.LastError) {
			view.Checks = append(view.Checks, ServiceCheck{
				Kind: ServiceCheckCertificateIssuance, CertificateID: failed.ID, AgentID: service.EntryAgentID, Target: failed.Domain,
				Status: ServiceCheckFailed, Message: failed.LastError,
			})
		}
	}
	if !view.Path.Determined {
		view.Checks = append(view.Checks, ServiceCheck{Kind: ServiceCheckPath, AgentID: service.EntryAgentID, Status: ServiceCheckUntested, Message: view.Path.Reason})
	}
	view.Checks = append(view.Checks, probeChecks...)
	if cutover := view.State.Cutover; cutover != nil {
		// The read snapshot can observe a recovered leaf before the next
		// reconciliation clears its old failure. Only update the view copy.
		if cutover.LastError == entryCertificateFailure && view.Certificate != nil && view.Certificate.State == "ready" {
			cutover.LastError = ""
		}
		cv := &ServiceCutoverView{Mode: cutover.Mode, Phase: cutover.Phase, ToAgentID: service.EntryAgentID, LastError: cutover.LastError, StartedAt: cutover.StartedAt}
		if cutover.Previous != nil {
			cv.FromAgentID = cutover.Previous.Config.EntryAgentID
			for _, layer := range storage.ServiceRelayLayers(cutover.Previous.Config) {
				for _, id := range layer {
					if row, ok := facts.listener(id); ok {
						view.previousRelayAgents = append(view.previousRelayAgents, row.AgentID)
					}
				}
			}
			cv.OldEntryServing = true
			cv.NewEntryReady, _ = s.newEntryReady(service, facts)
			cv.AwaitingCompletion = cutover.Mode == storage.ServiceCutoverParallel && cv.NewEntryReady
		} else {
			cv.Phase = storage.ServiceCutoverPhaseRetiring
			cv.NewEntryReady = true
			for agentID := range cutover.RequiredRevision {
				if agentID != service.EntryAgentID {
					cv.FromAgentID = agentID
				}
			}
		}
		status := ServiceCheckPending
		if cutover.LastError != "" {
			status = ServiceCheckFailed
		}
		view.Checks = append(view.Checks, ServiceCheck{Kind: ServiceCheckCutover, AgentID: service.EntryAgentID, Status: status, Message: cutover.LastError, CheckedAt: cutover.StartedAt})
		view.Cutover = cv
	}
	if check := service.State.ClientCheck; check != nil {
		cc := &ServiceClientCheckView{Confirmed: check.Confirmed, ConfirmedAt: check.ConfirmedAt, Note: check.Note, Stale: !check.Confirmed && check.ConfirmedAt != ""}
		view.ClientCheck = cc
		status := ServiceCheckPending
		if check.Confirmed {
			status = ServiceCheckOK
		}
		view.Checks = append(view.Checks, ServiceCheck{Kind: ServiceCheckClient, Status: status, CheckedAt: check.ConfirmedAt, Message: check.Note, Stale: cc.Stale})
	}
	view.Health = s.serviceHealth(service, facts)
	view.Status, view.StatusReason = s.serviceStatus(service, view, facts)
	view.Remediations = BuildServiceRemediations(view)
	view.Issues = BuildServiceIssues(view)
	return view
}

// serviceStatus derives the overall state; the reason names the step that
// is not done or failed.
func (s *ServiceService) serviceStatus(service storage.Service, view ServiceView, facts *serviceFacts) (string, string) {
	if serviceIsDeleting(service) {
		for _, node := range view.Nodes {
			if node.State != ServiceNodeApplied {
				return ServiceStatusDeleting, fmt.Sprintf("deletion is waiting for node %s (%s)", node.AgentID, node.State)
			}
		}
		return ServiceStatusDeleting, "deletion is being finalized"
	}
	if !service.Enabled {
		return ServiceStatusDisabled, ""
	}
	inCutover := service.State.Cutover != nil && service.State.Cutover.Previous != nil
	for _, node := range view.Nodes {
		if node.State != ServiceNodeFailed && node.State != ServiceNodeMissing {
			continue
		}
		if inCutover && containsString(node.Roles, ServiceNodeRoleEntry) {
			return ServiceStatusDegraded, fmt.Sprintf("cutover incomplete: the new entry failed on node %s (%s); the old entry keeps serving", node.AgentID, node.Message)
		}
		return ServiceStatusFailed, fmt.Sprintf("node %s failed to apply the configuration: %s", node.AgentID, node.Message)
	}
	for _, node := range view.Nodes {
		if node.State == ServiceNodeBlocked {
			return ServiceStatusBlocked, fmt.Sprintf("node %s needs an agent upgrade; the change is not delivered yet", node.AgentID)
		}
		if node.State == ServiceNodeOffline {
			return ServiceStatusBlocked, fmt.Sprintf("node %s is offline; the change is not delivered yet", node.AgentID)
		}
	}
	for _, node := range view.Nodes {
		if node.State == ServiceNodePending {
			return ServiceStatusPending, fmt.Sprintf("saved; waiting for node %s to apply revision %d", node.AgentID, node.RequiredRevision)
		}
	}
	if cert := view.Certificate; cert != nil {
		switch cert.State {
		case "ready":
		case "error":
			if inCutover {
				return ServiceStatusDegraded, entryCertificateFailure
			}
			return ServiceStatusDegraded, "certificate failed: " + cert.LastError
		default:
			return ServiceStatusPending, "certificate for " + cert.Domain + " is " + cert.State
		}
	}
	if service.State.LastError != "" {
		return ServiceStatusDegraded, service.State.LastError
	}
	if cutover := view.State.Cutover; cutover != nil {
		if cutover.LastError != "" {
			return ServiceStatusDegraded, "cutover incomplete: " + cutover.LastError
		}
		if cutover.Previous != nil && cutover.Mode == storage.ServiceCutoverReplace {
			return ServiceStatusPending, "switching to the new entry; the old entry keeps serving until then"
		}
	}
	if h := view.Health; h != nil {
		switch h.State {
		case "unavailable":
			return ServiceStatusFailed, "all monitored backends are unhealthy"
		case "degraded":
			return ServiceStatusDegraded, "one or more monitored backends are unhealthy"
		case "healthy":
			return ServiceStatusActive, ""
		}
	}
	if probe := failedServiceProbe(view); probe != nil {
		if probe.HTTPStatusCode >= 500 {
			return ServiceStatusDegraded, fmt.Sprintf("backend probe from node %s returned HTTP %d", probe.AgentID, probe.HTTPStatusCode)
		}
		return ServiceStatusDegraded, fmt.Sprintf("node %s cannot reach the backend %s", probe.AgentID, probe.Target)
	}
	return ServiceStatusActive, ""
}

// redactService removes secrets (basic auth hashes, proxy entry passwords)
// from a service shown to clients.
func redactService(service storage.Service) storage.Service {
	redacted := cloneService(service)
	redacted.EntryToken = ""
	redactServiceSecrets(&redacted)
	if cutover := redacted.State.Cutover; cutover != nil {
		cutover.LastError = PublicCutoverMessage(cutover.LastError)
		if previous := cutover.Previous; previous != nil {
			previous.EntryToken = ""
			previous.Config.EntryToken = ""
			previous.Config.State = storage.ServiceState{} // only the previous configuration participates
			redactServiceSecrets(&previous.Config)
		}
	}
	return redacted
}

func redactServiceSecrets(service *storage.Service) {
	if auth := service.Options.BasicAuth; auth != nil {
		users := make([]storage.HTTPBasicAuthUser, 0, len(auth.Users))
		for _, user := range auth.Users {
			users = append(users, storage.HTTPBasicAuthUser{Username: user.Username})
		}
		service.Options.BasicAuth = &storage.HTTPBasicAuth{Enabled: auth.Enabled, Realm: auth.Realm, Users: users}
	}
	if auth := service.Entry.ProxyEntryAuth; auth != nil {
		copied := *auth
		copied.Password = ""
		service.Entry.ProxyEntryAuth = &copied
	}
}

func serviceHostIsIP(host string) bool {
	return net.ParseIP(strings.Trim(strings.TrimSpace(host), "[]")) != nil
}

func isWindowsPlatform(platform string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(platform)), "windows")
}

func servicePrimaryListenPort(service storage.Service) int {
	if service.Kind == storage.ServiceKindPort {
		return service.Entry.ListenPort
	}
	parsed, err := url.Parse(strings.TrimSpace(service.Entry.FrontendURL))
	if err != nil || parsed == nil {
		return 0
	}
	if p := parsed.Port(); p != "" {
		if port, convErr := strconv.Atoi(p); convErr == nil && port > 0 {
			return port
		}
	}
	switch strings.ToLower(strings.TrimSpace(parsed.Scheme)) {
	case "https":
		return 443
	case "http":
		return 80
	default:
		return 0
	}
}

// ClassifyServiceListenError maps raw or neterr-wrapped listener errors to a
// structured diagnostic category with platform-specific troubleshooting steps.
func ClassifyServiceListenError(agentID, platform, rawMessage string, port int) *ServiceListenError {
	msg := strings.TrimSpace(rawMessage)
	if msg == "" {
		return nil
	}
	lower := strings.ToLower(msg)
	isWin := isWindowsPlatform(platform) ||
		strings.Contains(lower, "wsaeacces") ||
		strings.Contains(lower, "wsaeaddrinuse") ||
		strings.Contains(lower, "win_port_") ||
		strings.Contains(lower, "forbidden by its access permissions") ||
		strings.Contains(lower, "only one usage of each socket address")

	// Prefer an explicit bind/listen :port parsed from the raw error message
	// over the caller-supplied fallback port (for example, HTTPS+redirect port
	// 80 failures or mid-range port-range conflicts).
	if parsedPort := extractListenErrorPort(msg); parsedPort > 0 {
		port = parsedPort
	}

	if isWin {
		if strings.Contains(lower, "win_port_reserved_or_denied") ||
			strings.Contains(lower, "wsaeacces") ||
			strings.Contains(lower, "10013") ||
			strings.Contains(lower, "forbidden by its access permissions") {
			return &ServiceListenError{
				Code:       "windows_port_reserved_or_denied",
				Platform:   platform,
				Port:       port,
				AgentID:    agentID,
				RawMessage: msg,
				Summary:    "Windows blocked listening on this port (WSAEACCES): the port may fall inside a Hyper-V/WinNAT excluded port range or require Administrator privileges.",
				Command:    "netsh interface ipv4 show excludedportrange protocol=tcp",
			}
		}
		if strings.Contains(lower, "win_port_in_use_http_sys") ||
			((port == 80 || port == 443 || strings.Contains(lower, "http.sys") || strings.Contains(lower, "pid 4")) &&
				(strings.Contains(lower, "win_port_in_use") ||
					strings.Contains(lower, "wsaeaddrinuse") ||
					strings.Contains(lower, "10048") ||
					strings.Contains(lower, "only one usage of each socket address") ||
					strings.Contains(lower, "address already in use"))) {
			checkPort := port
			if checkPort <= 0 {
				checkPort = 80
			}
			return &ServiceListenError{
				Code:       "windows_port_in_use_http_sys",
				Platform:   platform,
				Port:       checkPort,
				AgentID:    agentID,
				RawMessage: msg,
				Summary:    fmt.Sprintf("Port %d is already in use on Windows (often held by HTTP.sys / System PID 4, IIS, or another web server). Stop the conflicting service or choose another port.", checkPort),
				Command:    fmt.Sprintf("netstat -ano | findstr :%d", checkPort),
			}
		}
		if strings.Contains(lower, "win_port_in_use") ||
			strings.Contains(lower, "wsaeaddrinuse") ||
			strings.Contains(lower, "10048") ||
			strings.Contains(lower, "only one usage of each socket address") ||
			strings.Contains(lower, "address already in use") {
			cmd := "netstat -ano"
			if port > 0 {
				cmd = fmt.Sprintf("netstat -ano | findstr :%d", port)
			}
			return &ServiceListenError{
				Code:       "windows_port_in_use",
				Platform:   platform,
				Port:       port,
				AgentID:    agentID,
				RawMessage: msg,
				Summary:    "The port is already occupied by another process on Windows. Check the owning PID or switch to a free port.",
				Command:    cmd,
			}
		}
	}

	if strings.Contains(lower, "address already in use") {
		cmd := "ss -tulpn"
		if port > 0 {
			cmd = fmt.Sprintf("ss -tulpn | grep :%d", port)
		}
		return &ServiceListenError{
			Code:       "port_in_use",
			Platform:   platform,
			Port:       port,
			AgentID:    agentID,
			RawMessage: msg,
			Summary:    "The listen port is already in use by another process on the node.",
			Command:    cmd,
		}
	}
	if strings.Contains(lower, "permission denied") && (strings.Contains(lower, "bind") || strings.Contains(lower, "listen")) {
		return &ServiceListenError{
			Code:       "permission_denied",
			Platform:   platform,
			Port:       port,
			AgentID:    agentID,
			RawMessage: msg,
			Summary:    "The node lacks permission to bind the requested listen port.",
		}
	}
	return nil
}

// extractListenErrorPort parses an explicit bind/listen address port (such as
// 0.0.0.0:80, [::]:7005, or :443) from a raw listener error message, avoiding
// false positives like timestamps or error codes.
func extractListenErrorPort(msg string) int {
	for _, field := range strings.Fields(msg) {
		token := strings.TrimLeft(field, `("'`)
		token = strings.TrimRight(token, `):,;"'.`)
		if token == "" || !strings.Contains(token, ":") {
			continue
		}
		for _, scheme := range []string{"tcp://", "udp://", "http://", "https://"} {
			if len(token) > len(scheme) && strings.EqualFold(token[:len(scheme)], scheme) {
				token = token[len(scheme):]
				break
			}
		}
		host, portStr, err := net.SplitHostPort(token)
		if err != nil {
			continue
		}
		baseHost, _, _ := strings.Cut(host, "%")
		if baseHost != "" && baseHost != "*" && !strings.EqualFold(baseHost, "localhost") && net.ParseIP(baseHost) == nil {
			continue
		}
		parsed, err := strconv.Atoi(portStr)
		if err != nil || parsed < 1 || parsed > 65535 {
			continue
		}
		return parsed
	}
	return 0
}

// BuildServiceFirewallCommand returns a copyable firewall allow command tailored
// to the entry node OS (PowerShell New-NetFirewallRule for Windows, ufw for Linux).
func BuildServiceFirewallCommand(view ServiceView) string {
	type portSpec struct {
		proto string
		ports string
	}
	specs := []portSpec{}
	if view.Kind == storage.ServiceKindWeb {
		port := servicePrimaryListenPort(view.Service)
		if port > 0 {
			specs = append(specs, portSpec{proto: "TCP", ports: strconv.Itoa(port)})
			if view.Entry.HTTP3Enabled != nil && *view.Entry.HTTP3Enabled {
				specs = append(specs, portSpec{proto: "UDP", ports: strconv.Itoa(port)})
			}
		}
		if view.Entry.RedirectHTTPToHTTPS && port != 80 {
			specs = append(specs, portSpec{proto: "TCP", ports: "80"})
		}
	} else if view.Kind == storage.ServiceKindPort && view.Entry.ListenPort > 0 {
		portExpr := strconv.Itoa(view.Entry.ListenPort)
		if view.Entry.ListenPortEnd > view.Entry.ListenPort {
			portExpr = fmt.Sprintf("%d-%d", view.Entry.ListenPort, view.Entry.ListenPortEnd)
		}
		switch strings.ToLower(strings.TrimSpace(view.Entry.Protocol)) {
		case storage.ServiceProtocolUDP:
			specs = append(specs, portSpec{proto: "UDP", ports: portExpr})
		case storage.ServiceProtocolTCPUDP:
			specs = append(specs,
				portSpec{proto: "TCP", ports: portExpr},
				portSpec{proto: "UDP", ports: portExpr},
			)
		default:
			specs = append(specs, portSpec{proto: "TCP", ports: portExpr})
		}
	}
	if len(specs) == 0 {
		return ""
	}
	if isWindowsPlatform(view.EntryAgentPlatform) {
		cmds := make([]string, 0, len(specs))
		for _, spec := range specs {
			ruleName := fmt.Sprintf("NRE-Service-%d-%s-%s", view.ID, spec.proto, spec.ports)
			cmds = append(cmds, fmt.Sprintf(`New-NetFirewallRule -DisplayName "%s" -Direction Inbound -Protocol %s -LocalPort %s -Action Allow`, ruleName, spec.proto, spec.ports))
		}
		return strings.Join(cmds, "; ")
	}
	cmds := make([]string, 0, len(specs))
	for _, spec := range specs {
		ufwPorts := strings.ReplaceAll(spec.ports, "-", ":")
		cmds = append(cmds, fmt.Sprintf("sudo ufw allow %s/%s", ufwPorts, strings.ToLower(spec.proto)))
	}
	return strings.Join(cmds, " && ")
}

// BuildServiceRemediations builds structured one-click remediation actions
// derived from the observed service view (zero extra DB/network calls).
func BuildServiceRemediations(view ServiceView) []ServiceRemediation {
	remediations := []ServiceRemediation{}
	added := map[string]struct{}{}
	add := func(item ServiceRemediation) {
		if _, dup := added[item.ID]; dup {
			return
		}
		added[item.ID] = struct{}{}
		remediations = append(remediations, item)
	}

	var retryID int
	if view.Certificate != nil && strings.EqualFold(view.Certificate.State, "error") {
		retryID = view.Certificate.CertificateID
	}
	for _, check := range view.Checks {
		if check.Kind == ServiceCheckCertificateIssuance && check.Status == ServiceCheckFailed && !check.Stale {
			retryID = check.CertificateID
			break
		}
	}
	if retryID > 0 {
		add(ServiceRemediation{
			ID:          "retry_certificate",
			Action:      "retry_certificate",
			Priority:    "primary",
			Title:       "Retry certificate issuance",
			Description: "Re-run certificate issuance after verifying DNS and port 80/DNS credentials.",
			Params: map[string]any{
				"service_id":     view.ID,
				"certificate_id": retryID,
			},
		})
	}

	if view.ListenError != nil {
		if view.ListenError.Command != "" {
			add(ServiceRemediation{
				ID:          "inspect_listen_port",
				Action:      "copy_command",
				Priority:    "primary",
				Title:       "Inspect port conflict",
				Description: view.ListenError.Summary,
				Command:     view.ListenError.Command,
			})
		}
		targetField := "entry.listen_port"
		if view.Kind == storage.ServiceKindWeb {
			targetField = "entry.frontend_url"
		}
		add(ServiceRemediation{
			ID:          "edit_listen_port",
			Action:      "edit_service",
			Priority:    "secondary",
			Title:       "Change listen port",
			Description: "Edit the service entry port to avoid the occupied or reserved port.",
			TargetField: targetField,
			Params:      map[string]any{"service_id": view.ID},
		})
	}

	hasFailedNode := false
	for _, node := range view.Nodes {
		if node.State == ServiceNodeFailed {
			hasFailedNode = true
			break
		}
	}
	if hasFailedNode {
		add(ServiceRemediation{
			ID:          "retry_apply",
			Action:      "retry_apply",
			Priority:    "primary",
			Title:       "Retry configuration push",
			Description: "Re-push the service configuration to affected nodes.",
			Params:      map[string]any{"service_id": view.ID},
		})
	}

	if failedServiceProbe(view) != nil {
		add(ServiceRemediation{
			ID:          "edit_backends",
			Action:      "edit_service",
			Priority:    "primary",
			Title:       "Check backend address",
			Description: "Verify that the backend service is running and reachable from the target node.",
			TargetField: "backends",
			Params:      map[string]any{"service_id": view.ID},
		})
		add(ServiceRemediation{
			ID:          "retry_apply",
			Action:      "retry_apply",
			Priority:    "secondary",
			Title:       "Re-probe and retry",
			Description: "Re-run reachability probe and re-publish the service.",
			Params:      map[string]any{"service_id": view.ID},
		})
	}

	if hint := view.PerformanceHint; hint != nil && hint.RecommendedMode != "" {
		params := map[string]any{"service_id": view.ID}
		if hint.ListenerID > 0 {
			params["listener_id"] = hint.ListenerID
		}
		if hint.ListenerAgentID != "" {
			params["agent_id"] = hint.ListenerAgentID
		}
		switch hint.RecommendedMode {
		case "quic":
			params["transport_mode"] = "quic"
			add(ServiceRemediation{
				ID:          "switch_relay_quic",
				Action:      "switch_relay_transport",
				Priority:    "secondary",
				Title:       "Switch relay to QUIC",
				Description: hint.Message,
				Params:      params,
			})
			accelParams := map[string]any{"service_id": view.ID, "relay_acceleration": true}
			if hint.ListenerID > 0 {
				accelParams["listener_id"] = hint.ListenerID
			}
			if hint.ListenerAgentID != "" {
				accelParams["agent_id"] = hint.ListenerAgentID
			}
			add(ServiceRemediation{
				ID:          "enable_relay_acceleration",
				Action:      "enable_relay_acceleration",
				Priority:    "secondary",
				Title:       "Enable multi-channel relay acceleration",
				Description: "Enable bonded multi-channel acceleration for high-latency or lossy links.",
				Params:      accelParams,
			})
		case "relay_acceleration":
			params["relay_acceleration"] = true
			add(ServiceRemediation{
				ID:          "enable_relay_acceleration",
				Action:      "enable_relay_acceleration",
				Priority:    "secondary",
				Title:       "Enable multi-channel relay acceleration",
				Description: hint.Message,
				Params:      params,
			})
		}
	}

	if fwCmd := BuildServiceFirewallCommand(view); fwCmd != "" && view.Enabled && view.Status != ServiceStatusDeleting {
		priority := "secondary"
		if isWindowsPlatform(view.EntryAgentPlatform) && (view.ClientCheck != nil && !view.ClientCheck.Confirmed) {
			priority = "primary"
		}
		title := "Copy firewall allow command"
		if isWindowsPlatform(view.EntryAgentPlatform) {
			title = "Copy Windows Defender Firewall command"
		}
		add(ServiceRemediation{
			ID:          "copy_firewall_command",
			Action:      "copy_command",
			Priority:    priority,
			Title:       title,
			Description: "Allow inbound traffic on the entry node firewall.",
			Command:     fwCmd,
		})
	}

	return remediations
}
