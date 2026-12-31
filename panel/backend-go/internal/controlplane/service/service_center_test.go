package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

// ---- harness -------------------------------------------------------------

type scHarness struct {
	t         *testing.T
	svc       *ServiceService
	store     *scStore
	agents    *scAgents
	relays    *scRelays
	certs     *scCerts
	probes    *scProbes
	committer *scCommitter
	planner   *scCertPlanner
	clock     time.Time
}

func newServiceCenterHarness(t *testing.T) *scHarness {
	t.Helper()
	h := &scHarness{t: t, clock: time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)}
	h.store = &scStore{services: map[int]storage.Service{}}
	h.agents = &scAgents{agents: map[string]AgentSummary{}}
	h.relays = &scRelays{h: h, security: AccessRelaySecurity{Ready: true, Mode: "pki_mtls", Transport: "tls_tcp"}}
	h.certs = &scCerts{}
	h.probes = &scProbes{script: map[string]map[string]any{}}
	h.committer = &scCommitter{h: h}
	h.planner = &scCertPlanner{}
	for _, id := range []string{"edge-a", "edge-b", "home"} {
		h.agents.agents[id] = AgentSummary{ID: id, Name: id, Status: "online", Capabilities: []string{serviceSnapshotV2Capability}, LastSeenIPv4: "203.0.113.50"}
	}
	h.agents.agents["local"] = AgentSummary{ID: "local", Name: "local", Status: "online", IsLocal: true}
	h.svc = NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{
		Store: h.store, Agents: h.agents, Relays: h.relays, Certs: h.certs, Probes: h.probes,
		Committer: h.committer, Certificates: h.planner, Now: func() time.Time { return h.clock },
	})
	return h
}

// apply marks agents as having applied their desired revision.
func (h *scHarness) apply(agentIDs ...string) {
	for _, id := range agentIDs {
		agent := h.agents.agents[id]
		agent.LastApplyRevision = agent.DesiredRevision
		agent.CurrentRevision = agent.DesiredRevision
		agent.LastApplyStatus = "success"
		agent.LastApplyMessage = ""
		h.agents.agents[id] = agent
	}
}

// reconcile runs one reconciler pass. List and Get are read-only: deletions
// and cutovers advance in the reconciler (every 20s in production) and in
// the explicit operations.
func (h *scHarness) reconcile() {
	h.t.Helper()
	if err := h.svc.Reconcile(context.Background()); err != nil {
		h.t.Fatalf("reconcile: %v", err)
	}
}

func (h *scHarness) applyAll() {
	ids := make([]string, 0, len(h.agents.agents))
	for id := range h.agents.agents {
		ids = append(ids, id)
	}
	h.apply(ids...)
}

func (h *scHarness) fail(agentID, message string) {
	agent := h.agents.agents[agentID]
	agent.LastApplyRevision = agent.DesiredRevision
	agent.LastApplyStatus = "failed"
	agent.LastApplyMessage = message
	h.agents.agents[agentID] = agent
}

func (h *scHarness) setOffline(agentID string, offline bool) {
	agent := h.agents.agents[agentID]
	agent.Status = "online"
	if offline {
		agent.Status = "offline"
	}
	h.agents.agents[agentID] = agent
}

func (h *scHarness) create(input ServiceInput) ServiceMutationResult {
	h.t.Helper()
	result, err := h.svc.Create(context.Background(), input)
	if err != nil {
		h.t.Fatalf("create: %v", err)
	}
	return result
}

// get reads a service the way the panel does after the reconciler ran.
func (h *scHarness) get(id int) ServiceView {
	h.t.Helper()
	h.reconcile()
	view, err := h.svc.Get(context.Background(), id)
	if err != nil {
		h.t.Fatalf("get %d: %v", id, err)
	}
	return view
}

func (h *scHarness) stored(id int) storage.Service {
	h.t.Helper()
	service, ok := h.store.services[id]
	if !ok {
		h.t.Fatalf("service %d not stored", id)
	}
	return service
}

func (h *scHarness) runtimeAgents(id int) []string {
	h.t.Helper()
	rows, err := storage.CompileServiceRows(h.stored(id))
	if err != nil {
		h.t.Fatal(err)
	}
	agents := []string{}
	for _, row := range rows.HTTPRules {
		agents = append(agents, row.AgentID)
	}
	for _, row := range rows.L4Rules {
		agents = append(agents, row.AgentID)
	}
	sort.Strings(agents)
	return agents
}

func webInput(entryAgent, serviceAgent, frontend, backend string) ServiceInput {
	return ServiceInput{
		Kind: storage.ServiceKindWeb, EntryAgentID: entryAgent, ServiceAgentID: serviceAgent,
		Entry:    storage.ServiceEntryPoint{FrontendURL: frontend},
		Backends: []storage.ServiceBackend{{URL: backend}},
		Routing:  storage.ServiceRouting{RelayListenPort: 9443},
	}
}

func portInput(entryAgent, serviceAgent string, port int, host string, backendPort int) ServiceInput {
	return ServiceInput{
		Kind: storage.ServiceKindPort, EntryAgentID: entryAgent, ServiceAgentID: serviceAgent,
		Entry:    storage.ServiceEntryPoint{Protocol: "tcp", ListenPort: port},
		Backends: []storage.ServiceBackend{{Host: host, Port: backendPort}},
		Routing:  storage.ServiceRouting{RelayListenPort: 9443},
	}
}

func requireFieldError(t *testing.T, err error, field string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected field error on %s, got nil", field)
	}
	for _, item := range servicespec.FieldErrors(err) {
		if item.Field == field {
			return
		}
	}
	t.Fatalf("expected field error on %s, got %v (%#v)", field, err, servicespec.FieldErrors(err))
}

func findCheck(view ServiceView, kind, agentID string) *ServiceCheck {
	for index := range view.Checks {
		if view.Checks[index].Kind == kind && (agentID == "" || view.Checks[index].AgentID == agentID) {
			return &view.Checks[index]
		}
	}
	return nil
}

// ---- fakes ---------------------------------------------------------------

type scStore struct {
	services  map[int]storage.Service
	listeners []storage.RelayListenerRow
	profiles  []storage.EgressProfileRow
	certs     []storage.ManagedCertificateRow
	saves     int
	// read counters
	listServicesCalls     atomic.Int64
	listRelaysCalls       atomic.Int64
	listProfilesCalls     atomic.Int64
	listManagedCertsCalls atomic.Int64
	// policy catalog and fence
	policies map[string][]storage.PluginPolicy
	fenced   []string
	fenceErr error
	// plugin provider admission
	instances   map[string]storage.PluginInstanceRow
	generations []storage.PluginGeneration
	runtime     map[string]storage.PluginAgentRuntimeStatusRow
}

// The harness runs without an HTTP principal; tests that check
// authorization install a ResourceAuthorizer on the context.
func (s *scStore) allowUngovernedMutationsForTests() {}

func (s *scStore) EnsureAgentPluginPolicyCatalog(_ context.Context, agentID string) error {
	if s.fenceErr != nil {
		return s.fenceErr
	}
	s.fenced = append(s.fenced, agentID)
	return nil
}

func (s *scStore) LockAgentPluginPolicyCatalog(context.Context, string) error { return nil }

func (s *scStore) LoadAgentPluginPolicies(_ context.Context, agentID string) ([]storage.PluginPolicy, error) {
	return append([]storage.PluginPolicy(nil), s.policies[agentID]...), nil
}

// ruleStore surface used by the plugin provider admission.
func (s *scStore) ListAgents(context.Context) ([]storage.AgentRow, error) { return nil, nil }
func (s *scStore) ListHTTPRules(context.Context, string) ([]storage.HTTPRuleRow, error) {
	return nil, nil
}
func (s *scStore) GetHTTPRule(context.Context, string, int) (storage.HTTPRuleRow, bool, error) {
	return storage.HTTPRuleRow{}, false, nil
}
func (s *scStore) ListL4Rules(context.Context, string) ([]storage.L4RuleRow, error) { return nil, nil }
func (s *scStore) LoadLocalAgentState(context.Context) (storage.LocalAgentStateRow, error) {
	return storage.LocalAgentStateRow{}, nil
}
func (s *scStore) ListManagedCertificates(context.Context) ([]storage.ManagedCertificateRow, error) {
	s.listManagedCertsCalls.Add(1)
	return append([]storage.ManagedCertificateRow(nil), s.certs...), nil
}
func (s *scStore) SaveAgent(context.Context, storage.AgentRow) error { return errors.New("unexpected") }
func (s *scStore) SaveHTTPRules(context.Context, string, []storage.HTTPRuleRow) error {
	return errors.New("unexpected")
}
func (s *scStore) SaveManagedCertificates(context.Context, []storage.ManagedCertificateRow) error {
	return errors.New("unexpected")
}
func (s *scStore) CleanupManagedCertificateMaterial(context.Context, []storage.ManagedCertificateRow, []storage.ManagedCertificateRow) error {
	return nil
}

func (s *scStore) LoadAgentPluginGenerations(context.Context, string, string) ([]storage.PluginGeneration, error) {
	return append([]storage.PluginGeneration(nil), s.generations...), nil
}

func (s *scStore) GetPluginInstance(_ context.Context, id string) (storage.PluginInstanceRow, bool, error) {
	row, ok := s.instances[id]
	return row, ok, nil
}

func (s *scStore) GetPluginAgentRuntimeStatusFence(_ context.Context, _ string, agentID, instanceID string) (storage.PluginAgentRuntimeStatusRow, bool, error) {
	row, ok := s.runtime[agentID+"|"+instanceID]
	return row, ok, nil
}

func (s *scStore) ListServices(context.Context) ([]storage.Service, error) {
	s.listServicesCalls.Add(1)
	ids := make([]int, 0, len(s.services))
	for id := range s.services {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	out := make([]storage.Service, 0, len(ids))
	for _, id := range ids {
		out = append(out, cloneService(s.services[id]))
	}
	return out, nil
}

func (s *scStore) GetService(_ context.Context, id int) (storage.Service, bool, error) {
	service, ok := s.services[id]
	return cloneService(service), ok, nil
}

func (s *scStore) SaveService(_ context.Context, service storage.Service) error {
	s.saves++
	if service.EntryToken == "" {
		service.EntryToken = s.services[service.ID].EntryToken
	}
	if service.EntryToken == "" {
		service.EntryToken = fmt.Sprintf("token-%d", service.ID)
	}
	s.services[service.ID] = cloneService(service)
	return nil
}

func (s *scStore) DeleteService(_ context.Context, id int) error {
	delete(s.services, id)
	return nil
}

func (s *scStore) ListRelayListeners(_ context.Context, agentID string) ([]storage.RelayListenerRow, error) {
	s.listRelaysCalls.Add(1)
	out := []storage.RelayListenerRow{}
	for _, row := range s.listeners {
		if agentID == "" || row.AgentID == agentID {
			out = append(out, row)
		}
	}
	return out, nil
}

func (s *scStore) ListEgressProfiles(context.Context) ([]storage.EgressProfileRow, error) {
	s.listProfilesCalls.Add(1)
	return append([]storage.EgressProfileRow(nil), s.profiles...), nil
}

func (s *scStore) SetRelayListenerManagedBy(_ context.Context, listenerID, serviceID int) error {
	for index := range s.listeners {
		if s.listeners[index].ID == listenerID {
			if serviceID > 0 {
				value := serviceID
				s.listeners[index].ManagedByServiceID = &value
			} else {
				s.listeners[index].ManagedByServiceID = nil
			}
		}
	}
	return nil
}

type scAgents struct {
	agents    map[string]AgentSummary
	listCalls atomic.Int64
}

func (a *scAgents) Get(_ context.Context, id string) (AgentSummary, error) {
	agent, ok := a.agents[id]
	if !ok {
		return AgentSummary{}, ErrAgentNotFound
	}
	return agent, nil
}

func (a *scAgents) List(context.Context) ([]AgentSummary, error) {
	a.listCalls.Add(1)
	ids := make([]string, 0, len(a.agents))
	for id := range a.agents {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]AgentSummary, 0, len(ids))
	for _, id := range ids {
		out = append(out, a.agents[id])
	}
	return out, nil
}

// scRelays mirrors the relay listener service: every create/delete is its
// own revision on the listener agent.
type scRelays struct {
	h         *scHarness
	security  AccessRelaySecurity
	creates   int
	deletes   []int
	deleteErr error
	nextID    int
	// onDelete runs after a listener is removed (a concurrent cascade).
	onDelete func(agentID string, id int)
}

func (r *scRelays) List(_ context.Context, agentID string) ([]RelayListener, error) {
	out := []RelayListener{}
	for _, row := range r.h.store.listeners {
		if agentID == "" || row.AgentID == agentID {
			out = append(out, relayListenerFromRow(row))
		}
	}
	return out, nil
}

func (r *scRelays) Create(_ context.Context, agentID string, input RelayListenerInput) (RelayListener, error) {
	r.creates++
	r.nextID++
	id := 100 + r.nextID
	agent := r.h.agents.agents[agentID]
	agent.DesiredRevision++
	r.h.agents.agents[agentID] = agent
	row := storage.RelayListenerRow{
		ID: id, AgentID: agentID, Name: *input.Name, ListenHost: "0.0.0.0", ListenPort: *input.ListenPort,
		PublicHost: *input.PublicHost, PublicPort: *input.PublicPort, Enabled: true, TLSMode: *input.TLSMode,
		TransportMode: *input.TransportMode, Revision: agent.DesiredRevision, BindHostsJSON: `["0.0.0.0"]`,
	}
	r.h.store.listeners = append(r.h.store.listeners, row)
	return relayListenerFromRow(row), nil
}

func (r *scRelays) Delete(_ context.Context, agentID string, id int) (RelayListener, error) {
	if r.deleteErr != nil {
		return RelayListener{}, r.deleteErr
	}
	for index, row := range r.h.store.listeners {
		if row.ID == id {
			r.h.store.listeners = append(r.h.store.listeners[:index], r.h.store.listeners[index+1:]...)
			r.deletes = append(r.deletes, id)
			agent := r.h.agents.agents[agentID]
			agent.DesiredRevision++
			r.h.agents.agents[agentID] = agent
			if r.onDelete != nil {
				r.onDelete(agentID, id)
			}
			return relayListenerFromRow(row), nil
		}
	}
	return RelayListener{}, ErrRelayListenerNotFound
}

func (r *scRelays) AccessRelaySecurity(context.Context) (AccessRelaySecurity, error) {
	return r.security, nil
}

func (h *scHarness) addListener(row storage.RelayListenerRow) {
	if row.TLSMode == "" {
		row.TLSMode = "pki_mtls"
	}
	if row.TransportMode == "" {
		row.TransportMode = "tls_tcp"
	}
	if row.BindHostsJSON == "" {
		row.BindHostsJSON = `["0.0.0.0"]`
	}
	if row.ListenHost == "" {
		row.ListenHost = "0.0.0.0"
	}
	row.Enabled = true
	h.store.listeners = append(h.store.listeners, row)
}

func (h *scHarness) listenerRow(id int) (storage.RelayListenerRow, bool) {
	for _, row := range h.store.listeners {
		if row.ID == id {
			return row, true
		}
	}
	return storage.RelayListenerRow{}, false
}

type scCerts struct {
	items     []ManagedCertificate
	issued    []int
	issueErr  error
	listCalls atomic.Int64
}

func (c *scCerts) List(context.Context, string) ([]ManagedCertificate, error) {
	c.listCalls.Add(1)
	return append([]ManagedCertificate(nil), c.items...), nil
}

func (c *scCerts) Issue(_ context.Context, _ string, id int) (ManagedCertificate, error) {
	if c.issueErr != nil {
		return ManagedCertificate{}, c.issueErr
	}
	c.issued = append(c.issued, id)
	for index := range c.items {
		if c.items[index].ID == id {
			c.items[index].Status = "issuing"
			c.items[index].LastError = ""
			return c.items[index], nil
		}
	}
	return ManagedCertificate{}, errors.New("certificate not found")
}

type scProbes struct {
	// script maps "agent|mode" to the probe result; missing entries never
	// finish (nil result).
	script map[string]map[string]any
	calls  []string
}

func (p *scProbes) Probe(_ context.Context, agentID string, payload map[string]any) (map[string]any, string, error) {
	mode, _ := payload["mode"].(string)
	if mode == "" {
		mode = "http"
	}
	key := agentID + "|" + mode
	p.calls = append(p.calls, key)
	result, ok := p.script[key]
	if !ok {
		return nil, "task-" + key, nil
	}
	return result, "task-" + key, nil
}

type scCertPlanner struct {
	err   error
	calls int
}

func (p *scCertPlanner) PlanCertificate(_ context.Context, agentID, frontendURL string) (ServiceCertificatePlan, error) {
	p.calls++
	if p.err != nil {
		return ServiceCertificatePlan{}, p.err
	}
	host := strings.TrimPrefix(strings.TrimPrefix(frontendURL, "https://"), "http://")
	host = strings.Split(host, "/")[0]
	return ServiceCertificatePlan{Action: ServiceCertificateIssue, Domain: host, IssuerMode: "local_http01", State: "pending"}, nil
}

// scCommitter emulates the revision executor: one new revision per target
// agent, rows written atomically, create IDs must be free.
type scCommitter struct {
	h       *scHarness
	commits []serviceCommit
	err     error
	// failCommit rejects selected commits (nil error passes).
	failCommit func(serviceCommit) error
	// quota holds the allocations per "kind|id|metric" with the semantics of
	// ConsumeQuotaForResource: a positive delta on an allocated resource is a
	// no-op, a negative delta releases the whole allocation. quotaLimit
	// rejects a write that would push a metric's agent total above the limit.
	quota      map[string]int64
	quotaLimit map[string]int64
	// onCommit runs right before Commit returns and may report whether
	// managed certificates were changed during the transaction.
	onCommit func([]storage.Service) bool
}

func (c *scCommitter) metricTotal(agentID, metric string) int64 {
	total := int64(0)
	for key, value := range c.quota {
		parts := strings.Split(key, "|")
		if len(parts) == 3 && strings.HasPrefix(parts[1], agentID+":") && parts[2] == metric {
			total += value
		}
	}
	return total
}

func (c *scCommitter) Commit(_ context.Context, commit serviceCommit) (serviceCommitResult, error) {
	if c.err != nil {
		return serviceCommitResult{}, c.err
	}
	if c.failCommit != nil {
		if err := c.failCommit(commit); err != nil {
			return serviceCommitResult{}, err
		}
	}
	if len(commit.Targets) == 0 {
		return serviceCommitResult{}, fmt.Errorf("no targets")
	}
	for _, id := range commit.CreateIDs {
		if _, exists := c.h.store.services[id]; exists {
			return serviceCommitResult{}, newConflictError("service id %d already exists", id)
		}
	}
	if c.quota == nil {
		c.quota = map[string]int64{}
	}
	next := map[string]int64{}
	for key, value := range c.quota {
		next[key] = value
	}
	for _, delta := range commit.Quota {
		key := delta.ResourceKind + "|" + delta.ResourceID + "|" + delta.Metric
		switch {
		case delta.Delta > 0:
			if _, allocated := next[key]; !allocated {
				next[key] = delta.Delta
			}
		default:
			delete(next, key)
		}
	}
	previous := c.quota
	c.quota = next
	for _, delta := range commit.Quota {
		if limit, ok := c.quotaLimit[delta.Metric]; ok && delta.Delta > 0 && c.metricTotal(delta.OwnerAgentID, delta.Metric) > limit {
			c.quota = previous
			return serviceCommitResult{}, fmt.Errorf("quota exceeded: %s on agent %s", delta.Metric, delta.OwnerAgentID)
		}
	}
	c.commits = append(c.commits, commit)
	revisions := map[string]int64{}
	operation := ServiceOperation{ID: fmt.Sprintf("op-%d", len(c.commits)), Kind: commit.Kind, Status: "pending"}
	for _, agentID := range commit.Targets {
		agent := c.h.agents.agents[agentID]
		agent.DesiredRevision++
		c.h.agents.agents[agentID] = agent
		revisions[agentID] = int64(agent.DesiredRevision)
		operation.Agents = append(operation.Agents, ServiceOperationAgent{AgentID: agentID, DesiredRevision: int64(agent.DesiredRevision)})
	}
	saved := commit.Prepare(revisions)
	for _, service := range saved {
		if err := c.h.store.SaveService(context.Background(), service); err != nil {
			return serviceCommitResult{}, err
		}
	}
	for listenerID, serviceID := range commit.ManagedListeners {
		_ = c.h.store.SetRelayListenerManagedBy(context.Background(), listenerID, serviceID)
	}
	certsChanged := false
	if c.onCommit != nil {
		certsChanged = c.onCommit(saved)
	}
	return serviceCommitResult{Operation: operation, Revisions: revisions, Saved: saved, CertificatesChanged: certsChanged}, nil
}

func (c *scCommitter) last() serviceCommit {
	c.h.t.Helper()
	if len(c.commits) == 0 {
		c.h.t.Fatal("no commit recorded")
	}
	return c.commits[len(c.commits)-1]
}

func sortedTargets(commit serviceCommit) []string {
	targets := append([]string(nil), commit.Targets...)
	sort.Strings(targets)
	return targets
}

// ---- R7: configuration state vs real availability --------------------------

func TestServiceCenterSavedServiceIsPendingUntilApplied(t *testing.T) {
	h := newServiceCenterHarness(t)
	result := h.create(webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096"))
	if result.Operation == nil || len(result.Operation.Agents) != 1 || result.Operation.Agents[0].AgentID != "edge-a" {
		t.Fatalf("operation = %#v", result.Operation)
	}
	if result.Service.Status != ServiceStatusPending || !strings.Contains(result.Service.StatusReason, "edge-a") {
		t.Fatalf("saved service status = %s (%s), want pending", result.Service.Status, result.Service.StatusReason)
	}
	if check := findCheck(result.Service, ServiceCheckApply, "edge-a"); check == nil || check.Status != ServiceCheckPending {
		t.Fatalf("apply check = %#v", check)
	}
	h.apply("edge-a")
	view := h.get(result.Service.ID)
	if view.Status != ServiceStatusActive {
		t.Fatalf("applied service status = %s (%s), want active", view.Status, view.StatusReason)
	}
	if view.Revision != h.agents.agents["edge-a"].DesiredRevision {
		t.Fatalf("service revision %d does not track the entry revision %d", view.Revision, h.agents.agents["edge-a"].DesiredRevision)
	}

	// A failed apply is reported with the node and its message.
	updated := webInput("edge-a", "", "http://media.example.com", "http://10.0.0.9:8096")
	if _, err := h.svc.Update(context.Background(), view.ID, updated); err != nil {
		t.Fatal(err)
	}
	h.fail("edge-a", "listen tcp :80: address already in use")
	failed := h.get(view.ID)
	if failed.Status != ServiceStatusFailed || !strings.Contains(failed.StatusReason, "address already in use") {
		t.Fatalf("failed apply status = %s (%s)", failed.Status, failed.StatusReason)
	}
}

func TestServiceCenterBlockedAndOfflineNodes(t *testing.T) {
	h := newServiceCenterHarness(t)
	old := h.agents.agents["edge-b"]
	old.Capabilities = []string{"http_rules"}
	h.agents.agents["edge-b"] = old
	result := h.create(webInput("edge-b", "", "http://old-agent.example.com", "http://10.0.0.8:8096"))
	if result.Service.Status != ServiceStatusBlocked || !strings.Contains(result.Service.StatusReason, "upgrade") {
		t.Fatalf("needs-upgrade node status = %s (%s)", result.Service.Status, result.Service.StatusReason)
	}
	if len(result.Warnings) == 0 || !strings.Contains(result.Warnings[0], "upgrade") {
		t.Fatalf("save on a gated node must warn: %#v", result.Warnings)
	}
	if node := result.Service.Nodes[0]; node.Blocked != "needs_upgrade" || node.State != ServiceNodeBlocked {
		t.Fatalf("node = %#v", node)
	}

	// Offline: probes keep their time and location but are marked stale.
	checkedAt := h.clock.Add(-time.Minute).Format(time.RFC3339Nano)
	h.probes.script["edge-a|http"] = map[string]any{"status": "http_status", "http_status_code": 401, "checked_at": checkedAt}
	web := h.create(webInput("edge-a", "home", "http://public.example.com", "http://198.51.100.20:8096"))
	h.applyAll()
	view := h.get(web.Service.ID)
	probe := findCheck(view, ServiceCheckProbe, "edge-a")
	if view.Status != ServiceStatusActive || probe == nil || probe.Stale || probe.CheckedAt != checkedAt || probe.Message != "HTTP 401" {
		t.Fatalf("online view status=%s probe=%#v", view.Status, probe)
	}
	h.setOffline("edge-a", true)
	offline := h.get(web.Service.ID)
	probe = findCheck(offline, ServiceCheckProbe, "edge-a")
	if probe == nil || !probe.Stale || probe.CheckedAt != checkedAt {
		t.Fatalf("offline probe not marked stale: %#v", probe)
	}
}

func TestServiceCenterRenameAndTagsDoNotProduceRevisions(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.probes.script["edge-a|tcp"] = map[string]any{"status": "connected", "latency_ms": 12}
	created := h.create(portInput("edge-a", "home", 2222, "198.51.100.7", 22))
	h.applyAll()
	commits := len(h.committer.commits)
	revision := h.stored(created.Service.ID).Revision

	name := "ssh jump"
	tags := []string{"ops"}
	patched, err := h.svc.Patch(context.Background(), created.Service.ID, ServicePatch{Name: &name, Tags: &tags})
	if err != nil {
		t.Fatal(err)
	}
	if len(h.committer.commits) != commits || patched.Operation != nil || patched.Service.Name != name {
		t.Fatalf("rename produced a revision: commits %d->%d op %#v", commits, len(h.committer.commits), patched.Operation)
	}
	// PUT with only the name changed is also revision-free.
	input := serviceInputFromService(h.stored(created.Service.ID))
	input.Name = "ssh jump 2"
	replaced, err := h.svc.Update(context.Background(), created.Service.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(h.committer.commits) != commits || replaced.Operation != nil || h.stored(created.Service.ID).Revision != revision {
		t.Fatalf("name-only PUT produced a revision: %d commits", len(h.committer.commits)-commits)
	}

	// Client check is recorded apart from system probes.
	confirmed, err := h.svc.Patch(context.Background(), created.Service.ID, ServicePatch{ClientCheck: &ServiceClientCheckInput{Confirmed: true, Note: "nc ok"}})
	if err != nil {
		t.Fatal(err)
	}
	if confirmed.Service.ClientCheck == nil || !confirmed.Service.ClientCheck.Confirmed || confirmed.Service.ClientCheck.ConfirmedAt == "" || len(h.committer.commits) != commits {
		t.Fatalf("client check = %#v", confirmed.Service.ClientCheck)
	}
	if probe := findCheck(confirmed.Service, ServiceCheckProbe, "edge-a"); probe == nil || probe.Status != ServiceCheckOK || probe.Stale {
		t.Fatalf("probe check = %#v", probe)
	}

	// A forwarding change makes earlier checks no longer applicable.
	input = serviceInputFromService(h.stored(created.Service.ID))
	input.Entry.ListenPort = 2223
	changed, err := h.svc.Update(context.Background(), created.Service.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Operation == nil {
		t.Fatal("listen port change did not produce a revision")
	}
	if changed.Service.ClientCheck == nil || !changed.Service.ClientCheck.Stale || changed.Service.ClientCheck.Confirmed {
		t.Fatalf("client check after change = %#v", changed.Service.ClientCheck)
	}
	if probe := findCheck(changed.Service, ServiceCheckProbe, "edge-a"); probe == nil || !probe.Stale {
		t.Fatalf("probe after config change not stale: %#v", probe)
	}
}

func TestServiceCenterBatchActionsAreIndependent(t *testing.T) {
	h := newServiceCenterHarness(t)
	first := h.create(webInput("edge-a", "", "http://one.example.com", "http://10.0.0.1:80"))
	second := h.create(webInput("edge-a", "", "http://two.example.com", "http://10.0.0.2:80"))
	h.applyAll()
	result, err := h.svc.Batch(context.Background(), ServiceBatchInput{Action: "disable", IDs: []int{first.Service.ID, second.Service.ID, 999}})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Items) != 3 || !result.Items[0].OK || !result.Items[1].OK || result.Items[2].OK {
		t.Fatalf("batch items = %#v", result.Items)
	}
	if h.stored(first.Service.ID).Enabled || h.stored(second.Service.ID).Enabled {
		t.Fatal("batch disable did not disable")
	}
	if result.Items[0].Service.Status != ServiceStatusDisabled || result.Items[0].Operation == nil {
		t.Fatalf("disabled item = %#v", result.Items[0])
	}
	if _, err := h.svc.Batch(context.Background(), ServiceBatchInput{Action: "explode", IDs: []int{1}}); err == nil {
		t.Fatal("unknown batch action accepted")
	}
	deleted, err := h.svc.Batch(context.Background(), ServiceBatchInput{Action: "delete", IDs: []int{first.Service.ID, second.Service.ID}})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range deleted.Items {
		if !item.OK || item.Service.Status != ServiceStatusDeleting {
			t.Fatalf("batch delete item = %#v", item)
		}
	}
}

func TestServiceCenterListPageFiltersAndSorts(t *testing.T) {
	h := newServiceCenterHarness(t)
	web := webInput("edge-a", "", "http://media.example.com", "http://10.0.0.8:8096")
	web.Tags = []string{"media"}
	h.create(web)
	h.create(portInput("edge-b", "", 2222, "10.0.0.9", 22))
	h.applyAll()
	page, err := h.svc.ListPage(context.Background(), ServiceListQuery{Kind: storage.ServiceKindPort})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].Kind != storage.ServiceKindPort || page.Counts["all"] != 2 || page.Counts[storage.ServiceKindWeb] != 1 {
		t.Fatalf("kind filter page = %#v", page)
	}
	page, err = h.svc.ListPage(context.Background(), ServiceListQuery{Q: "media.example", Tag: "media", Status: ServiceStatusActive})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || page.Items[0].Kind != storage.ServiceKindWeb {
		t.Fatalf("query page = %#v", page)
	}
	page, err = h.svc.ListPage(context.Background(), ServiceListQuery{AgentID: "edge-b", Sort: "-id", PageSize: 1})
	if err != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].EntryAgentID != "edge-b" {
		t.Fatalf("agent page = %#v err %v", page, err)
	}
	if page.Counts[ServiceStatusAttention] != 0 {
		t.Fatalf("all-healthy counts[attention] = %d, want 0", page.Counts[ServiceStatusAttention])
	}
}

func TestServiceCenterListPageAttentionFilterAndCounts(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.agents.agents["legacy"] = AgentSummary{ID: "legacy", Name: "legacy", Status: "online", Capabilities: nil}

	// 1. Healthy active web service (should NOT need attention)
	healthy := h.create(webInput("edge-a", "", "http://ok.example.com", "http://10.0.0.1:8080"))

	// 2. Disabled port service (should NOT need attention)
	disabledInput := portInput("edge-a", "", 2223, "10.0.0.2", 22)
	disabled := false
	disabledInput.Enabled = &disabled
	h.create(disabledInput)

	// 3. Failed port service (edge-b fails apply)
	failedSvc := h.create(portInput("edge-b", "", 2224, "10.0.0.3", 22))

	// 4. Blocked web service (legacy agent lacks service_snapshot_v2)
	blockedSvc := h.create(webInput("legacy", "", "http://blocked.example.com", "http://10.0.0.4:8080"))

	// 5. Degraded / certificate error HTTPS web service (real cert error observed via h.certs)
	h.certs.items = append(h.certs.items, ManagedCertificate{
		ID:        99,
		Domain:    "cert-err.example.com",
		Scope:     "domain",
		Usage:     "https",
		Enabled:   true,
		Status:    "error",
		LastError: "ACME HTTP-01 challenge failed",
	})
	certErrSvc := h.create(webInput("edge-a", "", "https://cert-err.example.com", "http://10.0.0.5:8080"))

	// 6. Cutover failure web service (parallel cutover from edge-a to edge-b where edge-b fails apply)
	cutoverErrSvc := h.create(webInput("edge-a", "", "http://cutover-err.example.com", "http://10.0.0.6:8080"))
	h.apply("edge-a", "home", "local")
	moved := webInput("edge-b", "", "http://cutover-err.example.com", "http://10.0.0.6:8080")
	moved.CutoverMode = storage.ServiceCutoverParallel
	if _, err := h.svc.Update(context.Background(), cutoverErrSvc.Service.ID, moved); err != nil {
		t.Fatalf("cutover update: %v", err)
	}
	h.apply("edge-a", "home", "local")
	h.fail("edge-b", "bind: address already in use")

	// Unfiltered page reports exact counts across all dimensions.
	allPage, err := h.svc.ListPage(context.Background(), ServiceListQuery{})
	if err != nil {
		t.Fatal(err)
	}
	if allPage.Counts["all"] != 6 || allPage.Counts[storage.ServiceKindWeb] != 4 || allPage.Counts[storage.ServiceKindPort] != 2 {
		t.Fatalf("unfiltered counts = %#v, want all=6 web=4 port=2", allPage.Counts)
	}
	if allPage.Counts[ServiceStatusAttention] != 4 {
		t.Fatalf("counts[attention] = %d, want 4 (counts=%#v)", allPage.Counts[ServiceStatusAttention], allPage.Counts)
	}

	// status=attention returns the 4 services needing attention; counts
	// follow every filter except kind, so all equals the attention set.
	attentionPage, err := h.svc.ListPage(context.Background(), ServiceListQuery{Status: ServiceStatusAttention})
	if err != nil {
		t.Fatal(err)
	}
	if attentionPage.Total != 4 || len(attentionPage.Items) != 4 {
		t.Fatalf("attention page total=%d len=%d, want 4", attentionPage.Total, len(attentionPage.Items))
	}
	if attentionPage.Counts["all"] != 4 || attentionPage.Counts[ServiceStatusAttention] != 4 {
		t.Fatalf("attention page counts = %#v", attentionPage.Counts)
	}
	gotIDs := make(map[int]bool, len(attentionPage.Items))
	for _, item := range attentionPage.Items {
		gotIDs[item.ID] = true
	}
	for _, wantID := range []int{failedSvc.Service.ID, blockedSvc.Service.ID, certErrSvc.Service.ID, cutoverErrSvc.Service.ID} {
		if !gotIDs[wantID] {
			t.Fatalf("attention page missing service #%d, got %v", wantID, gotIDs)
		}
	}
	if gotIDs[healthy.Service.ID] {
		t.Fatalf("attention page unexpectedly included healthy service #%d", healthy.Service.ID)
	}

	// Single-status filtering stays 100% compatible.
	failedOnly, err := h.svc.ListPage(context.Background(), ServiceListQuery{Status: ServiceStatusFailed})
	if err != nil {
		t.Fatal(err)
	}
	if failedOnly.Total != 1 || failedOnly.Items[0].ID != failedSvc.Service.ID {
		t.Fatalf("failed-only page = %#v", failedOnly)
	}
	activeOnly, err := h.svc.ListPage(context.Background(), ServiceListQuery{Status: ServiceStatusActive})
	if err != nil {
		t.Fatal(err)
	}
	if activeOnly.Total != 1 || activeOnly.Items[0].ID != healthy.Service.ID {
		t.Fatalf("active-only page = %#v", activeOnly)
	}

	// Direct boundary check for ServiceNeedsAttention.
	if ServiceNeedsAttention(ServiceView{Status: ServiceStatusActive}) {
		t.Fatal("active service without errors should not need attention")
	}
	if !ServiceNeedsAttention(ServiceView{Status: ServiceStatusPending, Certificate: &storage.ServiceCertificateState{State: "error"}}) {
		t.Fatal("pending service with cert error should need attention")
	}
	if !ServiceNeedsAttention(ServiceView{Status: ServiceStatusPending, Cutover: &ServiceCutoverView{LastError: "failed"}}) {
		t.Fatal("pending service with cutover error should need attention")
	}
}

func TestServiceCenterViewRedactsSecrets(t *testing.T) {
	h := newServiceCenterHarness(t)
	input := webInput("edge-a", "", "http://secure.example.com", "http://10.0.0.8:8096")
	input.Options.BasicAuth = &servicespec.BasicAuthInput{Enabled: true, Users: []servicespec.BasicAuthUserInput{{Username: "alice", Password: "s3cret"}}}
	created := h.create(input)
	stored := h.stored(created.Service.ID)
	if stored.Options.BasicAuth == nil || stored.Options.BasicAuth.Users[0].PasswordHash == "" {
		t.Fatalf("stored basic auth = %#v", stored.Options.BasicAuth)
	}
	encoded, _ := json.Marshal(created.Service)
	if strings.Contains(string(encoded), stored.Options.BasicAuth.Users[0].PasswordHash) || strings.Contains(string(encoded), "s3cret") {
		t.Fatalf("view leaks basic auth secrets: %s", encoded)
	}
	// Round-tripping the view keeps the stored hash.
	again := serviceInputFromService(stored)
	again.Backends = []storage.ServiceBackend{{URL: "http://10.0.0.9:8096"}}
	if _, err := h.svc.Update(context.Background(), created.Service.ID, again); err != nil {
		t.Fatal(err)
	}
	if got := h.stored(created.Service.ID).Options.BasicAuth.Users[0].PasswordHash; got != stored.Options.BasicAuth.Users[0].PasswordHash {
		t.Fatal("update without password changed the stored hash")
	}
}

func TestServiceCenterNotFound(t *testing.T) {
	h := newServiceCenterHarness(t)
	if _, err := h.svc.Get(context.Background(), 42); !errors.Is(err, ErrServiceNotFound) {
		t.Fatalf("get missing = %v", err)
	}
	if _, err := h.svc.Delete(context.Background(), 42); !errors.Is(err, ErrServiceNotFound) {
		t.Fatalf("delete missing = %v", err)
	}
}

func TestServiceCenterSearchIndexingAndMultiToken(t *testing.T) {
	h := newServiceCenterHarness(t)
	const dmitID = "5c2b3da7c826794ad6d1b6742fc80926"
	h.agents.agents[dmitID] = AgentSummary{
		ID:           dmitID,
		Name:         "dmit-us",
		Status:       "online",
		Capabilities: []string{serviceSnapshotV2Capability},
		LastSeenIPv4: "203.0.113.88",
	}

	webSvc := webInput(dmitID, "", "https://cpa.example.com", "http://127.0.0.1:8317")
	webSvc.Name = "Emby Cinema"
	webSvc.Tags = []string{"media"}
	webCreated := h.create(webSvc)

	portRangeSvc := portInput(dmitID, "", 30000, "192.168.1.20", 25565)
	portRangeSvc.Name = "Voice Range"
	portRangeSvc.Entry.Protocol = "udp"
	portRangeSvc.Entry.ListenPortEnd = 30100
	portRangeSvc.Entry.ListenMode = "tcp"
	portRangeCreated := h.create(portRangeSvc)

	sniSvc := portInput("edge-a", "", 8443, "10.0.0.5", 9443)
	sniSvc.Name = "SNI Stream"
	sniSvc.Entry.Protocol = "tcp"
	sniSvc.Entry.ListenMode = "tls_sni"
	sniSvc.Entry.SNIHosts = []string{"stream.example.com"}
	sniCreated := h.create(sniSvc)

	// Store a plugin-provider-backed web service directly so we test search indexing
	// without needing plugin runtime admission fixtures.
	pluginSvcID := 999
	h.store.services[pluginSvcID] = storage.Service{
		ID:           pluginSvcID,
		Kind:         storage.ServiceKindWeb,
		Name:         "Docker Web App",
		EntryAgentID: "edge-b",
		Enabled:      true,
		Entry:        storage.ServiceEntryPoint{FrontendURL: "https://app.example.com"},
		Backends: []storage.ServiceBackend{{
			Kind: pluginsdk.HTTPBackendKindPluginProvider,
			PluginProvider: &pluginsdk.HTTPPluginProviderRef{
				InstanceID: "docker-inst-42",
				ProviderID: "container-gateway",
			},
		}},
	}
	h.svc.invalidate()

	queryIDs := func(q string) []int {
		t.Helper()
		page, err := h.svc.ListPage(context.Background(), ServiceListQuery{Q: q, Page: 1, PageSize: 20})
		if err != nil {
			t.Fatalf("ListPage(%q): %v", q, err)
		}
		ids := make([]int, 0, len(page.Items))
		for _, item := range page.Items {
			ids = append(ids, item.ID)
		}
		sort.Ints(ids)
		return ids
	}

	assertMatch := func(q string, want ...int) {
		t.Helper()
		sort.Ints(want)
		got := queryIDs(q)
		if len(got) != len(want) {
			t.Fatalf("query %q: got IDs %v, want %v", q, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("query %q: got IDs %v, want %v", q, got, want)
			}
		}
	}

	// Node display name (not just raw UUID)
	assertMatch("dmit-us", webCreated.Service.ID, portRangeCreated.Service.ID)
	// Multi-token AND search: node name + service name
	assertMatch("dmit emby", webCreated.Service.ID)
	assertMatch("DMIT  8317", webCreated.Service.ID)
	assertMatch("dmit nonexistent")
	// Backend port & host:port
	assertMatch("25565", portRangeCreated.Service.ID)
	assertMatch("192.168.1.20:25565", portRangeCreated.Service.ID)
	assertMatch("dmit 192.168.1.20:25565", portRangeCreated.Service.ID)
	// ListenPortEnd, range, and protocol
	assertMatch("30100", portRangeCreated.Service.ID)
	assertMatch("30000-30100", portRangeCreated.Service.ID)
	assertMatch("udp 30100", portRangeCreated.Service.ID)
	// ListenMode
	assertMatch("tls_sni", sniCreated.Service.ID)
	assertMatch("edge-a tls_sni 9443", sniCreated.Service.ID)
	// PluginProvider IDs
	assertMatch("container-gateway", pluginSvcID)
	assertMatch("docker-inst-42", pluginSvcID)
	assertMatch("edge-b container-gateway", pluginSvcID)
}

// ---- full tier: real revision executor -------------------------------------

func TestServiceCenterRevisionCommitterOnSQLite(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed service center persistence runs in the full test tier")
	}
	t.Parallel()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := WithSystemMutationPrincipal(context.Background(), "system:test")
	if err := store.EnsureServicesSchema(ctx); err != nil {
		t.Fatal(err)
	}
	agents := &scAgents{agents: map[string]AgentSummary{"local": {ID: "local", Name: "local", IsLocal: true, Status: "online"}}}
	svc := NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{Store: store, Agents: agents})

	created, err := svc.Create(ctx, webInput("local", "", "http://media.example.com", "http://127.0.0.1:8096"))
	if err != nil {
		t.Fatal(err)
	}
	if created.Operation == nil || created.Operation.ID == "" || len(created.Operation.Agents) != 1 || created.Operation.Agents[0].DesiredRevision <= 0 {
		t.Fatalf("operation = %#v", created.Operation)
	}
	stored, found, err := store.GetService(ctx, created.Service.ID)
	if err != nil || !found {
		t.Fatalf("stored service found=%v err=%v", found, err)
	}
	if int64(stored.Revision) != created.Operation.Agents[0].DesiredRevision || stored.EntryToken == "" {
		t.Fatalf("stored revision %d token %q, operation %#v", stored.Revision, stored.EntryToken, created.Operation)
	}
	// Quota is consumed for the runtime entry like an http rule.
	quotaID := fmt.Sprintf("local:%d", stored.ID)
	if binding, err := store.GetResourceBinding(ctx, "http_rule", quotaID); err != nil || binding.ParentResourceID != "local" {
		t.Fatalf("quota binding = %#v err %v", binding, err)
	}
	// Without a principal the write is refused.
	if _, err := svc.Create(context.Background(), webInput("local", "", "http://other.example.com", "http://127.0.0.1:8098")); !errors.Is(err, ErrMutationPrincipalRequired) {
		t.Fatalf("create without principal = %v", err)
	}

	name := "media"
	renamed, err := svc.Patch(ctx, stored.ID, ServicePatch{Name: &name})
	if err != nil || renamed.Operation != nil {
		t.Fatalf("rename = %#v err %v", renamed.Operation, err)
	}
	stored, _, _ = store.GetService(ctx, stored.ID)
	input := serviceInputFromService(stored)
	input.Backends = []storage.ServiceBackend{{URL: "http://127.0.0.1:8097"}}
	updated, err := svc.Update(ctx, stored.ID, input)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Operation == nil || updated.Operation.Agents[0].DesiredRevision <= created.Operation.Agents[0].DesiredRevision {
		t.Fatalf("update operation = %#v", updated.Operation)
	}
	if got, _, _ := store.GetService(ctx, stored.ID); got.Name != "media" || got.Backends[0].URL != "http://127.0.0.1:8097" {
		t.Fatalf("updated service = %#v", got)
	}
	deleted, err := svc.Delete(ctx, stored.ID)
	if err != nil {
		t.Fatal(err)
	}
	if deleted.Service.Status != ServiceStatusDeleting || deleted.Service.Deletion.RequiredRevision["local"] <= 0 {
		t.Fatalf("delete = %s %#v", deleted.Service.Status, deleted.Service.Deletion)
	}
	if _, err := store.GetResourceBinding(ctx, "http_rule", quotaID); err == nil {
		t.Fatal("quota binding survived the delete")
	}
	// policy_ref is validated against the catalog inside the transaction.
	bad := webInput("local", "", "http://policy.example.com", "http://127.0.0.1:8099")
	bad.PolicyRef = &storage.PolicyRef{ID: "missing-policy"}
	_, err = svc.Create(ctx, bad)
	requireFieldError(t, err, "policy_ref")
}

// A port range resize keeps the allocation-backed public_port_count equal to
// the current range on the real quota store, and deletion releases it.
func TestServiceCenterPortRangeQuotaOnSQLite(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed quota accounting runs in the full test tier")
	}
	t.Parallel()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	ctx := WithSystemMutationPrincipal(context.Background(), "system:test")
	if err := store.EnsureServicesSchema(ctx); err != nil {
		t.Fatal(err)
	}
	agents := &scAgents{agents: map[string]AgentSummary{"local": {ID: "local", Name: "local", IsLocal: true, Status: "online"}}}
	svc := NewServiceService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, ServiceServiceDeps{Store: store, Agents: agents})
	ports := func() int64 {
		t.Helper()
		rows, err := store.ListQuotaUsage(ctx)
		if err != nil {
			t.Fatal(err)
		}
		total := int64(0)
		for _, row := range rows {
			if row.Metric == "public_port_count" {
				total += row.Current
			}
		}
		return total
	}
	input := portInput("local", "", 3000, "127.0.0.1", 22)
	input.Routing = storage.ServiceRouting{}
	input.Entry.ListenPortEnd = 3009
	created, err := svc.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if got := ports(); got != 10 {
		t.Fatalf("created range accounts %d ports, want 10", got)
	}
	for _, step := range []struct {
		end  int
		want int64
	}{{3004, 5}, {3019, 20}, {0, 1}} {
		stored, _, _ := store.GetService(ctx, created.Service.ID)
		next := serviceInputFromService(stored)
		next.Entry.ListenPortEnd = step.end
		if _, err := svc.Update(ctx, created.Service.ID, next); err != nil {
			t.Fatalf("resize to %d: %v", step.end, err)
		}
		if got := ports(); got != step.want {
			t.Fatalf("resize to %d accounts %d ports, want %d", step.end, got, step.want)
		}
	}
	if _, err := svc.Delete(ctx, created.Service.ID); err != nil {
		t.Fatal(err)
	}
	if got := ports(); got != 0 {
		t.Fatalf("deleted service still accounts %d ports", got)
	}
}

func TestServiceCenterTCPUDPLifecycleAndReclaim(t *testing.T) {
	h := newServiceCenterHarness(t)

	// 1. Preview tcp_udp service (single port).
	input := portInput("edge-a", "", 7777, "10.0.0.8", 7777)
	input.Entry.Protocol = storage.ServiceProtocolTCPUDP
	preview, err := h.svc.Preview(context.Background(), nil, input)
	if err != nil {
		t.Fatalf("Preview(tcp_udp) error = %v", err)
	}
	if !preview.Valid {
		t.Fatalf("Preview(tcp_udp) invalid: %+v", preview.Errors)
	}

	// 2. Create allocates distinct SecondaryEntryID and compiles TCP + UDP L4 rules.
	created := h.create(input)
	stored := h.stored(created.Service.ID)
	if stored.State.SecondaryEntryID <= 0 || stored.State.SecondaryEntryID == stored.ID {
		t.Fatalf("expected distinct positive secondary_entry_id, got id=%d secondary=%d", stored.ID, stored.State.SecondaryEntryID)
	}
	rows, err := storage.CompileServiceRows(stored)
	if err != nil {
		t.Fatalf("CompileServiceRows() error = %v", err)
	}
	if len(rows.L4Rules) != 2 || rows.L4Rules[0].Protocol != "tcp" || rows.L4Rules[1].Protocol != "udp" {
		t.Fatalf("compiled tcp_udp rows = %+v", rows.L4Rules)
	}

	// 3. Another service colliding on TCP OR UDP port 7777 must be rejected.
	udpConflict := portInput("edge-a", "", 7777, "10.0.0.9", 7777)
	udpConflict.Entry.Protocol = "udp"
	if _, err := h.svc.Create(context.Background(), udpConflict); !errors.Is(err, servicespec.ErrConflict) {
		t.Fatalf("expected conflict for UDP on occupied tcp_udp port, got %v", err)
	}
	tcpConflict := portInput("edge-a", "", 7777, "10.0.0.9", 7777)
	tcpConflict.Entry.Protocol = "tcp"
	if _, err := h.svc.Create(context.Background(), tcpConflict); !errors.Is(err, servicespec.ErrConflict) {
		t.Fatalf("expected conflict for TCP on occupied tcp_udp port, got %v", err)
	}

	// 4. Switching back to TCP reclaims SecondaryEntryID and frees UDP port 7777.
	downgrade := serviceInputFromService(stored)
	downgrade.Entry.Protocol = "tcp"
	if _, err := h.svc.Update(context.Background(), stored.ID, downgrade); err != nil {
		t.Fatalf("Update(tcp_udp -> tcp) error = %v", err)
	}
	afterDowngrade := h.stored(stored.ID)
	if afterDowngrade.State.SecondaryEntryID != 0 {
		t.Fatalf("SecondaryEntryID was not reclaimed: %d", afterDowngrade.State.SecondaryEntryID)
	}
	if _, err := h.svc.Create(context.Background(), udpConflict); err != nil {
		t.Fatalf("UDP port 7777 should be free after switching primary service to TCP: %v", err)
	}
}

func TestServiceCenterObservabilityTransportHintAndWindowsListenError(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.agents.agents["edge-a"] = AgentSummary{
		ID:           "edge-a",
		Name:         "Win Edge",
		Platform:     "windows-amd64",
		Status:       "online",
		LastSeenIPv4: "203.0.113.50",
		Capabilities: []string{serviceSnapshotV2Capability},
	}
	h.store.listeners = append(h.store.listeners, storage.RelayListenerRow{
		ID:                42,
		AgentID:           "home",
		Name:              "home-relay",
		ListenHost:        "0.0.0.0",
		ListenPort:        9443,
		PublicHost:        "203.0.113.60",
		PublicPort:        9443,
		Enabled:           true,
		TLSMode:           "pki_mtls",
		TransportMode:     "tls_tcp",
		RelayAcceleration: false,
		Revision:          1,
	})

	input := webInput("edge-a", "home", "https://app.example.com", "http://127.0.0.1:8096")
	input.Routing = storage.ServiceRouting{PathMode: storage.ServicePathRelay, RelayLayers: [][]int{{42}}}
	created := h.create(input)

	// Record high-latency probe on the stored service.
	svc := h.stored(created.Service.ID)
	svc.State.Probes = []storage.ServiceProbe{{
		AgentID:           "home",
		Target:            "http://127.0.0.1:8096",
		Mode:              "http",
		Purpose:           serviceProbePurposeBackend,
		Status:            "http_status",
		HTTPStatusCode:    200,
		LatencyMs:         240,
		PublishedRevision: svc.Revision,
	}}
	h.store.services[svc.ID] = svc

	// Simulate Windows WSAEACCES listen failure on edge-a.
	h.fail("edge-a", "listen tcp 0.0.0.0:443: bind: An attempt was made to access a socket in a way forbidden by its access permissions. (WSAEACCES)")

	view := h.get(created.Service.ID)
	if view.EntryAgentPlatform != "windows-amd64" {
		t.Fatalf("EntryAgentPlatform = %q, want windows-amd64", view.EntryAgentPlatform)
	}
	if view.Path.TransportMode != "tls_tcp" || view.Path.RelayAcceleration {
		t.Fatalf("path transport = %+v", view.Path)
	}
	if view.ObservedRTTMs == nil || *view.ObservedRTTMs != 240 {
		t.Fatalf("ObservedRTTMs = %v, want 240", view.ObservedRTTMs)
	}
	if view.PerformanceHint == nil || view.PerformanceHint.Code != "relay_tcp_weak_network" || view.PerformanceHint.RecommendedMode != "quic" || view.PerformanceHint.ListenerID != 42 {
		t.Fatalf("PerformanceHint = %+v", view.PerformanceHint)
	}
	if view.ListenError == nil || view.ListenError.Code != "windows_port_reserved_or_denied" || !strings.Contains(view.ListenError.Command, "excludedportrange") {
		t.Fatalf("ListenError = %+v", view.ListenError)
	}

	hasAction := func(action string) bool {
		for _, r := range view.Remediations {
			if r.Action == action {
				return true
			}
		}
		return false
	}
	for _, wantAction := range []string{"copy_command", "retry_apply", "switch_relay_transport", "enable_relay_acceleration"} {
		if !hasAction(wantAction) {
			t.Fatalf("missing remediation action %q in %+v", wantAction, view.Remediations)
		}
	}

	// Verify Windows HTTP.sys port 80/443 classification.
	httpSysErr := ClassifyServiceListenError("edge-a", "windows-amd64", "listen tcp 0.0.0.0:443: bind: Only one usage of each socket address (protocol/network address/port) is normally permitted.", 443)
	if httpSysErr == nil || httpSysErr.Code != "windows_port_in_use_http_sys" || !strings.Contains(httpSysErr.Command, "netstat -ano") {
		t.Fatalf("httpSysErr = %+v", httpSysErr)
	}

	// Switch listener to QUIC + acceleration and verify view reflects it.
	h.store.listeners[0].TransportMode = "quic"
	h.store.listeners[0].RelayAcceleration = true
	h.applyAll()
	updatedView := h.get(created.Service.ID)
	if updatedView.Path.TransportMode != "quic" || !updatedView.Path.RelayAcceleration {
		t.Fatalf("updated path transport = %+v, want quic + relay_acceleration", updatedView.Path)
	}
}

func TestBackupRestoreRoundTripTCPUDPServices(t *testing.T) {
	ctx := backupTestContext()
	srcCfg := newBackupTestConfig(t)
	srcStore := newBackupTestStore(t, srcCfg)
	if err := srcStore.SaveAgent(ctx, storage.AgentRow{
		ID: "edge-a", Name: "edge-a", AgentToken: "token-edge-a", Platform: "linux-amd64",
		Version: "2.0.0", TagsJSON: `[]`, CapabilitiesJSON: backupTestCapabilities(),
	}); err != nil {
		t.Fatalf("SaveAgent() error = %v", err)
	}
	if err := srcStore.SaveEgressProfiles(ctx, []storage.EgressProfileRow{{
		ID: 5, Name: "socks-out", Type: "socks", ProxyURL: "socks5://127.0.0.1:1080", Enabled: true, Revision: 1,
	}}); err != nil {
		t.Fatalf("SaveEgressProfiles() error = %v", err)
	}
	egressID := 5
	srcServices := []storage.Service{
		{
			ID:           10,
			Kind:         storage.ServiceKindPort,
			Name:         "Game Direct Dual",
			EntryAgentID: "edge-a",
			Enabled:      true,
			Entry: storage.ServiceEntryPoint{
				Protocol:        storage.ServiceProtocolTCPUDP,
				ListenHost:      "0.0.0.0",
				ListenPort:      7000,
				ListenPortEnd:   7001,
				BackendPortMode: "offset",
			},
			Backends: []storage.ServiceBackend{{Host: "10.0.0.10", Port: 7000}},
			Routing:  storage.ServiceRouting{PathMode: storage.ServicePathDirect},
			Revision: 1,
			State:    storage.ServiceState{SecondaryEntryID: 11},
		},
		{
			ID:              20,
			Kind:            storage.ServiceKindPort,
			Name:            "Game Egress Dual",
			EntryAgentID:    "edge-a",
			Enabled:         true,
			EgressProfileID: &egressID,
			Entry: storage.ServiceEntryPoint{
				Protocol:   storage.ServiceProtocolTCPUDP,
				ListenHost: "0.0.0.0",
				ListenPort: 7100,
			},
			Backends: []storage.ServiceBackend{{Host: "10.0.0.20", Port: 7100}},
			Routing:  storage.ServiceRouting{PathMode: storage.ServicePathDirect},
			Revision: 2,
			State:    storage.ServiceState{SecondaryEntryID: 21},
		},
	}
	if err := srcStore.SaveServices(ctx, srcServices); err != nil {
		t.Fatalf("SaveServices() error = %v", err)
	}

	archive, _, err := newBackupTestService(srcCfg, srcStore).Export(ctx)
	if err != nil {
		t.Fatalf("Export() error = %v", err)
	}

	// Restore into an empty target store and into a store where ID 11 is already occupied.
	for _, tc := range []struct {
		name           string
		occupyID       int
		wantDistinctOf int
	}{
		{name: "empty target preserves distinct secondary ids"},
		{name: "occupied secondary id reallocates cleanly", occupyID: 11, wantDistinctOf: 11},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dstCfg := newBackupTestConfig(t)
			dstStore := newBackupTestStore(t, dstCfg)
			if tc.occupyID > 0 {
				if err := dstStore.SaveAgent(ctx, storage.AgentRow{
					ID: "edge-a", Name: "edge-a", AgentToken: "token-edge-a", Platform: "linux-amd64",
					Version: "2.0.0", TagsJSON: `[]`, CapabilitiesJSON: backupTestCapabilities(),
				}); err != nil {
					t.Fatal(err)
				}
				if err := dstStore.SaveServices(ctx, []storage.Service{{
					ID:           tc.occupyID,
					Kind:         storage.ServiceKindPort,
					Name:         "Existing TCP",
					EntryAgentID: "edge-a",
					Enabled:      true,
					Entry: storage.ServiceEntryPoint{
						Protocol:   storage.ServiceProtocolTCP,
						ListenHost: "0.0.0.0",
						ListenPort: 9999,
					},
					Backends: []storage.ServiceBackend{{Host: "10.0.0.99", Port: 9999}},
					Routing:  storage.ServiceRouting{PathMode: storage.ServicePathDirect},
					Revision: 1,
				}}); err != nil {
					t.Fatal(err)
				}
			}

			dstBackup := newBackupTestService(dstCfg, dstStore)
			preview, err := dstBackup.Preview(ctx, archive)
			if err != nil {
				t.Fatalf("Preview() error = %v", err)
			}
			if preview.Summary.Imported.Services != 2 || preview.Summary.SkippedInvalid.Services != 0 || preview.Summary.SkippedConflict.Services != 0 {
				t.Fatalf("Preview() unexpected summary: %+v", preview)
			}

			res, err := dstBackup.Import(ctx, archive)
			if err != nil {
				t.Fatalf("Import() error = %v", err)
			}
			if res.Summary.Imported.Services != 2 || res.Summary.SkippedInvalid.Services != 0 || res.Summary.SkippedConflict.Services != 0 {
				t.Fatalf("Import() unexpected summary: %+v", res)
			}

			restored, err := dstStore.ListServices(ctx)
			if err != nil {
				t.Fatalf("ListServices() error = %v", err)
			}
			foundDual := 0
			usedIDs := map[int]bool{}
			for _, svc := range restored {
				if usedIDs[svc.ID] {
					t.Fatalf("duplicate service id %d", svc.ID)
				}
				usedIDs[svc.ID] = true
				if svc.Entry.Protocol == storage.ServiceProtocolTCPUDP {
					foundDual++
					if svc.State.SecondaryEntryID <= 0 || svc.State.SecondaryEntryID == svc.ID {
						t.Fatalf("restored tcp_udp service %q invalid secondary_entry_id: id=%d secondary=%d", svc.Name, svc.ID, svc.State.SecondaryEntryID)
					}
					if tc.wantDistinctOf > 0 && svc.State.SecondaryEntryID == tc.wantDistinctOf {
						t.Fatalf("restored tcp_udp service %q reused occupied id %d", svc.Name, tc.wantDistinctOf)
					}
					if usedIDs[svc.State.SecondaryEntryID] {
						t.Fatalf("duplicate secondary_entry_id %d", svc.State.SecondaryEntryID)
					}
					usedIDs[svc.State.SecondaryEntryID] = true
					compiled, err := storage.CompileServiceRows(svc)
					if err != nil {
						t.Fatalf("CompileServiceRows(%q) error = %v", svc.Name, err)
					}
					if len(compiled.L4Rules) != 2 || compiled.L4Rules[0].Protocol != "tcp" || compiled.L4Rules[1].Protocol != "udp" {
						t.Fatalf("compiled L4 rules for %q = %+v", svc.Name, compiled.L4Rules)
					}
					if svc.Name == "Game Egress Dual" && (svc.EgressProfileID == nil || *svc.EgressProfileID <= 0) {
						t.Fatalf("Game Egress Dual lost egress_profile_id: %+v", svc)
					}
				}
			}
			if foundDual != 2 {
				t.Fatalf("restored tcp_udp service count = %d, want 2 (all=%+v)", foundDual, restored)
			}
			// Subsequent ListL4Rules compilation must succeed cleanly with all rules present.
			l4Rows, err := dstStore.ListL4Rules(ctx, "edge-a")
			if err != nil {
				t.Fatalf("ListL4Rules() failed after restore: %v", err)
			}
			wantL4 := 4
			if tc.occupyID > 0 {
				wantL4 = 5
			}
			if len(l4Rows) != wantL4 {
				t.Fatalf("ListL4Rules() count = %d, want %d", len(l4Rows), wantL4)
			}
		})
	}
}

func TestTCPUDPTrafficSummingTopRulesAndSummary(t *testing.T) {
	f := newTrafficBatchFixture(t)
	ctx := context.Background()
	if err := f.store.SaveAgent(ctx, storage.AgentRow{ID: "edge-a", Name: "Edge A", AgentToken: "tok-a"}); err != nil {
		t.Fatal(err)
	}
	dual := storage.Service{
		ID:           10,
		Kind:         storage.ServiceKindPort,
		Name:         "Game Server",
		EntryAgentID: "edge-a",
		Enabled:      true,
		Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolTCPUDP, ListenHost: "0.0.0.0", ListenPort: 7777},
		Backends:     []storage.ServiceBackend{{Host: "10.0.0.1", Port: 7777}},
		Routing:      storage.ServiceRouting{PathMode: storage.ServicePathDirect},
		Revision:     1,
		State:        storage.ServiceState{SecondaryEntryID: 11},
	}
	other := storage.Service{
		ID:           20,
		Kind:         storage.ServiceKindPort,
		Name:         "Hidden Dual",
		EntryAgentID: "edge-a",
		Enabled:      true,
		Entry:        storage.ServiceEntryPoint{Protocol: storage.ServiceProtocolTCPUDP, ListenHost: "0.0.0.0", ListenPort: 8888},
		Backends:     []storage.ServiceBackend{{Host: "10.0.0.2", Port: 8888}},
		Routing:      storage.ServiceRouting{PathMode: storage.ServicePathDirect},
		Revision:     2,
		State:        storage.ServiceState{SecondaryEntryID: 21},
	}
	if err := f.store.SaveServices(ctx, []storage.Service{dual, other}); err != nil {
		t.Fatal(err)
	}

	// Primary TCP (10): 300 RX + 30 TX = 330; Secondary UDP (11): 200 RX + 20 TX = 220; Total = 550.
	f.bucket(t, "edge-a", storage.ServiceTrafficScopeType, "10", dec(10, 8), 300, 30)
	f.bucket(t, "edge-a", storage.ServiceTrafficScopeType, "11", dec(10, 8), 200, 20)
	// Hidden dual (20 + 21): 100 + 50 = 150.
	f.bucket(t, "edge-a", storage.ServiceTrafficScopeType, "20", dec(10, 8), 80, 20)
	f.bucket(t, "edge-a", storage.ServiceTrafficScopeType, "21", dec(10, 8), 40, 10)

	// 1. ServiceTraffic sums primary + secondary without double-counting ServiceID.
	gotTraffic, err := f.svc.ServiceTraffic(ctx, []ServiceTrafficRef{
		{ServiceID: 10, EntryAgentID: "edge-a", EntryIDs: storage.ServiceRuntimeEntryIDs(dual)},
	})
	if err != nil {
		t.Fatalf("ServiceTraffic() error = %v", err)
	}
	if gotTraffic[10].UsedBytes != 550 {
		t.Fatalf("ServiceTraffic[10].UsedBytes = %d, want 550", gotTraffic[10].UsedBytes)
	}

	// 2. trafficServiceNames maps both 10 and 11 to "Game Server".
	names := f.svc.trafficServiceNames(ctx)
	if names["10"] != "Game Server" || names["11"] != "Game Server" {
		t.Fatalf("trafficServiceNames = %+v, want both 10 and 11 mapped to Game Server", names)
	}

	// 3. Aggregate top rules merges TCP (10) + UDP (11) into one rule under service ID 10 with no orphan #11.
	agg, err := f.svc.Aggregate(ctx, "edge-a", "day", map[string]string{"edge-a": "Edge A"})
	if err != nil {
		t.Fatalf("Aggregate() error = %v", err)
	}
	if len(agg.TopRules) != 2 {
		t.Fatalf("TopRules len = %d, want 2 (merged dual services): %+v", len(agg.TopRules), agg.TopRules)
	}
	if agg.TopRules[0].ScopeID != "10" || agg.TopRules[0].Label != "Game Server (#10)" || agg.TopRules[0].AccountedBytes != 550 {
		t.Fatalf("TopRules[0] = %+v, want ScopeID=10 Label='Game Server (#10)' AccountedBytes=550", agg.TopRules[0])
	}

	// 4. Restricted caller seeing only service 10 sees merged 550 bytes and never sees hidden service 20/21.
	restrictedCtx := WithVisibleTrafficServices(ctx, []int{10, 11})
	restrictedAgg, err := f.svc.Aggregate(restrictedCtx, "edge-a", "day", map[string]string{"edge-a": "Edge A"})
	if err != nil {
		t.Fatalf("restricted Aggregate() error = %v", err)
	}
	if len(restrictedAgg.TopRules) != 1 || restrictedAgg.TopRules[0].ScopeID != "10" || restrictedAgg.TopRules[0].AccountedBytes != 550 {
		t.Fatalf("restricted TopRules = %+v", restrictedAgg.TopRules)
	}

	// 5. Per-agent Summary merges SecondaryEntryID into owning service.ID in Summary.Services.
	summary, err := f.svc.Summary(restrictedCtx, "edge-a")
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}
	if len(summary.Services) != 1 || summary.Services[0].ScopeID != "10" || summary.Services[0].AccountedBytes != 550 {
		t.Fatalf("Summary.Services = %+v, want single merged entry for scope 10 with 550 bytes", summary.Services)
	}

	// 6. Per-service Trend merges TCP+UDP overlapping buckets and includes UDP-only buckets
	// sorted by BucketStart under canonical ScopeID, whether queried by service ID or legacy SecondaryEntryID.
	f.bucket(t, "edge-a", storage.ServiceTrafficScopeType, "11", dec(10, 7), 60, 15)
	f.bucket(t, "edge-a", storage.ServiceTrafficScopeType, "11", dec(10, 9), 70, 25)
	trendFrom := dec(10, 0).Format(time.RFC3339)
	trendTo := dec(11, 0).Format(time.RFC3339)

	for _, tc := range []struct {
		name      string
		scopeType string
		scopeID   string
	}{
		{name: "primary service id", scopeType: storage.ServiceTrafficScopeType, scopeID: "10"},
		{name: "secondary entry id", scopeType: storage.ServiceTrafficScopeType, scopeID: "11"},
		{name: "legacy l4_rule secondary id", scopeType: "l4_rule", scopeID: "11"},
	} {
		points, err := f.svc.Trend(ctx, TrafficTrendQuery{
			AgentID:     "edge-a",
			ScopeType:   tc.scopeType,
			ScopeID:     tc.scopeID,
			Granularity: "hour",
			From:        trendFrom,
			To:          trendTo,
		})
		if err != nil {
			t.Fatalf("Trend(%s) error = %v", tc.name, err)
		}
		if len(points) != 3 {
			t.Fatalf("Trend(%s) len = %d, want 3: %+v", tc.name, len(points), points)
		}
		want := []struct {
			bucketStart string
			rx          uint64
			tx          uint64
			accounted   uint64
		}{
			{bucketStart: dec(10, 7).Format(time.RFC3339), rx: 60, tx: 15, accounted: 75},
			{bucketStart: dec(10, 8).Format(time.RFC3339), rx: 500, tx: 50, accounted: 550},
			{bucketStart: dec(10, 9).Format(time.RFC3339), rx: 70, tx: 25, accounted: 95},
		}
		for i, w := range want {
			p := points[i]
			if p.ScopeType != storage.ServiceTrafficScopeType || p.ScopeID != "10" ||
				p.BucketStart != w.bucketStart || p.RXBytes != w.rx || p.TXBytes != w.tx || p.AccountedBytes != w.accounted {
				t.Fatalf("Trend(%s)[%d] = %+v, want ScopeType=%q ScopeID=10 BucketStart=%s RX=%d TX=%d Accounted=%d",
					tc.name, i, p, storage.ServiceTrafficScopeType, w.bucketStart, w.rx, w.tx, w.accounted)
			}
		}
	}

	// 7. Recompute AccountedBytes consistently with accounting direction after merging RX/TX.
	if err := f.store.SaveTrafficPolicy(ctx, storage.AgentTrafficPolicyRow{
		AgentID:       "edge-a",
		Direction:     "max",
		CycleStartDay: 1,
	}); err != nil {
		t.Fatal(err)
	}
	f.bucket(t, "edge-a", storage.ServiceTrafficScopeType, "10", dec(10, 10), 300, 30)
	f.bucket(t, "edge-a", storage.ServiceTrafficScopeType, "11", dec(10, 10), 20, 400)
	maxPoints, err := f.svc.Trend(ctx, TrafficTrendQuery{
		AgentID:     "edge-a",
		ScopeType:   storage.ServiceTrafficScopeType,
		ScopeID:     "10",
		Granularity: "hour",
		From:        dec(10, 10).Format(time.RFC3339),
		To:          dec(10, 11).Format(time.RFC3339),
	})
	if err != nil {
		t.Fatalf("Trend(direction=max) error = %v", err)
	}
	if len(maxPoints) != 1 || maxPoints[0].ScopeID != "10" || maxPoints[0].RXBytes != 320 || maxPoints[0].TXBytes != 430 || maxPoints[0].AccountedBytes != 430 {
		t.Fatalf("Trend(direction=max) = %+v, want single merged point RX=320 TX=430 Accounted=430", maxPoints)
	}
}

func TestClassifyServiceListenErrorPrefersExplicitPort(t *testing.T) {
	t.Run("prefers explicit port 80 over caller fallback 443 on Windows HTTPS redirect", func(t *testing.T) {
		got := ClassifyServiceListenError(
			"win-edge",
			"windows-amd64",
			"listen tcp 0.0.0.0:80: bind: Only one usage of each socket address (protocol/network address/port) is normally permitted.",
			443,
		)
		if got == nil || got.Code != "windows_port_in_use_http_sys" || got.Port != 80 || got.Command != "netstat -ano | findstr :80" {
			t.Fatalf("got = %+v, want port 80 windows_port_in_use_http_sys", got)
		}
	})

	t.Run("prefers explicit mid-range IPv6 port over range start fallback on Linux", func(t *testing.T) {
		got := ClassifyServiceListenError(
			"edge-a",
			"linux-amd64",
			"listen tcp [::]:7005: bind: address already in use",
			7000,
		)
		if got == nil || got.Code != "port_in_use" || got.Port != 7005 || got.Command != "ss -tulpn | grep :7005" {
			t.Fatalf("got = %+v, want port 7005 port_in_use", got)
		}
	})

	t.Run("ignores timestamps and non-address colons and keeps caller fallback port", func(t *testing.T) {
		got := ClassifyServiceListenError(
			"win-edge",
			"windows-amd64",
			"2026-12-21T16:40:14Z WSAEADDRINUSE:10048 Only one usage of each socket address is normally permitted",
			8443,
		)
		if got == nil || got.Code != "windows_port_in_use" || got.Port != 8443 || got.Command != "netstat -ano | findstr :8443" {
			t.Fatalf("got = %+v, want fallback port 8443 windows_port_in_use", got)
		}
	})
}
