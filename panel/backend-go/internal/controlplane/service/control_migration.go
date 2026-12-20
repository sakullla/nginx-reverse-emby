package service

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	goagentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

const (
	controlMigrationInterval  = 5 * time.Second
	controlMigrationFreshness = 5 * time.Minute
)

type AgentControlMigrationReport = goagentembedded.AgentControlMigrationReport

type ControlMigrationHandshake struct {
	AgentID       string
	CertificateID string
	Strict        bool
	Server        AgentControlHandshake
	ValidUntil    time.Time
}

type ControlMigrationBlocker struct {
	AgentID   string    `json:"agent_id,omitempty"`
	Kind      string    `json:"kind"`
	Resource  string    `json:"resource,omitempty"`
	Code      string    `json:"code"`
	LastProof time.Time `json:"last_proof,omitempty"`
}

type ControlMigrationStatus struct {
	Enabled     bool                      `json:"enabled"`
	Phase       string                    `json:"phase"`
	Mode        pkicrypto.TransportMode   `json:"mode"`
	OperationID string                    `json:"operation_id,omitempty"`
	Required    int                       `json:"required"`
	Ready       int                       `json:"ready"`
	Authority   int64                     `json:"ca_generation,omitempty"`
	CommittedAt *time.Time                `json:"strict_committed_at,omitempty"`
	Blockers    []ControlMigrationBlocker `json:"blockers"`
}

type migrationAgentObservation struct {
	report     AgentControlMigrationReport
	inner      bool
	receivedAt time.Time
	revision   int64
}

type ControlMigrationOptions struct {
	Store             *storage.GormStore
	Policy            *pkicrypto.TransportPolicy
	Runtime           func() *InternalPKIService
	Signer            PKIEnrollmentAuthoritySigner
	LocalID           string
	LocalEnabled      bool
	LocalReport       func(context.Context, []storage.RelayListener) (AgentControlMigrationReport, error)
	ActivateLocal     func(context.Context) error
	HostReadiness     func(context.Context, string, int64) ([]ControlMigrationRPCProof, error)
	LockHostReadiness func([]ControlMigrationRPCProof) (func(), bool)
	ActivateHost      func(context.Context) error
	FenceControl      func()
	Interval          time.Duration
	Logger            *log.Logger
}

// ControlMigration advances one durable migration under the existing PKI
// authority lease. Evidence is deliberately process-local. Restarting the
// coordinator requires fresh reports, while the committed floor survives.
type ControlMigration struct {
	options           ControlMigrationOptions
	status            atomic.Pointer[ControlMigrationStatus]
	operation         atomic.Pointer[storage.PKITransportMigrationState]
	legacy            context.Context
	fenceLegacy       context.CancelFunc
	fenceOnce         sync.Once
	strictFloorSynced bool

	mu            sync.Mutex
	reports       map[string]migrationAgentObservation
	handshakes    map[string]ControlMigrationHandshake
	taskStreams   map[string]context.Context
	probeTargets  map[string][]storage.RelayListener
	setCapacity   func(int)
	notices       map[string]pkicrypto.SignedControlMigration
	topologies    map[string]migrationNodeTopology
	channelProofs map[migrationChannelProofKey][]migrationChannelProof
}

func NewControlMigration(options ControlMigrationOptions, state storage.PKITransportMigrationState) *ControlMigration {
	legacy, cancel := context.WithCancel(context.Background())
	m := &ControlMigration{
		options: options, legacy: legacy, fenceLegacy: cancel,
		reports:       make(map[string]migrationAgentObservation),
		handshakes:    make(map[string]ControlMigrationHandshake),
		taskStreams:   make(map[string]context.Context),
		notices:       make(map[string]pkicrypto.SignedControlMigration),
		topologies:    make(map[string]migrationNodeTopology),
		channelProofs: make(map[migrationChannelProofKey][]migrationChannelProof),
	}
	m.publishOperation(state)
	if options.Policy.Mode() == pkicrypto.TransportStrict {
		m.fenceLegacy()
	}
	m.publishStatus(state, "", 0, 0, 0, nil)
	return m
}

func (m *ControlMigration) BindCapacity(update func(int)) {
	m.setCapacity = update
}

func (m *ControlMigration) Enabled() bool {
	state := m.operation.Load()
	return state != nil && state.OperationID != ""
}

// LegacyAllowed checks the durable commit before accepting another legacy
// request during an enabled migration, even before local convergence runs.
func (m *ControlMigration) LegacyAllowed(ctx context.Context) (bool, error) {
	if m.options.Policy.Mode() == pkicrypto.TransportStrict {
		return false, nil
	}
	state, err := m.options.Store.LoadPKITransportMigration(ctx)
	return err == nil && state.StrictCommittedAt == nil, err
}

func (m *ControlMigration) LegacyContext() context.Context { return m.legacy }

func (m *ControlMigration) Status() ControlMigrationStatus { return *m.status.Load() }

func (m *ControlMigration) Enable(ctx context.Context) (ControlMigrationStatus, error) {
	if m.Enabled() {
		return m.Status(), nil
	}
	runtime := m.options.Runtime()
	if runtime == nil {
		return ControlMigrationStatus{}, ErrPKIRuntimeUnavailable
	}
	grant, err := runtime.lease.RequirePKILease(ctx)
	if err != nil {
		return ControlMigrationStatus{}, err
	}
	id, err := randomPKIIdentifier(rand.Reader)
	if err != nil {
		return ControlMigrationStatus{}, err
	}
	state, err := m.options.Store.EnablePKITransportMigration(ctx, controlMigrationFence(grant), "transport-"+id, time.Now().UTC())
	if err != nil {
		return ControlMigrationStatus{}, err
	}
	m.publishOperation(state)
	m.publishStatus(state, "waiting_for_agents", 0, 0, 0, nil)
	return m.Status(), nil
}

func (m *ControlMigration) publishOperation(state storage.PKITransportMigrationState) {
	for {
		previous := m.operation.Load()
		if previous != nil && previous.OperationID != "" &&
			(state.OperationID == "" || (previous.StrictCommittedAt != nil && state.StrictCommittedAt == nil)) {
			return
		}
		if m.operation.CompareAndSwap(previous, &state) {
			return
		}
	}
}

func (m *ControlMigration) publishStatus(state storage.PKITransportMigrationState, phase string, required, ready int, authority int64, blockers []ControlMigrationBlocker) {
	if phase == "" {
		phase = "disabled"
		if state.StrictCommittedAt != nil {
			phase = "applying_strict"
		} else if state.OperationID != "" {
			phase = "waiting_for_agents"
		}
	}
	if blockers == nil {
		blockers = []ControlMigrationBlocker{}
	}
	m.status.Store(&ControlMigrationStatus{
		Enabled: state.OperationID != "", Phase: phase, Mode: m.options.Policy.Mode(), OperationID: state.OperationID,
		Required: required, Ready: ready, Authority: authority,
		CommittedAt: state.StrictCommittedAt, Blockers: blockers,
	})
}

func (m *ControlMigration) ObserveHandshake(proof ControlMigrationHandshake) {
	if !m.Enabled() || proof.AgentID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if previous := m.handshakes[proof.AgentID]; !previous.Server.At.After(proof.Server.At) {
		m.handshakes[proof.AgentID] = proof
	}
}

// ObserveHeartbeat must follow token verification. Reports from the legacy
// carrier can record capability and blockers but cannot certify readiness.
func (m *ControlMigration) ObserveHeartbeat(agentID string, revision int64, report AgentControlMigrationReport, tunneled bool) {
	if !m.Enabled() || agentID == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reports[agentID] = migrationAgentObservation{report: report, inner: tunneled, revision: revision, receivedAt: time.Now().UTC()}
}

// ObserveTaskStream ties liveness to a registered inner request for the
// current Agent. A replaced stream can close without removing its successor.
func (m *ControlMigration) ObserveTaskStream(agentID string, ctx context.Context) func() {
	m.mu.Lock()
	m.taskStreams[agentID] = ctx
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.taskStreams[agentID] == ctx {
			delete(m.taskStreams, agentID)
		}
	}
}

func (m *ControlMigration) ProbeTargets(agentID string) []storage.RelayListener {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.probeTargets[agentID]
}

func (m *ControlMigration) BootstrapFingerprint(ctx context.Context) (string, error) {
	authorities, err := m.options.Store.ListAgentControlAuthorities(ctx)
	if err != nil {
		return "", err
	}
	active, found := activePKIAuthority(authorities)
	if !found {
		return "", ErrPKIRuntimeUnavailable
	}
	return active.FingerprintSHA256, nil
}

// The persisted rollout survives a PKI epoch change. Each wire operation
// requires a confirmed Agent adoption in the current trusted epoch.
func controlMigrationOperationID(id string, epoch int64) string {
	return fmt.Sprintf("%s:%d", id, epoch)
}

func controlMigrationNoticePhase(report AgentControlMigrationReport, operationID string, epoch int64, canCommit bool) pkicrypto.ControlMigrationPhase {
	if canCommit && report.Adopted && report.OperationID == operationID && report.PKIEpoch == epoch {
		return pkicrypto.ControlMigrationStrict
	}
	return pkicrypto.ControlMigrationOffer
}

// Notice binds the operation to the security snapshot carried by the reply.
func (m *ControlMigration) Notice(ctx context.Context, agentID string, snapshot *storage.PKISecuritySnapshot, report AgentControlMigrationReport, tunneled, bootstrap bool) (*pkicrypto.SignedControlMigration, error) {
	state := m.operation.Load()
	if state == nil || state.OperationID == "" || agentID == "" || snapshot == nil {
		return nil, nil
	}
	if !bootstrap && (report.Version != pkicrypto.ControlMigrationVersion || report.Carrier != pkicrypto.ControlMigrationCarrierPOST) {
		return nil, nil
	}
	operationID := controlMigrationOperationID(state.OperationID, snapshot.PKIEpoch)
	strictCommitted := state.StrictCommittedAt != nil && m.options.Policy.Mode() == pkicrypto.TransportStrict
	phase := controlMigrationNoticePhase(report, operationID, snapshot.PKIEpoch, tunneled && !bootstrap && strictCommitted)
	if !bootstrap && report.Mode == pkicrypto.TransportStrict && phase == pkicrypto.ControlMigrationStrict {
		return nil, nil
	}
	now := time.Now().UTC()
	m.mu.Lock()
	cached := m.notices[agentID]
	m.mu.Unlock()
	if cached.OperationID == operationID && cached.DomainID == snapshot.PKIDomainID &&
		cached.Epoch == snapshot.PKIEpoch && cached.SecurityRevision == snapshot.SecurityRevision &&
		cached.SignerGeneration == snapshot.SignerGeneration && cached.Phase == phase && now.Before(cached.ExpiresAt.Add(-time.Minute)) {
		return &cached, nil
	}
	authorities, err := m.options.Store.ListAgentControlAuthorities(ctx)
	if err != nil {
		return nil, err
	}
	active, ok := activePKIAuthority(authorities)
	if !ok || active.PKIDomainID != snapshot.PKIDomainID || active.Generation != snapshot.SignerGeneration {
		return nil, nil
	}
	var matchedRoot bool
	for _, root := range snapshot.TrustRoots {
		if root.Status == "active" && root.AuthorityID == active.ID && root.FingerprintSHA256 == active.FingerprintSHA256 {
			matchedRoot = true
			break
		}
	}
	if !matchedRoot {
		return nil, nil
	}
	signer, err := m.options.Signer.LoadSigner(ctx, active)
	if err != nil {
		return nil, err
	}
	signed, err := pkicrypto.SignControlMigration(rand.Reader, signer, pkicrypto.ControlMigrationNotice{
		Version: pkicrypto.ControlMigrationVersion, AgentID: agentID, DomainID: snapshot.PKIDomainID,
		Epoch: snapshot.PKIEpoch, SecurityRevision: snapshot.SecurityRevision, SignerGeneration: snapshot.SignerGeneration,
		OperationID: operationID, Carrier: pkicrypto.ControlMigrationCarrierPOST, Phase: phase,
		IssuedAt: now, ExpiresAt: now.Add(pkicrypto.ControlMigrationNoticeLifetime),
	})
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	m.notices[agentID] = signed
	m.mu.Unlock()
	return &signed, nil
}

func (m *ControlMigration) Run(ctx context.Context) {
	interval := m.options.Interval
	if interval <= 0 {
		interval = controlMigrationInterval
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		checkCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		err := m.reconcile(checkCtx)
		cancel()
		if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, ErrPKILeaseNotHeld) && m.options.Logger != nil {
			m.options.Logger.Printf("[agent-control] automatic migration: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *ControlMigration) reconcile(ctx context.Context) error {
	state, err := m.options.Store.LoadPKITransportMigration(ctx)
	if err != nil {
		return err
	}
	m.publishOperation(state)
	if state.OperationID == "" {
		return nil
	}
	var convergenceBlockers []ControlMigrationBlocker
	var convergenceErr error
	if state.StrictCommittedAt != nil {
		convergenceBlockers, convergenceErr = m.convergeCommittedPolicy(ctx)
	}
	pki, err := m.options.Store.LoadPKICanonicalState(ctx)
	if err != nil {
		return err
	}
	active, ok := activePKIAuthority(pki.Authorities)
	if !ok || pki.Settings == nil {
		m.publishStatus(state, "waiting_for_agents", 0, 0, 0, []ControlMigrationBlocker{{Kind: "authority", Code: "authority_unavailable"}})
		return nil
	}
	agents, err := m.options.Store.ListAgents(ctx)
	if err != nil {
		return err
	}
	// Each node can hold a live stream and a separate control HTTP session.
	// Leave room for overlapping reconnects and short-lived proofs.
	if m.setCapacity != nil {
		m.setCapacity(max(256, len(agents)*6+64))
	}
	manifest, err := m.loadMigrationManifest(ctx, agents, pki)
	if err != nil {
		return err
	}
	m.mu.Lock()
	m.probeTargets = manifest.probeTargets
	for id := range m.reports {
		if !manifest.containsAgent(id) {
			delete(m.reports, id)
			delete(m.handshakes, id)
			delete(m.notices, id)
		}
	}
	for key := range m.channelProofs {
		if !manifest.containsAgent(key.agentID) {
			delete(m.channelProofs, key)
		}
	}
	m.mu.Unlock()

	root, err := parsePKIAuthorityCertificate(active.CertificatePEM)
	if err != nil {
		return err
	}
	strictRoot := pkicrypto.KeyProfile(root.PublicKey) == pkicrypto.MLDSA65
	local, localErr := m.collectLocal(ctx, manifest)
	hostGeneration := fmt.Sprintf("control-plane:%d:%d", pki.Settings.PKIEpoch, active.Generation)
	var hostProofs []ControlMigrationRPCProof
	var hostErr error
	if strictRoot && m.options.HostReadiness != nil {
		hostProofs, hostErr = m.options.HostReadiness(ctx, hostGeneration, pki.Settings.SecurityRevision)
	}
	now := time.Now().UTC()
	m.mu.Lock()
	blockers := m.agentBlockers(manifest, pki, active, state, local, localErr, now, strictRoot)
	m.mu.Unlock()
	blockers = append(blockers, convergenceBlockers...)
	if hostErr != nil {
		blockers = append(blockers, ControlMigrationBlocker{Kind: "plugin_rpc", Code: "rpc_roster_pending"})
	}
	for _, proof := range hostProofs {
		if !validMigrationRPC(proof, hostGeneration, pki.Settings.SecurityRevision, now) ||
			(state.StrictCommittedAt != nil && proof.Transport == "tcp" && proof.ProbeAttemptID != proof.ActiveAttemptID) {
			blockers = append(blockers, ControlMigrationBlocker{
				Kind: "plugin_rpc", Resource: proof.InstanceID, Code: "rpc_handshake_pending", LastProof: proof.ObservedAt,
			})
		}
	}
	phase := "waiting_for_agents"
	if strictRoot {
		phase = "verifying_links"
	}
	if state.StrictCommittedAt != nil {
		phase = "applying_strict"
		if len(blockers) == 0 {
			phase = "complete"
		}
		m.publishStatus(state, phase, len(manifest.agents), readyMigrationAgents(manifest, blockers), active.Generation, blockers)
		return convergenceErr
	}
	if len(blockers) != 0 {
		m.publishStatus(state, phase, len(manifest.agents), readyMigrationAgents(manifest, blockers), active.Generation, blockers)
		return nil
	}

	runtime := m.options.Runtime()
	if runtime == nil {
		return ErrPKIRuntimeUnavailable
	}
	grant, err := runtime.lease.RequirePKILease(ctx)
	if err != nil {
		return err
	}
	if !strictRoot {
		op, err := runtime.startControlMigrationRotation(ctx, state.OperationID, active, grant)
		if err != nil {
			blockers = []ControlMigrationBlocker{{Kind: "authority", Resource: op, Code: "rotation_blocked"}}
		}
		m.publishStatus(state, "rotating_ca", len(manifest.agents), len(manifest.agents), active.Generation, blockers)
		return err
	}
	if m.options.LockHostReadiness != nil {
		release, current := m.options.LockHostReadiness(hostProofs)
		if !current {
			return errors.New("control-plane RPC roster changed before strict commit")
		}
		defer release()
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	state, err = m.options.Store.CommitPKITransportMigration(ctx, controlMigrationFence(grant), storage.PKITransportMigrationCommit{
		OperationID: state.OperationID, AuthorityID: active.ID, AuthorityFingerprint: active.FingerprintSHA256,
		SecurityRevision: pki.Settings.SecurityRevision, AuthorityGeneration: active.Generation, CommittedAt: now,
	}, func(tx *storage.PKITransaction) error {
		return m.recheckMigrationManifest(ctx, tx, manifest, state, active, local, localErr, hostProofs)
	})
	if err != nil {
		return err
	}
	m.publishOperation(state)
	err = m.applyCommittedPolicy()
	m.publishStatus(state, "applying_strict", len(manifest.agents), 0, active.Generation, nil)
	return err
}

func (m *ControlMigration) convergeCommittedPolicy(ctx context.Context) ([]ControlMigrationBlocker, error) {
	var blockers []ControlMigrationBlocker
	markerErr := m.applyCommittedPolicy()
	if markerErr != nil {
		blockers = append(blockers, ControlMigrationBlocker{Kind: "policy", Code: "strict_marker_retry"})
	}
	var hostErr, localErr error
	if m.options.ActivateHost != nil {
		hostErr = m.options.ActivateHost(ctx)
		if hostErr != nil {
			blockers = append(blockers, ControlMigrationBlocker{Kind: "plugin_rpc", Code: "strict_mode_pending"})
		}
	}
	if m.options.ActivateLocal != nil {
		localErr = m.options.ActivateLocal(ctx)
		if localErr != nil {
			blockers = append(blockers, ControlMigrationBlocker{AgentID: m.options.LocalID, Kind: "agent", Code: "strict_mode_pending"})
		}
	}
	return blockers, errors.Join(markerErr, hostErr, localErr)
}

func (m *ControlMigration) applyCommittedPolicy() error {
	var err error
	if !m.strictFloorSynced {
		err = m.options.Policy.PromoteCommittedStrict()
		m.strictFloorSynced = err == nil
	}
	m.fenceOnce.Do(func() {
		m.fenceLegacy()
		if m.options.FenceControl != nil {
			m.options.FenceControl()
		}
	})
	return err
}

func controlMigrationFence(grant PKILeaseGrant) storage.PKILeaseFence {
	return storage.PKILeaseFence{
		PKIDomainID: grant.PKIDomainID, PKIEpoch: grant.PKIEpoch, InstanceID: grant.InstanceID,
		LeaseTerm: grant.LeaseTerm, LeaseDeadline: grant.LeaseDeadline,
	}
}

func (s *InternalPKIService) startControlMigrationRotation(ctx context.Context, id string, active storage.PKIAuthorityRow, grant PKILeaseGrant) (string, error) {
	if s.authority == nil {
		return "", ErrPKIRuntimeUnavailable
	}
	const reason = "Automatically rotate Agent control PKI to ML-DSA-65"
	const operator = "system:control-migration"
	key := fmt.Sprintf("%s:%d:%s:%s", id, grant.PKIEpoch, active.ID, pkicrypto.MLDSA65)
	payload, err := marshalPKIAuthorityQueuedPayload(reason, operator, pkicrypto.MLDSA65)
	if err != nil {
		return "", err
	}
	var job storage.PKILifecycleJobRow
	err = s.store.WithPKITransaction(ctx, func(tx *storage.PKITransaction) error {
		if err := requirePKIEnrollmentLeaseFence(ctx, tx, grant); err != nil {
			return err
		}
		current, found, err := tx.GetActivePKIAuthorityForUpdate(ctx, grant.PKIDomainID)
		if err != nil {
			return err
		}
		if !found || current.ID != active.ID || current.FingerprintSHA256 != active.FingerprintSHA256 {
			return ErrPKILifecycleInvalid
		}
		existing, found, err := tx.FindPKILifecycleJobByIdempotencyForUpdate(ctx, key)
		if err != nil {
			return err
		}
		if found {
			job = existing
			return nil
		}
		for _, kind := range []string{"ca_rotate", "emergency_ca_rotate"} {
			running, found, err := tx.FindActivePKILifecycleJobForTargetForUpdate(ctx, grant.PKIDomainID, "pki_domain", grant.PKIDomainID, kind)
			if err != nil {
				return err
			}
			if found {
				job = running
				return nil
			}
		}
		jobID, err := randomPKIIdentifier(s.random)
		if err != nil {
			return err
		}
		now, deadline := s.clock().UTC(), grant.LeaseDeadline
		job = storage.PKILifecycleJobRow{
			ID: "pki-op-" + jobID, PKIDomainID: grant.PKIDomainID, TargetType: "pki_domain", TargetID: grant.PKIDomainID,
			Kind: "ca_rotate", Phase: "queued", State: storage.PKILifecycleJobStatePending, OperationID: "pki-op-" + jobID,
			IdempotencyKey: key, RuntimeJSON: payload, LeaseOwner: grant.InstanceID, LeaseDeadline: &deadline, CreatedAt: now, UpdatedAt: now,
		}
		return tx.CreatePKILifecycleJob(ctx, job)
	})
	if err != nil {
		return "", err
	}
	if job.IdempotencyKey != key {
		return job.ID, nil
	}
	if job.State == storage.PKILifecycleJobStateFailed || job.State == storage.PKILifecycleJobStateCancelled {
		return job.ID, fmt.Errorf("CA rotation %s stopped in phase %s", job.ID, job.Phase)
	}
	return job.ID, nil
}

func validControlMigrationTime(at, expires, now time.Time) bool {
	return !at.IsZero() && !at.After(now.Add(15*time.Second)) && at.After(now.Add(-controlMigrationFreshness)) && expires.After(now)
}

func strictControlMigrationTLS(version uint16, group string) bool {
	if version != tls.VersionTLS13 {
		return false
	}
	for _, hybrid := range []tls.CurveID{tls.X25519MLKEM768, tls.SecP256r1MLKEM768, tls.SecP384r1MLKEM1024} {
		if strings.EqualFold(group, hybrid.String()) {
			return true
		}
	}
	return false
}
