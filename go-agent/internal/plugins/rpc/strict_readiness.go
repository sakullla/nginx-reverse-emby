package rpc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	pluginprocess "github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/process"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
)

type StrictRPCReadiness struct {
	InstanceID        string    `json:"instance_id"`
	Generation        string    `json:"generation"`
	RuntimeGeneration string    `json:"runtime_generation"`
	PackageDigest     string    `json:"package_digest"`
	ActiveAttemptID   string    `json:"active_attempt_id"`
	ProbeAttemptID    string    `json:"probe_attempt_id,omitempty"`
	Transport         string    `json:"transport"`
	TLSVersion        uint16    `json:"tls_version,omitempty"`
	TLSGroup          string    `json:"tls_group,omitempty"`
	CertificateSHA256 string    `json:"certificate_sha256,omitempty"`
	AuthoritySHA256   string    `json:"authority_sha256,omitempty"`
	SecurityRevision  int64     `json:"security_revision"`
	ObservedAt        time.Time `json:"observed_at"`
	ExpiresAt         time.Time `json:"expires_at"`
	Blocker           string    `json:"blocker,omitempty"`
	retryAt           time.Time
}

const strictRPCRenewBefore = 90 * time.Second

func rpcProofNeedsRenewal(observed, expires, now time.Time) bool {
	if !now.Before(expires) {
		return true
	}
	renewBefore := strictRPCRenewBefore
	if lifetime := expires.Sub(observed); lifetime > 0 {
		if third := lifetime / 3; third < renewBefore {
			renewBefore = third
		}
	}
	return !now.Add(renewBefore).Before(expires)
}

type rpcTLSProof struct {
	version           uint16
	group             string
	cert, authority   string
	observed, expires time.Time
	credentialExpires time.Time
}

func strictRPCPeerProof(authenticated peer.Peer) (*rpcTLSProof, error) {
	info, ok := authenticated.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) != 1 || len(info.State.VerifiedChains[0]) < 2 {
		return nil, errors.New("strict plugin RPC requires its authenticated TLS attempt chain")
	}
	if err := pkicrypto.ValidateStrictConnection(info.State); err != nil {
		return nil, err
	}
	chain := info.State.VerifiedChains[0]
	now := time.Now().UTC()
	credentialExpires := chain[0].NotAfter
	for _, certificate := range chain {
		if certificate.NotAfter.Before(credentialExpires) {
			credentialExpires = certificate.NotAfter
		}
	}
	expires := now.Add(5 * time.Minute)
	if credentialExpires.Before(expires) {
		expires = credentialExpires
	}
	cert := sha256.Sum256(chain[0].Raw)
	ca := sha256.Sum256(chain[len(chain)-1].Raw)
	return &rpcTLSProof{version: info.State.Version, group: info.State.CurveID.String(), cert: hex.EncodeToString(cert[:]),
		authority: hex.EncodeToString(ca[:]), observed: now, expires: expires, credentialExpires: credentialExpires}, nil
}

func (h *Host) SetTransportPolicy(policy *pkicrypto.TransportPolicy) {
	if h != nil {
		h.transportPolicy.Store(policy)
	}
}

func (h *Host) effectiveTransportMode() pkicrypto.TransportMode {
	if policy := h.transportPolicy.Load(); policy != nil && policy.Mode() == pkicrypto.TransportStrict {
		return pkicrypto.TransportStrict
	}
	return h.transportMode
}

func (h *Host) attemptTransportAllowed(network string, attempt *hostAttempt) bool {
	return !strings.EqualFold(network, "tcp") || h.effectiveTransportMode() != pkicrypto.TransportStrict ||
		(attempt != nil && attempt.transport == pkicrypto.TransportStrict && attempt.proof != nil)
}

func (h *Host) strictOperation(ctx context.Context) (context.Context, func(), error) {
	if h == nil || ctx == nil {
		return nil, nil, errors.New("Agent RPC transport operation requires a host and context")
	}
	h.strictMu.Lock()
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		h.strictMu.Unlock()
		return nil, nil, errors.New("Agent RPC plugin host is closed")
	}
	h.activationWG.Add(1)
	operation, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(h.ctx, cancel)
	h.mu.Unlock()
	return operation, func() {
		stop()
		cancel()
		h.activationWG.Done()
		h.strictMu.Unlock()
	}, nil
}

func (h *Host) activeRPCInstances() []*HostedInstance {
	h.mu.RLock()
	defer h.mu.RUnlock()
	instances := make([]*HostedInstance, 0, len(h.active))
	for _, instance := range h.active {
		instances = append(instances, instance)
	}
	slices.SortFunc(instances, func(a, b *HostedInstance) int { return strings.Compare(a.candidate.InstanceID, b.candidate.InstanceID) })
	return instances
}

func (h *Host) StrictRPCReadiness(ctx context.Context, generation string, securityRevision int64) ([]StrictRPCReadiness, error) {
	if strings.TrimSpace(generation) == "" || securityRevision < 0 {
		return nil, errors.New("Agent RPC readiness requires a running generation and security revision")
	}
	ctx, finish, err := h.strictOperation(ctx)
	if err != nil {
		return nil, err
	}
	defer finish()
	if err := h.retryStrictRetirements(); err != nil {
		return nil, err
	}
	if h.effectiveTransportMode() == pkicrypto.TransportStrict {
		if err := h.retireCompatibilityGenerations(ctx); err != nil {
			return nil, err
		}
	}
	instances := h.activeRPCInstances()
	reports := make([]StrictRPCReadiness, 0, len(instances))
	if h.strictProofs == nil {
		h.strictProofs = make(map[string]StrictRPCReadiness, len(instances))
	}
	h.mu.RLock()
	for id := range h.strictProofs {
		if h.active[id] == nil {
			delete(h.strictProofs, id)
		}
	}
	h.mu.RUnlock()
	for _, instance := range instances {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		report := h.probeRPCInstance(ctx, instance, generation, securityRevision)
		if report.ActiveAttemptID != "" && report.Transport == "tcp" && ctx.Err() == nil {
			h.strictProofs[report.InstanceID] = report
		}
		reports = append(reports, report)
	}
	return reports, ctx.Err()
}

func (h *Host) probeRPCInstance(ctx context.Context, instance *HostedInstance, generation string, revision int64) StrictRPCReadiness {
	instance.mu.RLock()
	candidate, active, retired, status := instance.candidate, instance.attempt, instance.retired, instance.status.State
	instance.mu.RUnlock()
	report := StrictRPCReadiness{InstanceID: candidate.InstanceID, Generation: candidate.Generation, RuntimeGeneration: generation,
		PackageDigest: candidate.PackageDigest, Transport: strings.ToLower(strings.TrimSpace(candidate.Dial.Network)), SecurityRevision: revision}
	if active == nil || active.handle == nil || retired || status != "healthy" || processAttemptError(active.handle) != nil {
		report.Blocker = "plugin has no healthy active RPC attempt"
		return report
	}
	report.ActiveAttemptID = active.id
	if report.Transport == "unix" {
		report.ObservedAt = time.Now().UTC()
		report.ExpiresAt = report.ObservedAt.Add(5 * time.Minute)
		return report
	}
	if report.Transport != "tcp" {
		report.Blocker = "plugin RPC transport is unsupported"
		return report
	}
	if !h.attemptTransportAllowed(candidate.Dial.Network, active) {
		report.Blocker = "plugin RPC is awaiting strict activation"
		return report
	}
	now := time.Now()
	cached := h.strictProofs[report.InstanceID]
	cachedMatches := cached.ActiveAttemptID == active.id && cached.Generation == candidate.Generation && cached.RuntimeGeneration == generation &&
		cached.SecurityRevision == revision
	cachedUnexpired := cachedMatches && cached.Blocker == "" && now.Before(cached.ExpiresAt)
	if cachedMatches && (now.Before(cached.retryAt) || (cachedUnexpired && !rpcProofNeedsRenewal(cached.ObservedAt, cached.ExpiresAt, now))) {
		return cached
	}
	proof, proofAttemptID := active.proof, active.id
	if active.transport == pkicrypto.TransportStrict {
		if proof == nil || rpcProofNeedsRenewal(proof.observed, proof.expires, now) {
			var err error
			proof, err = h.observeActiveRPC(ctx, active)
			if err != nil {
				if cachedUnexpired {
					cached.retryAt = time.Now().Add(30 * time.Second)
					return cached
				}
				report.Blocker = safeHostError(err)
				report.retryAt = time.Now().Add(30 * time.Second)
				return report
			}
		}
	} else {
		probe, err := h.startStrictRPCReplacement(ctx, candidate, true)
		if err == nil {
			proof, proofAttemptID = probe.proof, probe.id
		}
		if err := errors.Join(err, h.retireStrictRPCAttempt(instance, probe)); err != nil {
			if cachedUnexpired {
				cached.retryAt = time.Now().Add(30 * time.Second)
				return cached
			}
			report.Blocker = safeHostError(err)
			report.retryAt = time.Now().Add(30 * time.Second)
			return report
		}
	}
	report.ProbeAttemptID = proofAttemptID
	report.TLSVersion, report.TLSGroup = proof.version, proof.group
	report.CertificateSHA256, report.AuthoritySHA256 = proof.cert, proof.authority
	report.ObservedAt, report.ExpiresAt = proof.observed, proof.expires
	h.mu.RLock()
	instance.mu.RLock()
	current := h.active[report.InstanceID] == instance && instance.attempt == active && !instance.retired && processAttemptError(active.handle) == nil
	instance.mu.RUnlock()
	h.mu.RUnlock()
	if !current {
		report.Blocker = "plugin RPC attempt changed during strict readiness probe"
	}
	return report
}

func (h *Host) observeActiveRPC(ctx context.Context, active *hostAttempt) (*rpcTLSProof, error) {
	client, closeClient, err := h.dial(ctx, active.dialConfig)
	if err != nil {
		return nil, err
	}
	defer closeClient.Close()
	response, err := performAgentHandshake(ctx, active.dialConfig.Deadline, active.handle, client, active.handshake)
	if err != nil {
		return nil, err
	}
	if err := ValidateHandshake(active.handshake, response); err != nil {
		return nil, err
	}
	if client, ok := client.(*Client); ok && active.proof != nil {
		if proof := client.handshakeProof.Load(); proof != nil && proof.cert == active.proof.cert && proof.authority == active.proof.authority {
			return proof, nil
		}
	}
	return nil, errors.New("strict Agent RPC re-observation did not authenticate the active attempt")
}

func (h *Host) startStrictRPCReplacement(ctx context.Context, candidate HostCandidate, probeOnly bool) (*hostAttempt, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	candidate.Dial.Address = listener.Addr().String()
	if err := listener.Close(); err != nil {
		return nil, err
	}
	candidate.Process.ID += "-strict-" + rand.Text()
	if !probeOnly {
		return h.startAttemptTransport(ctx, candidate, nil, true, false, pkicrypto.TransportStrict)
	}
	probeRoot, err := os.MkdirTemp(h.installer.RuntimeRoot, ".rpc-probe-")
	if err != nil {
		return nil, err
	}
	installer := pluginprocess.Installer{RuntimeRoot: probeRoot}
	executable, err := installer.InstallContext(ctx, "plugin", candidate.Artifact)
	if err != nil {
		return nil, errors.Join(err, os.RemoveAll(probeRoot))
	}
	candidate.Process.Executable, candidate.Process.Directory = executable, filepath.Dir(executable)
	candidate.Process.Environment, candidate.Process.GeneratedEnvironment, candidate.Process.SensitiveValues = nil, nil, nil
	candidate.Process.RuntimeLogIdentity = pluginprocess.RuntimeLogIdentity{}
	candidate.Process.Security.DirectoryBindings = nil
	candidate.Process.Security.AllowProcessExec = false
	candidate.Dial.HTTPBackendProviders, candidate.Dial.UIRoute = nil, false
	attempt, err := h.startAttemptTransport(ctx, candidate, nil, false, true, pkicrypto.TransportStrict)
	if attempt == nil {
		return nil, errors.Join(err, os.RemoveAll(probeRoot))
	}
	cleanup := attempt.cleanup
	attempt.cleanup = func() error {
		if err := cleanup(); err != nil {
			return err
		}
		return os.RemoveAll(probeRoot)
	}
	return attempt, err
}

// ActivateStrictRPC replaces compatibility TCP attempts in their published
// generation. Existing provider handles continue to resolve the same owner.
func (h *Host) ActivateStrictRPC(ctx context.Context) error {
	ctx, finish, err := h.strictOperation(ctx)
	if err != nil {
		return err
	}
	defer finish()
	if h.effectiveTransportMode() != pkicrypto.TransportStrict {
		return errors.New("Agent RPC transport policy has not committed strict mode")
	}
	result := h.retryStrictRetirements()
	for _, instance := range h.activeRPCInstances() {
		if err := ctx.Err(); err != nil {
			return errors.Join(result, err)
		}
		if strings.EqualFold(instance.candidate.Dial.Network, "tcp") {
			result = errors.Join(result, h.replaceCompatibilityRPC(ctx, instance))
		}
	}
	return errors.Join(result, h.retireCompatibilityGenerations(ctx))
}

func (h *Host) retireCompatibilityGenerations(ctx context.Context) error {
	h.mu.RLock()
	var draining []*HostedInstance
	var result error
	for instance := range h.instances {
		instance.mu.RLock()
		attempt := instance.attempt
		if attempt == nil {
			attempt = instance.stoppedAttempt
		}
		if strings.EqualFold(instance.candidate.Dial.Network, "tcp") && attempt != nil && attempt.transport != pkicrypto.TransportStrict {
			if _, pending := h.pending[instance]; pending && !instance.prepared && !instance.retired {
				result = errors.Join(result, fmt.Errorf("compatibility RPC attempt for %q is still preparing", instance.candidate.InstanceID))
			} else if instance.retired || pending {
				draining = append(draining, instance)
			}
		}
		instance.mu.RUnlock()
	}
	h.mu.RUnlock()
	for _, instance := range draining {
		stopErr := instance.stop(ctx)
		if !instance.terminated() {
			result = errors.Join(result, stopErr, fmt.Errorf("compatibility RPC attempt for %q is still retiring", instance.candidate.InstanceID))
			continue
		}
		h.mu.Lock()
		delete(h.pending, instance)
		h.mu.Unlock()
	}
	return result
}

func (h *Host) replaceCompatibilityRPC(ctx context.Context, instance *HostedInstance) error {
	lock := h.instanceLock(instance.candidate.InstanceID)
	lock.Lock()
	defer lock.Unlock()
	instance.mu.RLock()
	active, retired, status := instance.attempt, instance.retired, instance.status.State
	instance.mu.RUnlock()
	if retired || (active != nil && active.transport == pkicrypto.TransportStrict && status == "healthy" &&
		active.proof != nil && time.Now().Before(active.proof.credentialExpires)) {
		return nil
	}
	if active == nil || active.handle == nil || status != "healthy" {
		return fmt.Errorf("plugin %q has no healthy attempt to replace", instance.candidate.InstanceID)
	}
	replacement, err := h.startStrictRPCReplacement(ctx, instance.candidate, false)
	if err != nil {
		return errors.Join(err, h.retireStrictRPCAttempt(instance, replacement))
	}
	h.mu.Lock()
	instance.mu.Lock()
	current := !h.closed && h.active[instance.candidate.InstanceID] == instance && instance.attempt == active && !instance.retired &&
		instance.status.State == "healthy" && processAttemptError(replacement.handle) == nil
	if current {
		status := replacement.handle.Status()
		instance.attempt = replacement
		instance.status.PID, instance.status.SandboxProvider = status.PID, status.Sandbox.Provider
		if replacement.network != nil {
			replacement.network.Activate()
		}
		if active.network != nil {
			active.network.Retire()
		}
	}
	instance.mu.Unlock()
	h.mu.Unlock()
	if !current {
		return errors.Join(errors.New("plugin RPC attempt changed during strict activation"), h.retireStrictRPCAttempt(instance, replacement))
	}
	return h.retireStrictRPCAttempt(instance, active)
}

func (h *Host) retireStrictRPCAttempt(owner *HostedInstance, attempt *hostAttempt) error {
	if attempt == nil {
		return nil
	}
	attempt.closeTransport()
	err := owner.stopAttemptWithTimeout(attempt, false)
	if attemptTerminal(attempt) {
		delete(h.strictRetired, attempt)
	} else {
		if h.strictRetired == nil {
			h.strictRetired = make(map[*hostAttempt]*HostedInstance)
		}
		h.strictRetired[attempt] = owner
		err = errors.Join(err, fmt.Errorf("RPC attempt for %q is still retiring", owner.candidate.InstanceID))
	}
	return err
}

func (h *Host) retryStrictRetirements() error {
	var result error
	for attempt, owner := range h.strictRetired {
		result = errors.Join(result, h.retireStrictRPCAttempt(owner, attempt))
	}
	return result
}
