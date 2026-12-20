package pluginhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"slices"
	"strings"
	"time"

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

func (h *Host) attemptTransportAllowed(instance *Instance) bool {
	return !strings.EqualFold(instance.candidate.Endpoint.Network, "tcp") || h.effectiveTransportMode() != pkicrypto.TransportStrict ||
		(instance.transport == pkicrypto.TransportStrict && instance.tlsProof != nil)
}

func (h *Host) activeRPCInstances() []*Instance {
	h.mu.RLock()
	defer h.mu.RUnlock()
	instances := make([]*Instance, 0, len(h.active))
	for _, instance := range h.active {
		instances = append(instances, instance)
	}
	slices.SortFunc(instances, func(a, b *Instance) int { return strings.Compare(a.ID, b.ID) })
	return instances
}

func (h *Host) StrictRPCReadiness(ctx context.Context, generation string, securityRevision int64) ([]StrictRPCReadiness, error) {
	if h == nil || ctx == nil || strings.TrimSpace(generation) == "" || securityRevision < 0 {
		return nil, errors.New("control-plane RPC readiness requires a host, running generation and security revision")
	}
	h.strictMu.Lock()
	defer h.strictMu.Unlock()
	if err := h.retireRPCProbes(ctx, h.effectiveTransportMode() == pkicrypto.TransportStrict); err != nil {
		return nil, err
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

func (h *Host) probeRPCInstance(ctx context.Context, active *Instance, generation string, revision int64) StrictRPCReadiness {
	active.mu.RLock()
	candidate := active.candidate
	active.mu.RUnlock()
	report := StrictRPCReadiness{InstanceID: active.ID, Generation: active.Generation, RuntimeGeneration: generation,
		PackageDigest: candidate.Identity.PackageDigest, ActiveAttemptID: active.attemptID,
		Transport: strings.ToLower(strings.TrimSpace(candidate.Endpoint.Network)), SecurityRevision: revision}
	if !active.rpcAttemptReady() {
		report.Blocker = "plugin has no healthy active RPC attempt"
		return report
	}
	if report.Transport == "unix" {
		report.ObservedAt = time.Now().UTC()
		report.ExpiresAt = report.ObservedAt.Add(5 * time.Minute)
		return report
	}
	if report.Transport != "tcp" {
		report.Blocker = "plugin RPC transport is unsupported"
		return report
	}
	if !h.attemptTransportAllowed(active) {
		report.Blocker = "plugin RPC is awaiting strict activation"
		return report
	}
	now := time.Now()
	cached := h.strictProofs[report.InstanceID]
	cachedMatches := cached.ActiveAttemptID == active.attemptID && cached.Generation == active.Generation && cached.RuntimeGeneration == generation &&
		cached.SecurityRevision == revision
	cachedUnexpired := cachedMatches && cached.Blocker == "" && now.Before(cached.ExpiresAt)
	if cachedMatches && (now.Before(cached.retryAt) || (cachedUnexpired && !rpcProofNeedsRenewal(cached.ObservedAt, cached.ExpiresAt, now))) {
		return cached
	}
	proof, proofAttemptID := active.tlsProof, active.attemptID
	if active.transport == pkicrypto.TransportStrict {
		if proof == nil || rpcProofNeedsRenewal(proof.observed, proof.expires, now) {
			var err error
			proof, err = h.observeActiveRPC(ctx, active, candidate)
			if err != nil {
				if cachedUnexpired {
					cached.retryAt = time.Now().Add(30 * time.Second)
					return cached
				}
				report.Blocker = safeError(controlLifecycleError(candidate, "strict readiness", err))
				report.retryAt = time.Now().Add(30 * time.Second)
				return report
			}
		}
	} else {
		probe, err := h.prepareStrictRPCReplacement(ctx, candidate, true)
		if err != nil {
			if cachedUnexpired {
				cached.retryAt = time.Now().Add(30 * time.Second)
				return cached
			}
			report.Blocker = safeError(controlLifecycleError(candidate, "strict readiness", err))
			report.retryAt = time.Now().Add(30 * time.Second)
			return report
		}
		proof, proofAttemptID = probe.tlsProof, probe.attemptID
		if err := h.stopStrictRPCCandidate(probe); err != nil {
			if cachedUnexpired {
				cached.retryAt = time.Now().Add(30 * time.Second)
				return cached
			}
			report.Blocker = safeError(controlLifecycleError(candidate, "strict probe retirement", err))
			return report
		}
	}
	report.ProbeAttemptID = proofAttemptID
	report.TLSVersion, report.TLSGroup = proof.version, proof.group
	report.CertificateSHA256, report.AuthoritySHA256 = proof.cert, proof.authority
	report.ObservedAt, report.ExpiresAt = proof.observed, proof.expires
	h.mu.RLock()
	current := h.active[active.ID] == active && active.rpcAttemptReady()
	h.mu.RUnlock()
	if !current {
		report.Blocker = "plugin RPC attempt changed during strict readiness probe"
	}
	return report
}

func (h *Host) observeActiveRPC(ctx context.Context, active *Instance, candidate Candidate) (*rpcTLSProof, error) {
	client, closer, err := h.dialer.Dial(ctx, candidate.Endpoint, candidate.Deadline)
	if err != nil {
		return nil, err
	}
	defer closer.Close()
	response, err := retryControlHandshake(ctx, candidate.Deadline, active.process, client, active.rpcHandshake)
	if err != nil {
		return nil, err
	}
	if err := validateHandshake(active.rpcHandshake, response); err != nil {
		return nil, err
	}
	if client, ok := client.(*dynamicRPCClient); ok && active.tlsProof != nil {
		if proof := client.handshakeProof.Load(); proof != nil && proof.cert == active.tlsProof.cert && proof.authority == active.tlsProof.authority {
			return proof, nil
		}
	}
	return nil, errors.New("strict control-plane RPC re-observation did not authenticate the active attempt")
}

// LockStrictRPCReadiness checks the complete active roster and prevents host
// publication until the caller releases the reservation after committing.
func (h *Host) LockStrictRPCReadiness(reports []StrictRPCReadiness) (release func(), current bool) {
	if h == nil {
		return func() {}, len(reports) == 0
	}
	h.mu.RLock()
	now := time.Now()
	if h.closed || len(reports) != len(h.active) ||
		len(h.pendingRPCRetirementsLocked(h.effectiveTransportMode() == pkicrypto.TransportStrict)) != 0 {
		h.mu.RUnlock()
		return nil, false
	}
	seen := make(map[string]struct{}, len(reports))
	for _, report := range reports {
		i := h.active[report.InstanceID]
		_, duplicate := seen[report.InstanceID]
		if duplicate || i == nil || i.Generation != report.Generation || i.attemptID != report.ActiveAttemptID ||
			i.candidate.Identity.PackageDigest != report.PackageDigest || !strings.EqualFold(i.candidate.Endpoint.Network, report.Transport) ||
			report.Blocker != "" || now.Before(report.ObservedAt) || !now.Before(report.ExpiresAt) || !i.rpcAttemptReady() {
			h.mu.RUnlock()
			return nil, false
		}
		seen[report.InstanceID] = struct{}{}
	}
	return h.mu.RUnlock, true
}

func (h *Host) ValidateStrictRPCReadiness(reports []StrictRPCReadiness) bool {
	release, current := h.LockStrictRPCReadiness(reports)
	if release != nil {
		release()
	}
	return current
}

func (i *Instance) rpcAttemptReady() bool {
	i.mu.RLock()
	defer i.mu.RUnlock()
	if i.State != "healthy" || i.process == nil || i.client == nil || i.done == nil {
		return false
	}
	select {
	case <-i.done:
		return false
	default:
		return true
	}
}

func (h *Host) prepareStrictRPCReplacement(ctx context.Context, candidate Candidate, probeOnly bool) (*Instance, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	candidate.Endpoint.Address = listener.Addr().String()
	if err := listener.Close(); err != nil {
		return nil, err
	}
	return h.prepareCandidateTransport(ctx, candidate, pkicrypto.TransportStrict, probeOnly)
}

// ActivateStrictRPC uses the normal ControlPlane publication and retirement
// paths to move active TCP instances onto freshly authenticated attempts.
func (h *Host) ActivateStrictRPC(ctx context.Context) error {
	if h == nil || ctx == nil {
		return errors.New("control-plane RPC activation requires a host and context")
	}
	h.strictMu.Lock()
	defer h.strictMu.Unlock()
	if h.effectiveTransportMode() != pkicrypto.TransportStrict {
		return errors.New("control-plane RPC transport policy has not committed strict mode")
	}
	result := h.retireRPCProbes(ctx, true)
	for _, active := range h.activeRPCInstances() {
		if err := ctx.Err(); err != nil {
			return errors.Join(result, err)
		}
		active.mu.RLock()
		candidate := active.candidate
		active.mu.RUnlock()
		if !strings.EqualFold(candidate.Endpoint.Network, "tcp") || (active.transport == pkicrypto.TransportStrict &&
			active.tlsProof != nil && time.Now().Before(active.tlsProof.credentialExpires) && active.rpcAttemptReady()) {
			continue
		}
		if !active.rpcAttemptReady() {
			result = errors.Join(result, fmt.Errorf("plugin %q has no healthy attempt to replace", active.ID))
			continue
		}
		result = errors.Join(result, h.replaceCompatibilityRPC(ctx, active, candidate))
	}
	return errors.Join(result, h.retireRPCProbes(ctx, true))
}

func (h *Host) pendingRPCRetirementsLocked(includeCompatibility bool) []*Instance {
	var pending []*Instance
	for instance := range h.prepared {
		instance.mu.RLock()
		retire := instance.probeOnly || (includeCompatibility && strings.EqualFold(instance.candidate.Endpoint.Network, "tcp") && instance.transport != pkicrypto.TransportStrict)
		instance.mu.RUnlock()
		if retire {
			pending = append(pending, instance)
		}
	}
	return pending
}

func (h *Host) retireRPCProbes(ctx context.Context, includeCompatibility bool) error {
	h.mu.RLock()
	pending := h.pendingRPCRetirementsLocked(includeCompatibility)
	h.mu.RUnlock()
	var result error
	for _, instance := range pending {
		stopErr := h.StopCandidate(ctx, instance)
		if !instance.terminated() {
			result = errors.Join(result, stopErr, fmt.Errorf("RPC attempt for %q is still retiring", instance.ID))
		}
	}
	return result
}

func (h *Host) replaceCompatibilityRPC(ctx context.Context, active *Instance, candidate Candidate) error {
	replacement, err := h.prepareStrictRPCReplacement(ctx, candidate, false)
	if err != nil {
		return err
	}
	publication, err := h.PreparePublication([]*Instance{replacement})
	if err != nil {
		return errors.Join(err, h.stopStrictRPCCandidate(replacement))
	}
	if publication.entries[0].previous != active || !active.rpcAttemptReady() {
		publication.Abort()
		return errors.Join(errors.New("plugin RPC attempt changed during strict activation"), h.stopStrictRPCCandidate(replacement))
	}
	publication.Publish()
	return nil
}

func (h *Host) stopStrictRPCCandidate(instance *Instance) error {
	ctx, cancel := context.WithTimeout(context.Background(), hostProcessJoinTimeout(instance.grace))
	defer cancel()
	return h.StopCandidate(ctx, instance)
}
