package relay

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync/atomic"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

var relayOutboundProxyURL atomic.Value

func (s *Server) openUpstream(network, target string, chain []Hop, options DialOptions) (net.Conn, error) {
	conn, _, err := s.openUpstreamWithResult(network, target, chain, options)
	return conn, err
}

func (s *Server) openUpstreamWithResult(network, target string, chain []Hop, options DialOptions) (net.Conn, DialResult, error) {
	return s.openUpstreamWithContext(s.ctx, network, target, chain, options)
}

func (s *Server) openUpstreamWithContext(ctx context.Context, network, target string, chain []Hop, options DialOptions) (net.Conn, DialResult, error) {
	options.poolScope = s.outboundPoolScope()
	if strings.TrimSpace(options.OutboundProxyURL) == "" {
		options.OutboundProxyURL = s.currentOutboundProxyURL()
	}
	if len(chain) > 0 {
		conn, result, err := DialWithResult(ctx, network, target, chain, s.provider, options)
		if err != nil {
			return nil, result, err
		}
		return conn, result, nil
	}

	if !strings.EqualFold(network, "tcp") {
		return nil, DialResult{}, fmt.Errorf("unsupported network %q", network)
	}

	selector := s.finalHopSelector
	if selector == nil {
		// Start() initializes the selector; keep a fallback for tests/manual Server construction.
		selector = newFinalHopSelector(finalHopSelectorConfig{})
	}
	conn, selectedAddress, err := selector.dialTCP(ctx, target, options)
	return conn, DialResult{SelectedAddress: selectedAddress}, err
}

func (s *Server) openUDPPeer(target string, chain []Hop) (udpPacketPeer, error) {
	peer, _, err := s.openUDPPeerWithResult(target, chain)
	return peer, err
}

func (s *Server) openUDPPeerWithResult(target string, chain []Hop) (udpPacketPeer, string, error) {
	return s.openUDPPeerWithResultOptions(target, chain, DialOptions{})
}

func (s *Server) openUDPPeerWithResultOptions(target string, chain []Hop, options DialOptions) (udpPacketPeer, string, error) {
	options.poolScope = s.outboundPoolScope()
	if strings.TrimSpace(options.OutboundProxyURL) == "" {
		options.OutboundProxyURL = s.currentOutboundProxyURL()
	}
	if len(chain) > 0 {
		conn, result, err := DialWithResult(s.ctx, "udp", target, chain, s.provider, options)
		if err != nil {
			return nil, "", err
		}
		return newUDPStreamPeer(conn), result.SelectedAddress, nil
	}

	selector := s.finalHopSelector
	if selector == nil {
		// Start() initializes the selector; keep a fallback for tests/manual Server construction.
		selector = newFinalHopSelector(finalHopSelectorConfig{})
	}
	peer, selectedAddress, err := selector.openUDPPeer(s.ctx, target, options)
	return peer, selectedAddress, err
}

func (s *Server) resolveTargetCandidates(target string, chain []Hop) ([]string, error) {
	if len(chain) > 0 {
		return ResolveCandidatesWithOptions(s.ctx, target, chain, s.provider, DialOptions{poolScope: s.outboundPoolScope(), OutboundProxyURL: s.currentOutboundProxyURL()})
	}

	selector := s.finalHopSelector
	if selector == nil {
		selector = newFinalHopSelector(finalHopSelectorConfig{})
	}
	candidates, err := selector.resolvedCandidates(s.ctx, target)
	if err != nil {
		return nil, err
	}
	addresses := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		addresses = append(addresses, candidate.Address)
	}
	return addresses, nil
}

func Dial(ctx context.Context, network, target string, chain []Hop, provider TLSMaterialProvider, opts ...DialOptions) (net.Conn, error) {
	conn, _, err := DialWithResult(ctx, network, target, chain, provider, opts...)
	return conn, err
}

func DialWithResult(ctx context.Context, network, target string, chain []Hop, provider TLSMaterialProvider, opts ...DialOptions) (net.Conn, DialResult, error) {
	if len(opts) > 1 {
		return nil, DialResult{}, fmt.Errorf("multiple relay dial options are not supported")
	}
	options := DialOptions{}
	if len(opts) > 0 {
		options = opts[0].clone()
	}
	if strings.TrimSpace(options.OutboundProxyURL) == "" {
		options.OutboundProxyURL = OutboundProxyURL()
	}
	if !strings.EqualFold(network, "tcp") && !strings.EqualFold(network, "udp") {
		return nil, DialResult{}, fmt.Errorf("unsupported network %q", network)
	}
	if len(chain) == 0 {
		return nil, DialResult{}, fmt.Errorf("relay chain is required")
	}
	if _, _, err := net.SplitHostPort(target); err != nil {
		return nil, DialResult{}, fmt.Errorf("invalid relay target %q: %w", target, err)
	}
	if strings.EqualFold(network, "tcp") && ChainUsesAcceleration(chain) {
		options.SingleOpen = true
	}
	if options.SingleOpen && options.poolScope == nil {
		options.poolScope = globalRelayPoolScope()
	}
	firstHop := chain[0]
	if err := ValidateListener(firstHop.Listener); err != nil {
		return nil, DialResult{}, fmt.Errorf("relay hop listener %d: %w", firstHop.Listener.ID, err)
	}
	if strings.TrimSpace(firstHop.Address) == "" {
		return nil, DialResult{}, fmt.Errorf("relay hop address is required")
	}
	chain, err := bindTunnelSecurityToFirstHop(ctx, provider, chain)
	if err != nil {
		return nil, DialResult{}, fmt.Errorf("bind relay tunnel security: %w", err)
	}
	firstHop = chain[0]

	transportMode := selectRelayRuntimeTransport(firstHop)
	if strings.TrimSpace(options.OutboundProxyURL) != "" && transportMode == ListenerTransportModeQUIC {
		if !firstHop.Listener.AllowTransportFallback {
			return nil, DialResult{}, fmt.Errorf("outbound proxy does not support quic relay transport")
		}
		if !relayVerifiedFallbackAvailable(firstHop) {
			return nil, DialResult{}, fmt.Errorf("outbound proxy requires a verified tls_tcp fallback for quic relay transport")
		}
		transportMode = ListenerTransportModeTLSTCP
	}

	if transportMode == ListenerTransportModeQUIC && !consumeRelayQUICProbe(firstHop) {
		transportMode = selectRelayRuntimeTransport(firstHop)
	}
	if strings.EqualFold(network, "tcp") && firstHop.Listener.RelayAcceleration {
		conn, result, bondErr := dialBond(ctx, transportMode, target, chain, provider, options)
		if bondErr == nil {
			if result.TransportMode == ListenerTransportModeQUIC {
				observeRelayQUICSuccessForHop(firstHop)
			} else {
				markRelayVerifiedFallback(firstHop)
			}
			return conn, result, nil
		}
		if !errors.Is(bondErr, errBondUnsupported) && !errors.Is(bondErr, errBondCapacity) {
			return nil, result, bondErr
		}
		transportMode = result.TransportMode
		// Lack of capability or session capacity is known before a
		// target open. The ordinary path can safely submit it once.
	}

	if transportMode == ListenerTransportModeQUIC {
		if err := requireTLSMaterialProvider(provider); err != nil {
			return nil, DialResult{}, err
		}
		conn, result, err := dialQUICWithResult(ctx, network, target, chain, provider, options)
		if err == nil {
			result.TransportMode = transportMode
			return conn, result, nil
		}
		if errors.Is(err, ErrOpenCommitted) {
			return nil, result, err
		}
		var appErr *relayApplicationError
		if errors.As(err, &appErr) {
			return nil, DialResult{SelectedAddress: result.SelectedAddress}, err
		}
		if !firstHop.Listener.AllowTransportFallback || (options.SingleOpen && !bondTransportUnavailable(err) && !errors.Is(err, errLegacyIntermediate)) {
			return nil, DialResult{}, err
		}

		if err := requireTLSMaterialProvider(provider); err != nil {
			return nil, DialResult{}, err
		}
		fallbackConn, fallbackResult, fallbackErr := dialTLSTCPMuxWithResult(ctx, network, target, chain, provider, options)
		if fallbackErr != nil {
			if !isRelayApplicationError(fallbackErr) {
				clearRelayVerifiedFallback(firstHop)
			}
			return nil, DialResult{SelectedAddress: fallbackResult.SelectedAddress}, fmt.Errorf("quic relay failed: %v; tls_tcp fallback failed: %w", err, fallbackErr)
		}
		markRelayVerifiedFallback(firstHop)
		fallbackResult.TransportMode = ListenerTransportModeTLSTCP
		return fallbackConn, fallbackResult, nil
	}

	if err := requireTLSMaterialProvider(provider); err != nil {
		return nil, DialResult{}, err
	}
	conn, result, err := dialTLSTCPMuxWithResult(ctx, network, target, chain, provider, options)
	if err != nil {
		if !isRelayApplicationError(err) {
			clearRelayVerifiedFallback(firstHop)
		}
		return nil, DialResult{SelectedAddress: result.SelectedAddress}, err
	}
	markRelayVerifiedFallback(firstHop)
	result.TransportMode = transportMode
	return conn, result, nil
}

func SetOutboundProxyURL(raw string) {
	relayOutboundProxyURL.Store(strings.TrimSpace(raw))
}

func OutboundProxyURL() string {
	value, _ := relayOutboundProxyURL.Load().(string)
	return strings.TrimSpace(value)
}

func ResolveCandidates(ctx context.Context, target string, chain []Hop, provider TLSMaterialProvider) ([]string, error) {
	return ResolveCandidatesWithOptions(ctx, target, chain, provider, DialOptions{})
}

func ResolveCandidatesWithOptions(ctx context.Context, target string, chain []Hop, provider TLSMaterialProvider, options DialOptions) ([]string, error) {
	options = options.clone()
	if len(chain) == 0 {
		return nil, fmt.Errorf("relay chain is required")
	}
	if _, _, err := net.SplitHostPort(target); err != nil {
		return nil, fmt.Errorf("invalid relay target %q: %w", target, err)
	}
	firstHop := chain[0]
	if err := ValidateListener(firstHop.Listener); err != nil {
		return nil, fmt.Errorf("relay hop listener %d: %w", firstHop.Listener.ID, err)
	}
	if strings.TrimSpace(firstHop.Address) == "" {
		return nil, fmt.Errorf("relay hop address is required")
	}
	chain, err := bindTunnelSecurityToFirstHop(ctx, provider, chain)
	if err != nil {
		return nil, fmt.Errorf("bind relay tunnel security: %w", err)
	}
	firstHop = chain[0]

	transportMode := selectRelayRuntimeTransport(firstHop)
	if transportMode == ListenerTransportModeQUIC {
		if err := requireTLSMaterialProvider(provider); err != nil {
			return nil, err
		}
		addresses, err := resolveCandidatesQUIC(ctx, target, chain, provider, options)
		if err == nil {
			return addresses, nil
		}
		if !firstHop.Listener.AllowTransportFallback {
			return nil, err
		}
		return resolveCandidatesTLSTCPMux(ctx, target, chain, provider, options)
	}

	if err := requireTLSMaterialProvider(provider); err != nil {
		return nil, err
	}
	return resolveCandidatesTLSTCPMux(ctx, target, chain, provider, options)
}

func requireTLSMaterialProvider(provider TLSMaterialProvider) error {
	if provider == nil {
		return fmt.Errorf("tls material provider is required")
	}
	return nil
}

func relayDialTrafficClass(network string, options DialOptions) model.TrafficClass {
	if options.TrafficClass != "" {
		return options.TrafficClass
	}
	if strings.EqualFold(network, "udp") {
		return model.TrafficClassBulk
	}
	return model.TrafficClassUnknown
}

func relayMetadataForDialOptions(network string, options DialOptions) map[string]any {
	class := relayDialTrafficClass(network, options)
	metadata := make(map[string]any)
	if options.SingleOpen {
		metadata["single_open"] = true
	}
	if class != model.TrafficClassUnknown {
		metadata[relayMetadataTrafficClass] = string(class)
	}
	if options.EgressProfileID != nil && *options.EgressProfileID > 0 {
		metadata[relayMetadataEgressProfileID] = *options.EgressProfileID
	}
	if len(metadata) == 0 {
		return nil
	}
	return metadata
}

func relayDialOptionsFromMetadata(network string, metadata map[string]any) DialOptions {
	class := relayTrafficClassFromMetadata(metadata)
	if class == model.TrafficClassUnknown {
		class = relayDialTrafficClass(network, DialOptions{})
	}
	single, _ := metadata["single_open"].(bool)
	return DialOptions{
		SingleOpen:      single,
		TrafficClass:    class,
		EgressProfileID: relayEgressProfileIDFromMetadata(metadata),
	}
}

func dialRelayTCPWithProxy(ctx context.Context, address string, _ Listener, proxyURL string) (net.Conn, error) {
	if strings.TrimSpace(proxyURL) == "" {
		return dialRelayTCP(ctx, address)
	}
	dialCtx, cancel := context.WithTimeout(ctx, getRelayDialTimeout())
	defer cancel()

	conn, err := model.Dial(dialCtx, proxyURL, address)
	if err != nil {
		return nil, err
	}
	tuneBulkRelayConn(conn)
	return conn, nil
}

// dialTLSTCP is the legacy one-stream-per-TLS-connection path. Runtime relay
// dialing uses dialTLSTCPMux, so InitialPayload is intentionally not accepted here.
func dialTLSTCP(ctx context.Context, network, target string, chain []Hop, provider TLSMaterialProvider) (net.Conn, error) {
	firstHop := chain[0]

	tlsConfig, err := clientTLSConfig(ctx, provider, firstHop.Listener, firstHop.Address, firstHop.ServerName)
	if err != nil {
		return nil, err
	}

	rawConn, err := dialRelayTCP(ctx, firstHop.Address)
	if err != nil {
		return nil, err
	}

	relayConn := tls.Client(rawConn, tlsConfig)
	if err := handshakeTLS(ctx, relayConn); err != nil {
		rawConn.Close()
		return nil, err
	}

	request := relayRequest{
		Network: network,
		Target:  target,
		Chain:   append([]Hop(nil), chain[1:]...),
	}
	if err := withFrameDeadline(relayConn, func() error {
		return writeRelayRequest(relayConn, request)
	}); err != nil {
		relayConn.Close()
		return nil, err
	}

	var response relayResponse
	err = withConnDeadline(relayConn, relayOpenTimeout(len(request.Chain)), func() error {
		var readErr error
		response, readErr = readRelayResponse(relayConn)
		return readErr
	})
	if err != nil {
		relayConn.Close()
		return nil, err
	}
	if !response.OK {
		relayConn.Close()
		if response.Error == "" {
			return nil, fmt.Errorf("relay connection failed")
		}
		return nil, fmt.Errorf("relay connection failed: %s", response.Error)
	}

	if listenerUsesEarlyWindowMask(firstHop.Listener) {
		return wrapConnWithEarlyWindowMask(relayConn, defaultEarlyWindowMaskConfig()), nil
	}

	return relayConn, nil
}
