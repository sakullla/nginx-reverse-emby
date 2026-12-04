package channel

import (
	"context"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

const (
	strictProbeRetry     = 5 * time.Second
	channelReadinessALPN = "nre-channel-readiness/1"
)

// StrictSessionReadiness represents the current Channel session, including a
// blocker when either the session or its authenticated proof is unavailable.
type StrictSessionReadiness struct {
	SessionID          string                      `json:"session_id"`
	Role               string                      `json:"role"`
	PeerAgentID        string                      `json:"peer_agent_id"`
	ActiveConnectionID string                      `json:"active_connection_id,omitempty"`
	Proof              *relay.StrictTransportProof `json:"proof,omitempty"`
	Blocker            string                      `json:"blocker,omitempty"`
}

type channelHandshake struct {
	generation string
	strict     bool
	proof      *relay.StrictTransportProof
	blocker    string
}

type channelProbe struct {
	active    *mux
	handshake channelHandshake
	retryAt   time.Time
}

// StrictReadiness starts collecting full handshakes for the requested applied
// generation. A separate TLS probe over the active path keeps compatibility
// traffic on the existing mux until the shared transport policy changes.
func (m *Manager) StrictReadiness(ctx context.Context, generation string) ([]StrictSessionReadiness, error) {
	if m == nil || strings.TrimSpace(generation) == "" {
		return nil, errors.New("Channel readiness requires a manager and active generation")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.strictMu.Lock()
	defer m.strictMu.Unlock()
	previous := m.proofGeneration.Load()
	if previous == nil || *previous != generation {
		m.proofGeneration.Store(&generation)
	}
	m.mu.Lock()
	sessions := make([]*session, 0, len(m.sessions))
	for _, session := range m.sessions {
		sessions = append(sessions, session)
	}
	m.mu.Unlock()
	if len(sessions) == 0 {
		return nil, nil
	}
	security, err := m.cfg.Credentials.LoadTunnelSecurity(ctx)
	if err != nil {
		return nil, err
	}
	local, err := m.cfg.Credentials.LoadTunnelCredential(ctx, relay.AgentTunnelCredentialIdentity)
	if err != nil {
		return nil, err
	}
	reports := make([]StrictSessionReadiness, 0, len(sessions))
	for _, session := range sessions {
		status := StrictSessionReadiness{SessionID: session.spec.SessionID, Role: session.spec.Role, PeerAgentID: session.spec.peerAgentID()}
		current := session.runtime.currentMux()
		if current == nil || muxFinished(current) {
			status.Blocker = "Channel has no active connection"
		} else {
			status.ActiveConnectionID = current.identity
			status.Proof, status.Blocker = currentChannelProof(ctx, session, current, generation, security, local)
			if session.runtime.currentMux() != current || muxFinished(current) {
				status.Proof = nil
				status.Blocker = "active Channel changed during the readiness probe"
			}
		}
		reports = append(reports, status)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(sessions) != len(m.sessions) {
		return nil, errors.New("active Channel set changed during readiness probes")
	}
	for _, session := range sessions {
		if m.sessions[session.spec.SessionID] != session {
			return nil, errors.New("active Channel set changed during readiness probes")
		}
	}
	slices.SortFunc(reports, func(a, b StrictSessionReadiness) int { return strings.Compare(a.SessionID, b.SessionID) })
	return reports, ctx.Err()
}

func currentChannelProof(ctx context.Context, session *session, active *mux, generation string, security relay.TunnelSecurityState, local relay.TunnelCredentialMetadata) (*relay.StrictTransportProof, string) {
	if security.TransportMode == pkicrypto.TransportStrict && active.strict && active.peerConfirmed.Load() {
		if proof := active.handshake.proof; proof != nil && proof.Current(security, local, proof.Generation, time.Now()) {
			result := *proof
			result.Generation = generation
			return &result, ""
		}
	}
	var probe channelProbe
	switch runtime := session.runtime.(type) {
	case *entryRuntime:
		runtime.mu.Lock()
		probe = runtime.probe
		runtime.mu.Unlock()
	case *exitRuntime:
		runtime.mu.Lock()
		probe = runtime.probe
		runtime.mu.Unlock()
		if probe.active != active || probe.handshake.generation != generation ||
			(probe.handshake.proof == nil && !time.Now().Before(probe.retryAt)) ||
			(probe.handshake.proof != nil && !probe.handshake.proof.Current(security, local, generation, time.Now())) {
			probe = runtime.probeStrict(ctx, active, generation, security.TransportMode == pkicrypto.TransportStrict)
		}
	}
	if security.TransportMode == pkicrypto.TransportStrict && (!active.strict || !active.peerConfirmed.Load()) {
		return nil, "waiting for the active Channel mux to enforce strict TLS"
	}
	if proof := probe.handshake.proof; probe.active == active && proof != nil && proof.Current(security, local, generation, time.Now()) {
		result := *proof
		return &result, ""
	}
	if probe.active == active && probe.handshake.generation == generation && probe.handshake.blocker != "" {
		return nil, probe.handshake.blocker
	}
	return nil, "waiting for a fresh authenticated Channel probe"
}

func muxFinished(conn *mux) bool {
	select {
	case <-conn.Done():
		return true
	default:
		return false
	}
}

func (spec SessionSpec) peerAgentID() string {
	if spec.Role == RoleEntry {
		return spec.ExitAgentID
	}
	return spec.EntryAgentID
}

func (cfg Config) observeHandshake(ctx context.Context, config *tls.Config, server bool) (channelHandshake, *relay.StrictHandshake) {
	if cfg.probeGeneration == nil {
		return channelHandshake{}, nil
	}
	generation := cfg.probeGeneration()
	if generation == "" {
		mode, ok := cfg.Credentials.(interface {
			TunnelTransportMode() pkicrypto.TransportMode
		})
		if !ok || mode.TunnelTransportMode() != pkicrypto.TransportStrict {
			return channelHandshake{}, nil
		}
	}
	handshake := channelHandshake{generation: generation}
	observation, err := relay.ObserveStrictHandshake(ctx, cfg.Credentials, config, server)
	if err != nil {
		handshake.blocker = err.Error()
	} else {
		handshake.strict = observation.TransportMode() == pkicrypto.TransportStrict
	}
	return handshake, observation
}

func (h *channelHandshake) complete(ctx context.Context, config Config, observation *relay.StrictHandshake, spec SessionSpec, state tls.ConnectionState) {
	if observation == nil {
		return
	}
	proof, err := observation.AgentProof(ctx, config.Credentials, h.generation, spec.peerAgentID(), state)
	if err != nil {
		h.blocker = err.Error()
		return
	}
	h.proof = &proof
}

func (r *entryRuntime) acceptStrictProbe(ctx context.Context, conn *tls.Conn, observation *relay.StrictHandshake, generation string) {
	active := r.currentMux()
	if active == nil || muxFinished(active) || observation == nil {
		return
	}
	handshake := channelHandshake{generation: generation}
	handshake.complete(ctx, r.cfg, observation, r.spec, conn.ConnectionState())
	if handshake.proof == nil {
		return
	}
	var message [1]byte
	if _, err := io.ReadFull(conn, message[:]); err != nil || message[0] != 1 {
		return
	}
	r.mu.Lock()
	if r.active != active || muxFinished(active) {
		r.mu.Unlock()
		return
	}
	r.probe = channelProbe{active: active, handshake: handshake}
	r.mu.Unlock()
	_, _ = conn.Write(message[:])
}

func (r *exitRuntime) probeStrict(ctx context.Context, active *mux, generation string, strict bool) channelProbe {
	probe := channelProbe{active: active, handshake: channelHandshake{generation: generation}, retryAt: time.Now().Add(strictProbeRetry)}
	ctx, cancel := context.WithTimeout(ctx, r.cfg.ConnectTimeout)
	defer cancel()
	proof, err := r.dialStrictProbe(ctx, generation)
	if err != nil {
		probe.handshake.blocker = err.Error()
	} else if !strict || active.strict {
		probe.handshake.proof = &proof
	}
	r.mu.Lock()
	if r.active == active {
		r.probe = probe
	}
	r.mu.Unlock()
	return probe
}

func (r *exitRuntime) dialStrictProbe(ctx context.Context, generation string) (relay.StrictTransportProof, error) {
	config, err := relay.AgentTunnelClientTLSConfig(ctx, r.cfg.Credentials, r.spec.EntryAgentID)
	if err != nil {
		return relay.StrictTransportProof{}, err
	}
	config.NextProtos = []string{channelReadinessALPN}
	pkicrypto.ApplyStrictTLS(config)
	observation, err := relay.ObserveStrictHandshake(ctx, r.cfg.Credentials, config, false)
	if err != nil {
		return relay.StrictTransportProof{}, err
	}
	raw, err := r.dial(ctx)
	if err != nil {
		return relay.StrictTransportProof{}, err
	}
	defer raw.Close()
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	conn := tls.Client(raw, config)
	if err := conn.HandshakeContext(ctx); err != nil {
		return relay.StrictTransportProof{}, err
	}
	state := conn.ConnectionState()
	if state.NegotiatedProtocol != channelReadinessALPN {
		return relay.StrictTransportProof{}, errors.New("Channel peer did not negotiate the readiness protocol")
	}
	if _, err := conn.Write([]byte{1}); err != nil {
		return relay.StrictTransportProof{}, err
	}
	var reply [1]byte
	if _, err := io.ReadFull(conn, reply[:]); err != nil {
		return relay.StrictTransportProof{}, err
	}
	if reply[0] != 1 {
		return relay.StrictTransportProof{}, errors.New("invalid authenticated Channel readiness reply")
	}
	return observation.AgentProof(ctx, r.cfg.Credentials, generation, r.spec.EntryAgentID, state)
}

func currentChannelIdentity(state tls.ConnectionState) string {
	identity, err := state.ExportKeyingMaterial("EXPORTER-NRE-CHANNEL-SESSION-v1", nil, 16)
	if err != nil {
		return ""
	}
	return hex.EncodeToString(identity)
}
