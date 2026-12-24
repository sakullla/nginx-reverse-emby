package l4

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"runtime"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/neterr"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

func (s *Server) startTCPListener(rule model.L4Rule) error {
	addr := l4ListenAddress(rule)
	ln, err := s.listenTCP(rule, addr)
	if err != nil {
		return err
	}
	s.startTCPListenerOn(ln, rule)
	return nil
}

func (s *Server) startTCPListenerOn(ln net.Listener, rule model.L4Rule) {
	s.tcpListeners = append(s.tcpListeners, ln)

	s.wg.Add(1)
	go s.tcpAcceptLoop(ln, rule)
}

func (s *Server) listenTCP(rule model.L4Rule, addr string) (net.Listener, error) {
	return s.listenTCPWithMode(s.requiresSingleTCP(rule), addr)
}

func (s *Server) listenTCPWithMode(singleTCP bool, addr string) (net.Listener, error) {
	config := net.ListenConfig{
		KeepAlive: model.DefaultTCPKeepAlivePeriod,
	}
	if singleTCP {
		// Preserve reset versus FIN on the business socket of an accelerated rule.
		config.SetMultipathTCP(false)
	}
	ln, err := config.Listen(s.ctx, "tcp", addr)
	if err != nil {
		return nil, neterr.WrapListenError("tcp", addr, err)
	}
	return ln, nil
}

func (s *Server) requiresSingleTCP(rule model.L4Rule) bool {
	if runtime.GOOS != "linux" {
		return false
	}
	for _, layer := range rule.RelayLayers {
		for _, id := range layer {
			if s.relayListenersByID[id].RelayAcceleration {
				return true
			}
		}
	}
	return false
}

func (s *Server) tcpAcceptLoop(ln net.Listener, rule model.L4Rule) {
	defer s.wg.Done()
	for {
		conn, err := ln.Accept()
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

		s.trackTCPConn(conn, rule.ID)
		s.wg.Add(1)
		go func(c net.Conn) {
			defer s.wg.Done()
			s.handleTCPConnection(c, rule)
		}(conn)
	}
}

func isTemporaryAcceptError(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Temporary()
}

func (s *Server) handleTCPConnection(client net.Conn, rule model.L4Rule) {
	tuneL4TCPConn(client)
	startedAt := time.Now()
	protocol := "tcp"
	if isProxyEntryRule(rule) {
		protocol = "proxy"
	}
	if rule.ID > 0 {
		observability.DefaultBusinessMetrics().ObserveL4Start(rule.ID, protocol)
	}
	outcome := "ok"
	upstreamAddr := ""
	errMsg := ""
	var bytesIn, bytesOut int64
	defer func() {
		recordL4Access(protocol, rule.ID, rule.AccessLogEnabled, client.RemoteAddr(), l4ListenAddress(rule), upstreamAddr, outcome, errMsg, bytesIn, bytesOut, time.Since(startedAt))
	}()

	defer s.untrackTCPConn(client)
	defer client.Close()
	sessionHandle, err := s.registerSession(rule.ID, "tcp", l4ConnectionSession{conn: client})
	if err != nil {
		outcome = "error"
		errMsg = err.Error()
		return
	}
	if sessionHandle != nil {
		defer sessionHandle.Finish()
	}

	if state := s.currentTrafficBlockState(); state.Blocked {
		outcome = "blocked"
		errMsg = state.Reason
		return
	}

	releaseLimit, allowed := s.tryAcquireRuleConnection(rule)
	if !allowed {
		outcome = "limited"
		errMsg = "max connections exceeded"
		return
	}
	defer releaseLimit()

	recorder := traffic.NewL4RuleRecorder(rule.ID)
	if sessionHandle != nil {
		recorder.OnTransfer(sessionHandle.RecordTransfer)
	}
	if isProxyEntryRule(rule) {
		outcome, upstreamAddr, errMsg, bytesIn, bytesOut = s.handleProxyEntryConnection(client, rule, recorder)
		return
	}

	downstreamSource, downstreamProxyInfo, err := s.prepareTCPDownstream(client, rule)
	if err != nil {
		outcome = "error"
		errMsg = err.Error()
		return
	}
	outcome, upstreamAddr, errMsg, bytesIn, bytesOut = s.forwardTCPConnection(client, downstreamSource, downstreamProxyInfo, rule, recorder)
}

func (s *Server) forwardTCPConnection(client net.Conn, downstreamSource io.Reader, downstreamProxyInfo *proxyInfo, rule model.L4Rule, recorder *traffic.Recorder) (string, string, string, int64, int64) {
	if !s.allowClientIP(rule, client.RemoteAddr(), downstreamProxyInfo) {
		return "denied", "", "ip acl denied", 0, 0
	}
	if !s.allowTCPPolicy(rule, client, downstreamSource, downstreamProxyInfo) {
		return "denied", "", "policy denied", 0, 0
	}

	var initialPayload []byte
	var err error
	if s.canPrefetchRelayPayload(rule) {
		initialPayload, downstreamSource, err = s.prefetchRelayInitialPayload(client, downstreamSource)
		if err != nil {
			return "error", "", err.Error(), 0, 0
		}
	}

	upstream, candidate, connectDuration, err := s.dialTCPUpstreamForClient(rule, client, relay.DialOptions{
		InitialPayload: initialPayload,
		TrafficClass:   relayTCPDialTrafficClass(initialPayload),
	})
	if err != nil {
		return "error", candidate.address, err.Error(), 0, 0
	}
	s.trackTCPConn(upstream, rule.ID)
	defer s.untrackTCPConn(upstream)
	defer upstream.Close()

	if err := s.writeTCPProxyHeader(upstream, client, downstreamProxyInfo, rule); err != nil {
		s.observeCandidateFailure(candidate)
		return "error", candidate.address, err.Error(), 0, 0
	}
	s.observeCandidateSuccess(candidate, connectDuration)

	if len(initialPayload) > 0 {
		recorder.Add(int64(len(initialPayload)), 0)
		recorder.FlushIfPendingBelow(32 * 1024)
	}
	inBytes, outBytes := copyBidirectionalTCPFromWithIdleTimeoutAndAbort(client, downstreamSource, upstream, recorder, l4RuleIdleTimeout(rule), s.isTrafficBlocked)
	return "ok", candidate.address, "", int64(len(initialPayload)) + inBytes, outBytes
}

func (s *Server) handleProxyEntryConnection(client net.Conn, rule model.L4Rule, recorder *traffic.Recorder) (string, string, string, int64, int64) {
	if !s.allowClientIP(rule, client.RemoteAddr(), nil) {
		return "denied", "", "ip acl denied", 0, 0
	}
	auth := model.EntryAuth{
		Enabled:  rule.ProxyEntryAuth.Enabled,
		Username: rule.ProxyEntryAuth.Username,
		Password: rule.ProxyEntryAuth.Password,
	}
	req, err := model.ReadClientRequest(s.ctx, client, auth)
	if err != nil {
		return "error", "", err.Error(), 0, 0
	}
	if !s.allowProxyEntryTCPPolicy(rule, client, req.Target, req.InitialPayload) {
		_ = model.WriteClientRequestFailure(client, req, http.StatusForbidden)
		return "denied", req.Target, "policy denied", 0, 0
	}
	if req.Protocol == "socks5-udp" {
		bindAddr := s.proxyUDPBindAddr(client, rule)
		associationAddr := s.proxyUDPAssociationListenAddr(rule, bindAddr)
		unregister, err := s.registerProxyUDPAssociation(client, rule, req, associationAddr)
		if err != nil {
			_ = model.WriteClientRequestFailure(client, req, 0)
			return "error", req.Target, err.Error(), 0, 0
		}
		defer unregister()
		if err := model.WriteClientRequestSuccessWithBind(client, req, bindAddr); err != nil {
			return "error", req.Target, err.Error(), 0, 0
		}
		done := make(chan struct{}, 1)
		go func() {
			defer func() { done <- struct{}{} }()
			buf := make([]byte, 1)
			for {
				_ = client.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
				_, err := client.Read(buf)
				if err == nil {
					continue
				}
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					if s.ctx.Err() != nil {
						return
					}
					continue
				}
				return
			}
		}()
		<-done
		return "ok", req.Target, "", 0, 0
	}
	upstream, err := s.dialProxyEntryUpstream(rule, req.Target)
	if err != nil {
		_ = model.WriteClientRequestFailure(client, req, http.StatusBadGateway)
		return "error", req.Target, err.Error(), 0, 0
	}
	s.trackTCPConn(upstream, rule.ID)
	defer s.untrackTCPConn(upstream)
	defer upstream.Close()
	if err := model.WriteClientRequestSuccess(client, req); err != nil {
		return "error", req.Target, err.Error(), 0, 0
	}
	if len(req.InitialPayload) > 0 {
		if _, err := upstream.Write(req.InitialPayload); err != nil {
			return "error", req.Target, err.Error(), 0, 0
		}
		recorder = l4RecorderOrAggregate(recorder)
		recorder.Add(int64(len(req.InitialPayload)), 0)
		recorder.FlushIfPendingBelow(32 * 1024)
	}

	inBytes, outBytes := copyBidirectionalTCPFromWithIdleTimeoutAndAbort(client, client, upstream, recorder, l4RuleIdleTimeout(rule), s.isTrafficBlocked)
	return "ok", req.Target, "", int64(len(req.InitialPayload)) + inBytes, outBytes
}

func (s *Server) dialProxyEntryUpstream(rule model.L4Rule, target string) (net.Conn, error) {
	if ruleUsesRelay(rule) {
		return s.dialRelayPath("tcp", target, rule, relay.DialOptions{})
	}
	return s.dialTCPLocalEgress(rule, target)
}

func copyBidirectionalTCP(a net.Conn, b net.Conn, recorder *traffic.Recorder) (int64, int64) {
	return copyBidirectionalTCPFrom(a, a, b, recorder)
}

func copyBidirectionalTCPFrom(client net.Conn, clientSource io.Reader, upstream net.Conn, recorder *traffic.Recorder) (int64, int64) {
	return copyBidirectionalTCPFromWithAbort(client, clientSource, upstream, recorder, nil)
}

func copyBidirectionalTCPFromWithAbort(client net.Conn, clientSource io.Reader, upstream net.Conn, recorder *traffic.Recorder, shouldAbort func() bool) (int64, int64) {
	recorder = l4RecorderOrAggregate(recorder)
	done := make(chan struct{})
	var bytesIn, bytesOut int64
	copySide := func(dst, src net.Conn, reader io.Reader, inbound bool) int64 {
		n, err := copyL4TCPWithAbort(dst, reader, inbound, recorder, shouldAbort)
		if err == nil {
			err = closeTCPWrite(dst)
		}
		if err != nil {
			relay.AbortTCP(client)
			relay.AbortTCP(upstream)
			return n
		}
		closeTCPRead(src)
		return n
	}
	go func() {
		bytesIn = copySide(upstream, client, clientSource, true)
		close(done)
	}()
	bytesOut = copySide(client, upstream, upstream, false)
	<-done
	recorder.Flush()
	return bytesIn, bytesOut
}

func (s *Server) isTrafficBlocked() bool {
	return s != nil && s.currentTrafficBlockState().Blocked
}

func l4RecorderOrAggregate(recorder *traffic.Recorder) *traffic.Recorder {
	if recorder != nil {
		return recorder
	}
	return traffic.NewL4Recorder()
}

func copyL4TCP(dst io.Writer, src io.Reader, rxDirection bool, recorder *traffic.Recorder) (int64, error) {
	return copyL4TCPWithAbort(dst, src, rxDirection, recorder, nil)
}

func copyL4TCPWithAbort(dst io.Writer, src io.Reader, rxDirection bool, recorder *traffic.Recorder, shouldAbort func() bool) (int64, error) {
	direction := traffic.DirectionTX
	if rxDirection {
		direction = traffic.DirectionRX
	}
	wrapped := traffic.NewTrafficWriterFlushBelow(dst, direction, l4RecorderOrAggregate(recorder), 32*1024)
	if shouldAbort != nil {
		wrapped.SetShouldAbort(shouldAbort)
	}
	return traffic.CopyPreferReaderFrom(wrapped, src)
}

// Application bytes must never be raced or retried against multiple targets.
func (s *Server) canPrefetchRelayPayload(rule model.L4Rule) bool {
	if !ruleUsesRelay(rule) || rule.Tuning.ProxyProtocol.Send || len(rule.Backends) != 1 {
		return false
	}
	for _, layer := range rule.RelayLayers {
		if len(layer) != 1 {
			return false
		}
		listener, ok := s.relayListenersByID[layer[0]]
		// QUIC fallback may open a second transport after an uncertain failure.
		// Keep its bytes in the ordinary copy path until a connection is selected.
		if !ok || listener.TransportMode != relay.ListenerTransportModeTLSTCP {
			return false
		}
	}
	return true
}

func (s *Server) prefetchRelayInitialPayload(client net.Conn, source io.Reader) ([]byte, io.Reader, error) {
	if source == nil {
		return nil, source, nil
	}
	if buffered, ok := source.(*bufio.Reader); ok && buffered.Buffered() > 0 {
		limit := buffered.Buffered()
		if limit > relayInitialPayloadMax {
			limit = relayInitialPayloadMax
		}
		buf := make([]byte, limit)
		n, err := io.ReadFull(buffered, buf)
		if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
			return nil, source, err
		}
		return buf[:n], source, nil
	}

	// Read only bytes already queued on a plain TCP socket. Never wait for a
	// client-first protocol or bypass a reader that transforms the wire data.
	if source == client {
		payload, err := prefetchTCPAvailable(client, relayInitialPayloadMax)
		return payload, source, err
	}
	return nil, source, nil
}

func relayTCPDialTrafficClass(initialPayload []byte) model.TrafficClass {
	if len(initialPayload) == 0 {
		return model.TrafficClassUnknown
	}
	if len(initialPayload) >= relayInitialPayloadMax {
		return model.TrafficClassBulk
	}
	return model.ClassifyL4("tcp", int64(len(initialPayload)), 0)
}

func (s *Server) prepareTCPDownstream(client net.Conn, rule model.L4Rule) (io.Reader, *proxyInfo, error) {
	if !rule.Tuning.ProxyProtocol.Decode {
		return client, nil, nil
	}

	reader := bufio.NewReader(client)
	info, _, err := parseProxyHeader(reader)
	if err != nil {
		return nil, nil, err
	}
	return reader, info, nil
}

func (s *Server) writeTCPProxyHeader(upstream net.Conn, client net.Conn, decoded *proxyInfo, rule model.L4Rule) error {
	if !rule.Tuning.ProxyProtocol.Send {
		return nil
	}

	info := decoded
	if info == nil {
		source, destination, err := proxyInfoFromConn(client)
		if err != nil {
			return err
		}
		info = &proxyInfo{
			Source:      source,
			Destination: destination,
			Version:     1,
		}
	}

	header, err := buildProxyHeader(*info)
	if err != nil {
		return err
	}
	_, err = upstream.Write(header)
	return err
}

func proxyInfoFromConn(conn net.Conn) (*net.TCPAddr, *net.TCPAddr, error) {
	source, ok := conn.RemoteAddr().(*net.TCPAddr)
	if !ok {
		return nil, nil, fmt.Errorf("unsupported downstream source address type %T", conn.RemoteAddr())
	}
	destination, ok := conn.LocalAddr().(*net.TCPAddr)
	if !ok {
		return nil, nil, fmt.Errorf("unsupported downstream destination address type %T", conn.LocalAddr())
	}
	return cloneTCPAddr(source), cloneTCPAddr(destination), nil
}

func cloneTCPAddr(addr *net.TCPAddr) *net.TCPAddr {
	if addr == nil {
		return nil
	}
	out := *addr
	if addr.IP != nil {
		out.IP = append(net.IP(nil), addr.IP...)
	}
	return &out
}

func closeTCPWrite(conn net.Conn) error {
	if conn == nil {
		return nil
	}
	if closer, ok := conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return conn.Close()
}

func closeTCPRead(conn net.Conn) {
	if conn == nil {
		return
	}
	if closer, ok := conn.(interface{ CloseRead() error }); ok {
		_ = closer.CloseRead()
	}
}
