package relay

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"sync"
	"syscall"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/bond"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
)

const (
	// The initiator chooses the session key, so prepare, join and the
	// business open are pipelined behind the TLS handshakes instead of
	// costing extra round trips.
	relayBondALPN        = "nre-relay-bond/1"
	relayStrictALPN      = "nre-relay-single-open/1"
	bondPrepare     byte = 1
	bondJoin        byte = 2
	bondAccepted    byte = 1
	bondBusy        byte = 2
	bondRefused     byte = 3
)

var (
	errBondUnsupported    = errors.New("peer negotiated ordinary relay transport")
	ErrOpenCommitted      = errors.New("relay target open already submitted")
	errBondCapacity       = errors.New("relay bond session limit reached")
	errLegacyIntermediate = errors.New("relay intermediate cannot guarantee a single downstream open")
	// Each endpoint may hold up to 64 MiB of lazily allocated payload per direction.
	// Include outbound endpoints, inbound endpoints, and pending prepares
	// in the same process-wide admission bound.
	bondCapacity = make(chan struct{}, 32)
)

// ChainUsesAcceleration reports whether any hop requests independent data lanes.
func ChainUsesAcceleration(chain []Hop) bool {
	for _, h := range chain {
		if h.Listener.RelayAcceleration {
			return true
		}
	}
	return false
}

// Only an intermediate enforcing single-open can prove its downstream
// never submitted the target. An unknown reply or final-origin error stays
// ambiguous. Old peers omit the flag.
func knownUnsubmitted(req relayOpenFrame, err error) bool {
	single, _ := req.Metadata["single_open"].(bool)
	return single && len(req.Chain) > 0 && !errors.Is(err, ErrOpenCommitted)
}

func reserveBond() bool {
	select {
	case bondCapacity <- struct{}{}:
		return true
	default:
		return false
	}
}
func releaseBond() { <-bondCapacity }

type bondOutboundSet struct {
	mu     sync.Mutex
	closed bool
	active map[*bond.Conn]struct{}
}

func (s *bondOutboundSet) add(c *bond.Conn) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return net.ErrClosed
	}
	if s.active == nil {
		s.active = make(map[*bond.Conn]struct{})
	}
	s.active[c] = struct{}{}
	go func() {
		<-c.Done()
		s.mu.Lock()
		delete(s.active, c)
		s.mu.Unlock()
		releaseBond()
	}()
	return nil
}

func (s *bondOutboundSet) close() {
	s.mu.Lock()
	s.closed = true
	active := s.active
	s.active = nil
	s.mu.Unlock()
	for c := range active {
		_ = c.Close()
	}
}

type bondSession struct {
	conn       *bond.Conn
	listenerID int
	peer       [sha256.Size]byte
	binding    [sha256.Size]byte
}
type bondRegistry struct {
	mu      sync.Mutex
	entries map[bond.Key]bondSession
	changed chan struct{}
}

func (r *bondRegistry) register(key bond.Key, entry bondSession) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.entries[key]; exists {
		return false
	}
	if r.entries == nil {
		r.entries = make(map[bond.Key]bondSession)
	}
	r.entries[key] = entry
	if r.changed != nil {
		close(r.changed)
		r.changed = nil
	}
	return true
}

// A pipelined join can overtake its prepare lane. Wait for the session
// only until the shared preparation deadline; no target is opened here.
func (r *bondRegistry) await(ctx context.Context, key bond.Key, deadline time.Time) (bondSession, bool) {
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	for {
		r.mu.Lock()
		entry, exists := r.entries[key]
		if exists {
			r.mu.Unlock()
			return entry, true
		}
		if r.changed == nil {
			r.changed = make(chan struct{})
		}
		changed := r.changed
		r.mu.Unlock()
		select {
		case <-changed:
		case <-timer.C:
			return bondSession{}, false
		case <-ctx.Done():
			return bondSession{}, false
		}
	}
}

func (r *bondRegistry) remove(key bond.Key) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.entries, key)
}

// A new lane must not emit a bond data frame in front of its handshake
// acknowledgement. Closing the lane unblocks both the handshake and I/O.
type bondLane struct {
	net.Conn
	ready  chan struct{}
	closed chan struct{}
	once   sync.Once
}

func (l *bondLane) Write(p []byte) (int, error) {
	select {
	case <-l.ready:
		return l.Conn.Write(p)
	case <-l.closed:
		return 0, net.ErrClosed
	}
}
func (l *bondLane) Close() error {
	l.once.Do(func() { close(l.closed); _ = l.Conn.Close() })
	return nil
}

// The exporter binds a lane to its TLS handshake even in legacy server-only
// certificate modes. Possession of a session identifier alone cannot join it.
func bondChannelBinding(state tls.ConnectionState) ([sha256.Size]byte, error) {
	var out [sha256.Size]byte
	material, err := state.ExportKeyingMaterial("EXPORTER-NRE-relay-bond/1", nil, len(out))
	copy(out[:], material)
	return out, err
}

func bondJoinProof(first, current [sha256.Size]byte, key bond.Key) []byte {
	h := hmac.New(sha256.New, first[:])
	_, _ = h.Write(key[:])
	_, _ = h.Write(current[:])
	return h.Sum(nil)
}

func (s *Server) handleBondLane(raw net.Conn, listener Listener, state tls.ConnectionState, startBy time.Time, rttHint time.Duration) {
	tracked, ok := s.sessions.startChild(relayListenerEntityID(listener), "bond-lane", raw.Close)
	if !ok {
		return
	}
	defer tracked.Finish()
	if state.NegotiatedProtocol != relayBondALPN || !listener.RelayAcceleration || s.currentTrafficBlockState().Blocked {
		return
	}
	var peer [sha256.Size]byte
	if len(state.PeerCertificates) > 0 {
		peer = sha256.Sum256(state.PeerCertificates[0].Raw)
	}
	if listener.TLSMode == TLSModePKIMTLS && len(state.PeerCertificates) == 0 {
		return
	}
	binding, err := bondChannelBinding(state)
	if err != nil {
		return
	}
	// The first authenticated lane may be waiting for its sibling to finish
	// dialing and authenticating. No target is opened during this wait.
	var op [1]byte
	var key bond.Key
	if err := raw.SetReadDeadline(startBy); err != nil {
		return
	}
	_, err = io.ReadFull(raw, op[:])
	_ = raw.SetReadDeadline(time.Time{})
	if err != nil {
		return
	}
	l := &bondLane{Conn: raw, ready: make(chan struct{}), closed: make(chan struct{})}
	defer l.Close()
	switch op[0] {
	case bondJoin:
		var proof [sha256.Size]byte
		err := withFrameDeadline(raw, func() error {
			if _, err := io.ReadFull(raw, key[:]); err != nil {
				return err
			}
			_, err := io.ReadFull(raw, proof[:])
			return err
		})
		if err != nil {
			return
		}
		entry, exists := s.bondSessions.await(s.ctx, key, startBy)
		if !exists || entry.listenerID != listener.ID || entry.peer != peer || !hmac.Equal(proof[:], bondJoinProof(entry.binding, binding, key)) {
			return
		}
		if err := entry.conn.Join(key, l); err != nil {
			return
		}
		entry.conn.SetRTTHint(rttHint)
		if err := withFrameDeadline(raw, func() error { return writeAll(raw, []byte{bondAccepted}) }); err != nil {
			return
		}
		close(l.ready)
		select {
		case <-l.closed:
		case <-s.ctx.Done():
		}
	case bondPrepare:
		if !reserveBond() {
			rejectBondPrepare(raw, bondBusy)
			return
		}
		defer releaseBond()
		if err := withFrameDeadline(raw, func() error { _, err := io.ReadFull(raw, key[:]); return err }); err != nil || key == (bond.Key{}) {
			return
		}
		c, err := bond.New(key, l)
		if err != nil {
			return
		}
		defer c.Close()
		c.SetRTTHint(rttHint)
		if !s.bondSessions.register(key, bondSession{conn: c, listenerID: listener.ID, peer: peer, binding: binding}) {
			_ = withFrameDeadline(raw, func() error { return writeAll(raw, []byte{bondRefused}) })
			return
		}
		defer s.bondSessions.remove(key)
		if err := withFrameDeadline(raw, func() error { return writeAll(raw, []byte{bondAccepted}) }); err != nil {
			return
		}
		close(l.ready)
		s.serveBondCommit(c, listener)
	}
}

// Exactly one goroutine reads the one commit frame for this logical stream.
// All lanes, including the prepare lane, carry sequenced bond data thereafter.
func (s *Server) serveBondCommit(c *bond.Conn, listener Listener) {
	var req relayOpenFrame
	err := withConnDeadline(c, relayOpenTimeout(1), func() error {
		var err error
		req, err = readRelayOpenFrame(c)
		return err
	})
	if err != nil {
		return
	}
	if req.Kind != "tcp" || s.currentTrafficBlockState().Blocked {
		return
	}
	opts := relayDialOptionsFromMetadata(req.Kind, req.Metadata)
	opts.SingleOpen = true
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	go func() {
		select {
		case <-c.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	up, result, err := s.openUpstreamWithContext(ctx, "tcp", req.Target, req.Chain, opts)
	if err != nil {
		_ = withFrameDeadline(c, func() error {
			if err := writeRelayResponse(c, relayResponse{Error: err.Error(), SelectedAddress: result.SelectedAddress, NotSubmitted: knownUnsubmitted(req, err)}); err != nil {
				return err
			}
			return c.CloseWrite()
		})
		return
	}
	s.trackConn(up)
	defer s.untrackConn(up)
	defer up.Close()
	stop := context.AfterFunc(ctx, func() { AbortTCP(up) })
	defer stop()
	if err := withWriteDeadline(up, getRelayFrameTimeout(), func() error { return writeAll(up, req.InitialData) }); err != nil {
		return
	}
	if err := withFrameDeadline(c, func() error {
		return writeRelayResponse(c, relayResponse{OK: true, SelectedAddress: result.SelectedAddress})
	}); err != nil {
		return
	}
	recorder := traffic.NewRelayListenerRecorder(listener.ID)
	recorder.Add(int64(len(req.InitialData)), 0)
	recorder.Flush()
	left, right := wrapIdleConn(c), wrapIdleConn(up)
	done := make(chan bool, 1)
	copySide := func(dst, src net.Conn, inbound bool) bool {
		_, err := copyRelayTraffic(dst, src, inbound, recorder)
		if err == nil {
			err = withWriteDeadline(dst, getRelayIdleTimeout(), func() error {
				if w, ok := dst.(interface{ CloseWrite() error }); ok {
					return w.CloseWrite()
				}
				return dst.Close()
			})
		}
		if err != nil {
			// An incomplete bonded stream must never be translated into a
			// successful FIN on the opposite leg.
			_ = c.Close()
			AbortTCP(up)
			return false
		}
		return true
	}
	go func() { done <- copySide(right, left, true) }()
	sent := copySide(left, right, false)
	received := <-done
	recorder.Flush()
	if sent && received {
		// QUIC CloseWithError may discard buffered ACK bytes. The passive
		// endpoint has finished both directions; retire its target now and
		// let the initiator receive the last FIN ACK before retiring lanes.
		stop()
		_ = up.Close()
		timer := time.NewTimer(getRelayIdleTimeout())
		defer timer.Stop()
		select {
		case <-ctx.Done():
		case <-timer.C:
		}
	}
}

type ownedBondQUICStream struct{ *quicStreamConn }

func (c *ownedBondQUICStream) Close() error {
	return c.conn.CloseWithError(0, "relay bond lane closed")
}

type bondTransport struct {
	net.Conn
	binding [sha256.Size]byte
	rtt     time.Duration // handshake round-trip estimate, zero if unknown
}

func authenticatedBondTransport(conn net.Conn, state tls.ConnectionState) (*bondTransport, error) {
	b, err := bondChannelBinding(state)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &bondTransport{Conn: conn, binding: b}, nil
}

// bondAcceptGate consumes the listener's one-byte admission reply in front
// of the first bond frame. Requests are pipelined behind it, and a refusal
// proves the listener never read the business open on this lane.
type bondAcceptGate struct {
	net.Conn
	once     sync.Once
	err      error
	rejected chan struct{}
}

func newBondAcceptGate(conn net.Conn) *bondAcceptGate {
	return &bondAcceptGate{Conn: conn, rejected: make(chan struct{})}
}

func (g *bondAcceptGate) Read(p []byte) (int, error) {
	g.once.Do(func() {
		if err := readBondAccepted(g.Conn); err != nil {
			g.err = err
			close(g.rejected)
		}
	})
	if g.err != nil {
		return 0, g.err
	}
	return g.Conn.Read(p)
}

func (g *bondAcceptGate) rejection() error {
	select {
	case <-g.rejected:
		return g.err
	default:
		return nil
	}
}

// Each call creates a fresh physical transport. No stream pool participates.
func dialBondLane(ctx context.Context, mode string, hop Hop, provider TLSMaterialProvider, opts DialOptions) (*bondTransport, error) {
	cfg, err := clientTLSConfig(ctx, provider, hop.Listener, hop.Address, hop.ServerName)
	if err != nil {
		return nil, err
	}
	if mode == ListenerTransportModeQUIC {
		cfg = relayQUICTLSConfig(cfg)
		cfg.NextProtos = []string{relayBondALPN, relayStrictALPN, relayQUICALPN}
		session, err := dialQUICRelayHop(ctx, hop.Address, cfg)
		if err != nil {
			return nil, err
		}
		if session.ConnectionState().TLS.NegotiatedProtocol != relayBondALPN {
			_ = session.CloseWithError(0, "ordinary relay transport")
			return nil, errBondUnsupported
		}
		stream, err := session.OpenStreamSync(ctx)
		if err != nil {
			_ = session.CloseWithError(0, "cannot open lane")
			return nil, err
		}
		lane, err := authenticatedBondTransport(&ownedBondQUICStream{&quicStreamConn{conn: session, stream: stream}}, session.ConnectionState().TLS)
		if lane != nil {
			lane.rtt = session.ConnectionStats().MinRTT
		}
		return lane, err
	}
	started := time.Now()
	raw, err := dialRelayRawTCP(ctx, hop, opts)
	if err != nil {
		return nil, err
	}
	cfg.NextProtos = []string{relayBondALPN, relayStrictALPN}
	tc := tls.Client(raw, cfg)
	if err := handshakeTLS(ctx, tc); err != nil {
		_ = raw.Close()
		return nil, err
	}
	if tc.ConnectionState().NegotiatedProtocol != relayBondALPN {
		_ = tc.Close()
		return nil, errBondUnsupported
	}
	var conn net.Conn = tc
	if listenerUsesEarlyWindowMask(hop.Listener) {
		conn = wrapConnWithEarlyWindowMask(tc, defaultEarlyWindowMaskConfig())
	}
	lane, err := authenticatedBondTransport(conn, tc.ConnectionState())
	if lane != nil && opts.OutboundProxyURL == "" {
		// TCP connect plus a TLS 1.3 handshake take two round trips.
		lane.rtt = time.Since(started) / 2
	}
	return lane, err
}

// bondLaneCount is the number of independent physical lanes per accelerated
// hop. Each lane brings its own congestion window, so a long-haul stream
// in slow start or losing packets recovers its rate sooner. Lanes are dialed
// concurrently; the first authenticated lane carries the session and the
// business open, and later lanes join as their handshakes finish, so a lost
// SYN or slow handshake on one lane never delays the stream.
var bondLaneCount = bond.MaxLanes

type bondLaneResult struct {
	conn *bondTransport
	err  error
}

// dialFirstBondLane starts every lane and returns the first authenticated
// one. No prepare, join, target address, or payload is emitted by any
// handshake. The remaining results arrive on pending.
func dialFirstBondLane(ctx context.Context, mode string, hop Hop, provider TLSMaterialProvider, opts DialOptions) (*bondTransport, <-chan bondLaneResult, int, context.CancelFunc, error) {
	n := min(max(bondLaneCount, 2), bond.MaxLanes)
	results := make(chan bondLaneResult, n)
	// Secondary lanes may outlive the caller's dial context; the bond owner
	// cancels them when the session ends.
	lanesCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	stopWithCaller := context.AfterFunc(ctx, cancel)
	for range n {
		go func() {
			conn, err := dialBondLane(lanesCtx, mode, hop, provider, opts)
			results <- bondLaneResult{conn: conn, err: err}
		}()
	}
	var errs []error
	for i := range n {
		r := <-results
		if r.err == nil {
			stopWithCaller()
			return r.conn, results, n - i - 1, cancel, nil
		}
		errs = append(errs, r.err)
		// Certificate/identity failures are terminal and must not wait
		// for, or fall back from, sibling handshakes.
		if !errors.Is(r.err, errBondUnsupported) && !bondTransportUnavailable(r.err) {
			break
		}
	}
	cancel()
	go drainBondLanes(results, n-len(errs))
	if ctx.Err() != nil {
		return nil, nil, 0, nil, ctx.Err()
	}
	for _, err := range errs {
		if !errors.Is(err, errBondUnsupported) && !bondTransportUnavailable(err) {
			return nil, nil, 0, nil, err
		}
	}
	return nil, nil, 0, nil, errs[0]
}

func drainBondLanes(results <-chan bondLaneResult, n int) {
	for range n {
		if r := <-results; r.conn != nil {
			_ = r.conn.Close()
		}
	}
}

// joinBondLanes attaches secondary lanes as their handshakes complete.
// A failed or late lane only reduces the number of lanes.
func joinBondLanes(c *bond.Conn, key bond.Key, first *bondTransport, results <-chan bondLaneResult, n int, cancel context.CancelFunc) {
	go func() {
		<-c.Done()
		cancel()
	}()
	for range n {
		r := <-results
		if r.conn == nil {
			continue
		}
		lane := r.conn
		request := append([]byte{bondJoin}, key[:]...)
		request = append(request, bondJoinProof(first.binding, lane.binding, key)...)
		if err := withWriteDeadline(lane, getRelayFrameTimeout(), func() error { return writeAll(lane, request) }); err != nil {
			_ = lane.Close()
			continue
		}
		if err := c.Join(key, newBondAcceptGate(lane)); err != nil {
			_ = lane.Close()
			continue
		}
		c.SetRTTHint(lane.rtt)
	}
	cancel()
}

func dialBond(ctx context.Context, mode, target string, chain []Hop, provider TLSMaterialProvider, opts DialOptions) (net.Conn, DialResult, error) {
	if !reserveBond() {
		return nil, DialResult{TransportMode: mode}, errBondCapacity
	}
	// Ownership moves to the security scope after admission.
	transferred := false
	defer func() {
		if !transferred {
			releaseBond()
		}
	}()
	hop := chain[0]
	first, pending, remaining, cancelLanes, err := dialFirstBondLane(ctx, mode, hop, provider, opts)
	if mode == ListenerTransportModeQUIC && err != nil && hop.Listener.AllowTransportFallback && ctx.Err() == nil && bondTransportUnavailable(err) {
		observeRelayQUICFailureIfTransportError(hop, ctx, err)
		mode = ListenerTransportModeTLSTCP
		first, pending, remaining, cancelLanes, err = dialFirstBondLane(ctx, mode, hop, provider, opts)
	}
	result := DialResult{TransportMode: mode}
	if err != nil {
		return nil, result, err
	}
	joining := false
	defer func() {
		if !joining {
			cancelLanes()
			go drainBondLanes(pending, remaining)
		}
	}()
	var key bond.Key
	if _, err := rand.Read(key[:]); err != nil {
		_ = first.Close()
		return nil, result, err
	}
	// The prepare is written without waiting for its reply. The listener
	// reads the business open only after admitting the prepare lane, so a
	// refusal read by the gate proves it was never submitted.
	prepare := append([]byte{bondPrepare}, key[:]...)
	if err := withWriteDeadline(first, getRelayFrameTimeout(), func() error { return writeAll(first, prepare) }); err != nil {
		_ = first.Close()
		return nil, result, err
	}
	firstGate := newBondAcceptGate(first)
	c, err := bond.New(key, firstGate)
	if err != nil {
		_ = first.Close()
		return nil, result, err
	}
	if err := opts.poolScope.bonds.add(c); err != nil {
		_ = c.Close()
		return nil, result, err
	}
	transferred = true
	c.SetRTTHint(first.rtt)
	joining = true
	go joinBondLanes(c, key, first, pending, remaining, cancelLanes)
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	// A refused prepare means the session never existed; stop waiting for
	// the open response instead of letting the join lanes time out.
	go func() {
		select {
		case <-firstGate.rejected:
			_ = c.Close()
		case <-c.Done():
		}
	}()
	request := relayOpenFrame{Kind: "tcp", Target: target, Chain: chain[1:], Metadata: relayMetadataForDialOptions("tcp", opts), InitialData: opts.InitialPayload}
	response, err := exchangeRelayOpenFrame(c, request)
	if err != nil {
		_ = c.Close()
		if rejected := firstGate.rejection(); rejected != nil {
			return nil, result, rejected
		}
		if response.NotSubmitted {
			return nil, result, err
		}
		return nil, result, errors.Join(ErrOpenCommitted, err)
	}
	if !stop() || ctx.Err() != nil {
		_ = c.Close()
		return nil, result, errors.Join(ErrOpenCommitted, ctx.Err())
	}
	result.SelectedAddress = response.SelectedAddress
	return c, result, nil
}

// Deliver a prepare rejection before retiring the transport. Closing a QUIC
// connection or a TCP socket with unread pipelined open bytes immediately
// resets the link and hides the rejection code from the initiator.
func rejectBondPrepare(raw net.Conn, code byte) {
	if raw == nil {
		return
	}
	_ = withFrameDeadline(raw, func() error {
		if err := writeAll(raw, []byte{code}); err != nil {
			return err
		}
		if cw, ok := raw.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
		_, _ = io.Copy(io.Discard, io.LimitReader(raw, maxRequestSize+1024))
		return nil
	})
}

func readBondAccepted(conn net.Conn) error {
	var b [1]byte
	if _, err := io.ReadFull(conn, b[:]); err != nil {
		return err
	}
	if b[0] == bondBusy {
		return errBondCapacity
	}
	if b[0] != bondAccepted {
		return errors.New("relay bond lane refused")
	}
	return nil
}

func bondTransportUnavailable(err error) bool {
	var timeout net.Error
	return errors.As(err, &timeout) && timeout.Timeout() || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH)
}
