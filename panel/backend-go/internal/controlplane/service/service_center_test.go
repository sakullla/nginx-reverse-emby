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

	// Restore over an existing TCP service that owns a secondary ID from the backup.
	const occupiedID = 11
	dstCfg := newBackupTestConfig(t)
	dstStore := newBackupTestStore(t, dstCfg)
	if err := dstStore.SaveAgent(ctx, storage.AgentRow{
		ID: "edge-a", Name: "edge-a", AgentToken: "token-edge-a", Platform: "linux-amd64",
		Version: "2.0.0", TagsJSON: `[]`, CapabilitiesJSON: backupTestCapabilities(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := dstStore.SaveServices(ctx, []storage.Service{{
		ID:           occupiedID,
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
			if svc.State.SecondaryEntryID == occupiedID {
				t.Fatalf("restored tcp_udp service %q reused occupied id %d", svc.Name, occupiedID)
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
	if len(l4Rows) != 5 {
		t.Fatalf("restored rules = %d, want 2 TCP/UDP pairs and the existing TCP rule", len(l4Rows))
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
