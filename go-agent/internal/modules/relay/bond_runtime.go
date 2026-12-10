package relay

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"syscall"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/bond"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
)

const (
	relayBondALPN        = "nre-relay-bond/1"
	relayStrictALPN      = "nre-relay-single-open/1"
	bondPrepare     byte = 1
	bondJoin        byte = 2
	bondAccepted    byte = 1
	bondBusy        byte = 2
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
	return true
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

func (s *Server) handleBondLane(raw net.Conn, listener Listener, state tls.ConnectionState, startBy time.Time) {
	tracked, ok := s.sessions.startChild(relayListenerEntityID(listener), "bond-lane", raw.Close)
	if !ok {
		return
	}
	defer tracked.Finish()
	if !listener.RelayAcceleration || s.currentTrafficBlockState().Blocked {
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
		s.bondSessions.mu.Lock()
		entry, exists := s.bondSessions.entries[key]
		s.bondSessions.mu.Unlock()
		if !exists || entry.listenerID != listener.ID || entry.peer != peer || !hmac.Equal(proof[:], bondJoinProof(entry.binding, binding, key)) {
			return
		}
		if err := entry.conn.Join(key, l); err != nil {
			return
		}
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
			_ = withFrameDeadline(raw, func() error { return writeAll(raw, []byte{bondBusy}) })
			return
		}
		defer releaseBond()
		if _, err := rand.Read(key[:]); err != nil {
			return
		}
		c, err := bond.New(key, l)
		if err != nil {
			return
		}
		defer c.Close()
		if !s.bondSessions.register(key, bondSession{conn: c, listenerID: listener.ID, peer: peer, binding: binding}) {
			return
		}
		defer s.bondSessions.remove(key)
		reply := append([]byte{bondAccepted}, key[:]...)
		if err := withFrameDeadline(raw, func() error { return writeAll(raw, reply) }); err != nil {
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
}

func authenticatedBondTransport(conn net.Conn, state tls.ConnectionState) (*bondTransport, error) {
	b, err := bondChannelBinding(state)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &bondTransport{Conn: conn, binding: b}, nil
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
		return authenticatedBondTransport(&ownedBondQUICStream{&quicStreamConn{conn: session, stream: stream}}, session.ConnectionState().TLS)
	}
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
	if listenerUsesEarlyWindowMask(hop.Listener) {
		return authenticatedBondTransport(wrapConnWithEarlyWindowMask(tc, defaultEarlyWindowMaskConfig()), tc.ConnectionState())
	}
	return authenticatedBondTransport(tc, tc.ConnectionState())
}

// Open exactly two independent, authenticated physical lanes. No prepare,
// join, target address, or payload is emitted by either handshake.
func dialBondPair(ctx context.Context, mode string, hop Hop, provider TLSMaterialProvider, opts DialOptions) (*bondTransport, *bondTransport, error) {
	type result struct {
		conn *bondTransport
		err  error
	}
	second := make(chan result, 1)
	speculative, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		conn, err := dialBondLane(speculative, mode, hop, provider, opts)
		second <- result{conn: conn, err: err}
	}()
	first, firstErr := dialBondLane(ctx, mode, hop, provider, opts)
	if firstErr != nil && !errors.Is(firstErr, errBondUnsupported) && !bondTransportUnavailable(firstErr) {
		cancel()
	}
	other := <-second
	if firstErr == nil && other.err == nil {
		return first, other.conn, nil
	}
	if first != nil {
		_ = first.Close()
	}
	if other.conn != nil {
		_ = other.conn.Close()
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	// Certificate/identity failures are terminal. A fallback is allowed
	// only from consistent, side-effect-free preparatory outcomes.
	for _, err := range []error{firstErr, other.err} {
		if err != nil && !errors.Is(err, errBondUnsupported) && !bondTransportUnavailable(err) {
			return nil, nil, err
		}
	}
	// Preserve the existing primary's pure negotiation/transport fallback.
	// A secondary failure after a successful primary cannot initiate retry
	// through another transport or turn into an ordinary business request.
	if firstErr != nil {
		return nil, nil, firstErr
	}
	return nil, nil, fmt.Errorf("second physical lane preparation failed: %v", other.err)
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
	first, second, err := dialBondPair(ctx, mode, hop, provider, opts)
	if mode == ListenerTransportModeQUIC && err != nil && hop.Listener.AllowTransportFallback && ctx.Err() == nil && bondTransportUnavailable(err) {
		observeRelayQUICFailureIfTransportError(hop, ctx, err)
		mode = ListenerTransportModeTLSTCP
		first, second, err = dialBondPair(ctx, mode, hop, provider, opts)
	}
	result := DialResult{TransportMode: mode}
	if err != nil {
		return nil, result, err
	}
	secondJoined := false
	defer func() {
		if !secondJoined {
			_ = second.Close()
		}
	}()
	stopFirst := context.AfterFunc(ctx, func() { _ = first.Close() })
	defer stopFirst()
	var key bond.Key
	err = withFrameDeadline(first, func() error {
		if err := writeAll(first, []byte{bondPrepare}); err != nil {
			return err
		}
		if err := readBondAccepted(first); err != nil {
			return err
		}
		_, err := io.ReadFull(first, key[:])
		return err
	})
	if err != nil {
		_ = first.Close()
		return nil, result, err
	}
	c, err := bond.New(key, first)
	if err != nil {
		_ = first.Close()
		return nil, result, err
	}
	if err := opts.poolScope.bonds.add(c); err != nil {
		_ = c.Close()
		return nil, result, err
	}
	transferred = true
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()
	stopJoin := context.AfterFunc(ctx, func() { _ = second.Close() })
	err = withFrameDeadline(second, func() error {
		request := append([]byte{bondJoin}, key[:]...)
		request = append(request, bondJoinProof(first.binding, second.binding, key)...)
		if err := writeAll(second, request); err != nil {
			return err
		}
		return readBondAccepted(second)
	})
	stopJoin()
	if err == nil {
		err = c.Join(key, second)
	}
	secondJoined = err == nil
	if err != nil {
		_ = c.Close()
		// The first peer supported the extension. A join sent elsewhere
		// cannot turn into an unbound business open via legacy fallback.
		return nil, result, fmt.Errorf("join relay bond: %v", err)
	}
	request := relayOpenFrame{Kind: "tcp", Target: target, Chain: chain[1:], Metadata: relayMetadataForDialOptions("tcp", opts), InitialData: opts.InitialPayload}
	response, err := exchangeRelayOpenFrame(c, request)
	if err != nil {
		_ = c.Close()
		if response.NotSubmitted {
			return nil, result, err
		}
		return nil, result, errors.Join(ErrOpenCommitted, err)
	}
	if !stop() || !stopFirst() || ctx.Err() != nil {
		_ = c.Close()
		return nil, result, errors.Join(ErrOpenCommitted, ctx.Err())
	}
	result.SelectedAddress = response.SelectedAddress
	go joinExtraBondLanes(c, mode, hop, provider, opts, key, first.binding)
	return c, result, nil
}

// Expand a live bond to MaxLanes asynchronously so initial open latency is
// unchanged while sustained bulk streams utilize four independent transports.
func joinExtraBondLanes(c *bond.Conn, mode string, hop Hop, provider TLSMaterialProvider, opts DialOptions, key bond.Key, firstBinding [sha256.Size]byte) {
	extraCtx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-c.Done():
			cancel()
		case <-extraCtx.Done():
		}
	}()
	var wg sync.WaitGroup
	for i := 2; i < bond.MaxLanes; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			dialCtx, dialCancel := context.WithTimeout(extraCtx, relayOpenTimeout(1))
			defer dialCancel()
			extra, err := dialBondLane(dialCtx, mode, hop, provider, opts)
			if err != nil {
				return
			}
			stopExtra := context.AfterFunc(extraCtx, func() { _ = extra.Close() })
			err = withFrameDeadline(extra, func() error {
				request := append([]byte{bondJoin}, key[:]...)
				request = append(request, bondJoinProof(firstBinding, extra.binding, key)...)
				if err := writeAll(extra, request); err != nil {
					return err
				}
				return readBondAccepted(extra)
			})
			stopExtra()
			if err != nil || extraCtx.Err() != nil {
				_ = extra.Close()
				return
			}
			if err := c.Join(key, extra); err != nil {
				_ = extra.Close()
			}
		}()
	}
	wg.Wait()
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
