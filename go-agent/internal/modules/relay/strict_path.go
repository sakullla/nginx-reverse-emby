package relay

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

const (
	strictPathOpenKind = "strict_tcp"
	strictPathMaxHops  = 32
)

// DialStrictPath opens a temporary TCP stream on a fresh, strictly
// authenticated connection for each configured Relay hop. The receiving
// Relay must implement the same forwarding operation for downstream hops.
func DialStrictPath(ctx context.Context, target string, chain []Hop, provider TLSMaterialProvider) (net.Conn, error) {
	conn, _, err := dialStrictPath(ctx, target, chain, provider, OutboundProxyURL())
	return conn, err
}

func dialStrictPath(ctx context.Context, target string, chain []Hop, provider TLSMaterialProvider, outboundProxy string) (net.Conn, DialResult, error) {
	if len(chain) == 0 || len(chain) > strictPathMaxHops {
		return nil, DialResult{}, errors.New("strict Relay path length is invalid")
	}
	if _, _, err := net.SplitHostPort(target); err != nil {
		return nil, DialResult{}, fmt.Errorf("invalid strict Relay target: %w", err)
	}
	hop := chain[0]
	if err := ValidateListener(hop.Listener); err != nil {
		return nil, DialResult{}, fmt.Errorf("strict Relay listener %d: %w", hop.Listener.ID, err)
	}
	if !hop.Listener.Enabled || normalizeTLSModeValue(hop.Listener.TLSMode) != TLSModePKIMTLS {
		return nil, DialResult{}, errors.New("strict Relay path requires enabled mutual TLS listeners")
	}
	tunnel, err := tunnelCredentialProvider(provider)
	if err != nil {
		return nil, DialResult{}, err
	}
	config, err := clientTunnelTLSConfigForProvider(ctx, tunnel, hop.Listener, hop.Address, hop.ServerName)
	if err != nil {
		return nil, DialResult{}, err
	}
	pkicrypto.ApplyStrictTLS(config)
	config.NextProtos = []string{relayStrictALPN}
	observation, err := ObserveStrictHandshake(ctx, tunnel, config, false)
	if err != nil {
		return nil, DialResult{}, err
	}
	mode := normalizeListenerTransportModeValue(hop.Listener.TransportMode)
	request := relayOpenFrame{Kind: strictPathOpenKind, Target: target, Chain: chain[1:]}
	verify := func(state tls.ConnectionState) error {
		if state.NegotiatedProtocol != relayStrictALPN {
			return errors.New("Relay did not negotiate strict path forwarding")
		}
		_, err := observation.proof(ctx, tunnel, "", mode, tunnelPeerExpectation{
			purpose: model.PKICertificatePurposeServer, agentID: hop.Listener.AgentID, listenerID: strconv.Itoa(hop.Listener.ID),
			identityID: hop.Listener.PKIIdentityID, verificationName: config.ServerName,
		}, state)
		return err
	}
	var conn net.Conn
	var response relayResponse
	switch mode {
	case ListenerTransportModeQUIC:
		if strings.TrimSpace(outboundProxy) != "" {
			return nil, DialResult{}, errors.New("outbound proxy does not support the configured strict QUIC Relay path")
		}
		conn, response, err = openStrictPathQUIC(ctx, hop, config, request, verify)
	case ListenerTransportModeTLSTCP:
		conn, response, err = openStrictPathTCP(ctx, hop, config, request, outboundProxy, verify)
	default:
		return nil, DialResult{}, fmt.Errorf("unsupported strict Relay transport %q", mode)
	}
	if err != nil {
		return nil, DialResult{}, fmt.Errorf("fresh %s Relay listener %d: %w", mode, hop.Listener.ID, err)
	}
	if response.Readiness == nil || response.Readiness.Generation == "" || response.Readiness.ListenerRevision != hop.Listener.Revision {
		_ = conn.Close()
		return nil, DialResult{}, errors.New("strict Relay stream did not reach the requested listener revision")
	}
	return conn, DialResult{SelectedAddress: response.SelectedAddress, TransportMode: mode}, nil
}

type ownedStrictStream struct {
	net.Conn
	closeOuter func() error
}

func (c *ownedStrictStream) Close() error {
	return errors.Join(c.closeOuter(), c.Conn.Close())
}

func openStrictPathTCP(ctx context.Context, hop Hop, config *tls.Config, request relayOpenFrame, proxy string, verify func(tls.ConnectionState) error) (net.Conn, relayResponse, error) {
	raw, err := dialRelayRawTCP(ctx, hop, DialOptions{OutboundProxyURL: proxy})
	if err != nil {
		return nil, relayResponse{}, err
	}
	conn := tls.Client(raw, config)
	if err := handshakeTLS(ctx, conn); err != nil {
		_ = raw.Close()
		return nil, relayResponse{}, err
	}
	if err := verify(conn.ConnectionState()); err != nil {
		_ = raw.Close()
		return nil, relayResponse{}, err
	}
	tunnel := startTLSTCPTunnel(hop, conn)
	closeTunnel := func() error {
		// This connection has one temporary reader. Close the socket first
		// to release blocked mux I/O at the caller's cancellation deadline.
		_ = raw.Close()
		return tunnel.close()
	}
	stream, response, err := tunnel.openStream(ctx, request)
	if err != nil {
		_ = closeTunnel()
		return nil, response, err
	}
	return &ownedStrictStream{Conn: stream, closeOuter: closeTunnel}, response, nil
}

func openStrictPathQUIC(ctx context.Context, hop Hop, config *tls.Config, request relayOpenFrame, verify func(tls.ConnectionState) error) (net.Conn, relayResponse, error) {
	session, err := dialQUICRelayHop(ctx, hop.Address, config)
	if err != nil {
		return nil, relayResponse{}, err
	}
	closeSession := func() error { return session.CloseWithError(0, "strict Relay stream finished") }
	if err := verify(session.ConnectionState().TLS); err != nil {
		_ = closeSession()
		return nil, relayResponse{}, err
	}
	stream, err := session.OpenStreamSync(ctx)
	if err != nil {
		_ = closeSession()
		return nil, relayResponse{}, err
	}
	conn := &ownedStrictStream{Conn: &quicStreamConn{conn: session, stream: stream}, closeOuter: closeSession}
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	response, err := exchangeRelayOpenFrame(conn, request)
	if err != nil {
		_ = conn.Close()
		return nil, response, err
	}
	return conn, response, nil
}

func relayTCPRequest(kind string) bool {
	return strings.EqualFold(kind, "tcp") || kind == strictPathOpenKind
}

func (s *Server) openRelayTCPRequest(listener Listener, peer tls.ConnectionState, request relayOpenFrame, options DialOptions) (net.Conn, DialResult, *relayProbeReadiness, error) {
	if request.Kind != strictPathOpenKind {
		conn, result, err := s.openUpstreamWithResult(request.Kind, request.Target, request.Chain, options)
		return conn, result, nil, err
	}
	if len(request.Chain) >= strictPathMaxHops || len(request.InitialData) != 0 ||
		normalizeTLSModeValue(listener.TLSMode) != TLSModePKIMTLS || peer.NegotiatedProtocol != relayStrictALPN {
		return nil, DialResult{}, nil, errors.New("invalid authenticated strict Relay path request")
	}
	if err := pkicrypto.ValidateStrictNegotiation(peer); err != nil {
		return nil, DialResult{}, nil, err
	}
	readiness := s.currentRelayReadiness(listener)
	if readiness == nil {
		return nil, DialResult{}, nil, errors.New("strict Relay path requires a running listener generation")
	}
	ctx, cancel := context.WithTimeout(s.ctx, min(30*time.Second, relayOpenTimeout(len(request.Chain)+1)))
	defer cancel()
	provider, err := tunnelCredentialProvider(s.provider)
	if err != nil {
		return nil, DialResult{}, nil, err
	}
	security, err := provider.LoadTunnelSecurity(ctx)
	if err != nil {
		return nil, DialResult{}, nil, err
	}
	security.TransportMode = pkicrypto.TransportStrict
	identity, err := verifyTunnelPeer(peer.PeerCertificates, security, tunnelPeerExpectation{
		purpose: model.PKICertificatePurposeClient, domain: security.Snapshot.PKIDomainID,
	})
	if err != nil {
		return nil, DialResult{}, nil, err
	}
	if root, ok := tunnelTrustRootByGeneration(security.Snapshot, identity.CAGeneration); !ok || root.Status != "active" {
		return nil, DialResult{}, nil, errors.New("strict Relay forwarding requires the active peer CA")
	}
	if len(request.Chain) == 0 {
		conn, result, err := s.openUpstreamWithContext(ctx, "tcp", request.Target, nil, options)
		return conn, result, readiness, err
	}
	conn, result, err := dialStrictPath(ctx, request.Target, request.Chain, s.provider, s.currentOutboundProxyURL())
	return conn, result, readiness, err
}
