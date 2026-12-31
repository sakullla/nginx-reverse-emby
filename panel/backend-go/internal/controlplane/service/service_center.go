package service

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicespec"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

// Overall service states shown to users (R7). A service is active only when
// every node that has to run its configuration applied it and the
// certificate (https) is ready.
const (
	ServiceStatusActive   = "active"
	ServiceStatusPending  = "pending"
	ServiceStatusDegraded = "degraded"
	ServiceStatusFailed   = "failed"
	ServiceStatusDisabled = "disabled"
	ServiceStatusBlocked  = "blocked"
	ServiceStatusDeleting = "deleting"
	ServiceStatusDeleted  = "deleted"
	// Query-only groups. Each service keeps its individual observed status.
	ServiceStatusImpaired  = "impaired"
	ServiceStatusAttention = "attention"
)

// Batch actions accepted by ServiceService.Batch.
const (
	ServiceBatchEnable  = "enable"
	ServiceBatchDisable = "disable"
	ServiceBatchDelete  = "delete"
)

const (
	// serviceSnapshotV2Capability gates remote agents: without it an agent
	// cannot receive service configuration and its changes stay blocked.
	serviceSnapshotV2Capability = "service_snapshot_v2"
	serviceReplayResourceField  = "service"
	serviceProbeTimeout         = 8 * time.Second
	serviceProbeTaskType        = "probe_backend_reachability"
)

var ErrServiceNotFound = errors.New("service not found")

// ServiceInput is a complete service definition submitted on create (POST)
// and replace (PUT). Control-plane owned values (state, entry token,
// revision, managed listener) are never taken from input.
type ServiceInput struct {
	Kind             string                    `json:"kind"`
	Name             string                    `json:"name,omitempty"`
	EntryAgentID     string                    `json:"entry_agent_id"`
	ServiceAgentID   string                    `json:"service_agent_id,omitempty"`
	Enabled          *bool                     `json:"enabled,omitempty"`
	Tags             []string                  `json:"tags,omitempty"`
	Entry            storage.ServiceEntryPoint `json:"entry"`
	Backends         []storage.ServiceBackend  `json:"backends"`
	LoadBalancing    storage.LoadBalancing     `json:"load_balancing"`
	Routing          storage.ServiceRouting    `json:"routing"`
	Options          ServiceOptionsInput       `json:"options"`
	PolicyRef        *storage.PolicyRef        `json:"policy_ref,omitempty"`
	EgressProfileID  *int                      `json:"egress_profile_id,omitempty"`
	AccessLogEnabled *bool                     `json:"access_log_enabled,omitempty"`
	// CutoverMode selects how a cross-node entry move is applied: replace
	// (default) retires the old entry automatically once the new one is
	// live; parallel keeps both until cutover/complete.
	CutoverMode string `json:"cutover_mode,omitempty"`
}

// ServiceOptionsInput carries advanced options. Basic auth takes plaintext
// passwords (an empty password keeps the stored hash); proxy_redirect and
// pass_proxy_headers fall back to their defaults (create) or stored values
// (update) when omitted.
type ServiceOptionsInput struct {
	storage.ServiceOptions
	BasicAuth        *servicespec.BasicAuthInput `json:"basic_auth,omitempty"`
	ProxyRedirect    *bool                       `json:"proxy_redirect,omitempty"`
	PassProxyHeaders *bool                       `json:"pass_proxy_headers,omitempty"`
}

// ServicePatch changes single fields. Name, tags and client_check never
// produce a revision; enabled does.
type ServicePatch struct {
	Name        *string                  `json:"name,omitempty"`
	Tags        *[]string                `json:"tags,omitempty"`
	Enabled     *bool                    `json:"enabled,omitempty"`
	ClientCheck *ServiceClientCheckInput `json:"client_check,omitempty"`
}

// ServiceClientCheckInput records the user's own client access result. It is
// kept apart from system probes.
type ServiceClientCheckInput struct {
	Confirmed bool   `json:"confirmed"`
	Note      string `json:"note,omitempty"`
}

type ServiceBatchInput struct {
	PlanTokens map[int]string `json:"plan_tokens,omitempty"`
	Versions   map[int]string `json:"versions,omitempty"`
	Action     string         `json:"action"`
	IDs        []int          `json:"ids"`
}

type ServiceBatchItem struct {
	ID        int                      `json:"id"`
	OK        bool                     `json:"ok"`
	Error     string                   `json:"error,omitempty"`
	Fields    []servicespec.FieldError `json:"fields,omitempty"`
	Service   *ServiceView             `json:"service,omitempty"`
	Operation *ServiceOperation        `json:"operation,omitempty"`
}

type ServiceBatchResult struct {
	Action string             `json:"action"`
	Items  []ServiceBatchItem `json:"items"`
}

// ServiceOperation is the revision operation a write produced. Writes that
// change no runtime configuration (name, tags, client check) have none.
type ServiceOperation struct {
	ID     string                  `json:"id"`
	Kind   string                  `json:"kind"`
	Status string                  `json:"status,omitempty"`
	NoOp   bool                    `json:"no_op,omitempty"`
	Agents []ServiceOperationAgent `json:"agents"`
}

type ServiceOperationAgent struct {
	AgentID         string `json:"agent_id"`
	DesiredRevision int64  `json:"desired_revision"`
}

// ServiceMutationResult is returned by every write.
type ServiceMutationResult struct {
	ChangeID  string            `json:"change_id,omitempty"`
	Replayed  bool              `json:"replayed,omitempty"`
	Service   ServiceView       `json:"service"`
	Operation *ServiceOperation `json:"operation,omitempty"`
	Plan      *ServicePlan      `json:"plan,omitempty"`
	Warnings  []string          `json:"warnings,omitempty"`
}

// ServiceListQuery filters, sorts and pages the service list.
//
// AgentID matches the entry node only (R13); ViaAgentID matches a service
// whose entry, service node or any path node is the agent (the meaning
// agent_id had before). EgressProfileID and RelayListenerID select the
// services using that profile or listener; RelayListenerIDs (with
// RelayListenerID) selects the services using any of the listeners. Facets
// names extra aggregates to return (ServiceFacetTags). Visible, when set, hides the services a
// restricted caller may not see before anything is counted.
type ServiceListQuery struct {
	Kind             string
	AgentID          string
	ViaAgentID       string
	Status           string
	Tag              string
	Q                string
	EgressProfileID  int
	RelayListenerID  int
	RelayListenerIDs []int
	Page             int
	PageSize         int
	Sort             string
	Facets           []string
	Visible          func(ServiceView) (bool, error)
}

// ServiceListPage is one page of services. Counts (all, web, port,
// impaired, attention) follow every filter except kind; Facets["tags"] maps each tag
// to its count over every filter except tag.
type ServiceListPage struct {
	Items    []ServiceView             `json:"items"`
	Total    int                       `json:"total"`
	Page     int                       `json:"page"`
	PageSize int                       `json:"page_size"`
	Counts   map[string]int            `json:"counts"`
	Facets   map[string]map[string]int `json:"facets,omitempty"`
}

// serviceCenterStore is the persistence ServiceService needs outside the
// revision mutation (reads, metadata-only writes, final row removal).
type serviceCenterStore interface {
	ListServices(context.Context) ([]storage.Service, error)
	GetService(context.Context, int) (storage.Service, bool, error)
	SaveService(context.Context, storage.Service) error
	DeleteService(context.Context, int) error
	ListRelayListeners(context.Context, string) ([]storage.RelayListenerRow, error)
	ListEgressProfiles(context.Context) ([]storage.EgressProfileRow, error)
	SetRelayListenerManagedBy(context.Context, int, int) error
}

type serviceCenterAgentAPI interface {
	Get(context.Context, string) (AgentSummary, error)
	List(context.Context) ([]AgentSummary, error)
}

// serviceCenterRelayAPI creates and deletes service-managed listeners through
// the relay listener service (PKI identity, certificates and its own
// revision). Shared listeners are only read.
type serviceCenterRelayAPI interface {
	List(context.Context, string) ([]RelayListener, error)
	Create(context.Context, string, RelayListenerInput) (RelayListener, error)
	Delete(context.Context, string, int) (RelayListener, error)
	AccessRelaySecurity(context.Context) (AccessRelaySecurity, error)
}

type serviceCenterCertAPI interface {
	List(context.Context, string) ([]ManagedCertificate, error)
}

// serviceProbeRunner runs one probe_backend_reachability task and returns its
// result, or a nil result when the agent did not answer in time.
type serviceProbeRunner interface {
	Probe(context.Context, string, map[string]any) (map[string]any, string, error)
}

// serviceCertificatePlanner decides, without writing, how an https entry gets
// its certificate: reuse a matching managed certificate or issue one with an
// available issuer. An error means https cannot be prepared; the service is
// never downgraded to http.
type serviceCertificatePlanner interface {
	PlanCertificate(context.Context, string, string) (ServiceCertificatePlan, error)
}

// serviceCommit is one revision mutation of the services table. Prepare runs
// inside the mutation with the per-agent revisions allocated for Targets and
// returns the rows to write. Quota is consumed/released and PolicyAgents'
// policy catalog fences are locked in the same transaction; ValidatePolicy
// re-validates policy_ref under those locks.
type serviceCommit struct {
	Kind             string
	Request          any
	Targets          []string
	CreateIDs        []int
	Delete           bool
	Force            bool
	ManagedListeners map[int]int
	Quota            []serviceQuotaDelta
	PolicyAgents     []string
	ValidatePolicy   bool
	Prepare          func(map[string]int64) []storage.Service
	// Expected is the stored row the write was planned from (nil on
	// create). The commit re-reads it in the revision transaction and
	// rejects the write with a conflict when it changed or was deleted
	// meanwhile; quota deltas are then computed from that in-transaction row.
	Expected *storage.Service
}

type serviceCommitResult struct {
	Operation           ServiceOperation
	Revisions           map[string]int64
	Saved               []storage.Service
	CertificatesChanged bool
}

type serviceCommitter interface {
	Commit(context.Context, serviceCommit) (serviceCommitResult, error)
}

// ServiceServiceDeps wires ServiceService. Store must be the control-plane
// store; Committer and Certificates default to the revision executor and the
// managed certificate helpers when Store is a *storage.GormStore.
type ServiceServiceDeps struct {
	Store        serviceCenterStore
	Agents       serviceCenterAgentAPI
	Relays       serviceCenterRelayAPI
	Certs        serviceCenterCertAPI
	Tasks        *TaskService
	Probes       serviceProbeRunner
	Committer    serviceCommitter
	Certificates serviceCertificatePlanner
	AllocateID   func(context.Context) (int, error)
	Now          func() time.Time
	DNSResolver  serviceDNSResolver
	// DNSTokenProviderReady and DNSCredential mirror the rule service
	// certificate issuer selection.
	DNSTokenProviderReady func() bool
	DNSCredential         func(context.Context, string) (DNSCredential, error)
	// Invalidation is the bus the snapshot follows and every mutation
	// publishes to; nil uses DefaultInvalidationBus.
	Invalidation *InvalidationBus
	// SnapshotTTL bounds how long an uninvalidated snapshot is reused;
	// zero uses DefaultReadSnapshotTTL.
	SnapshotTTL time.Duration
}

// serviceCertificateIssuer reschedules issuance of a managed certificate
// (the certificate service's issue action).
type serviceCertificateIssuer interface {
	Issue(context.Context, string, int) (ManagedCertificate, error)
}

// ServiceService orchestrates web and port services: validate and plan
// (path, listener, certificate, conflicts), persist through one revision
// mutation, observe per-node application, cut entries over, and delete with
// shared-resource protection (ADR-2).
//
// Locking: writes of one service are serialized by a per-service lock that
// is held while planning (probes may wait for agents). Only the short
// commit phase (fresh conflict check, listener creation, revision commit)
// is serialized globally by writeMu. Reads never wait for a write: a
// service whose lock is taken is shown as stored and advanced later.
type ServiceService struct {
	cfg         config.Config
	store       serviceCenterStore
	agents      serviceCenterAgentAPI
	relays      serviceCenterRelayAPI
	certs       serviceCenterCertAPI
	probes      serviceProbeRunner
	committer   serviceCommitter
	certPlans   serviceCertificatePlanner
	allocateID  func(context.Context) (int, error)
	now         func() time.Time
	dnsResolver serviceDNSResolver

	writeMu        sync.Mutex
	locksMu        sync.Mutex
	createRetries  [64]sync.Mutex
	locks          map[int]*sync.Mutex
	reserved       map[int]struct{}
	nextReservedID int

	// Read model: List, ListPage, Get and Reconcile read the snapshot;
	// mutations invalidate it through bus.
	bus            *InvalidationBus
	snapshots      readSnapshotCache[serviceSnapshot]
	snapshotTTL    time.Duration
	snapshotClock  func() time.Time
	snapshotBuilds atomic.Int64
}

func NewServiceService(cfg config.Config, deps ServiceServiceDeps) *ServiceService {
	s := &ServiceService{
		cfg: cfg, store: deps.Store, agents: deps.Agents, relays: deps.Relays, certs: deps.Certs,
		probes: deps.Probes, committer: deps.Committer, certPlans: deps.Certificates,
		allocateID: deps.AllocateID, now: deps.Now, dnsResolver: deps.DNSResolver,
		bus: deps.Invalidation, snapshotTTL: deps.SnapshotTTL, snapshotClock: time.Now,
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.dnsResolver == nil {
		s.dnsResolver = defaultServiceDNSResolver{}
	}
	if s.bus == nil {
		s.bus = DefaultInvalidationBus()
	}
	if s.snapshotTTL <= 0 {
		s.snapshotTTL = DefaultReadSnapshotTTL
	}
	if s.probes == nil && deps.Tasks != nil {
		s.probes = taskServiceProbeRunner{tasks: deps.Tasks, timeout: serviceProbeTimeout}
	}
	if gorm, ok := deps.Store.(*storage.GormStore); ok {
		if s.committer == nil {
			s.committer = &revisionServiceCommitter{
				cfg: cfg, executor: newConfigMutationExecutor(cfg, gorm),
				dnsTokenProviderReady: deps.DNSTokenProviderReady, dnsCredential: deps.DNSCredential,
			}
		}
		if s.certPlans == nil {
			s.certPlans = ruleCertificatePlanner{
				cfg: cfg, store: gorm,
				dnsTokenProviderReady: deps.DNSTokenProviderReady, dnsCredential: deps.DNSCredential,
			}
		}
	}
	if s.allocateID == nil {
		s.allocateID = s.defaultAllocateID
	}
	// Every revision commit and service-managed listener change invalidates
	// the snapshot as soon as it happened, also inside multi-step writes
	// (cutover retirement, deletion cleanup).
	if s.committer != nil {
		s.committer = invalidatingServiceCommitter{inner: s.committer, bus: s.bus}
	}
	if s.relays != nil {
		s.relays = invalidatingServiceRelays{serviceCenterRelayAPI: s.relays, bus: s.bus}
	}
	s.locks = map[int]*sync.Mutex{}
	s.reserved = map[int]struct{}{}
	return s
}

type invalidatingServiceCommitter struct {
	inner serviceCommitter
	bus   *InvalidationBus
}

func (c invalidatingServiceCommitter) Commit(ctx context.Context, commit serviceCommit) (serviceCommitResult, error) {
	defer c.bus.Invalidate()
	return c.inner.Commit(ctx, commit)
}

type invalidatingServiceRelays struct {
	serviceCenterRelayAPI
	bus *InvalidationBus
}

func (r invalidatingServiceRelays) Create(ctx context.Context, agentID string, input RelayListenerInput) (RelayListener, error) {
	defer r.bus.Invalidate()
	return r.serviceCenterRelayAPI.Create(ctx, agentID, input)
}

func (r invalidatingServiceRelays) Delete(ctx context.Context, agentID string, id int) (RelayListener, error) {
	defer r.bus.Invalidate()
	return r.serviceCenterRelayAPI.Delete(ctx, agentID, id)
}

func (s *ServiceService) serviceMutex(id int) *sync.Mutex {
	s.locksMu.Lock()
	defer s.locksMu.Unlock()
	mu := s.locks[id]
	if mu == nil {
		mu = &sync.Mutex{}
		s.locks[id] = mu
	}
	return mu
}

// lockService serializes writes of one service.
func (s *ServiceService) lockService(id int) func() {
	mu := s.serviceMutex(id)
	mu.Lock()
	return mu.Unlock
}

func (s *ServiceService) tryLockService(id int) (func(), bool) {
	mu := s.serviceMutex(id)
	if !mu.TryLock() {
		return nil, false
	}
	return mu.Unlock, true
}

// reserveServiceID allocates the ID of a new service and keeps it reserved
// until the create finished, so concurrent creates never plan the same ID.
// allocateID runs outside locksMu; nextReservedID enforces a monotonic high-water
// mark under locksMu so an allocation that read a stale base ID before another
// goroutine committed and released its reservation cannot reuse that ID.
func (s *ServiceService) reserveServiceID(ctx context.Context) (int, func(), error) {
	id, err := s.allocateID(ctx)
	if err != nil {
		return 0, func() {}, err
	}
	if id <= 0 {
		return 0, func() {}, newConflictError("service id %d is not available", id)
	}
	s.locksMu.Lock()
	if id < s.nextReservedID {
		id = s.nextReservedID
	}
	for {
		if _, taken := s.reserved[id]; !taken {
			break
		}
		id++
	}
	s.reserved[id] = struct{}{}
	if id >= s.nextReservedID {
		s.nextReservedID = id + 1
	}
	s.locksMu.Unlock()
	return id, func() {
		s.locksMu.Lock()
		delete(s.reserved, id)
		s.locksMu.Unlock()
	}, nil
}

func (s *ServiceService) defaultAllocateID(ctx context.Context) (int, error) {
	services, err := s.store.ListServices(ctx)
	if err != nil {
		return 0, err
	}
	next := 1
	for _, service := range services {
		for _, id := range storage.ServiceRuntimeEntryIDs(service) {
			if id >= next {
				next = id + 1
			}
		}
	}
	return next, nil
}

// List returns every service with its observed state. It reads the cached
// snapshot and never writes: deletions and cutovers advance in Reconcile and
// in the explicit operations.
func (s *ServiceService) List(ctx context.Context) ([]ServiceView, error) {
	snap, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	return append([]ServiceView(nil), snap.views...), nil
}

// ServiceStatusIsImpaired is the running-fault group shared by the dashboard
// and service list. Blocked changes have their own destination.
func ServiceStatusIsImpaired(status string) bool {
	return status == ServiceStatusFailed || status == ServiceStatusDegraded
}

// ServiceNeedsAttention also covers problems masked by a pending change.
// Health has already been checked against the published revision and age.
func ServiceNeedsAttention(view ServiceView) bool {
	switch view.Status {
	case ServiceStatusDisabled, ServiceStatusDeleting, ServiceStatusDeleted:
		return false
	case ServiceStatusBlocked:
		return true
	}
	if ServiceStatusIsImpaired(view.Status) || view.Health.needsAttention() || failedServiceProbe(view) != nil {
		return true
	}
	if view.Certificate != nil && strings.EqualFold(strings.TrimSpace(view.Certificate.State), "error") {
		return true
	}
	for _, check := range view.Checks {
		if check.Kind == ServiceCheckCertificateIssuance && !check.Stale && check.Status == ServiceCheckFailed {
			return true
		}
	}
	if view.Cutover != nil && strings.TrimSpace(view.Cutover.LastError) != "" {
		return true
	}
	return false
}

// ListPage filters, counts, sorts and pages the observed services from the
// snapshot indexes.
func (s *ServiceService) ListPage(ctx context.Context, query ServiceListQuery) (ServiceListPage, error) {
	snap, err := s.snapshot(ctx)
	if err != nil {
		return ServiceListPage{}, err
	}
	return snap.listPage(query)
}

func serviceUsesAgent(view ServiceView, agentID string) bool {
	return containsString(ServiceAgentIDs(view), agentID)
}

func serviceMatchesQuery(view ServiceView, q string) bool {
	return strings.Contains(serviceSearchText(view), strings.ToLower(q))
}

func sortServiceViews(views []ServiceView, order string) {
	indexes := make([]int, len(views))
	for index := range indexes {
		indexes[index] = index
	}
	sortServiceIndexes(views, indexes, order)
	sorted := make([]ServiceView, len(views))
	for position, index := range indexes {
		sorted[position] = views[index]
	}
	copy(views, sorted)
}

// Get returns one observed service from the snapshot. A service the
// snapshot does not know yet (written by a path that does not publish to
// the invalidation bus) forces one rebuild before ErrServiceNotFound.
func (s *ServiceService) Get(ctx context.Context, id int) (ServiceView, error) {
	if id <= 0 {
		return ServiceView{}, ErrServiceNotFound
	}
	snap, err := s.snapshot(ctx)
	if err != nil {
		return ServiceView{}, err
	}
	if index, ok := snap.byID[id]; ok {
		return snap.views[index], nil
	}
	if _, found, err := s.store.GetService(ctx, id); err != nil {
		return ServiceView{}, err
	} else if !found {
		return ServiceView{}, ErrServiceNotFound
	}
	s.invalidate()
	snap, err = s.snapshot(ctx)
	if err != nil {
		return ServiceView{}, err
	}
	if index, ok := snap.byID[id]; ok {
		return snap.views[index], nil
	}
	return ServiceView{}, ErrServiceNotFound
}

// observe advances one service from the observed node state unless a write
// holds it; a service being written is shown as stored and advanced by the
// next observation. Only deleting services and cutovers advance, and they
// are re-read under the service lock so a finished write is never undone.
func (s *ServiceService) observe(ctx context.Context, service storage.Service, facts *serviceFacts) (storage.Service, bool, error) {
	if !serviceIsDeleting(service) && service.State.Cutover == nil {
		return service, false, nil
	}
	unlock, ok := s.tryLockService(service.ID)
	if !ok {
		return service, false, nil
	}
	defer unlock()
	fresh, found, err := s.store.GetService(ctx, service.ID)
	if err != nil {
		return service, false, err
	}
	if !found {
		facts.remove(service.ID)
		return service, true, nil
	}
	facts.replace(fresh)
	return s.refresh(ctx, fresh, facts)
}

// Reconcile advances every service once: automatic cutover retirement,
// cutover and deletion completion. It is the only read-triggered place
// these advance (List and Get are read-only). The snapshot tells whether
// anything is pending; only then fresh facts are loaded. The caller
// schedules it periodically so cutovers and deletions finish without anyone
// opening the panel.
func (s *ServiceService) Reconcile(ctx context.Context) error {
	snap, err := s.snapshot(ctx)
	if err != nil {
		return err
	}
	if !snap.pending {
		return nil
	}
	facts, err := s.loadFacts(ctx)
	if err != nil {
		return err
	}
	advanced := false
	defer func() {
		if advanced {
			s.invalidate()
		}
	}()
	for _, service := range append([]storage.Service(nil), facts.services...) {
		if !serviceIsDeleting(service) && service.State.Cutover == nil {
			continue
		}
		advanced = true
		if _, _, err := s.observe(ctx, service, facts); err != nil {
			return err
		}
	}
	return nil
}

// Preview is a dry run of create (id nil) or replace (id set): it returns
// the normalized service, path, listener, certificate and cutover plans or
// the field errors, and writes nothing.
func (s *ServiceService) Preview(ctx context.Context, id *int, input ServiceInput) (ServicePreview, error) {
	facts, err := s.loadFacts(ctx)
	if err != nil {
		return ServicePreview{}, err
	}
	var previous *storage.Service
	if id != nil {
		stored, found := facts.service(*id)
		if !found {
			return ServicePreview{}, ErrServiceNotFound
		}
		if err := checkServiceVersion(ctx, stored); err != nil {
			return ServicePreview{}, err
		}
		previous = &stored
	}
	candidateID := 0
	if previous != nil {
		candidateID = previous.ID
	} else {
		candidateID = facts.maxRuntimeID() + 1
	}
	plan, err := s.plan(ctx, facts, planRequest{input: input, previous: previous, id: candidateID, dryRun: true})
	if err != nil {
		if fields := servicespec.FieldErrors(err); len(fields) > 0 {
			return ServicePreview{Valid: false, Errors: fields}, nil
		}
		return ServicePreview{}, err
	}
	return buildServicePreview(plan, facts), nil
}

// Create validates, plans and persists a new service in one revision
// mutation. Field errors are returned as servicespec errors and nothing is
// written.
func (s *ServiceService) Create(ctx context.Context, input ServiceInput) (ServiceMutationResult, error) {
	// Creates have no service ID to lock yet. Bound lock storage while
	// serializing duplicate requests before allocation and listener creation.
	if scope, key, ok := revision.MutationIdempotencyFromContext(ctx); ok {
		digest := sha256.Sum256([]byte(scope + "\x00" + key))
		lock := &s.createRetries[int(digest[0])%len(s.createRetries)]
		lock.Lock()
		defer lock.Unlock()
	}
	ctx, replay, err := s.startServiceChange(ctx, "service.create", 0, input)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if replay != nil {
		return *replay, nil
	}
	defer s.invalidate()
	id, release, err := s.reserveServiceID(ctx)
	defer release()
	if err != nil {
		return ServiceMutationResult{}, err
	}
	secondaryID := 0
	if serviceInputNeedsSecondaryID(input) {
		var releaseSecondary func()
		secondaryID, releaseSecondary, err = s.reserveServiceID(ctx)
		defer releaseSecondary()
		if err != nil {
			return ServiceMutationResult{}, err
		}
	}
	unlock := s.lockService(id)
	defer unlock()
	if !serviceNeedsAsyncPathProbe(input) {
		return s.createLocked(ctx, id, secondaryID, input)
	}
	facts, err := s.loadFacts(ctx)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if err := checkServiceRuntimeIDsAvailable(facts, id, secondaryID, nil); err != nil {
		return ServiceMutationResult{}, err
	}
	plan, err := s.plan(ctx, facts, planRequest{input: input, id: id, secondaryID: secondaryID})
	if err != nil {
		return ServiceMutationResult{}, err
	}
	return s.persistPlan(ctx, facts, plan, "service.create", input, nil)
}

func (s *ServiceService) createLocked(ctx context.Context, id, secondaryID int, input ServiceInput) (ServiceMutationResult, error) {
	committed, err := func() (persistedServiceCommit, error) {
		s.writeMu.Lock()
		defer s.writeMu.Unlock()
		facts, err := s.loadFacts(ctx)
		if err != nil {
			return persistedServiceCommit{}, err
		}
		if err := checkServiceRuntimeIDsAvailable(facts, id, secondaryID, nil); err != nil {
			return persistedServiceCommit{}, err
		}
		plan, err := s.plan(ctx, facts, planRequest{input: input, id: id, secondaryID: secondaryID})
		if err != nil {
			return persistedServiceCommit{}, err
		}
		plan.recheck = false
		return s.persistPlanLocked(ctx, facts, plan, "service.create", input, nil, true)
	}()
	if err != nil {
		return ServiceMutationResult{}, err
	}
	return s.finalizePersistedPlan(ctx, committed)
}

// serviceNeedsAsyncPathProbe reports whether planning may dispatch remote
// cross-node reachability probes (legacy cross-node path_mode=auto). All
// other paths (direct, custom, relay, same-node) never probe remotely and
// can load facts once under writeMu.
func serviceNeedsAsyncPathProbe(input ServiceInput) bool {
	mode := strings.ToLower(strings.TrimSpace(input.Routing.PathMode))
	if mode != "" && mode != storage.ServicePathAuto {
		return false
	}
	entryAgent := strings.TrimSpace(input.EntryAgentID)
	serviceAgent := strings.TrimSpace(input.ServiceAgentID)
	return serviceAgent != "" && serviceAgent != entryAgent
}

// Update replaces the service definition. Entry changes on the same node are
// applied atomically; entry moves to another node start a cutover.
func (s *ServiceService) Update(ctx context.Context, id int, input ServiceInput) (ServiceMutationResult, error) {
	unlock := s.lockService(id)
	defer unlock()
	ctx, replay, err := s.startServiceChange(ctx, "service.update", id, input)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if replay != nil {
		return *replay, nil
	}
	return s.updateLocked(ctx, id, input)
}

func (s *ServiceService) updateLocked(ctx context.Context, id int, input ServiceInput) (ServiceMutationResult, error) {
	defer s.invalidate()
	if !serviceNeedsAsyncPathProbe(input) {
		return s.updateFastLocked(ctx, id, input)
	}
	previous, facts, err := s.loadService(ctx, id)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if serviceIsDeleting(previous) {
		return ServiceMutationResult{}, newConflictError("service %d is being deleted", id)
	}
	secondaryID, releaseSecondary, err := s.reserveUpdateSecondaryID(ctx, id, previous, input)
	defer releaseSecondary()
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if err := checkServiceRuntimeIDsAvailable(facts, id, secondaryID, &previous); err != nil {
		return ServiceMutationResult{}, err
	}
	plan, err := s.plan(ctx, facts, planRequest{input: input, previous: &previous, id: id, secondaryID: secondaryID})
	if err != nil {
		return ServiceMutationResult{}, err
	}
	return s.persistPlan(ctx, facts, plan, "service.update", input, &previous)
}

func (s *ServiceService) updateFastLocked(ctx context.Context, id int, input ServiceInput) (ServiceMutationResult, error) {
	committed, err := func() (persistedServiceCommit, error) {
		s.writeMu.Lock()
		defer s.writeMu.Unlock()
		previous, facts, err := s.loadService(ctx, id)
		if err != nil {
			return persistedServiceCommit{}, err
		}
		if serviceIsDeleting(previous) {
			return persistedServiceCommit{}, newConflictError("service %d is being deleted", id)
		}
		secondaryID, releaseSecondary, err := s.reserveUpdateSecondaryID(ctx, id, previous, input)
		defer releaseSecondary()
		if err != nil {
			return persistedServiceCommit{}, err
		}
		if err := checkServiceRuntimeIDsAvailable(facts, id, secondaryID, &previous); err != nil {
			return persistedServiceCommit{}, err
		}
		plan, err := s.plan(ctx, facts, planRequest{input: input, previous: &previous, id: id, secondaryID: secondaryID})
		if err != nil {
			return persistedServiceCommit{}, err
		}
		plan.recheck = false
		return s.persistPlanLocked(ctx, facts, plan, "service.update", input, &previous, true)
	}()
	if err != nil {
		return ServiceMutationResult{}, err
	}
	return s.finalizePersistedPlan(ctx, committed)
}

func (s *ServiceService) reserveUpdateSecondaryID(ctx context.Context, id int, previous storage.Service, input ServiceInput) (int, func(), error) {
	if !serviceInputNeedsSecondaryID(input) {
		return 0, func() {}, nil
	}
	if previous.State.SecondaryEntryID > 0 && previous.State.SecondaryEntryID != id {
		return previous.State.SecondaryEntryID, func() {}, nil
	}
	return s.reserveServiceID(ctx)
}

func serviceInputNeedsSecondaryID(input ServiceInput) bool {
	return strings.EqualFold(strings.TrimSpace(input.Kind), storage.ServiceKindPort) &&
		strings.EqualFold(strings.TrimSpace(input.Entry.Protocol), storage.ServiceProtocolTCPUDP)
}

// Patch changes name, tags, enabled or the client check.
func (s *ServiceService) Patch(ctx context.Context, id int, patch ServicePatch) (ServiceMutationResult, error) {
	unlock := s.lockService(id)
	defer unlock()
	ctx, replay, err := s.startServiceChange(ctx, "service.patch", id, patch)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if replay != nil {
		return *replay, nil
	}
	defer s.invalidate()
	previous, facts, err := s.loadService(ctx, id)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	return s.patch(ctx, facts, previous, patch)
}

func (s *ServiceService) patch(ctx context.Context, facts *serviceFacts, previous storage.Service, patch ServicePatch) (ServiceMutationResult, error) {
	plan, err := s.patchPlan(ctx, facts, previous, patch, false)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if previous.Enabled == plan.service.Enabled {
		if err := s.validateServiceAction(ctx, plan, facts); err != nil {
			return ServiceMutationResult{}, err
		}
		return s.saveServiceMetadata(ctx, facts, plan.service, previous)
	}
	kind := "service.disable"
	if plan.service.Enabled {
		kind = "service.enable"
	}
	return s.persistPlan(ctx, facts, plan, kind, patch, &previous)
}

func (s *ServiceService) patchPlan(ctx context.Context, facts *serviceFacts, previous storage.Service, patch ServicePatch, preview bool) (*servicePlan, error) {
	if serviceIsDeleting(previous) {
		return nil, newConflictError("service %d is being deleted", previous.ID)
	}
	next := cloneService(previous)
	if patch.Name != nil {
		next.Name = *patch.Name
	}
	if patch.Tags != nil {
		next.Tags = append([]string(nil), (*patch.Tags)...)
	}
	if patch.Enabled != nil {
		next.Enabled = *patch.Enabled
	}
	if patch.ClientCheck != nil {
		check := &storage.ServiceClientCheck{Confirmed: patch.ClientCheck.Confirmed, Note: strings.TrimSpace(patch.ClientCheck.Note)}
		if check.Confirmed {
			check.ConfirmedAt = s.timestamp()
		}
		next.State.ClientCheck = check
	}
	normalized, err := servicespec.Normalize(next, &previous)
	if err != nil {
		return nil, err
	}
	normalized.State = next.State
	normalized.EntryToken = previous.EntryToken
	normalized.ConfigVersion = previous.ConfigVersion
	normalized.Revision = previous.Revision
	normalized.CreatedAt = previous.CreatedAt
	normalized.UpdatedAt = s.timestamp()
	if previous.Enabled && !normalized.Enabled {
		others := facts.servicesExcept(normalized.ID)
		if err := servicespec.ValidateUDPProxyPairs(append(others, normalized)); err != nil {
			return nil, err
		}
	}
	plan := serviceActionPlan(facts, previous, normalized, "patch")
	plan.recheck = normalized.Enabled && !previous.Enabled
	if plan.recheck {
		if !serviceHealthSupported(normalized, facts) {
			return nil, &servicespec.ValidationError{Fields: []servicespec.FieldError{{Field: "options.health_check", Message: "upgrade the entry agent to enable health checks"}}}
		}
		if err := servicespec.ValidateReferences(normalized, servicespec.Catalog{AgentIDs: facts.agentIDs, RelayListeners: facts.listenerRows, EgressProfiles: facts.egressProfiles}); err != nil {
			return nil, err
		}
		if err := servicespec.CheckConflicts(normalized, facts.services, facts.listenerRows); err != nil {
			return nil, err
		}
	}
	if token, _ := ctx.Value(servicePlanKey{}).(string); preview || token != "" || plan.recheck {
		if err := s.planCertificate(ctx, facts, &normalized, plan); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

// Retry re-probes, re-plans and re-publishes the current configuration. On a
// deleting service it retries the cleanup of managed resources.
func (s *ServiceService) Retry(ctx context.Context, id int) (ServiceMutationResult, error) {
	unlock := s.lockService(id)
	defer unlock()
	ctx, replay, err := s.startServiceChange(ctx, "service.retry", id, nil)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if replay != nil {
		return *replay, nil
	}
	defer s.invalidate()
	previous, facts, err := s.loadService(ctx, id)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if serviceIsDeleting(previous) {
		return s.retryDeletion(ctx, facts, previous)
	}
	input := serviceInputFromService(previous)
	plan, err := s.plan(ctx, facts, planRequest{input: input, previous: &previous, id: id, retry: true})
	if err != nil {
		return ServiceMutationResult{}, err
	}
	plan.service.State.LastError = ""
	if plan.service.State.Cutover != nil {
		plan.service.State.Cutover.LastError = ""
	}
	plan.force = true
	var failedCert *ManagedCertificate
	if observed := s.serviceCertificateState(plan.service, facts); observed != nil && observed.failed != nil && observed.failed.ID > 0 {
		failedCert = observed.failed
		// Authorize the actual retry target before publishing any changes.
		if err := authorizeReferencedResource(ctx, s.store, "certificate", strconv.Itoa(failedCert.ID)); err != nil {
			return ServiceMutationResult{}, err
		}
		for _, agentID := range failedCert.TargetAgentIDs {
			if agentID != plan.service.EntryAgentID {
				if err := authorizeReferencedResource(ctx, s.store, "agent", agentID); err != nil {
					return ServiceMutationResult{}, err
				}
			}
		}
	}
	result, err := s.persistPlan(ctx, facts, plan, "service.retry", map[string]any{"retry": id}, &previous)
	if err != nil {
		return ServiceMutationResult{}, err
	}
	if failedCert != nil {
		result = s.reissueCertificate(ctx, result, failedCert)
	}
	return result, nil
}

// reissueCertificate reschedules issuance of a failed certificate of the
// service through the certificate service, the failed step a retry has to
// repeat. A refusal is reported as a warning: the configuration itself was
// re-published.
func (s *ServiceService) reissueCertificate(ctx context.Context, result ServiceMutationResult, cert *ManagedCertificate) ServiceMutationResult {
	certificateID := cert.ID
	issuer, ok := s.certs.(serviceCertificateIssuer)
	if !ok {
		result.Warnings = append(result.Warnings, fmt.Sprintf("certificate %d failed and cannot be reissued from here; issue it from the certificate page", certificateID))
		return result
	}
	agentID := ""
	if cert.IssuerMode == "local_http01" {
		agentID = result.Service.EntryAgentID
	}
	if _, err := issuer.Issue(withoutMutationIdempotency(ctx), agentID, certificateID); err != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("certificate %d could not be reissued: %v", certificateID, err))
		return result
	}
	facts, err := s.loadFacts(ctx)
	if err != nil {
		return result
	}
	if current, found := facts.service(result.Service.ID); found {
		result.Service = s.present(current, facts)
	}
	return result
}

// Batch applies enable, disable or delete to each service independently.
func (s *ServiceService) Batch(ctx context.Context, input ServiceBatchInput) (ServiceBatchResult, error) {
	defer s.invalidate()
	action := strings.ToLower(strings.TrimSpace(input.Action))
	switch action {
	case ServiceBatchEnable, ServiceBatchDisable, ServiceBatchDelete:
	default:
		return ServiceBatchResult{}, &servicespec.ValidationError{Fields: []servicespec.FieldError{{Field: "action", Message: "action must be enable, disable, or delete"}}}
	}
	if len(input.IDs) == 0 {
		return ServiceBatchResult{}, &servicespec.ValidationError{Fields: []servicespec.FieldError{{Field: "ids", Message: "ids must not be empty"}}}
	}
	if err := s.bindServiceBatch(ctx, input); err != nil {
		return ServiceBatchResult{}, err
	}
	result := ServiceBatchResult{Action: action, Items: make([]ServiceBatchItem, 0, len(input.IDs))}
	ids := make([]int, 0, len(input.IDs))
	seen := map[int]struct{}{}
	for _, id := range input.IDs {
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	order := ids
	if action == ServiceBatchDelete {
		order = s.batchDeleteOrder(ctx, ids)
	}
	// A TCP/UDP proxy pair may be deleted together: UDP members go first, and
	// a TCP member is only exempt from the pair check for partners that this
	// batch has already deleted. When the UDP member fails, the TCP member
	// is refused and the pair stays intact.
	deleted := map[int]struct{}{}
	items := make(map[int]ServiceBatchItem, len(order))
	for _, id := range order {
		// Each item has an independent operation and retry receipt. A partial
		// failure must not cause the successful items to run a second time.
		itemCtx := serviceBatchItemContext(ctx, id, action)
		if input.PlanTokens != nil {
			token := strings.TrimSpace(input.PlanTokens[id])
			if token == "" {
				items[id] = ServiceBatchItem{ID: id, Error: ErrServicePlanConflict.Error()}
				continue
			}
			itemCtx = WithServicePlanToken(itemCtx, token)
		}
		if input.Versions != nil {
			itemCtx = WithServiceVersion(itemCtx, input.Versions[id])
		}
		var (
			outcome ServiceMutationResult
			err     error
		)
		switch action {
		case ServiceBatchDelete:
			outcome, err = s.deleteService(itemCtx, id, deleted)
			// A receipt for an older incarnation cannot waive the proxy-pair
			// check for a replacement that happens to use the same ID.
			if err == nil && !outcome.Replayed {
				deleted[id] = struct{}{}
			}
		default:
			enabled := action == ServiceBatchEnable
			outcome, err = s.Patch(itemCtx, id, ServicePatch{Enabled: &enabled})
		}
		item := ServiceBatchItem{ID: id, OK: err == nil}
		if err != nil {
			item.Error = err.Error()
			item.Fields = servicespec.FieldErrors(err)
		} else {
			if outcome.Service.ID != 0 {
				view := outcome.Service
				item.Service = &view
			}
			item.Operation = outcome.Operation
		}
		items[id] = item
	}
	for _, id := range ids {
		result.Items = append(result.Items, items[id])
	}
	return result, nil
}

// batchDeleteOrder moves UDP proxy services ahead of the other services so
// the UDP member of a proxy pair is removed before its TCP partner. Unknown
// ids keep their place and fail in deleteService.
func (s *ServiceService) batchDeleteOrder(ctx context.Context, ids []int) []int {
	first := make([]int, 0, len(ids))
	rest := make([]int, 0, len(ids))
	for _, id := range ids {
		service, found, err := s.store.GetService(ctx, id)
		if err == nil && found && service.Kind == storage.ServiceKindPort &&
			strings.EqualFold(strings.TrimSpace(service.Entry.Protocol), "udp") &&
			strings.EqualFold(strings.TrimSpace(service.Entry.ListenMode), "proxy") {
			first = append(first, id)
			continue
		}
		rest = append(rest, id)
	}
	return append(first, rest...)
}

type persistedServiceCommit struct {
	metadataResult      *ServiceMutationResult
	saved               storage.Service
	facts               *serviceFacts
	operation           *ServiceOperation
	plan                *ServicePlan
	warnings            []string
	certificatesChanged bool
}

// persistPlan writes a planned service. Runtime-neutral changes (name, tags,
// state) are saved directly without a revision; everything else goes
// through one revision mutation for the affected agents.
func (s *ServiceService) persistPlan(ctx context.Context, facts *serviceFacts, plan *servicePlan, kind string, request any, previous *storage.Service) (ServiceMutationResult, error) {
	committed, err := func() (persistedServiceCommit, error) {
		s.writeMu.Lock()
		defer s.writeMu.Unlock()
		return s.persistPlanLocked(ctx, facts, plan, kind, request, previous, false)
	}()
	if err != nil {
		return ServiceMutationResult{}, err
	}
	return s.finalizePersistedPlan(ctx, committed)
}

func (s *ServiceService) persistPlanLocked(ctx context.Context, facts *serviceFacts, plan *servicePlan, kind string, request any, previous *storage.Service, factsFreshUnderLock bool) (persistedServiceCommit, error) {
	defer s.invalidate()
	if plan.recheck {
		// Planning ran without the commit lock (probes may take seconds);
		// references and entry conflicts are checked again on fresh facts.
		fresh, err := s.loadFacts(ctx)
		if err != nil {
			return persistedServiceCommit{}, err
		}
		if err := checkServiceRuntimeIDsAvailable(fresh, plan.service.ID, plan.service.State.SecondaryEntryID, previous); err != nil {
			return persistedServiceCommit{}, err
		}
		if plan.service.Enabled && !serviceHealthSupported(plan.service, fresh) {
			return persistedServiceCommit{}, &servicespec.ValidationError{Fields: []servicespec.FieldError{{Field: "options.health_check", Message: "entry agent no longer supports health checks"}}}
		}
		if err := servicespec.ValidateReferences(plan.service, servicespec.Catalog{
			AgentIDs: fresh.agentIDs, RelayListeners: fresh.listenerRows, EgressProfiles: fresh.egressProfiles,
		}); err != nil {
			return persistedServiceCommit{}, err
		}
		if err := servicespec.CheckConflicts(plan.service, fresh.services, fresh.listenerRows); err != nil {
			return persistedServiceCommit{}, err
		}
		if err := validatePlannedChange(ctx, plan, facts, fresh); err != nil {
			return persistedServiceCommit{}, err
		}
		facts = fresh
	} else if factsFreshUnderLock {
		if token, _ := ctx.Value(servicePlanKey{}).(string); token != "" {
			if err := validatePlannedChange(ctx, plan, facts, facts); err != nil {
				return persistedServiceCommit{}, err
			}
		}
	} else if err := s.validateServiceAction(ctx, plan, facts); err != nil {
		return persistedServiceCommit{}, err
	}
	now := s.timestamp()
	service := plan.service
	if _, restoring := ctx.Value(serviceRestoreKey{}).(string); restoring && previous != nil && !serviceRestorableChange(*previous, service) {
		return persistedServiceCommit{}, newConflictError("no_restorable_changes")
	}
	service.UpdatedAt = now
	if service.CreatedAt == "" {
		service.CreatedAt = now
	}
	if previous != nil && !plan.force && !plan.listener.needsCreate() && len(serviceChangedTargets(previous, service, facts)) == 0 {
		result, err := s.saveServiceMetadata(ctx, facts, service, *previous)
		if err != nil {
			return persistedServiceCommit{}, err
		}
		result.Plan, result.Warnings = plan.public(), plan.warnings
		return persistedServiceCommit{metadataResult: &result}, nil
	}
	if previous != nil && serviceForwardingChanged(*previous, service) && service.State.ClientCheck != nil && service.State.ClientCheck.Confirmed {
		// The old client confirmation cannot prove the new configuration. It
		// is kept with its time and shown as no longer applicable.
		check := *service.State.ClientCheck
		check.Confirmed = false
		service.State.ClientCheck = &check
	}

	createdListener, err := s.ensurePlannedListener(ctx, plan, &service)
	if err != nil {
		return persistedServiceCommit{}, err
	}
	targets := serviceChangedTargets(previous, service, facts)
	if createdListener != nil {
		targets = uniqueAgentIDs(append(targets, strings.TrimSpace(createdListener.AgentID)))
	}
	if len(targets) == 0 {
		targets = serviceRuntimeAgents(service, facts)
	}
	managed := map[int]int{}
	if service.Routing.ManagedListenerID > 0 {
		managed[service.Routing.ManagedListenerID] = service.ID
	}
	commit := serviceCommit{
		Kind: kind, Request: request, Targets: targets, Force: plan.force, ManagedListeners: managed,
		ValidatePolicy: kind != "service.disable",
		Prepare: func(revisions map[string]int64) []storage.Service {
			stamped := cloneService(service)
			stampServiceRevision(&stamped, revisions)
			return []storage.Service{stamped}
		},
	}
	if previous == nil {
		commit.CreateIDs = []int{service.ID}
	}
	result, err := s.commitService(ctx, previous, service, commit)
	if err != nil {
		if createdListener != nil {
			// The listener was created for this write only; a failed write
			// must not leave it behind.
			_, _ = s.relays.Delete(withoutMutationIdempotency(ctx), createdListener.AgentID, createdListener.ID)
		}
		return persistedServiceCommit{}, err
	}
	saved := service
	if len(result.Saved) > 0 {
		saved = result.Saved[0]
	}
	facts.replace(saved)
	if createdListener != nil {
		row := relayListenerToRow(*createdListener)
		if saved.Routing.ManagedListenerID == row.ID && saved.ID > 0 {
			owner := saved.ID
			row.ManagedByServiceID = &owner
		}
		facts.upsertListener(row)
	}
	if previous != nil {
		s.releaseUnusedManagedListeners(ctx, facts, *previous, saved)
	}
	operation := result.Operation
	return persistedServiceCommit{
		saved:               saved,
		facts:               facts,
		operation:           &operation,
		plan:                plan.public(),
		warnings:            plan.warnings,
		certificatesChanged: result.CertificatesChanged,
	}, nil
}

func (s *ServiceService) finalizePersistedPlan(ctx context.Context, committed persistedServiceCommit) (ServiceMutationResult, error) {
	if committed.metadataResult != nil {
		return *committed.metadataResult, nil
	}
	if committed.certificatesChanged {
		if err := s.refreshCertificates(ctx, committed.facts); err != nil {
			return ServiceMutationResult{}, err
		}
	}
	return ServiceMutationResult{
		Service:   s.present(committed.saved, committed.facts),
		Operation: committed.operation,
		Plan:      committed.plan,
		Warnings:  committed.warnings,
	}, nil
}

// stampServiceRevision records the allocated revision of the entry agent and
// binds probe results taken for this write to it.
func stampServiceRevision(service *storage.Service, revisions map[string]int64) {
	if revision, ok := revisions[service.EntryAgentID]; ok && revision > 0 {
		service.Revision = int(revision)
		for index := range service.State.Probes {
			if service.State.Probes[index].PublishedRevision == 0 {
				service.State.Probes[index].PublishedRevision = int(revision)
			}
		}
	}
}

func (s *ServiceService) loadService(ctx context.Context, id int) (storage.Service, *serviceFacts, error) {
	if id <= 0 {
		return storage.Service{}, nil, ErrServiceNotFound
	}
	facts, err := s.loadFacts(ctx)
	if err != nil {
		return storage.Service{}, nil, err
	}
	service, found := facts.service(id)
	if !found {
		return storage.Service{}, nil, ErrServiceNotFound
	}
	if err := checkServiceVersion(ctx, service); err != nil {
		return storage.Service{}, nil, err
	}
	if db, ok := s.store.(*storage.GormStore); ok {
		if err := db.CheckServiceRecovery(ctx, service); err != nil {
			return storage.Service{}, nil, err
		}
	}
	return service, facts, nil
}

func (s *ServiceService) timestamp() string {
	return s.now().UTC().Format(time.RFC3339)
}

// serviceFacts is one consistent read of the inputs planning and observation
// need.
type serviceFacts struct {
	observedAt     time.Time
	health         map[int][]storage.ServiceHealthTarget
	services       []storage.Service
	agents         map[string]AgentSummary
	agentIDs       []string
	listenerRows   []storage.RelayListenerRow
	egressProfiles []storage.EgressProfileRow
	certificates   []storage.ManagedCertificateRow
	certsLoaded    bool

	// Lookup indexes, built once per facts load (see
	// service_center_snapshot.go).
	listenerByID    map[int]int
	listenerIndexed int
	certHosts       *certificateHostIndex
}

// A list snapshot evaluates expiry, probe age and monitor freshness at
// one instant. Outside a snapshot, operations may outlive a probe or retry.
func (s *ServiceService) observationTime(facts *serviceFacts) time.Time {
	if !facts.observedAt.IsZero() {
		return facts.observedAt
	}
	return s.now().UTC()
}

func (s *ServiceService) loadFacts(ctx context.Context) (*serviceFacts, error) {
	services, err := s.store.ListServices(ctx)
	if err != nil {
		return nil, err
	}
	agentList, err := s.agents.List(ctx)
	if err != nil {
		return nil, err
	}
	listeners, err := s.store.ListRelayListeners(ctx, "")
	if err != nil {
		return nil, err
	}
	profiles, err := s.store.ListEgressProfiles(ctx)
	if err != nil {
		return nil, err
	}
	facts := &serviceFacts{services: services, agents: map[string]AgentSummary{}, listenerRows: listeners, egressProfiles: profiles}
	if db, ok := s.store.(*storage.GormStore); ok {
		// Missing observations remain unknown; availability of telemetry must not
		// become a prerequisite for disabling a service.
		facts.health, _ = db.ServiceHealthTargets(ctx, services)
	}
	for _, agent := range agentList {
		id := strings.TrimSpace(agent.ID)
		if id == "" {
			continue
		}
		facts.agents[id] = agent
		facts.agentIDs = append(facts.agentIDs, id)
	}
	if err := s.refreshCertificates(ctx, facts); err != nil {
		return nil, err
	}
	return facts, nil
}

// refreshCertificates reloads only the managed_certificates table into facts
// without touching agents, services, listeners or egress profiles.
func (s *ServiceService) refreshCertificates(ctx context.Context, facts *serviceFacts) error {
	if s.certs == nil || facts == nil {
		return nil
	}
	if direct, ok := s.certs.(*certificateService); ok && direct.store != nil {
		// The rows are all the service center needs; the certificate
		// service's List would also match every certificate against
		// every service for its usage column.
		rows, err := direct.store.ListManagedCertificates(ctx)
		if err != nil {
			return err
		}
		facts.certificates = rows
	} else {
		certs, err := s.certs.List(ctx, "")
		if err != nil {
			return err
		}
		rows := make([]storage.ManagedCertificateRow, 0, len(certs))
		for _, cert := range certs {
			rows = append(rows, managedCertificateToRow(cert))
		}
		facts.certificates = rows
	}
	facts.certsLoaded = true
	facts.certHosts = nil
	return nil
}

func (f *serviceFacts) upsertListener(row storage.RelayListenerRow) {
	for index := range f.listenerRows {
		if f.listenerRows[index].ID == row.ID {
			f.listenerRows[index] = row
			f.listenerByID = nil
			f.listenerIndexed = 0
			return
		}
	}
	f.listenerRows = append(f.listenerRows, row)
	f.listenerByID = nil
	f.listenerIndexed = 0
}

func (f *serviceFacts) service(id int) (storage.Service, bool) {
	for _, service := range f.services {
		if service.ID == id {
			return cloneService(service), true
		}
	}
	return storage.Service{}, false
}

func (f *serviceFacts) servicesExcept(id int) []storage.Service {
	others := make([]storage.Service, 0, len(f.services))
	for _, service := range f.services {
		if service.ID != id {
			others = append(others, service)
		}
	}
	return others
}

func (f *serviceFacts) replace(service storage.Service) {
	for index := range f.services {
		if f.services[index].ID == service.ID {
			f.services[index] = cloneService(service)
			return
		}
	}
	f.services = append(f.services, cloneService(service))
}

func (f *serviceFacts) remove(id int) {
	f.services = f.servicesExcept(id)
}

func (f *serviceFacts) maxRuntimeID() int {
	max := 0
	for _, service := range f.services {
		for _, id := range storage.ServiceRuntimeEntryIDs(service) {
			if id > max {
				max = id
			}
		}
	}
	return max
}

func (f *serviceFacts) runtimeEntryIDUsed(id int, excludeServiceID int) bool {
	if id <= 0 {
		return false
	}
	for _, service := range f.services {
		if excludeServiceID > 0 && service.ID == excludeServiceID {
			continue
		}
		for _, entryID := range storage.ServiceRuntimeEntryIDs(service) {
			if entryID == id {
				return true
			}
		}
	}
	return false
}

func checkServiceRuntimeIDsAvailable(facts *serviceFacts, id, secondaryID int, previous *storage.Service) error {
	if previous == nil {
		if id <= 0 || facts.runtimeEntryIDUsed(id, 0) {
			return newConflictError("service id %d is not available", id)
		}
		if secondaryID != 0 {
			if secondaryID <= 0 || secondaryID == id || facts.runtimeEntryIDUsed(secondaryID, 0) {
				return newConflictError("service secondary entry id %d is not available", secondaryID)
			}
		}
		return nil
	}
	if secondaryID != 0 {
		if secondaryID <= 0 || secondaryID == previous.ID || facts.runtimeEntryIDUsed(secondaryID, previous.ID) {
			return newConflictError("service secondary entry id %d is not available", secondaryID)
		}
		if previous.State.SecondaryEntryID != secondaryID {
			for _, existing := range storage.ServiceRuntimeEntryIDs(*previous) {
				if existing == secondaryID {
					return newConflictError("service secondary entry id %d is not available", secondaryID)
				}
			}
		}
	}
	return nil
}

func (f *serviceFacts) listener(id int) (storage.RelayListenerRow, bool) {
	if position, ok := f.listenerIndex()[id]; ok {
		return f.listenerRows[position], true
	}
	return storage.RelayListenerRow{}, false
}

func (f *serviceFacts) agent(id string) (AgentSummary, bool) {
	agent, ok := f.agents[strings.TrimSpace(id)]
	return agent, ok
}

// cloneService returns a deep copy of a service (typed reflection copy; no
// JSON round trip). Entry tokens are kept.
func cloneService(service storage.Service) storage.Service {
	var cloned storage.Service
	deepCopyValue(reflect.ValueOf(&cloned).Elem(), reflect.ValueOf(service))
	return cloned
}

func serviceIsDeleting(service storage.Service) bool {
	return service.State.Deletion != nil && service.State.Deletion.Pending
}

// serviceRuntimeComparable is the runtime projection of a service on one
// agent without volatile metadata (revision) and without the display fields
// (name, tags) whose edits never produce a revision.
func serviceRuntimeComparable(service storage.Service, agentID string) string {
	rows, err := storage.CompileServiceRows(service)
	if err != nil {
		return "invalid:" + err.Error()
	}
	rows = rows.ForAgent(agentID)
	for index := range rows.HTTPRules {
		rows.HTTPRules[index].Revision = 0
		rows.HTTPRules[index].TagsJSON = ""
	}
	for index := range rows.L4Rules {
		rows.L4Rules[index].Revision = 0
		rows.L4Rules[index].Name = ""
		rows.L4Rules[index].TagsJSON = ""
	}
	data, _ := json.Marshal(rows)
	return string(data)
}

// serviceChangedTargets lists the agents whose runtime entries of this
// service change, plus the relay listener agents of the old and new paths
// (they publish the hop the entry dials).
func serviceChangedTargets(before *storage.Service, after storage.Service, facts *serviceFacts) []string {
	agents := map[string]struct{}{}
	collect := func(service storage.Service) {
		for _, agentID := range storage.ServiceEntryAgentIDs(service) {
			agents[agentID] = struct{}{}
		}
		if serviceIsDeleting(service) && service.EntryAgentID != "" {
			agents[service.EntryAgentID] = struct{}{}
		}
	}
	if before != nil {
		collect(*before)
	}
	collect(after)
	changed := []string{}
	for agentID := range agents {
		left := ""
		if before != nil {
			left = serviceRuntimeComparable(*before, agentID)
		}
		if left != serviceRuntimeComparable(after, agentID) {
			changed = append(changed, agentID)
		}
	}
	if len(changed) == 0 {
		return []string{}
	}
	listeners := []int{}
	if before != nil {
		listeners = append(listeners, serviceListenerIDs(*before)...)
	}
	listeners = append(listeners, serviceListenerIDs(after)...)
	for _, listenerID := range listeners {
		if row, ok := facts.listener(listenerID); ok {
			changed = append(changed, strings.TrimSpace(row.AgentID))
		}
	}
	return uniqueAgentIDs(changed)
}

// serviceListenerIDs lists the relay listeners a service uses, including a
// previous cutover entry, even while it is deleting.
func serviceListenerIDs(service storage.Service) []int {
	copyService := service
	copyService.State.Deletion = nil
	seen := map[int]struct{}{}
	ids := []int{}
	add := func(layers [][]int) {
		for _, layer := range layers {
			for _, id := range layer {
				if _, ok := seen[id]; !ok && id > 0 {
					seen[id] = struct{}{}
					ids = append(ids, id)
				}
			}
		}
	}
	add(storage.ServiceRelayLayers(copyService))
	if cutover := service.State.Cutover; cutover != nil && cutover.Previous != nil {
		add(storage.ServiceRelayLayers(cutover.Previous.Config))
	}
	sort.Ints(ids)
	return ids
}

// serviceRuntimeAgents lists every agent that runs or relays the service.
func serviceRuntimeAgents(service storage.Service, facts *serviceFacts) []string {
	agents := append([]string(nil), storage.ServiceEntryAgentIDs(service)...)
	if len(agents) == 0 && strings.TrimSpace(service.EntryAgentID) != "" {
		agents = append(agents, strings.TrimSpace(service.EntryAgentID))
	}
	for _, listenerID := range serviceListenerIDs(service) {
		if row, ok := facts.listener(listenerID); ok {
			agents = append(agents, strings.TrimSpace(row.AgentID))
		}
	}
	return uniqueAgentIDs(agents)
}

// serviceForwardingChanged reports a change of anything that affects how
// clients reach the backend (everything except name, tags and state).
func serviceForwardingChanged(before, after storage.Service) bool {
	left := cloneService(before)
	right := cloneService(after)
	for _, service := range []*storage.Service{&left, &right} {
		service.Name = ""
		service.Tags = nil
		service.State = storage.ServiceState{}
		service.Revision = 0
		service.CreatedAt = ""
		service.UpdatedAt = ""
	}
	leftJSON, _ := json.Marshal(left)
	rightJSON, _ := json.Marshal(right)
	return string(leftJSON) != string(rightJSON)
}

func serviceInputFromService(service storage.Service) ServiceInput {
	enabled := service.Enabled
	proxyRedirect := service.Options.ProxyRedirect
	passProxyHeaders := service.Options.PassProxyHeaders
	options := ServiceOptionsInput{ServiceOptions: service.Options, ProxyRedirect: &proxyRedirect, PassProxyHeaders: &passProxyHeaders}
	options.ServiceOptions.BasicAuth = nil
	if auth := service.Options.BasicAuth; auth != nil {
		// Users without a password keep their stored hash.
		input := &servicespec.BasicAuthInput{Enabled: auth.Enabled, Realm: auth.Realm}
		for _, user := range auth.Users {
			input.Users = append(input.Users, servicespec.BasicAuthUserInput{Username: user.Username})
		}
		options.BasicAuth = input
	}
	mode := ""
	if service.State.Cutover != nil {
		mode = service.State.Cutover.Mode
	}
	return ServiceInput{
		Kind: service.Kind, Name: service.Name, EntryAgentID: service.EntryAgentID, ServiceAgentID: service.ServiceAgentID,
		Enabled: &enabled, Tags: append([]string(nil), service.Tags...), Entry: service.Entry,
		Backends: append([]storage.ServiceBackend(nil), service.Backends...), LoadBalancing: service.LoadBalancing,
		Routing: service.Routing, Options: options, PolicyRef: service.PolicyRef, EgressProfileID: service.EgressProfileID,
		AccessLogEnabled: service.AccessLogEnabled, CutoverMode: mode,
	}
}

// withoutMutationIdempotency drops the request idempotency key for nested
// writes (listener creation, batch items), so only the service mutation
// itself is bound to the client's Idempotency-Key and captured for the 202
// envelope.
func withoutMutationIdempotency(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	nested, _ := revision.WithMutationContext(ctx, revision.MutationContextOptions{})
	return nested
}

// revisionServiceCommitter persists service writes through the revision
// mutation executor: the services rows, listener ownership and https
// certificate rows change in the same transaction that allocates the
// revisions of the affected agents.
type revisionServiceCommitter struct {
	cfg                   config.Config
	executor              *revision.Executor
	dnsTokenProviderReady func() bool
	dnsCredential         func(context.Context, string) (DNSCredential, error)
}

func (c *revisionServiceCommitter) Commit(ctx context.Context, commit serviceCommit) (serviceCommitResult, error) {
	if c == nil || c.executor == nil {
		return serviceCommitResult{}, errRevisionMutationStoreRequired
	}
	if len(commit.Targets) == 0 {
		return serviceCommitResult{}, fmt.Errorf("%w: service write has no target agent", ErrInvalidArgument)
	}
	var saved []storage.Service
	var revisions map[string]int64
	var certsChanged bool
	var (
		stateTx     *storage.GormStore
		cachedState any
	)
	postCommit := []func(){}
	action := revision.DependencyActionApply
	change := serviceChange(ctx, commit.Kind, true)
	if commit.Delete {
		action = revision.DependencyActionDelete
	}
	result, err := c.executor.Execute(ctx, revision.MutationRequest{
		OperationID:      change.OperationID,
		Kind:             commit.Kind,
		DependencyAction: action,
		ForceRevision:    commit.Force,
		Request:          commit.Request,
		Targets:          configMutationTargets(c.cfg, commit.Targets, nil),
		ResourceState: func(ctx context.Context, tx *storage.GormStore, _ revision.Target) (any, error) {
			if stateTx != tx {
				stateTx = tx
				cachedState = nil
			}
			if cachedState != nil {
				return cachedState, nil
			}
			state, err := serviceRuntimeResourceState(ctx, tx)
			if err != nil {
				return nil, err
			}
			cachedState = state
			return state, nil
		},
		ReplayResourceField: serviceReplayResourceField,
		ReplayResource: func() any {
			if len(saved) == 0 {
				return nil
			}
			return struct {
				storage.Service
				Version string `json:"version"`
			}{redactService(saved[0]), saved[0].ConfigVersion}
		},
		Mutate: func(ctx context.Context, tx *storage.GormStore, allocated map[string]int64) error {
			stateTx = tx
			cachedState = nil
			certsChanged = false
			postCommit = postCommit[:0]
			revisions = allocated
			for _, agentID := range commit.PolicyAgents {
				if err := lockRulePolicyCatalogFence(ctx, tx, agentID, true); err != nil {
					return err
				}
			}
			for _, id := range commit.CreateIDs {
				if _, found, err := tx.GetService(ctx, id); err != nil {
					return err
				} else if found {
					return newConflictError("service id %d already exists", id)
				}
			}
			saved = commit.Prepare(allocated)
			quota := commit.Quota
			if commit.Expected != nil {
				current, err := tx.CheckServiceCurrent(ctx, *commit.Expected)
				if err != nil {
					return serviceConcurrentWriteError(err)
				}
				quota = nil
				for index := range saved {
					var before *storage.Service
					if saved[index].ID == current.ID {
						before = &current
					}
					quota = append(quota, serviceQuotaDeltas(before, &saved[index])...)
				}
			}
			if commit.ValidatePolicy {
				for index := range saved {
					if serviceIsDeleting(saved[index]) {
						continue
					}
					if err := validateServicePolicyRef(ctx, tx, &saved[index]); err != nil {
						return serviceAdmissionFieldError("policy_ref", err)
					}
				}
			}
			if err := applyServiceQuota(ctx, tx, quota); err != nil {
				return err
			}
			if err := tx.SaveServiceChanges(ctx, saved, change); err != nil {
				return err
			}
			for listenerID, serviceID := range commit.ManagedListeners {
				if err := tx.SetRelayListenerManagedBy(ctx, listenerID, serviceID); err != nil {
					return err
				}
			}
			actions, changed, err := c.prepareCertificatesWithStatus(ctx, tx, saved)
			if err != nil {
				return err
			}
			certsChanged = changed
			postCommit = append(postCommit, actions...)
			return nil
		},
	})
	if err != nil {
		return serviceCommitResult{}, err
	}
	runConfigPostCommitActions(postCommit)
	operation := ServiceOperation{
		ID: result.Operation.ID, Kind: result.Operation.Kind, Status: result.Operation.Status, NoOp: result.NoOp,
		Agents: make([]ServiceOperationAgent, 0, len(result.Agents)),
	}
	for _, agent := range result.Agents {
		operation.Agents = append(operation.Agents, ServiceOperationAgent{AgentID: agent.AgentID, DesiredRevision: agent.DesiredRevision})
	}
	return serviceCommitResult{Operation: operation, Revisions: revisions, Saved: saved, CertificatesChanged: certsChanged}, nil
}

// prepareCertificates makes sure every https entry of the written services
// has a managed certificate targeting its entry agent, as https rules did.
func (c *revisionServiceCommitter) prepareCertificates(ctx context.Context, tx *storage.GormStore, services []storage.Service) ([]func(), error) {
	actions, _, err := c.prepareCertificatesWithStatus(ctx, tx, services)
	return actions, err
}

func (c *revisionServiceCommitter) prepareCertificatesWithStatus(ctx context.Context, tx *storage.GormStore, services []storage.Service) ([]func(), bool, error) {
	helper := &ruleService{
		cfg: c.cfg, store: tx, revisionMutation: true,
		dnsTokenProviderReady: c.dnsTokenProviderReady, dnsCredential: c.dnsCredential,
	}
	actions := []func(){}
	anyChanged := false
	for _, service := range services {
		if service.Kind != storage.ServiceKindWeb || serviceIsDeleting(service) {
			continue
		}
		scheme, _, ok := parseRuleFrontendTarget(service.Entry.FrontendURL)
		if !ok || scheme != "https" {
			continue
		}
		rule := HTTPRule{AgentID: service.EntryAgentID, FrontendURL: service.Entry.FrontendURL, Tags: append([]string(nil), service.Tags...)}
		original, next, changed, err := helper.prepareManagedCertificatesForRuleMutation(ctx, service.EntryAgentID, &rule, nil, false)
		if err != nil {
			return nil, false, err
		}
		if !changed {
			continue
		}
		anyChanged = true
		issueIDs, err := helper.prepareAutoManagedDNSCertificateIssues(original, next)
		if err != nil {
			return nil, false, err
		}
		if err := tx.SaveManagedCertificates(ctx, next); err != nil {
			return nil, false, err
		}
		for _, certID := range issueIDs {
			certID := certID
			actions = append(actions, func() { ManagedCertificateDispatcher().Submit(certID) })
		}
	}
	return actions, anyChanged, nil
}

// serviceRuntimeResourceState is the global runtime projection of all
// services. Any runtime change makes every target of the mutation changed,
// as the rule-era resource state did.
func serviceRuntimeResourceState(ctx context.Context, tx *storage.GormStore) (any, error) {
	services, err := tx.ListServices(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := storage.CompileServicesRows(services)
	if err != nil {
		return nil, err
	}
	for index := range rows.HTTPRules {
		rows.HTTPRules[index].Revision = 0
	}
	for index := range rows.L4Rules {
		rows.L4Rules[index].Revision = 0
	}
	return rows, nil
}

// taskServiceProbeRunner dispatches probe_backend_reachability and waits a
// bounded time for the result.
type taskServiceProbeRunner struct {
	tasks   *TaskService
	timeout time.Duration
}

func (r taskServiceProbeRunner) Probe(ctx context.Context, agentID string, payload map[string]any) (map[string]any, string, error) {
	if r.tasks == nil {
		return nil, "", errTaskSessionUnavailable
	}
	record, err := r.tasks.CreateAndDispatchContext(ctx, TaskCreateRequest{AgentID: agentID, Type: serviceProbeTaskType, Payload: payload})
	if err != nil {
		return nil, "", err
	}
	if record.State == "completed" {
		return record.Result, record.ID, nil
	}
	waitCtx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	final, err := r.tasks.WaitForTask(waitCtx, record.ID)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
			return nil, record.ID, nil
		}
		return map[string]any{"status": "untested", "error": err.Error()}, record.ID, nil
	}
	return final.Result, final.ID, nil
}
