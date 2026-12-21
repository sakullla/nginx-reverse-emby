package relay

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
)

const (
	relayQUICALPN                           = "nre-relay-quic/1"
	relayQUICInitialStreamReceiveWindow     = 4 << 20  // 4 MiB
	relayQUICMaxStreamReceiveWindow         = 16 << 20 // 16 MiB
	relayQUICInitialConnectionReceiveWindow = 8 << 20  // 8 MiB
	relayQUICMaxConnectionReceiveWindow     = 32 << 20 // 32 MiB
)

var (
	quicDialAddr   = dialQUICAddrTuned
	quicListenAddr = quic.ListenAddr
)

type relayApplicationError struct {
	message string
}

func (e *relayApplicationError) Error() string {
	if e == nil {
		return ""
	}
	return e.message
}

func relayApplicationFailure(operation string, response relayResponse) *relayApplicationError {
	return &relayApplicationError{message: relayResponseError(operation, response).Error()}
}

type quicStreamConn struct {
	conn   *quic.Conn
	stream *quic.Stream
}

type quicListenerHandle struct {
	listener  *quic.Listener
	transport *quic.Transport
	packet    net.PacketConn
}

func (s *Server) startQUICListener(ctx context.Context, provider TLSMaterialProvider, listener Listener, address string) (*quicListenerHandle, error) {
	tlsConfig, err := serverQUICTLSConfig(ctx, provider, listener)
	if err != nil {
		return nil, err
	}
	udpAddr, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, err
	}
	packetConn, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return nil, err
	}
	model.TuneUDPBuffers(packetConn)
	transport := &quic.Transport{Conn: packetConn}
	s.configureQUICSecurityAdmission(transport)
	ln, err := transport.Listen(tlsConfig, newRelayQUICConfig())
	if err != nil {
		_ = packetConn.Close()
		return nil, err
	}
	return &quicListenerHandle{
		listener:  ln,
		transport: transport,
		packet:    packetConn,
	}, nil
}

func (s *Server) startQUICListenerOnPacket(ctx context.Context, provider TLSMaterialProvider, listener Listener, packetConn net.PacketConn, classifiers ...*relayQUICClassifier) (*quicListenerHandle, error) {
	tlsConfig, err := serverQUICTLSConfig(ctx, provider, listener)
	if err != nil {
		return nil, err
	}
	transport := &quic.Transport{Conn: packetConn}
	if len(classifiers) > 0 {
		if err := configureRelayQUICGenerationTransport(transport, classifiers[0]); err != nil {
			return nil, err
		}
	}
	s.configureQUICSecurityAdmission(transport)
	ln, err := transport.Listen(tlsConfig, newRelayQUICConfig())
	if err != nil {
		return nil, err
	}
	return &quicListenerHandle{listener: ln, transport: transport}, nil
}

func (s *Server) acceptQUICLoop(ln *quic.Listener, listener Listener, releaseAssociation ...func(*quic.Conn)) {
	defer s.wg.Done()

	for {
		conn, err := ln.Accept(s.ctx)
		if err != nil {
			if s.ctx.Err() != nil {
				return
			}
			if !isTemporaryAcceptError(err) {
				return
			}
			time.Sleep(50 * time.Millisecond)
			continue
		}

		if !s.trackQUICConn(conn) {
			if len(releaseAssociation) > 0 && releaseAssociation[0] != nil {
				releaseAssociation[0](conn)
			}
			continue
		}
		parent := s.sessions.start(relayListenerEntityID(listener), "quic-connection", true, func() error {
			return conn.CloseWithError(0, "relay generation drained")
		})
		s.wg.Add(1)
		go func(session *quic.Conn, parent *relayTrackedSession) {
			s.handleQUICConn(session, listener)
			if len(releaseAssociation) > 0 && releaseAssociation[0] != nil {
				releaseAssociation[0](session)
			}
			s.wg.Done()
			parent.Finish()
		}(conn, parent)
	}
}

func (s *Server) handleQUICConn(conn *quic.Conn, listener Listener) {
	defer s.untrackQUICConn(conn)
	if conn.ConnectionState().TLS.NegotiatedProtocol == relayBondALPN {
		defer conn.CloseWithError(0, "relay bond lane finished")
		// QUIC does not expose an opened stream to the receiver until the
		// peer sends on it. Share one preparation deadline with the first byte.
		startBy := time.Now().Add(relayOpenTimeout(1))
		ctx, cancel := context.WithDeadline(s.ctx, startBy)
		stream, err := conn.AcceptStream(ctx)
		cancel()
		if err == nil {
			s.handleBondLane(&quicStreamConn{conn: conn, stream: stream}, listener, conn.ConnectionState().TLS, startBy, conn.ConnectionStats().MinRTT)
		}
		return
	}

	for {
		stream, err := conn.AcceptStream(s.ctx)
		if err != nil {
			return
		}

		clientConn := &quicStreamConn{conn: conn, stream: stream}
		tracked, admitted := s.sessions.startChild(relayListenerEntityID(listener), "quic-stream", clientConn.Close)
		if !admitted {
			stream.CancelRead(0)
			stream.CancelWrite(0)
			continue
		}
		s.wg.Add(1)
		go func(stream *quic.Stream, tracked *relayTrackedSession) {
			s.handleQUICStream(conn, stream, listener)
			s.wg.Done()
			tracked.Finish()
		}(stream, tracked)
	}
}

func (s *Server) handleQUICStream(conn *quic.Conn, stream *quic.Stream, listener Listener) {
	clientConn := &quicStreamConn{conn: conn, stream: stream}
	cancelStream := true
	defer func() {
		_ = clientConn.closeWithCancel(cancelStream)
	}()

	var request relayOpenFrame
	err := withFrameDeadline(clientConn, func() error {
		var readErr error
		request, readErr = readRelayOpenFrame(clientConn)
		return readErr
	})
	if err != nil {
		return
	}
	if !relayTCPRequest(request.Kind) && !strings.EqualFold(request.Kind, "udp") && !strings.EqualFold(request.Kind, "resolve") && !strings.EqualFold(request.Kind, relayOpenKindProbe) {
		_ = withFrameDeadline(clientConn, func() error {
			return writeRelayResponse(clientConn, relayResponse{OK: false, Error: fmt.Sprintf("unsupported network %q", request.Kind)})
		})
		cancelStream = false
		return
	}
	if strings.EqualFold(request.Kind, relayOpenKindProbe) {
		timings, err := s.probeRelayPath(s.ctx, relayProbeNetworkFromMetadata(request.Metadata), request.Target, request.Chain, relayDialOptionsFromMetadata(request.Kind, request.Metadata))
		if err != nil {
			_ = withFrameDeadline(clientConn, func() error {
				return writeRelayResponse(clientConn, relayResponse{OK: false, Error: err.Error()})
			})
			cancelStream = false
			return
		}
		_ = withFrameDeadline(clientConn, func() error {
			return writeRelayResponse(clientConn, relayResponse{OK: true, ProbeTimings: timings, Readiness: s.probeReadiness(listener, request)})
		})
		cancelStream = false
		return
	}
	if strings.EqualFold(request.Kind, "resolve") {
		resolvedCandidates, err := s.resolveTargetCandidates(request.Target, request.Chain)
		if err != nil {
			_ = withFrameDeadline(clientConn, func() error {
				return writeRelayResponse(clientConn, relayResponse{OK: false, Error: err.Error()})
			})
			cancelStream = false
			return
		}
		_ = withFrameDeadline(clientConn, func() error {
			return writeRelayResponse(clientConn, relayResponse{OK: true, ResolvedCandidates: resolvedCandidates})
		})
		cancelStream = false
		return
	}
	if state := s.currentTrafficBlockState(); state.Blocked {
		_ = withFrameDeadline(clientConn, func() error {
			return writeRelayResponse(clientConn, relayResponse{OK: false, Error: trafficBlockErrorMessage(state)})
		})
		cancelStream = false
		return
	}
	if strings.EqualFold(request.Kind, "udp") {
		s.handleUDPRelayStream(clientConn, listener, request.Target, request.Chain, relayDialOptionsFromMetadata(request.Kind, request.Metadata))
		return
	}
	var peer tls.ConnectionState
	if request.Kind == strictPathOpenKind {
		peer = conn.ConnectionState().TLS
	}
	upstream, upstreamResult, readiness, err := s.openRelayTCPRequest(
		listener,
		peer,
		request,
		relayDialOptionsFromMetadata(request.Kind, request.Metadata),
	)
	if err != nil {
		_ = withFrameDeadline(clientConn, func() error {
			return writeRelayResponse(clientConn, relayResponse{OK: false, Error: err.Error(), SelectedAddress: upstreamResult.SelectedAddress, NotSubmitted: knownUnsubmitted(request, err)})
		})
		cancelStream = false
		return
	}
	s.trackConn(upstream)
	defer s.untrackConn(upstream)
	defer upstream.Close()

	if len(request.InitialData) > 0 {
		n, err := upstream.Write(request.InitialData)
		if err != nil {
			_ = withFrameDeadline(clientConn, func() error {
				return writeRelayResponse(clientConn, relayResponse{OK: false, Error: err.Error()})
			})
			cancelStream = false
			return
		}
		if n != len(request.InitialData) {
			_ = withFrameDeadline(clientConn, func() error {
				return writeRelayResponse(clientConn, relayResponse{OK: false, Error: io.ErrShortWrite.Error()})
			})
			cancelStream = false
			return
		}
	}
	if err := withFrameDeadline(clientConn, func() error {
		return writeRelayResponse(clientConn, relayResponse{OK: true, SelectedAddress: upstreamResult.SelectedAddress, Readiness: readiness})
	}); err != nil {
		return
	}
	cancelStream = false

	recorder := traffic.NewRelayListenerRecorder(listener.ID)
	pipeBothWaysWithInitialRelayRX(wrapIdleConn(clientConn), wrapIdleConn(upstream), int64(len(request.InitialData)), recorder)
}

type quicSecurityGenerationKey struct{}

// ConnContext runs before TLS starts. Preserve the ingress classifier's context
// callback while binding every handshake to the current session-fence generation.
func (s *Server) configureQUICSecurityAdmission(transport *quic.Transport) {
	previous := transport.ConnContext
	transport.ConnContext = func(ctx context.Context, info *quic.ClientInfo) (context.Context, error) {
		s.mu.Lock()
		generation, closing := s.quicSecurityGeneration, s.closing
		s.mu.Unlock()
		if closing {
			return nil, errors.New("relay shutting down")
		}
		if previous != nil {
			var err error
			ctx, err = previous(ctx, info)
			if err != nil {
				return nil, err
			}
		}
		return context.WithValue(ctx, quicSecurityGenerationKey{}, generation), nil
	}
}

func (s *Server) trackQUICConn(conn *quic.Conn) bool {
	if conn == nil {
		return false
	}

	generation, hasGeneration := conn.Context().Value(quicSecurityGenerationKey{}).(uint64)
	s.mu.Lock()
	admitted := !s.closing && hasGeneration && generation == s.quicSecurityGeneration
	if admitted {
		if s.quicConns == nil {
			s.quicConns = make(map[*quic.Conn]struct{})
		}
		s.quicConns[conn] = struct{}{}
	}
	s.mu.Unlock()

	if !admitted {
		_ = conn.CloseWithError(0, "relay security generation retired or shutting down")
	}
	return admitted
}

func (s *Server) untrackQUICConn(conn *quic.Conn) {
	if conn == nil {
		return
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.quicConns, conn)
}

func (s *Server) closeQUICConns() {
	s.mu.Lock()
	// Admission and generation advancement share the lock: a handshake either
	// enters this sweep or is rejected before it can serve streams.
	s.quicSecurityGeneration++
	conns := s.quicConns
	s.quicConns = nil
	s.mu.Unlock()

	for conn := range conns {
		_ = conn.CloseWithError(0, "relay shutting down")
	}
}

func dialQUIC(ctx context.Context, network, target string, chain []Hop, provider TLSMaterialProvider, options DialOptions) (net.Conn, error) {
	conn, _, err := dialQUICWithResult(ctx, network, target, chain, provider, options)
	return conn, err
}

func dialQUICWithResult(ctx context.Context, network, target string, chain []Hop, provider TLSMaterialProvider, options DialOptions) (net.Conn, DialResult, error) {
	if !strings.EqualFold(network, "tcp") && !strings.EqualFold(network, "udp") {
		return nil, DialResult{}, fmt.Errorf("unsupported network %q", network)
	}
	if len(chain) == 0 {
		return nil, DialResult{}, fmt.Errorf("relay chain is required")
	}
	if _, _, err := net.SplitHostPort(target); err != nil {
		return nil, DialResult{}, fmt.Errorf("invalid relay target %q: %w", target, err)
	}

	firstHop := chain[0]
	tlsConfig, err := clientQUICTLSConfig(ctx, provider, firstHop.Listener, firstHop.Address, firstHop.ServerName)
	if err != nil {
		observeRelayQUICFailureIfTransportError(firstHop, ctx, err)
		return nil, DialResult{}, err
	}
	sessionKey, err := quicSessionPoolKey(firstHop)
	if err != nil {
		observeRelayQUICFailureIfTransportError(firstHop, ctx, err)
		return nil, DialResult{}, err
	}

	strictForward := options.SingleOpen && len(chain) > 1
	if strictForward {
		tlsConfig.NextProtos = []string{relayStrictALPN, relayQUICALPN}
		sessionKey += "|single-open-forward"
	}
	pool := globalRelayPoolScope().quic
	if options.poolScope != nil {
		pool = options.poolScope.quic
	}
	session, stream, err := openQUICStreamFromPool(ctx, pool, sessionKey, func(dialCtx context.Context) (*quic.Conn, error) {
		session, err := dialQUICRelayHop(dialCtx, firstHop.Address, tlsConfig)
		if err == nil && strictForward && session.ConnectionState().TLS.NegotiatedProtocol != relayStrictALPN {
			_ = session.CloseWithError(0, "single open forwarding unsupported")
			return nil, errLegacyIntermediate
		}
		return session, err
	})
	if err != nil {
		observeRelayQUICFailureIfTransportError(firstHop, ctx, err)
		return nil, DialResult{}, err
	}

	conn := &quicStreamConn{conn: session, stream: stream}
	request := relayOpenFrame{
		Kind:        network,
		Target:      target,
		Chain:       append([]Hop(nil), chain[1:]...),
		Metadata:    relayMetadataForDialOptions(network, options),
		InitialData: options.InitialPayload,
	}
	response, err := exchangeRelayOpenFrame(conn, request)
	if err != nil {
		conn.Close()
		if options.SingleOpen {
			if response.NotSubmitted {
				return nil, DialResult{}, relayApplicationFailure("relay connection", response)
			}
			return nil, DialResult{}, errors.Join(ErrOpenCommitted, err)
		}
		if !response.OK {
			return nil, DialResult{SelectedAddress: response.SelectedAddress}, relayApplicationFailure("relay connection", response)
		}
		observeRelayQUICFailureIfTransportError(firstHop, ctx, err)
		return nil, DialResult{}, err
	}
	observeRelayQUICSuccessForHop(firstHop)

	return conn, DialResult{
		SelectedAddress: response.SelectedAddress,
		TransportMode:   ListenerTransportModeQUIC,
	}, nil
}

func resolveCandidatesQUIC(ctx context.Context, target string, chain []Hop, provider TLSMaterialProvider, opts ...DialOptions) ([]string, error) {
	firstHop := chain[0]
	tlsConfig, err := clientQUICTLSConfig(ctx, provider, firstHop.Listener, firstHop.Address, firstHop.ServerName)
	if err != nil {
		return nil, err
	}
	sessionKey, err := quicSessionPoolKey(firstHop)
	if err != nil {
		return nil, err
	}

	pool := globalRelayPoolScope().quic
	if len(opts) > 0 && opts[0].poolScope != nil {
		pool = opts[0].poolScope.quic
	}
	session, stream, err := openQUICStreamFromPool(ctx, pool, sessionKey, func(dialCtx context.Context) (*quic.Conn, error) {
		return dialQUICRelayHop(dialCtx, firstHop.Address, tlsConfig)
	})
	if err != nil {
		return nil, err
	}

	conn := &quicStreamConn{conn: session, stream: stream}
	defer conn.Close()

	request := relayOpenFrame{
		Kind:   "resolve",
		Target: target,
		Chain:  append([]Hop(nil), chain[1:]...),
	}
	response, err := exchangeRelayOpenFrame(conn, request)
	if err != nil {
		if !response.OK {
			return nil, relayResponseError("relay resolve", response)
		}
		return nil, err
	}
	return cloneRelayResponse(response).ResolvedCandidates, nil
}

func openQUICStream(ctx context.Context, sessionKey string, dial func(context.Context) (*quic.Conn, error)) (*quic.Conn, *quic.Stream, error) {
	return openQUICStreamFromPool(ctx, globalRelayPoolScope().quic, sessionKey, dial)
}

func openQUICStreamFromPool(ctx context.Context, pool *sessionPool, sessionKey string, dial func(context.Context) (*quic.Conn, error)) (*quic.Conn, *quic.Stream, error) {
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		session, err := pool.getOrDial(ctx, sessionKey, dial)
		if err != nil {
			return nil, nil, err
		}

		streamCtx, cancel := context.WithTimeout(ctx, getRelayHandshakeTimeout())
		stream, err := session.OpenStreamSync(streamCtx)
		cancel()
		if err == nil {
			return session, stream, nil
		}

		lastErr = err
		pool.remove(sessionKey, session)
		_ = session.CloseWithError(0, "relay stream open failed")
	}
	if lastErr == nil {
		lastErr = errors.New("failed to open relay stream")
	}
	return nil, nil, lastErr
}

func dialQUICRelayHop(ctx context.Context, address string, tlsConfig *tls.Config) (*quic.Conn, error) {
	candidates, err := resolveRelayHopCandidates(ctx, address)
	if err != nil {
		return nil, err
	}
	candidates = relayHopCandidatesAvailableForDial(candidates)

	var lastErr error
	for i, candidate := range candidates {
		attemptCtx, cancel := relayHopAttemptContext(ctx, len(candidates)-i)
		start := time.Now()
		conn, err := quicDialAddr(attemptCtx, candidate.Address, tlsConfig, newRelayQUICConfig())
		cancel()
		if err != nil {
			// See dialRelayHopTCP: judge against the caller context so a
			// per-candidate sub-timeout still records the failure for backoff.
			if !isCallerDrivenContextError(ctx, err) {
				relayHopMarkFailure(candidate.Address)
			}
			lastErr = err
			continue
		}
		relayHopObserveSuccess(candidate.Address, time.Since(start))
		return conn, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("no healthy relay hop candidates for %s", address)
}

func dialQUICAddrTuned(ctx context.Context, addr string, tlsConf *tls.Config, conf *quic.Config) (*quic.Conn, error) {
	host, portText, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, err
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return nil, fmt.Errorf("invalid quic target port in %q", addr)
	}

	var udpAddr *net.UDPAddr
	if ip := net.ParseIP(host); ip != nil {
		udpAddr = &net.UDPAddr{IP: ip, Port: port}
	} else {
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, &net.DNSError{Err: "no such host", Name: host}
		}
		udpAddr = &net.UDPAddr{IP: ips[0].IP, Port: port, Zone: ips[0].Zone}
	}

	network := "udp"
	if udpAddr.IP != nil {
		if udpAddr.IP.To4() != nil {
			network = "udp4"
		} else {
			network = "udp6"
		}
	}
	packetConn, err := net.ListenUDP(network, nil)
	if err != nil {
		return nil, err
	}
	model.TuneUDPBuffers(packetConn)

	transport := &quic.Transport{Conn: packetConn}
	conn, err := transport.Dial(ctx, udpAddr, tlsConf, conf)
	if err != nil {
		_ = transport.Close()
		_ = packetConn.Close()
		return nil, err
	}
	go func() {
		<-conn.Context().Done()
		_ = transport.Close()
		_ = packetConn.Close()
	}()
	return conn, nil
}

func newRelayQUICConfig() *quic.Config {
	idleTimeout := getRelayIdleTimeout()
	config := &quic.Config{
		HandshakeIdleTimeout:           getRelayHandshakeTimeout(),
		MaxIdleTimeout:                 idleTimeout,
		InitialStreamReceiveWindow:     relayQUICInitialStreamReceiveWindow,
		MaxStreamReceiveWindow:         relayQUICMaxStreamReceiveWindow,
		InitialConnectionReceiveWindow: relayQUICInitialConnectionReceiveWindow,
		MaxConnectionReceiveWindow:     relayQUICMaxConnectionReceiveWindow,
	}
	if idleTimeout > 0 {
		config.KeepAlivePeriod = idleTimeout / 3
		if config.KeepAlivePeriod <= 0 {
			config.KeepAlivePeriod = idleTimeout
		}
	}
	return config
}

func serverQUICTLSConfig(ctx context.Context, provider TLSMaterialProvider, listener Listener) (*tls.Config, error) {
	base, err := serverTLSConfig(ctx, provider, listener)
	if err != nil {
		return nil, err
	}
	cfg := relayQUICTLSConfig(base)
	cfg.NextProtos = []string{relayStrictALPN, relayQUICALPN}
	if listener.RelayAcceleration {
		cfg.NextProtos = []string{relayBondALPN, relayStrictALPN, relayQUICALPN}
	}
	if normalizeTLSModeValue(listener.TLSMode) == TLSModePKIMTLS {
		protocols := cfg.NextProtos
		cfg.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
			active, err := serverTLSConfig(hello.Context(), provider, listener)
			if err != nil {
				return nil, err
			}
			active.MinVersion = tls.VersionTLS13
			active.NextProtos = protocols
			return active, nil
		}
	}
	return cfg, nil
}

func clientQUICTLSConfig(ctx context.Context, provider TLSMaterialProvider, listener Listener, address, serverNameOverride string) (*tls.Config, error) {
	base, err := clientTLSConfig(ctx, provider, listener, address, serverNameOverride)
	if err != nil {
		return nil, err
	}
	return relayQUICTLSConfig(base), nil
}

func relayQUICTLSConfig(base *tls.Config) *tls.Config {
	cfg := base.Clone()
	cfg.MinVersion = tls.VersionTLS13
	cfg.NextProtos = []string{relayQUICALPN}
	return cfg
}

func (c *quicStreamConn) Read(p []byte) (int, error) {
	return c.stream.Read(p)
}

func (c *quicStreamConn) Write(p []byte) (int, error) {
	return c.stream.Write(p)
}

func (c *quicStreamConn) Close() error {
	if c.stream == nil {
		return nil
	}
	return c.closeWithCancel(true)
}

func (c *quicStreamConn) LocalAddr() net.Addr {
	return c.conn.LocalAddr()
}

func (c *quicStreamConn) RemoteAddr() net.Addr {
	return c.conn.RemoteAddr()
}

func (c *quicStreamConn) SetDeadline(t time.Time) error {
	return c.stream.SetDeadline(t)
}

func (c *quicStreamConn) SetReadDeadline(t time.Time) error {
	return c.stream.SetReadDeadline(t)
}

func (c *quicStreamConn) SetWriteDeadline(t time.Time) error {
	return c.stream.SetWriteDeadline(t)
}

func (c *quicStreamConn) CloseWrite() error {
	return c.stream.Close()
}

func (c *quicStreamConn) CloseRead() error {
	c.stream.CancelRead(0)
	return nil
}

func (c *quicStreamConn) closeWithCancel(cancel bool) error {
	if c.stream == nil {
		return nil
	}
	err := c.stream.Close()
	if cancel {
		c.stream.CancelRead(0)
		c.stream.CancelWrite(0)
	}
	return err
}

func observeRelayQUICFailureIfTransportError(firstHop Hop, ctx context.Context, err error) {
	if err == nil || isCallerDrivenContextError(ctx, err) {
		return
	}
	observeRelayQUICFailureForHop(firstHop)
}

func isCallerDrivenContextError(ctx context.Context, err error) bool {
	if err == nil {
		return false
	}
	if ctx == nil {
		return false
	}
	ctxErr := ctx.Err()
	if ctxErr == nil {
		return false
	}
	if errors.Is(err, ctxErr) {
		return true
	}
	return (errors.Is(ctxErr, context.Canceled) && errors.Is(err, context.Canceled)) ||
		(errors.Is(ctxErr, context.DeadlineExceeded) && errors.Is(err, context.DeadlineExceeded))
}

func (h *quicListenerHandle) Close() error {
	if h == nil {
		return nil
	}

	var closeErr error
	if h.transport != nil {
		if err := h.transport.Close(); err != nil && !errors.Is(err, net.ErrClosed) && closeErr == nil {
			closeErr = err
		}
	}
	if h.packet != nil {
		if err := h.packet.Close(); err != nil && !errors.Is(err, net.ErrClosed) && closeErr == nil {
			closeErr = err
		}
	}
	return closeErr
}
