package relay

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

const (
	strictProbeMetadata = "strict_readiness"
	strictProofLifetime = 5 * time.Minute
)

// StrictTransportProof describes a full, authenticated handshake on the actual
// transport. It carries no certificate or key material.
type StrictTransportProof struct {
	Generation                string    `json:"generation"`
	PeerGeneration            string    `json:"peer_generation,omitempty"`
	ConnectionID              string    `json:"connection_id"`
	ListenerID                int       `json:"listener_id,omitempty"`
	ListenerRevision          int64     `json:"listener_revision,omitempty"`
	Transport                 string    `json:"transport"`
	PKIDomainID               string    `json:"pki_domain_id"`
	PKIEpoch                  int64     `json:"pki_epoch"`
	SecurityRevision          int64     `json:"security_revision"`
	LocalAgentID              string    `json:"local_agent_id"`
	LocalCertificateID        string    `json:"local_certificate_id"`
	LocalCertificateSHA256    string    `json:"local_certificate_sha256"`
	LocalCAGeneration         int64     `json:"local_ca_generation"`
	PeerAgentID               string    `json:"peer_agent_id"`
	PeerCertificateSerial     string    `json:"peer_certificate_serial"`
	PeerCertificateSHA256     string    `json:"peer_certificate_sha256"`
	PeerCAGeneration          int64     `json:"peer_ca_generation"`
	TLSVersion                uint16    `json:"tls_version"`
	TLSGroup                  string    `json:"tls_group"`
	ObservedAt                time.Time `json:"observed_at"`
	ExpiresAt                 time.Time `json:"expires_at"`
	securityHash              string
	localCredentialGeneration string
}

// StrictHandshake observes the exact local certificate selected by an
// agent-authenticated TLS handshake. The TLS configuration remains per dial.
type StrictHandshake struct {
	security TunnelSecurityState
	local    TunnelCredentialMetadata
	chain    [][]byte
}

func ObserveStrictHandshake(ctx context.Context, provider TunnelCredentialProvider, config *tls.Config, server bool) (*StrictHandshake, error) {
	security, err := provider.LoadTunnelSecurity(ctx)
	if err != nil {
		return nil, err
	}
	local, err := provider.LoadTunnelCredential(ctx, AgentTunnelCredentialIdentity)
	if err != nil {
		return nil, err
	}
	observation := &StrictHandshake{security: security, local: local}
	if server {
		get := config.GetCertificate
		if get == nil {
			return nil, errors.New("tunnel has no server certificate callback")
		}
		config.GetCertificate = func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			cert, err := get(hello)
			if cert != nil {
				observation.chain = cert.Certificate
			}
			return cert, err
		}
	} else {
		get := config.GetClientCertificate
		if get == nil {
			return nil, errors.New("tunnel has no client certificate callback")
		}
		config.GetClientCertificate = func(request *tls.CertificateRequestInfo) (*tls.Certificate, error) {
			cert, err := get(request)
			if cert != nil {
				observation.chain = cert.Certificate
			}
			return cert, err
		}
	}
	return observation, nil
}

// AgentProof records a Channel handshake between the two enrolled agents.
func (o *StrictHandshake) AgentProof(ctx context.Context, provider TunnelCredentialProvider, generation, peerAgentID string, state tls.ConnectionState) (StrictTransportProof, error) {
	return o.proof(ctx, provider, generation, ListenerTransportModeTLSTCP, tunnelPeerExpectation{
		purpose: model.PKICertificatePurposeClient, agentID: peerAgentID,
	}, state)
}

func (o *StrictHandshake) proof(ctx context.Context, provider TunnelCredentialProvider, generation, transport string, expected tunnelPeerExpectation, state tls.ConnectionState) (StrictTransportProof, error) {
	if o == nil || len(o.chain) == 0 {
		return StrictTransportProof{}, errors.New("tunnel handshake did not present the local certificate")
	}
	defer func() { *o = StrictHandshake{} }()
	if err := pkicrypto.ValidateStrictNegotiation(state); err != nil {
		return StrictTransportProof{}, err
	}
	current, err := provider.LoadTunnelSecurity(ctx)
	if err != nil {
		return StrictTransportProof{}, err
	}
	if current.Hash != o.security.Hash || current.Snapshot.PKIDomainID != o.security.Snapshot.PKIDomainID ||
		current.Snapshot.PKIEpoch != o.security.Snapshot.PKIEpoch || current.Snapshot.SecurityRevision != o.security.Snapshot.SecurityRevision {
		return StrictTransportProof{}, errors.New("tunnel security generation changed during handshake")
	}
	current.TransportMode = pkicrypto.TransportStrict
	if err := validateCurrentAgentTunnelCredential(provider, current, o.local); err != nil {
		return StrictTransportProof{}, err
	}
	if derFingerprint(o.chain[0]) != normalizeTunnelFingerprint(o.local.CredentialFingerprintSHA256) {
		return StrictTransportProof{}, errors.New("tunnel handshake used a different local certificate")
	}
	localChain := make([]*x509.Certificate, 0, len(o.chain))
	for _, der := range o.chain {
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return StrictTransportProof{}, err
		}
		localChain = append(localChain, cert)
	}
	now := time.Now().UTC()
	expected.domain = current.Snapshot.PKIDomainID
	localID, err := verifyTunnelPeerAt(localChain, current, tunnelPeerExpectation{
		purpose: model.PKICertificatePurposeClient, domain: expected.domain, agentID: o.local.AgentID, identityID: o.local.IdentityID,
	}, now)
	if err != nil {
		return StrictTransportProof{}, err
	}
	if localID.CAGeneration != o.local.CAGeneration {
		return StrictTransportProof{}, errors.New("tunnel local certificate CA generation changed")
	}
	peerID, err := verifyTunnelPeerAt(state.PeerCertificates, current, expected, now)
	if err != nil {
		return StrictTransportProof{}, err
	}
	expires := now.Add(strictProofLifetime)
	for _, chain := range [][]*x509.Certificate{localChain, state.PeerCertificates} {
		for _, cert := range chain {
			if cert.NotAfter.Before(expires) {
				expires = cert.NotAfter
			}
		}
	}
	for _, ca := range []int64{localID.CAGeneration, peerID.CAGeneration} {
		root, exists := tunnelTrustRootByGeneration(current.Snapshot, ca)
		if !exists || root.Status != "active" {
			return StrictTransportProof{}, errors.New("tunnel handshake requires the active CA generation")
		}
		if !root.NotAfter.IsZero() && root.NotAfter.Before(expires) {
			expires = root.NotAfter
		}
		if root.RetireDeadline != nil && root.RetireDeadline.Before(expires) {
			expires = *root.RetireDeadline
		}
	}
	if !now.Before(expires) {
		return StrictTransportProof{}, errors.New("tunnel handshake proof expired")
	}
	connectionID, err := state.ExportKeyingMaterial("EXPORTER-NRE-STRICT-READINESS-v1", nil, 16)
	if err != nil {
		return StrictTransportProof{}, err
	}
	return StrictTransportProof{
		Generation: generation, ConnectionID: hex.EncodeToString(connectionID), Transport: transport,
		PKIDomainID: expected.domain, PKIEpoch: current.Snapshot.PKIEpoch, SecurityRevision: current.Snapshot.SecurityRevision,
		LocalAgentID: localID.AgentID, LocalCertificateID: o.local.CertificateID, LocalCAGeneration: localID.CAGeneration,
		LocalCertificateSHA256: derFingerprint(localChain[0].Raw), PeerAgentID: peerID.AgentID,
		PeerCertificateSerial: peerID.SerialHex, PeerCertificateSHA256: derFingerprint(state.PeerCertificates[0].Raw), PeerCAGeneration: peerID.CAGeneration,
		TLSVersion: state.Version, TLSGroup: state.CurveID.String(), ObservedAt: now, ExpiresAt: expires,
		securityHash: current.Hash, localCredentialGeneration: o.local.Generation,
	}, nil
}

// Current checks an observed handshake against this process's current trust
// and local credential, without retaining the TLS connection or its keys.
func (p StrictTransportProof) Current(security TunnelSecurityState, local TunnelCredentialMetadata, generation string, at time.Time) bool {
	return p.Generation == generation && p.securityHash == security.Hash && p.PKIDomainID == security.Snapshot.PKIDomainID &&
		p.PKIEpoch == security.Snapshot.PKIEpoch && p.SecurityRevision == security.Snapshot.SecurityRevision &&
		p.localCredentialGeneration == local.Generation && p.LocalCertificateSHA256 == normalizeTunnelFingerprint(local.CredentialFingerprintSHA256) &&
		!at.Before(p.ObservedAt) && at.Before(p.ExpiresAt)
}

func derFingerprint(der []byte) string {
	digest := sha256.Sum256(der)
	return hex.EncodeToString(digest[:])
}

// ProbeStrictTransport opens an independent connection and completes a Relay
// application probe using exactly the requested transport.
func ProbeStrictTransport(ctx context.Context, hop Hop, transport, generation string, provider TunnelCredentialProvider, opts ...DialOptions) (StrictTransportProof, error) {
	transport = strings.ToLower(strings.TrimSpace(transport))
	if generation == "" || provider == nil || hop.Address == "" || !hop.Listener.Enabled || normalizeTLSModeValue(hop.Listener.TLSMode) != TLSModePKIMTLS {
		return StrictTransportProof{}, errors.New("strict Relay probe requires a running generation and an enabled mutual TLS listener")
	}
	if err := ValidateListener(hop.Listener); err != nil {
		return StrictTransportProof{}, err
	}
	configured := normalizeListenerTransportModeValue(hop.Listener.TransportMode)
	if (transport != ListenerTransportModeQUIC && transport != ListenerTransportModeTLSTCP) ||
		(transport != configured && !(transport == ListenerTransportModeTLSTCP && hop.Listener.AllowTransportFallback)) {
		return StrictTransportProof{}, fmt.Errorf("Relay listener %d does not expose transport %q", hop.Listener.ID, transport)
	}
	ctx, cancel := context.WithTimeout(ctx, getRelayDialTimeout()+getRelayHandshakeTimeout()+relayOpenTimeout(0))
	defer cancel()
	cfg, err := clientTunnelTLSConfigForProvider(ctx, provider, hop.Listener, hop.Address, hop.ServerName)
	if err != nil {
		return StrictTransportProof{}, err
	}
	pkicrypto.ApplyStrictTLS(cfg)
	cfg.NextProtos = []string{relayStrictALPN}
	observation, err := ObserveStrictHandshake(ctx, provider, cfg, false)
	if err != nil {
		return StrictTransportProof{}, err
	}
	request := relayOpenFrame{Kind: relayOpenKindProbe, Metadata: map[string]any{strictProbeMetadata: true}}
	var state tls.ConnectionState
	var response relayResponse
	switch transport {
	case ListenerTransportModeQUIC:
		state, response, err = strictQUICRelayProbe(ctx, hop.Address, cfg, request)
	case ListenerTransportModeTLSTCP:
		options := DialOptions{OutboundProxyURL: OutboundProxyURL()}
		if len(opts) > 0 && strings.TrimSpace(opts[0].OutboundProxyURL) != "" {
			options.OutboundProxyURL = opts[0].OutboundProxyURL
		}
		state, response, err = strictTCPRelayProbe(ctx, hop, cfg, request, options)
	}
	if err != nil {
		return StrictTransportProof{}, err
	}
	if response.Readiness == nil || response.Readiness.Generation == "" || response.Readiness.ListenerRevision != hop.Listener.Revision {
		return StrictTransportProof{}, errors.New("Relay probe did not reach the requested listener revision and running generation")
	}
	proof, err := observation.proof(ctx, provider, generation, transport, tunnelPeerExpectation{
		purpose: model.PKICertificatePurposeServer, agentID: hop.Listener.AgentID, listenerID: strconv.Itoa(hop.Listener.ID),
		identityID: hop.Listener.PKIIdentityID, verificationName: cfg.ServerName,
	}, state)
	if err != nil {
		return StrictTransportProof{}, err
	}
	proof.ListenerID, proof.ListenerRevision = hop.Listener.ID, hop.Listener.Revision
	proof.PeerGeneration = response.Readiness.Generation
	return proof, nil
}

func strictTCPRelayProbe(ctx context.Context, hop Hop, config *tls.Config, request relayOpenFrame, options DialOptions) (tls.ConnectionState, relayResponse, error) {
	raw, err := dialRelayRawTCP(ctx, hop, options)
	if err != nil {
		return tls.ConnectionState{}, relayResponse{}, err
	}
	defer raw.Close()
	conn := tls.Client(raw, config)
	if err := handshakeTLS(ctx, conn); err != nil {
		return tls.ConnectionState{}, relayResponse{}, err
	}
	state := conn.ConnectionState()
	if state.NegotiatedProtocol != relayStrictALPN {
		return tls.ConnectionState{}, relayResponse{}, errLegacyIntermediate
	}
	tunnel := startTLSTCPTunnel(hop, conn)
	defer tunnel.close()
	stream, response, err := tunnel.openStream(ctx, request)
	if err == nil {
		_ = stream.Close()
	}
	return state, response, err
}

func strictQUICRelayProbe(ctx context.Context, address string, config *tls.Config, request relayOpenFrame) (tls.ConnectionState, relayResponse, error) {
	candidates, err := resolveRelayHopCandidates(ctx, address)
	if err != nil {
		return tls.ConnectionState{}, relayResponse{}, err
	}
	var lastErr error
	for i, candidate := range candidates {
		attemptCtx, cancel := relayHopAttemptContext(ctx, len(candidates)-i)
		conn, err := quicDialAddr(attemptCtx, candidate.Address, config, newRelayQUICConfig())
		cancel()
		if err != nil {
			lastErr = err
			continue
		}
		defer conn.CloseWithError(0, "Relay readiness probe finished")
		stream, err := conn.OpenStreamSync(ctx)
		if err != nil {
			return tls.ConnectionState{}, relayResponse{}, err
		}
		probe := &quicStreamConn{conn: conn, stream: stream}
		defer probe.Close()
		stop := context.AfterFunc(ctx, func() { _ = conn.CloseWithError(0, "Relay readiness probe canceled") })
		defer stop()
		response, err := exchangeRelayOpenFrame(probe, request)
		return conn.ConnectionState().TLS, response, err
	}
	return tls.ConnectionState{}, relayResponse{}, fmt.Errorf("fresh QUIC Relay probe failed: %w", lastErr)
}

type relayProbeReadiness struct {
	Generation       string `json:"generation"`
	ListenerRevision int64  `json:"listener_revision"`
}

func (s *Server) probeReadiness(listener Listener, request relayOpenFrame) *relayProbeReadiness {
	requested, _ := request.Metadata[strictProbeMetadata].(bool)
	if !requested {
		return nil
	}
	return s.currentRelayReadiness(listener)
}

func (s *Server) currentRelayReadiness(listener Listener) *relayProbeReadiness {
	if s.draining.Load() || s.sessions == nil || s.sessions.generation == "" {
		return nil
	}
	return &relayProbeReadiness{Generation: s.sessions.generation, ListenerRevision: listener.Revision}
}
