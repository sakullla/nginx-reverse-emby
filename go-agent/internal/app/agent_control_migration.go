package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"log"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	modulepki "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/pki"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

const (
	agentControlCheckPath       = "/api/agent-control/check"
	agentControlRecheckInterval = time.Minute
	controlLinkRefreshInterval  = 15 * time.Second
	controlLinkMaximumAge       = 45 * time.Second
)

type agentControlMigration struct {
	cfg         Config
	store       *modulepki.Store
	tunnel      *control.AgentPOSTTunnel
	policy      *pkicrypto.TransportPolicy
	adopted     atomic.Bool
	persist     func(string, string, pkicrypto.VerifiedControlMigration) error
	reconnect   func()
	activate    func(context.Context) error
	readiness   func(context.Context, ...model.RelayListener) (model.AgentControlMigrationReport, error)
	generation  func() string
	strictMu    sync.Mutex
	converged   bool
	workerCtx   context.Context
	stopWorkers context.CancelFunc
	workers     sync.WaitGroup
	closed      bool

	mu             sync.Mutex
	state          pkicrypto.AgentControlMigrationState
	blocker        string
	lastCheck      time.Time
	checking       bool
	checkedState   pkicrypto.AgentControlMigrationState
	checkedCertID  string
	checkedMode    pkicrypto.TransportMode
	relayTargets   []model.RelayListener
	relayTargetRev uint64
	linkReport     model.AgentControlMigrationReport
	linkReportKey  controlLinkReadinessKey
	linkReportAt   time.Time
	linkChecking   bool
}

type controlLinkReadinessKey struct {
	epoch, revision    int64
	certID, generation string
	targets            uint64
	mode               pkicrypto.TransportMode
}

func newAgentControlMigration(cfg Config, store *modulepki.Store, policy *pkicrypto.TransportPolicy, state pkicrypto.AgentControlMigrationState, adopted bool) (*agentControlMigration, error) {
	baseURL := cfg.MasterURL
	if baseURL == "" {
		baseURL = cfg.AgentControlURL
	}
	var outerTLS *tls.Config
	if cfg.AgentControlURL != "" && strings.TrimRight(strings.TrimSpace(baseURL), "/") == cfg.AgentControlURL {
		outerTLS = agentControlTLS(cfg, store).Config()
	}
	tunnel, err := control.NewAgentPOSTTunnel(baseURL, cfg.HTTPTransport, outerTLS)
	if err != nil {
		if adopted {
			return nil, err
		}
		return nil, nil
	}
	if adopted && !state.MatchesEndpoint(cfg.AgentID, tunnel.BaseURL()) {
		return nil, errors.New("the configured panel address or Agent identity differs from the adopted control tunnel")
	}
	ctx, cancel := context.WithCancel(context.Background())
	migration := &agentControlMigration{
		cfg: cfg, store: store, tunnel: tunnel, policy: policy, state: state,
		persist: pkicrypto.PersistAgentControlMigration, workerCtx: ctx, stopWorkers: cancel,
	}
	migration.adopted.Store(adopted)
	return migration, nil
}

func (m *agentControlMigration) tls() control.AgentTLS {
	config := agentControlTLS(m.cfg, m.store)
	loadTrust := config.Trust
	config.Trust = func() (model.PKISecuritySnapshot, error) {
		snapshot, err := loadTrust()
		if err != nil {
			return snapshot, err
		}
		m.mu.Lock()
		domain := m.state.DomainID
		m.mu.Unlock()
		if domain != "" && domain != snapshot.PKIDomainID {
			return model.PKISecuritySnapshot{}, errors.New("Agent control tunnel trust differs from the adopted PKI domain")
		}
		return snapshot, nil
	}
	config.Mode = m.policy.Mode()
	config.Tunneled = true
	config.Endpoint = m.tunnel.BaseURL()
	return config
}

func (m *agentControlMigration) transport(baseURL string, directTLS func() *tls.Config) *control.AgentControlTransport {
	return m.tunnel.Transport(baseURL, m.adopted.Load, directTLS, func() *tls.Config { return m.tls().Config() })
}

func (m *agentControlMigration) check(ctx context.Context, clientCert func(*tls.CertificateRequestInfo) (*tls.Certificate, error)) error {
	transportTLS := m.tls()
	if clientCert != nil {
		transportTLS.ClientCert = clientCert
	}
	client := m.tunnel.Client(transportTLS.Config)
	defer client.CloseIdleConnections()
	return checkAgentControl(ctx, client, m.tunnel.RequestURL(agentControlCheckPath), m.cfg.AgentToken)
}

func (m *agentControlMigration) apply(ctx context.Context, reply control.PKIHeartbeatReply) {
	if reply.Tunneled && len(reply.MigrationRelayListeners) != 0 {
		var listeners []model.RelayListener
		if err := json.Unmarshal(reply.MigrationRelayListeners, &listeners); err == nil {
			m.mu.Lock()
			if !reflect.DeepEqual(m.relayTargets, listeners) {
				m.relayTargets = listeners
				m.relayTargetRev++
			}
			m.mu.Unlock()
		}
	}
	raw := reply.Migration
	if len(raw) == 0 || string(raw) == "null" {
		return
	}
	var signed pkicrypto.SignedControlMigration
	if err := json.Unmarshal(raw, &signed); err != nil {
		m.reportBlocker("invalid_notice", err)
		return
	}
	if signed.Phase == pkicrypto.ControlMigrationStrict && !reply.Tunneled {
		m.reportBlocker("strict_notice_outside_tunnel", errors.New("strict activation requires an authenticated inner TLS response"))
		return
	}
	security, err := m.store.LoadSecuritySnapshot()
	if err != nil {
		m.reportBlocker("security_snapshot_unavailable", err)
		return
	}
	verified, err := verifyAgentControlMigration(signed, security.Snapshot, m.cfg.AgentID)
	if err != nil {
		m.reportBlocker("invalid_notice", err)
		return
	}
	switch notice := verified.Notice(); notice.Phase {
	case pkicrypto.ControlMigrationOffer:
		m.mu.Lock()
		current := m.state
		m.mu.Unlock()
		if current.Epoch == notice.Epoch && current.OperationID == notice.OperationID &&
			current.SecurityRevision == notice.SecurityRevision && current.SignerGeneration == notice.SignerGeneration {
			m.mu.Lock()
			if m.blocker == "invalid_notice" || m.blocker == "strict_notice_outside_tunnel" {
				m.blocker = ""
			}
			m.mu.Unlock()
			return
		}
		if err := m.check(ctx, nil); err != nil {
			m.reportBlocker("inner_tls_unavailable", err)
			return
		}
		m.persistAdoption(verified)
	case pkicrypto.ControlMigrationStrict:
		previous := m.policy.Mode()
		err := m.policy.ApplyAgentStrict(verified)
		if previous != m.policy.Mode() && m.reconnect != nil {
			m.reconnect()
		}
		if err != nil {
			m.reportBlocker("persist_strict_failed", err)
			return
		}
		m.reconcileStrict(ctx)
	}
}

func (m *agentControlMigration) persistAdoption(verified pkicrypto.VerifiedControlMigration) {
	baseURL := m.tunnel.BaseURL()
	if err := m.persist(m.cfg.DataDir, baseURL, verified); err != nil {
		// Publication may have made the file readable before directory sync
		// failed. Leave the live route unchanged until a retry confirms durability.
		m.reportBlocker("persist_adoption_failed", err)
		return
	}
	state, found, err := pkicrypto.LoadAgentControlMigration(m.cfg.DataDir)
	if err != nil {
		m.reportBlocker("persist_adoption_failed", err)
		return
	}
	if !found || !state.MatchesEndpoint(m.cfg.AgentID, baseURL) {
		m.reportBlocker("persist_adoption_failed", errors.New("persisted control tunnel does not match the selected Agent and address"))
		return
	}
	m.mu.Lock()
	m.state, m.blocker = state, ""
	m.mu.Unlock()
	if !m.adopted.Swap(true) && m.reconnect != nil {
		m.reconnect()
	}
}

func (m *agentControlMigration) reconcileStrict(ctx context.Context) {
	m.strictMu.Lock()
	defer m.strictMu.Unlock()
	if m.converged || m.activate == nil || !m.adopted.Load() || m.policy.Mode() != pkicrypto.TransportStrict {
		return
	}
	if err := m.activate(ctx); err != nil {
		m.reportBlocker("strict_activation_pending", err)
		return
	}
	m.converged = true
	m.mu.Lock()
	m.blocker = ""
	m.mu.Unlock()
}

func (m *agentControlMigration) report(ctx context.Context, ack *model.PKISecurityAcknowledgement) *model.AgentControlMigrationReport {
	m.reconcileStrict(ctx)
	report := model.AgentControlMigrationReport{
		Version: pkicrypto.ControlMigrationVersion, Carrier: pkicrypto.ControlMigrationCarrierPOST,
		Mode: m.policy.Mode(), Adopted: m.adopted.Load(),
	}
	if ack != nil {
		report.PKIDomainID = ack.PKIDomainID
		report.PKIEpoch, report.SecurityRevision, report.CertificateID = ack.PKIEpoch, ack.SecurityRevision, ack.CertificateID
	}
	generation := ""
	if m.generation != nil {
		generation = m.generation()
	}
	m.mu.Lock()
	if !m.closed && report.Adopted && ack != nil && m.readiness != nil && generation != "" {
		key := controlLinkReadinessKey{
			epoch: ack.PKIEpoch, revision: ack.SecurityRevision, certID: ack.CertificateID,
			generation: generation, targets: m.relayTargetRev, mode: report.Mode,
		}
		now := time.Now()
		report.Generation = generation
		if key == m.linkReportKey && now.Sub(m.linkReportAt) < controlLinkMaximumAge {
			current := m.linkReport
			report.SignerGeneration, report.CAGeneration = current.SignerGeneration, current.CAGeneration
			report.Generation, report.Relay, report.Channel, report.RPC = generation, current.Relay, current.Channel, current.RPC
			report.Blocker = current.Blocker
		}
		if !m.linkChecking && (key != m.linkReportKey || now.Sub(m.linkReportAt) >= controlLinkRefreshInterval) {
			m.linkChecking = true
			listeners := m.relayTargets
			m.workers.Go(func() { m.refreshLinkReadiness(m.workerCtx, key, listeners) })
		}
	}
	report.OperationID = m.state.OperationID
	if m.blocker != "" {
		report.Blocker = m.blocker
	}
	if !m.closed && report.Adopted && ack != nil && !m.checking &&
		(time.Since(m.lastCheck) >= agentControlRecheckInterval || m.state != m.checkedState ||
			report.CertificateID != m.checkedCertID || report.Mode != m.checkedMode) {
		m.checking = true
		m.lastCheck = time.Now()
		m.checkedState, m.checkedCertID, m.checkedMode = m.state, report.CertificateID, report.Mode
		m.workers.Go(func() { m.refreshHandshake(m.workerCtx) })
	}
	m.mu.Unlock()
	return &report
}

func (m *agentControlMigration) close() {
	m.mu.Lock()
	m.closed = true
	m.stopWorkers()
	m.mu.Unlock()
	m.workers.Wait()
	m.tunnel.CloseIdleConnections()
}

func (m *agentControlMigration) refreshLinkReadiness(ctx context.Context, key controlLinkReadinessKey, listeners []model.RelayListener) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	report, err := m.readiness(ctx, listeners...)
	if err != nil {
		report.Blocker = "controlled_links_unavailable"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.linkChecking = false
	m.linkReportKey, m.linkReportAt = key, time.Now()
	m.linkReport = model.AgentControlMigrationReport{Blocker: "controlled_links_unavailable"}
	if report.CertificateID == key.certID && report.PKIEpoch == key.epoch &&
		report.SecurityRevision == key.revision && report.Mode == key.mode && report.Generation == key.generation {
		m.linkReport = report
	}
}

func (m *agentControlMigration) refreshHandshake(ctx context.Context) {
	err := m.check(ctx, nil)
	if err != nil {
		m.reportBlocker("inner_tls_unavailable", err)
	}
	m.mu.Lock()
	if err == nil && m.blocker == "inner_tls_unavailable" {
		m.blocker = ""
	}
	m.checking = false
	m.mu.Unlock()
}

func (m *agentControlMigration) reportBlocker(blocker string, err error) {
	m.mu.Lock()
	changed := blocker != m.blocker
	m.blocker = blocker
	m.mu.Unlock()
	if changed {
		log.Printf("[agent] control migration %s: %v", blocker, err)
	}
}

func verifyAgentControlMigration(signed pkicrypto.SignedControlMigration, snapshot model.PKISecuritySnapshot, agentID string) (pkicrypto.VerifiedControlMigration, error) {
	now := time.Now()
	for _, root := range snapshot.TrustRoots {
		if root.Generation != snapshot.SignerGeneration || root.Status != "active" ||
			now.Before(root.NotBefore) || !now.Before(root.NotAfter) {
			continue
		}
		block, _ := pem.Decode([]byte(root.CertificatePEM))
		if block == nil || block.Type != "CERTIFICATE" {
			return pkicrypto.VerifiedControlMigration{}, errors.New("control migration signer certificate is invalid")
		}
		certificate, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return pkicrypto.VerifiedControlMigration{}, fmt.Errorf("parse control migration signer certificate: %w", err)
		}
		return pkicrypto.VerifyControlMigration(signed, pkicrypto.ControlMigrationTrust{
			DomainID: snapshot.PKIDomainID, Epoch: snapshot.PKIEpoch, SecurityRevision: snapshot.SecurityRevision,
			SignerGeneration: snapshot.SignerGeneration, AgentID: agentID, Signer: certificate.PublicKey,
		}, now)
	}
	return pkicrypto.VerifiedControlMigration{}, errors.New("control migration requires the current active snapshot signer")
}
