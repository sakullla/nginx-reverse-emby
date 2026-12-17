package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"sort"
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
	ServiceCheckApply       = "apply"
	ServiceCheckCertificate = "certificate"
	ServiceCheckProbe       = "probe"
	ServiceCheckPath        = "path"
	ServiceCheckCutover     = "cutover"
	ServiceCheckClient      = "client_check"

	ServiceCheckOK       = "ok"
	ServiceCheckPending  = "pending"
	ServiceCheckFailed   = "failed"
	ServiceCheckBlocked  = "blocked"
	ServiceCheckUntested = "untested"
)

// ServiceView is a service with its observed state: overall status, per-node
// application, checks (each with location and time) and the cutover,
// deletion and client check progress.
type ServiceView struct {
	storage.Service
	Status       string                           `json:"status"`
	StatusReason string                           `json:"status_reason,omitempty"`
	Path         ServicePathView                  `json:"path"`
	Nodes        []ServiceNodeState               `json:"nodes"`
	Checks       []ServiceCheck                   `json:"checks"`
	Certificate  *storage.ServiceCertificateState `json:"certificate,omitempty"`
	Cutover      *ServiceCutoverView              `json:"cutover,omitempty"`
	Deletion     *storage.ServiceDeletion         `json:"deletion,omitempty"`
	ClientCheck  *ServiceClientCheckView          `json:"client_check,omitempty"`
}

type ServicePathView struct {
	Requested  string `json:"requested"`
	Mode       string `json:"mode"`
	Summary    string `json:"summary"`
	Determined bool   `json:"determined"`
	Reason     string `json:"reason,omitempty"`
}

// ServiceNodeState is the application state of the service on one node.
type ServiceNodeState struct {
	AgentID          string   `json:"agent_id"`
	Name             string   `json:"name,omitempty"`
	Roles            []string `json:"roles"`
	RequiredRevision int      `json:"required_revision"`
	AppliedRevision  int      `json:"applied_revision"`
	State            string   `json:"state"`
	Online           bool     `json:"online"`
	Blocked          string   `json:"blocked,omitempty"`
	Message          string   `json:"message,omitempty"`
}

// ServiceCheck is one observed fact. Stale marks results that no longer
// prove anything: the node is offline or the configuration changed since.
type ServiceCheck struct {
	Kind      string `json:"kind"`
	AgentID   string `json:"agent_id,omitempty"`
	Target    string `json:"target,omitempty"`
	Status    string `json:"status"`
	Message   string `json:"message,omitempty"`
	CheckedAt string `json:"checked_at,omitempty"`
	Stale     bool   `json:"stale,omitempty"`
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
	if cert := serviceCertificateState(service, facts); cert != nil && cert.State != "ready" {
		if cert.State == "error" {
			return false, "certificate for the new entry failed: " + cert.LastError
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
	status := strings.ToLower(strings.TrimSpace(agent.LastApplyStatus))
	if status != "success" && status != "applied" {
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
	for _, agentID := range agentIDs {
		node := serviceNode(facts, agentID, required[agentID].revision)
		node.Roles = required[agentID].roles
		nodes = append(nodes, node)
	}
	return nodes
}

// serviceCertificateState observes the managed certificate of an https entry
// (nil for http entries or when certificates are not observable).
func serviceCertificateState(service storage.Service, facts *serviceFacts) *storage.ServiceCertificateState {
	if service.Kind != storage.ServiceKindWeb || !facts.certsLoaded {
		return nil
	}
	parsed, err := url.Parse(strings.TrimSpace(service.Entry.FrontendURL))
	if err != nil || parsed == nil || !strings.EqualFold(parsed.Scheme, "https") {
		return nil
	}
	host := parsed.Hostname()
	scope := "domain"
	if serviceHostIsIP(host) {
		scope = "ip"
	}
	cert, _, found := findBestManagedCertificateForHost(facts.certificates, service.EntryAgentID, host, scope)
	if !found {
		return &storage.ServiceCertificateState{State: "pending", Domain: host}
	}
	state := &storage.ServiceCertificateState{CertificateID: cert.ID, Domain: cert.Domain, NotAfter: cert.NotAfter, CheckedAt: cert.LastIssueAt}
	switch strings.ToLower(strings.TrimSpace(cert.Status)) {
	case "active":
		state.State = "ready"
	case "error":
		state.State = "error"
		state.LastError = cert.LastError
	case "issuing":
		state.State = "issuing"
	default:
		state.State = "pending"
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

func latestServiceProbe(probes []storage.ServiceProbe, agentID string) *storage.ServiceProbe {
	var found *storage.ServiceProbe
	for index := range probes {
		if probes[index].AgentID == agentID && probes[index].Purpose == serviceProbePurposeBackend {
			found = &probes[index]
		}
	}
	return found
}

// present builds the observed view of a service.
func (s *ServiceService) present(service storage.Service, facts *serviceFacts) ServiceView {
	view := ServiceView{Service: redactService(service), Checks: []ServiceCheck{}}
	view.Path = serviceObservedPath(service, facts)
	view.Nodes = serviceRequiredNodes(service, facts)
	view.Certificate = serviceCertificateState(service, facts)
	if serviceIsDeleting(service) {
		deletion := *service.State.Deletion
		view.Deletion = &deletion
	}
	offline := map[string]bool{}
	for _, agentID := range facts.agentIDs {
		if agent, ok := facts.agent(agentID); ok && serviceAgentOffline(agent) {
			offline[agentID] = true
		}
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
		check := ServiceCheck{Kind: ServiceCheckCertificate, AgentID: service.EntryAgentID, Target: cert.Domain, CheckedAt: cert.CheckedAt, Message: cert.LastError}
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
	}
	if !view.Path.Determined {
		view.Checks = append(view.Checks, ServiceCheck{Kind: ServiceCheckPath, AgentID: service.EntryAgentID, Status: ServiceCheckUntested, Message: view.Path.Reason})
	}
	for _, probe := range service.State.Probes {
		check := ServiceCheck{Kind: ServiceCheckProbe, AgentID: probe.AgentID, Target: probe.Target, CheckedAt: probe.CheckedAt, Message: probe.Error}
		switch {
		case serviceProbeReachable(probe.Status):
			check.Status = ServiceCheckOK
			if probe.HTTPStatusCode > 0 {
				check.Message = fmt.Sprintf("HTTP %d", probe.HTTPStatusCode)
			}
		case probe.Status == "network_error":
			check.Status = ServiceCheckFailed
		default:
			check.Status = ServiceCheckUntested
		}
		check.Stale = offline[probe.AgentID] || (probe.PublishedRevision > 0 && probe.PublishedRevision != service.Revision)
		view.Checks = append(view.Checks, check)
	}
	if cutover := service.State.Cutover; cutover != nil {
		cv := &ServiceCutoverView{Mode: cutover.Mode, Phase: cutover.Phase, ToAgentID: service.EntryAgentID, LastError: cutover.LastError, StartedAt: cutover.StartedAt}
		if cutover.Previous != nil {
			cv.FromAgentID = cutover.Previous.Config.EntryAgentID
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
	view.Status, view.StatusReason = s.serviceStatus(service, view, facts)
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
			return ServiceStatusDegraded, "certificate failed: " + cert.LastError
		default:
			return ServiceStatusPending, "certificate for " + cert.Domain + " is " + cert.State
		}
	}
	if service.State.LastError != "" {
		return ServiceStatusDegraded, service.State.LastError
	}
	if cutover := service.State.Cutover; cutover != nil {
		if cutover.LastError != "" {
			return ServiceStatusDegraded, "cutover incomplete: " + cutover.LastError
		}
		if cutover.Previous != nil && cutover.Mode == storage.ServiceCutoverReplace {
			return ServiceStatusPending, "switching to the new entry; the old entry keeps serving until then"
		}
	}
	dialAgent := service.EntryAgentID
	if view.Path.Mode == storage.ServicePathRelay {
		dialAgent = strings.TrimSpace(service.ServiceAgentID)
	}
	if probe := latestServiceProbe(service.State.Probes, dialAgent); probe != nil && probe.Status == "network_error" &&
		(probe.PublishedRevision == 0 || probe.PublishedRevision == service.Revision) {
		return ServiceStatusDegraded, fmt.Sprintf("node %s cannot reach the backend %s", dialAgent, probe.Target)
	}
	return ServiceStatusActive, ""
}

// redactService removes secrets (basic auth hashes, proxy entry passwords)
// from a service shown to clients.
func redactService(service storage.Service) storage.Service {
	redacted := cloneService(service)
	redacted.EntryToken = ""
	redactServiceSecrets(&redacted)
	if cutover := redacted.State.Cutover; cutover != nil && cutover.Previous != nil {
		cutover.Previous.EntryToken = ""
		cutover.Previous.Config.EntryToken = ""
		redactServiceSecrets(&cutover.Previous.Config)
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
