package channel

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

// Manager owns the reverse channel sessions of one agent. Sessions are applied
// idempotently by the control plane and survive until teardown or Close.
type Manager struct {
	cfg Config

	mu              sync.Mutex
	sessions        map[string]*session
	closed          bool
	proofGeneration atomic.Pointer[string]
	strictMu        sync.Mutex
}

type session struct {
	spec    SessionSpec
	cancel  context.CancelFunc
	runtime sessionRuntime
}

type sessionRuntime interface {
	status() SessionStatus
	currentMux() *mux
	probeBackend(context.Context) SessionStatus
}

// NewManager creates a channel manager. Credentials are required: channel
// peers always authenticate with agent-identity tunnel PKI credentials.
func NewManager(cfg Config) (*Manager, error) {
	cfg = cfg.withDefaults()
	if strings.TrimSpace(cfg.AgentID) == "" {
		return nil, errors.New("channel manager agent id is required")
	}
	if cfg.Credentials == nil {
		return nil, errors.New("channel manager tunnel credential provider is required")
	}
	m := &Manager{cfg: cfg, sessions: make(map[string]*session)}
	m.cfg.probeGeneration = func() string {
		if generation := m.proofGeneration.Load(); generation != nil {
			return *generation
		}
		return ""
	}
	return m, nil
}

// Ensure applies a session spec idempotently: an identical live session is
// kept and its current status returned. For the exit role Ensure performs one
// bounded connect attempt before returning so the caller observes the initial
// connectivity state; reconnect continues in the background.
func (m *Manager) Ensure(ctx context.Context, spec SessionSpec) (SessionStatus, error) {
	if m == nil {
		return SessionStatus{}, errors.New("channel manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := spec.validate(m.cfg.AgentID); err != nil {
		return SessionStatus{}, err
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return SessionStatus{}, errors.New("channel manager is closed")
	}
	if existing, ok := m.sessions[spec.SessionID]; ok {
		if existing.spec.comparableEqual(spec) {
			runtime := existing.runtime
			m.mu.Unlock()
			return runtime.status(), nil
		}
		existing.cancel()
		delete(m.sessions, spec.SessionID)
	}
	m.mu.Unlock()

	sessionCtx, cancel := context.WithCancel(context.Background())
	var runtime sessionRuntime
	var waitFirst <-chan SessionStatus
	var err error
	switch spec.Role {
	case RoleEntry:
		runtime, err = startEntryRuntime(sessionCtx, m.cfg, spec)
	case RoleExit:
		var exit *exitRuntime
		exit, err = startExitRuntime(sessionCtx, m.cfg, spec)
		if err == nil {
			runtime = exit
			waitFirst = exit.first
		}
	}
	if err != nil {
		cancel()
		return SessionStatus{}, err
	}
	current := &session{spec: spec.comparable(), cancel: cancel, runtime: runtime}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		cancel()
		return SessionStatus{}, errors.New("channel manager is closed")
	}
	if existing, ok := m.sessions[spec.SessionID]; ok {
		// A concurrent Ensure for the same session raced past the existence
		// check: exactly one runtime may own the slot, so discard this one
		// instead of overwriting (and leaking) the winner.
		if existing.spec.comparableEqual(spec) {
			m.mu.Unlock()
			cancel()
			return existing.runtime.status(), nil
		}
		existing.cancel()
	}
	m.sessions[spec.SessionID] = current
	m.mu.Unlock()

	if waitFirst != nil {
		waitCtx, waitCancel := context.WithTimeout(ctx, m.cfg.ConnectTimeout+5*time.Second)
		defer waitCancel()
		select {
		case status := <-waitFirst:
			return status, nil
		case <-waitCtx.Done():
			return runtime.status(), nil
		}
	}
	return runtime.status(), nil
}

// Teardown releases one session. It is idempotent.
func (m *Manager) Teardown(_ context.Context, sessionID string) error {
	if m == nil {
		return errors.New("channel manager is unavailable")
	}
	if err := validateSessionID(sessionID); err != nil {
		return err
	}
	m.mu.Lock()
	existing, ok := m.sessions[sessionID]
	if ok {
		delete(m.sessions, sessionID)
	}
	m.mu.Unlock()
	if ok {
		existing.cancel()
	}
	return nil
}

// Status reports the live state of one session. A canceled or expired caller
// context fails the lookup instead of returning a guessed online snapshot.
func (m *Manager) Status(ctx context.Context, sessionID string) (SessionStatus, error) {
	if m == nil {
		return SessionStatus{}, errors.New("channel manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SessionStatus{}, err
	}
	if err := validateSessionID(sessionID); err != nil {
		return SessionStatus{}, err
	}
	m.mu.Lock()
	existing, ok := m.sessions[sessionID]
	m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return SessionStatus{}, err
	}
	if !ok {
		return SessionStatus{SessionID: sessionID, State: StateOffline, LastError: "session is not tracked"}, nil
	}
	return existing.runtime.status(), nil
}

// Probe actively checks reachability of the session's configured exit backend(s)
// and returns the updated status including BackendHealth.
func (m *Manager) Probe(ctx context.Context, sessionID string) (SessionStatus, error) {
	if m == nil {
		return SessionStatus{}, errors.New("channel manager is unavailable")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SessionStatus{}, err
	}
	if err := validateSessionID(sessionID); err != nil {
		return SessionStatus{}, err
	}
	m.mu.Lock()
	existing, ok := m.sessions[sessionID]
	m.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return SessionStatus{}, err
	}
	if !ok {
		now := time.Now().UTC().Format(time.RFC3339)
		return SessionStatus{
			SessionID: sessionID,
			State:     StateOffline,
			LastError: "session is not tracked",
			BackendHealth: &BackendHealth{
				Reachable: false,
				Error:     "session is not tracked",
				CheckedAt: now,
			},
		}, nil
	}
	return existing.runtime.probeBackend(ctx), nil
}

// Close tears down every session.
func (m *Manager) Close() error {
	if m == nil {
		return nil
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	sessions := make([]*session, 0, len(m.sessions))
	for id, current := range m.sessions {
		sessions = append(sessions, current)
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	for _, current := range sessions {
		current.cancel()
	}
	return nil
}

func (spec SessionSpec) comparableEqual(other SessionSpec) bool {
	return spec.comparable().equal(other.comparable())
}

func (spec SessionSpec) equal(other SessionSpec) bool {
	if spec.SessionID != other.SessionID || spec.Role != other.Role || spec.Protocol != other.Protocol ||
		spec.EntryAgentID != other.EntryAgentID || spec.ExitAgentID != other.ExitAgentID ||
		spec.ListenHost != other.ListenHost || spec.BridgeHost != other.BridgeHost ||
		spec.DialAddress != other.DialAddress || spec.BackendAddress != other.BackendAddress ||
		spec.LoadBalancingStrategy != other.LoadBalancingStrategy ||
		!slices.Equal(spec.Backends, other.Backends) ||
		len(spec.RelayChain) != len(other.RelayChain) {
		return false
	}
	for index := range spec.RelayChain {
		if spec.RelayChain[index].Address != other.RelayChain[index].Address ||
			spec.RelayChain[index].ServerName != other.RelayChain[index].ServerName ||
			spec.RelayChain[index].Listener.ID != other.RelayChain[index].Listener.ID {
			return false
		}
	}
	return true
}

// ---------------------------------------------------------------------------
// entry role
// ---------------------------------------------------------------------------

type entryRuntime struct {
	spec   SessionSpec
	cfg    Config
	cancel context.CancelFunc
	wg     sync.WaitGroup

	ingress net.Listener
	bridge  net.Listener
	udp     *net.UDPConn

	mu               sync.Mutex
	active           *mux
	probe            channelProbe
	lastError        string
	closedBytesIn    int64
	closedBytesOut   int64
	lastActiveUnixNS int64
}

func startEntryRuntime(ctx context.Context, cfg Config, spec SessionSpec) (*entryRuntime, error) {
	_, err := relay.AgentTunnelServerTLSConfig(ctx, cfg.Credentials, spec.ExitAgentID)
	if err != nil {
		return nil, fmt.Errorf("channel entry tunnel tls: %w", err)
	}
	runtimeCtx, cancel := context.WithCancel(ctx)
	runtime := &entryRuntime{spec: spec, cfg: cfg, cancel: cancel}

	ingress, err := net.Listen("tcp", joinHostPort(normalizeListenHost(spec.ListenHost), spec.ListenPort))
	if err != nil {
		cancel()
		return nil, fmt.Errorf("channel entry ingress listen: %w", err)
	}
	runtime.ingress = ingress

	if spec.Protocol == ProtocolUDP {
		address, err := net.ResolveUDPAddr("udp", joinHostPort(normalizeBridgeHost(spec.BridgeHost), spec.BridgePort))
		if err != nil {
			cancel()
			_ = ingress.Close()
			return nil, fmt.Errorf("channel entry bridge address: %w", err)
		}
		socket, err := net.ListenUDP("udp", address)
		if err != nil {
			cancel()
			_ = ingress.Close()
			return nil, fmt.Errorf("channel entry bridge listen: %w", err)
		}
		runtime.udp = socket
	} else {
		bridge, err := net.Listen("tcp", joinHostPort(normalizeBridgeHost(spec.BridgeHost), spec.BridgePort))
		if err != nil {
			cancel()
			_ = ingress.Close()
			return nil, fmt.Errorf("channel entry bridge listen: %w", err)
		}
		runtime.bridge = bridge
	}

	runtime.wg.Add(1)
	go func() {
		defer runtime.wg.Done()
		runtime.acceptIngress(runtimeCtx)
	}()
	if runtime.bridge != nil {
		runtime.wg.Add(1)
		go func() {
			defer runtime.wg.Done()
			runtime.acceptBridge(runtimeCtx)
		}()
	}
	if runtime.udp != nil {
		runtime.wg.Add(1)
		go func() {
			defer runtime.wg.Done()
			runtime.serveBridgeUDP(runtimeCtx)
		}()
	}
	go func() {
		<-runtimeCtx.Done()
		runtime.close()
	}()
	return runtime, nil
}

func (r *entryRuntime) close() {
	r.cancel()
	if r.ingress != nil {
		_ = r.ingress.Close()
	}
	if r.bridge != nil {
		_ = r.bridge.Close()
	}
	if r.udp != nil {
		_ = r.udp.Close()
	}
	r.mu.Lock()
	active := r.active
	r.mu.Unlock()
	if active != nil {
		_ = active.Close()
	}
}

func (r *entryRuntime) status() SessionStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	status := SessionStatus{
		SessionID:      r.spec.SessionID,
		Role:           RoleEntry,
		State:          StateOffline,
		IngressAddress: r.ingress.Addr().String(),
		LastError:      r.lastError,
	}
	if r.bridge != nil {
		status.BridgeAddress = r.bridge.Addr().String()
	}
	if r.udp != nil {
		status.BridgeAddress = r.udp.LocalAddr().String()
	}
	bytesIn := r.closedBytesIn
	bytesOut := r.closedBytesOut
	lastActiveNS := r.lastActiveUnixNS
	var activeConns int64
	var rttMS int64
	if r.active != nil {
		status.State = StateOnline
		status.LastError = ""
		var curIn, curOut, curLast int64
		// On the entry side, data written to the mux is client->backend (bytesIn)
		// and data read from the mux is backend->client (bytesOut).
		activeConns, curOut, curIn, rttMS, curLast = r.active.telemetry()
		bytesIn += curIn
		bytesOut += curOut
		if curLast > lastActiveNS {
			lastActiveNS = curLast
		}
	}
	telemetry := &SessionTelemetry{
		ActiveConnections: activeConns,
		BytesIn:           bytesIn,
		BytesOut:          bytesOut,
		RTTMS:             rttMS,
	}
	if lastActiveNS > 0 {
		telemetry.LastActiveAt = time.Unix(0, lastActiveNS).UTC().Format(time.RFC3339)
	}
	status.Telemetry = telemetry
	return status
}

func (r *entryRuntime) probeBackend(_ context.Context) SessionStatus {
	return r.status()
}

func (r *entryRuntime) acceptIngress(ctx context.Context) {
	for {
		conn, err := r.ingress.Accept()
		if err != nil {
			if ctx.Err() == nil {
				r.setError("ingress accept: " + err.Error())
			}
			return
		}
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			r.serveIngressConn(ctx, conn)
		}()
	}
}

func (r *entryRuntime) serveIngressConn(ctx context.Context, conn net.Conn) {
	handshakeCtx, cancel := context.WithTimeout(ctx, r.cfg.ConnectTimeout)
	tlsConfig, err := relay.AgentTunnelServerTLSConfig(handshakeCtx, r.cfg.Credentials, r.spec.ExitAgentID)
	if err != nil {
		cancel()
		_ = conn.Close()
		r.setError("channel entry tunnel TLS: " + err.Error())
		return
	}
	serverCertificate := tlsConfig.GetCertificate
	var probeObservation *relay.StrictHandshake
	var probeGeneration string
	tlsConfig.GetConfigForClient = func(hello *tls.ClientHelloInfo) (*tls.Config, error) {
		if !slices.Contains(hello.SupportedProtos, channelReadinessALPN) {
			return nil, nil
		}
		if r.cfg.probeGeneration != nil {
			probeGeneration = r.cfg.probeGeneration()
		}
		if probeGeneration == "" {
			return nil, errors.New("Channel entry is not collecting readiness")
		}
		probeConfig := tlsConfig.Clone()
		probeConfig.GetConfigForClient = nil
		probeConfig.GetCertificate = serverCertificate
		probeConfig.NextProtos = []string{channelReadinessALPN}
		pkicrypto.ApplyStrictTLS(probeConfig)
		var err error
		probeObservation, err = relay.ObserveStrictHandshake(hello.Context(), r.cfg.Credentials, probeConfig, true)
		return probeConfig, err
	}
	tlsConn := tls.Server(conn, tlsConfig)
	err = tlsConn.HandshakeContext(handshakeCtx)
	if err != nil {
		cancel()
		_ = tlsConn.Close()
		r.setError("channel entry handshake: " + err.Error())
		return
	}
	state := tlsConn.ConnectionState()
	if state.NegotiatedProtocol == channelReadinessALPN {
		defer cancel()
		defer conn.Close()
		deadline, _ := handshakeCtx.Deadline()
		_ = conn.SetDeadline(deadline)
		r.acceptStrictProbe(handshakeCtx, tlsConn, probeObservation, probeGeneration)
		return
	}
	cancel()
	_ = tlsConn.SetDeadline(time.Time{})
	muxConn := newMuxOpener(tlsConn, r.cfg.KeepaliveInterval, r.cfg.KeepaliveTimeout)
	muxConn.identity, muxConn.strict = currentChannelIdentity(state), isStrictChannelMux(tlsConfig, state)
	r.mu.Lock()
	if previous := r.active; previous != nil {
		_, prevOut, prevIn, _, prevLast := previous.telemetry()
		r.closedBytesIn += prevIn
		r.closedBytesOut += prevOut
		if prevLast > r.lastActiveUnixNS {
			r.lastActiveUnixNS = prevLast
		}
		r.active = muxConn
		r.probe = channelProbe{}
		r.lastError = ""
		r.mu.Unlock()
		_ = previous.Close()
	} else {
		r.active = muxConn
		r.probe = channelProbe{}
		r.lastError = ""
		r.mu.Unlock()
	}
	securityErr := watchTunnelSecurity(ctx, muxConn, tlsConfig, state)
	r.mu.Lock()
	if r.active == muxConn {
		_, curOut, curIn, _, curLast := muxConn.telemetry()
		r.closedBytesIn += curIn
		r.closedBytesOut += curOut
		if curLast > r.lastActiveUnixNS {
			r.lastActiveUnixNS = curLast
		}
		r.active = nil
		r.probe = channelProbe{}
		if securityErr != nil {
			r.lastError = "channel security changed: " + securityErr.Error()
		} else if err := muxConn.Err(); err != nil && !errors.Is(err, errMuxClosed) && ctx.Err() == nil {
			r.lastError = "channel closed: " + err.Error()
		}
	}
	r.mu.Unlock()
	_ = muxConn.Close()
}

func watchTunnelSecurity(ctx context.Context, session *mux, config *tls.Config, state tls.ConnectionState) error {
	// TLS has no reauthentication for a live mux. Recheck the authenticated
	// peer against current revocations, trust deadlines and transport policy.
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-session.Done():
			return nil
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := config.VerifyConnection(state); err != nil {
				return err
			}
		}
	}
}

func (r *entryRuntime) setError(message string) {
	r.mu.Lock()
	r.lastError = message
	r.mu.Unlock()
}

func (r *entryRuntime) currentMux() *mux {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active
}

func (r *entryRuntime) acceptBridge(ctx context.Context) {
	for {
		conn, err := r.bridge.Accept()
		if err != nil {
			if ctx.Err() == nil {
				r.setError("bridge accept: " + err.Error())
			}
			return
		}
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			r.serveBridgeConn(ctx, conn)
		}()
	}
}

func (r *entryRuntime) serveBridgeConn(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	muxConn := r.currentMux()
	if muxConn == nil {
		return
	}
	stream, err := muxConn.OpenStream(ctx, false)
	if err != nil {
		return
	}
	defer stream.Close()
	pipeStream(stream, conn)
}

// pipeStream copies between a mux stream and a raw connection. A clean EOF on
// one side is propagated as a half-close so queued and in-flight tail bytes
// are still delivered to the peer; both endpoints are fully closed only after
// both directions ended. An abnormal end resets both endpoints to unblock the
// other direction.
func pipeStream(stream *muxStream, conn net.Conn) {
	rawReadDone := make(chan struct{})
	go func() {
		defer close(rawReadDone)
		if copyConnToStream(stream, conn) {
			// The raw peer finished sending: forward its FIN so the stream
			// peer can still drain everything already in flight.
			_ = stream.CloseWrite()
		} else {
			abortStreamPair(stream, conn)
		}
	}()
	rawWriteDone := make(chan struct{})
	go func() {
		defer close(rawWriteDone)
		if copyStreamToConn(stream, conn) {
			closeConnWrite(conn)
		} else {
			abortStreamPair(stream, conn)
		}
	}()
	select {
	case <-rawWriteDone:
	case <-stream.done:
		// The peer can send its final DATA, FIN and RST before the raw
		// socket accepts the tail. Give that tail a bounded drain.
		select {
		case <-stream.readEOF:
			if err := conn.SetWriteDeadline(time.Now().Add(muxWriteTimeout)); err != nil {
				_ = conn.Close()
			}
		default:
			_ = conn.Close()
		}
		<-rawWriteDone
	}
	select {
	case <-rawReadDone:
	case <-stream.done:
		// A FIN allows a tail response. A subsequent reset ends that wait,
		// even when the raw peer is idle and blocked in Read.
		_ = conn.Close()
		<-rawReadDone
	}
	_ = conn.Close()
	_ = stream.Close()
}

// abortStreamPair unblocks both directions after an abnormal end.
func abortStreamPair(stream *muxStream, conn net.Conn) {
	_ = conn.Close()
	_ = stream.Close()
}

// copyConnToStream pumps the raw connection into the mux stream and reports
// whether it ended with a clean EOF (io.EOF).
func copyConnToStream(stream *muxStream, conn net.Conn) bool {
	buf := make([]byte, 32*1024)
	for {
		n, err := conn.Read(buf)
		if n > 0 {
			if _, writeErr := stream.Write(buf[:n]); writeErr != nil {
				return false
			}
		}
		if err != nil {
			return errors.Is(err, io.EOF)
		}
	}
}

// copyStreamToConn pumps the mux stream into the raw connection and reports
// whether it ended with a clean EOF (io.EOF).
func copyStreamToConn(stream *muxStream, conn net.Conn) bool {
	for {
		data, err := stream.nextFrame()
		if len(data) > 0 {
			written, writeErr := conn.Write(data)
			if writeErr != nil || written != len(data) {
				return false
			}
		}
		if err != nil {
			return errors.Is(err, io.EOF)
		}
	}
}

// closeConnWrite half-closes a raw connection when it supports it.
func closeConnWrite(conn net.Conn) {
	type closeWriter interface{ CloseWrite() error }
	if writer, ok := conn.(closeWriter); ok {
		_ = writer.CloseWrite()
	}
}

// ---------------------------------------------------------------------------
// entry role UDP bridge
// ---------------------------------------------------------------------------

type udpAssociation struct {
	stream   *muxStream
	peer     *net.UDPAddr
	lastSeen time.Time
}

func (r *entryRuntime) serveBridgeUDP(ctx context.Context) {
	associations := make(map[string]*udpAssociation)
	sweepInterval := r.cfg.UDPIdleTimeout / 2
	_ = r.udp.SetReadDeadline(time.Now().Add(sweepInterval))
	buf := make([]byte, muxMaxPayload)
	for {
		n, peer, err := r.udp.ReadFromUDP(buf)
		now := time.Now()
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() && ctx.Err() == nil {
				for key, association := range associations {
					if now.Sub(association.lastSeen) > r.cfg.UDPIdleTimeout {
						_ = association.stream.Close()
						delete(associations, key)
					}
				}
				_ = r.udp.SetReadDeadline(time.Now().Add(sweepInterval))
				continue
			}
			return
		}
		key := peer.String()
		association := associations[key]
		if association != nil {
			select {
			case <-association.stream.done:
				delete(associations, key)
				association = nil
			default:
			}
		}
		if association == nil {
			muxConn := r.currentMux()
			if muxConn == nil {
				continue
			}
			stream, openErr := muxConn.OpenStream(ctx, true)
			if openErr != nil {
				continue
			}
			association = &udpAssociation{stream: stream, peer: peer}
			associations[key] = association
			r.wg.Add(1)
			go func() {
				defer r.wg.Done()
				r.pumpUDPAssociation(association)
			}()
		}
		association.lastSeen = now
		if _, err := association.stream.Write(buf[:n]); err != nil {
			_ = association.stream.Close()
			delete(associations, key)
		}
	}
}

func (r *entryRuntime) pumpUDPAssociation(association *udpAssociation) {
	for {
		payload, err := association.stream.nextFrame()
		if len(payload) > 0 {
			if _, writeErr := r.udp.WriteToUDP(payload, association.peer); writeErr != nil {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

// ---------------------------------------------------------------------------
// exit role
// ---------------------------------------------------------------------------

type exitRuntime struct {
	spec       SessionSpec
	cfg        Config
	backends   []string
	lbStrategy string

	cancel context.CancelFunc
	wg     sync.WaitGroup

	first            chan SessionStatus
	mu               sync.Mutex
	online           bool
	last             string
	active           *mux
	probe            channelProbe
	closedBytesIn    int64
	closedBytesOut   int64
	lastActiveUnixNS int64
	lastRTTMS        int64

	rrCursor        atomic.Uint64
	backendMu       sync.Mutex
	backendCooldown map[string]time.Time
	lastHealth      *BackendHealth
	probeDialTCP    func(ctx context.Context, addr string) (net.Conn, error)
}

func startExitRuntime(ctx context.Context, cfg Config, spec SessionSpec) (*exitRuntime, error) {
	runtimeCtx, cancel := context.WithCancel(ctx)
	runtime := &exitRuntime{
		spec:            spec,
		cfg:             cfg,
		backends:        spec.effectiveBackends(),
		lbStrategy:      spec.normalizedLBStrategy(),
		cancel:          cancel,
		first:           make(chan SessionStatus, 1),
		backendCooldown: make(map[string]time.Time),
	}
	runtime.wg.Add(1)
	go func() {
		defer runtime.wg.Done()
		runtime.run(runtimeCtx)
	}()
	return runtime, nil
}

func (r *exitRuntime) status() SessionStatus {
	r.mu.Lock()
	state := StateOffline
	lastError := r.last
	if r.online {
		state = StateOnline
		lastError = ""
	}
	bytesIn := r.closedBytesIn
	bytesOut := r.closedBytesOut
	lastActiveNS := r.lastActiveUnixNS
	rttMS := r.lastRTTMS
	var activeConns int64
	if r.active != nil {
		var curIn, curOut, curRTT, curLast int64
		activeConns, curIn, curOut, curRTT, curLast = r.active.telemetry()
		bytesIn += curIn
		bytesOut += curOut
		if curRTT > 0 {
			rttMS = curRTT
		}
		if curLast > lastActiveNS {
			lastActiveNS = curLast
		}
	}
	r.mu.Unlock()

	telemetry := &SessionTelemetry{
		ActiveConnections: activeConns,
		BytesIn:           bytesIn,
		BytesOut:          bytesOut,
		RTTMS:             rttMS,
	}
	if lastActiveNS > 0 {
		telemetry.LastActiveAt = time.Unix(0, lastActiveNS).UTC().Format(time.RFC3339)
	}

	r.backendMu.Lock()
	var health *BackendHealth
	if r.lastHealth != nil {
		copyHealth := *r.lastHealth
		health = &copyHealth
	}
	r.backendMu.Unlock()

	return SessionStatus{
		SessionID:     r.spec.SessionID,
		Role:          RoleExit,
		State:         state,
		LastError:     lastError,
		Telemetry:     telemetry,
		BackendHealth: health,
	}
}

func (r *exitRuntime) setState(online bool, lastError string) {
	r.mu.Lock()
	r.online = online
	r.last = lastError
	r.mu.Unlock()
}

func (r *exitRuntime) currentMux() *mux {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.active
}

func (r *exitRuntime) reportFirst() {
	select {
	case r.first <- r.status():
	default:
	}
}

func (r *exitRuntime) run(ctx context.Context) {
	defer r.cancel()
	backoff := r.cfg.BackoffBase
	for {
		if ctx.Err() != nil {
			return
		}
		lifetime, err := r.connectOnce(ctx)
		if ctx.Err() != nil {
			return
		}
		// Do not reset to the fastest retry after a peer accepts and then
		// immediately drops a generation. Repeated short-lived handshakes use
		// the same capped exponential backoff as dial failures.
		if lifetime >= r.cfg.KeepaliveInterval {
			backoff = r.cfg.BackoffBase
		}
		if err != nil {
			r.setState(false, err.Error())
		} else {
			r.setState(false, "channel closed")
		}
		r.reportFirst()
		timer := time.NewTimer(backoffWithJitter(backoff))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		backoff *= 2
		if backoff > r.cfg.BackoffLimit {
			backoff = r.cfg.BackoffLimit
		}
	}
}

func backoffWithJitter(base time.Duration) time.Duration {
	if base <= 0 {
		return base
	}
	jitter := int64(base) / 5
	if jitter <= 0 {
		return base
	}
	return base + time.Duration(rand.Int64N(2*jitter)) - time.Duration(jitter)
}

// connectOnce dials and serves one channel generation. A non-zero lifetime
// means the tunnel handshake completed; the caller uses it to distinguish a
// stable generation from a rapid connect/drop loop.
func (r *exitRuntime) connectOnce(ctx context.Context) (time.Duration, error) {
	dialCtx, cancel := context.WithTimeout(ctx, r.cfg.ConnectTimeout)
	conn, err := r.dial(dialCtx)
	cancel()
	if err != nil {
		return 0, err
	}
	tlsConfig, err := relay.AgentTunnelClientTLSConfig(ctx, r.cfg.Credentials, r.spec.EntryAgentID)
	if err != nil {
		_ = conn.Close()
		return 0, fmt.Errorf("channel exit tunnel tls: %w", err)
	}
	handshakeCtx, cancelHandshake := context.WithTimeout(ctx, r.cfg.ConnectTimeout)
	tlsConn := tls.Client(conn, tlsConfig)
	err = tlsConn.HandshakeContext(handshakeCtx)
	cancelHandshake()
	if err != nil {
		_ = tlsConn.Close()
		return 0, fmt.Errorf("channel exit handshake: %w", err)
	}
	_ = tlsConn.SetDeadline(time.Time{})
	establishedAt := time.Now()
	state := tlsConn.ConnectionState()
	strict := isStrictChannelMux(tlsConfig, state)
	// Always send one immediate lightweight ping on connect so initial channel
	// RTT telemetry is populated promptly alongside keepalive verification.
	muxConn := newMuxAcceptor(tlsConn, r.cfg.KeepaliveInterval, r.cfg.KeepaliveTimeout, true)
	muxConn.identity, muxConn.strict = currentChannelIdentity(state), strict
	defer muxConn.Close()
	r.mu.Lock()
	r.active, r.online, r.last = muxConn, true, ""
	r.probe = channelProbe{}
	r.mu.Unlock()
	r.reportFirst()
	defer func() {
		_, curIn, curOut, curRTT, curLast := muxConn.telemetry()
		r.mu.Lock()
		r.closedBytesIn += curIn
		r.closedBytesOut += curOut
		if curRTT > 0 {
			r.lastRTTMS = curRTT
		}
		if curLast > r.lastActiveUnixNS {
			r.lastActiveUnixNS = curLast
		}
		r.active, r.online = nil, false
		r.probe = channelProbe{}
		r.mu.Unlock()
	}()
	serveCtx, cancelServe := context.WithCancel(ctx)
	defer cancelServe()
	securityError := make(chan error, 1)
	go func() {
		if err := watchTunnelSecurity(serveCtx, muxConn, tlsConfig, state); err != nil {
			securityError <- err
		}
		cancelServe()
		_ = muxConn.Close()
	}()
	for {
		stream, acceptErr := muxConn.AcceptStream()
		if acceptErr != nil {
			if ctx.Err() != nil {
				return time.Since(establishedAt), nil
			}
			select {
			case err := <-securityError:
				return time.Since(establishedAt), fmt.Errorf("channel security changed: %w", err)
			default:
			}
			return time.Since(establishedAt), fmt.Errorf("channel mux accept: %w", muxConn.Err())
		}
		r.wg.Add(1)
		go func() {
			defer r.wg.Done()
			r.serveStream(serveCtx, stream)
		}()
	}
}

func (r *exitRuntime) dial(ctx context.Context) (net.Conn, error) {
	if len(r.spec.RelayChain) == 0 {
		dialer := &net.Dialer{}
		return dialer.DialContext(ctx, "tcp", r.spec.DialAddress)
	}
	conn, err := relay.Dial(ctx, "tcp", r.spec.DialAddress, r.spec.RelayChain, tunnelOnlyMaterialProvider{tunnel: r.cfg.Credentials})
	if err != nil {
		return nil, fmt.Errorf("channel exit relay dial: %w", err)
	}
	return conn, nil
}

func (r *exitRuntime) selectBackendOrder() []string {
	if len(r.backends) <= 1 {
		return append([]string(nil), r.backends...)
	}
	ordered := make([]string, len(r.backends))
	start := 0
	if r.lbStrategy == LBStrategyRoundRobin {
		start = int((r.rrCursor.Add(1) - 1) % uint64(len(r.backends)))
	}
	for i := range r.backends {
		ordered[i] = r.backends[(start+i)%len(r.backends)]
	}
	now := time.Now()
	healthy := make([]string, 0, len(ordered))
	cooling := make([]string, 0, len(ordered))
	r.backendMu.Lock()
	for _, addr := range ordered {
		if until, ok := r.backendCooldown[addr]; ok && now.Before(until) {
			cooling = append(cooling, addr)
		} else {
			healthy = append(healthy, addr)
		}
	}
	r.backendMu.Unlock()
	return append(healthy, cooling...)
}

func (r *exitRuntime) markBackendFailure(addr string) {
	if len(r.backends) <= 1 {
		return
	}
	r.backendMu.Lock()
	r.backendCooldown[addr] = time.Now().Add(backendCooldownDuration)
	r.backendMu.Unlock()
}

func (r *exitRuntime) markBackendSuccess(addr string) {
	r.backendMu.Lock()
	delete(r.backendCooldown, addr)
	r.backendMu.Unlock()
}

func (r *exitRuntime) recordHealth(health BackendHealth) {
	r.backendMu.Lock()
	copyHealth := health
	r.lastHealth = &copyHealth
	r.backendMu.Unlock()
}

func (r *exitRuntime) probeBackend(ctx context.Context) SessionStatus {
	probeCtx, cancel := context.WithTimeout(ctx, defaultProbeTimeout)
	defer cancel()
	probeDeadline, _ := probeCtx.Deadline()
	candidates := r.selectBackendOrder()
	checkedAt := time.Now().UTC().Format(time.RFC3339)
	if len(candidates) == 0 {
		health := BackendHealth{
			Reachable: false,
			Error:     "no backend configured",
			CheckedAt: checkedAt,
		}
		r.recordHealth(health)
		status := r.status()
		status.BackendHealth = &health
		return status
	}

	dialTCP := r.probeDialTCP
	if dialTCP == nil {
		dialTCP = func(dialCtx context.Context, addr string) (net.Conn, error) {
			dialer := &net.Dialer{}
			return dialer.DialContext(dialCtx, "tcp", addr)
		}
	}

	started := time.Now()
	var lastErr error
	for idx, addr := range candidates {
		if probeCtx.Err() != nil {
			if lastErr == nil {
				lastErr = probeCtx.Err()
			}
			break
		}
		attemptStart := time.Now()
		if r.spec.Protocol == ProtocolUDP {
			udpAddr, err := net.ResolveUDPAddr("udp", addr)
			if err != nil {
				lastErr = err
				if probeCtx.Err() == nil {
					r.markBackendFailure(addr)
				}
				continue
			}
			socket, err := net.DialUDP("udp", nil, udpAddr)
			if err != nil {
				lastErr = err
				if probeCtx.Err() == nil {
					r.markBackendFailure(addr)
				}
				continue
			}
			_ = socket.Close()
			r.markBackendSuccess(addr)
			latency := time.Since(attemptStart).Milliseconds()
			if latency < 0 {
				latency = 0
			}
			health := BackendHealth{
				Reachable:     true,
				LatencyMS:     latency,
				CheckedAt:     time.Now().UTC().Format(time.RFC3339),
				ActiveBackend: addr,
			}
			r.recordHealth(health)
			status := r.status()
			status.BackendHealth = &health
			return status
		}

		remainingCount := len(candidates) - idx
		remainingBudget := time.Until(probeDeadline)
		if remainingBudget <= 0 {
			if lastErr == nil {
				lastErr = context.DeadlineExceeded
			}
			break
		}
		attemptTimeout := remainingBudget
		if remainingCount > 1 {
			attemptTimeout = remainingBudget / time.Duration(remainingCount)
			if attemptTimeout <= 0 {
				attemptTimeout = remainingBudget
			}
		}
		attemptCtx, attemptCancel := context.WithTimeout(probeCtx, attemptTimeout)
		conn, err := dialTCP(attemptCtx, addr)
		attemptCancel()
		if err != nil {
			lastErr = err
			if probeCtx.Err() != nil {
				// Probe context expired or was canceled; avoid poisoning this or
				// remaining candidates into cooldown.
				break
			}
			r.markBackendFailure(addr)
			continue
		}
		_ = conn.Close()
		r.markBackendSuccess(addr)
		latency := time.Since(attemptStart).Milliseconds()
		if latency < 0 {
			latency = 0
		}
		health := BackendHealth{
			Reachable:     true,
			LatencyMS:     latency,
			CheckedAt:     time.Now().UTC().Format(time.RFC3339),
			ActiveBackend: addr,
		}
		r.recordHealth(health)
		status := r.status()
		status.BackendHealth = &health
		return status
	}

	errText := "backend probe failed"
	if lastErr != nil {
		errText = sanitizeChannelProbeError(lastErr.Error())
	}
	health := BackendHealth{
		Reachable: false,
		LatencyMS: time.Since(started).Milliseconds(),
		Error:     errText,
		CheckedAt: time.Now().UTC().Format(time.RFC3339),
	}
	r.recordHealth(health)
	status := r.status()
	status.BackendHealth = &health
	return status
}

func sanitizeChannelProbeError(raw string) string {
	cleaned := strings.NewReplacer("\r", " ", "\n", " ", "\x00", "").Replace(strings.TrimSpace(raw))
	if len(cleaned) > 256 {
		cleaned = cleaned[:256]
	}
	if cleaned == "" {
		return "backend probe failed"
	}
	return cleaned
}

func (r *exitRuntime) serveStream(ctx context.Context, stream *muxStream) {
	if stream.protocol == muxProtocolUDP {
		r.serveUDPStream(ctx, stream)
		return
	}
	candidates := r.selectBackendOrder()
	perAttemptTimeout := r.cfg.ConnectTimeout
	if len(candidates) > 1 && perAttemptTimeout > 5*time.Second {
		perAttemptTimeout = 5 * time.Second
	}
	var conn net.Conn
	var lastErr error
	for _, addr := range candidates {
		dialer := &net.Dialer{Timeout: perAttemptTimeout}
		attemptConn, err := dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			lastErr = err
			r.markBackendFailure(addr)
			continue
		}
		r.markBackendSuccess(addr)
		conn = attemptConn
		break
	}
	if conn == nil {
		if lastErr == nil {
			lastErr = errors.New("no backend configured")
		}
		stream.rejectOpen("backend dial failed: " + lastErr.Error())
		return
	}
	defer conn.Close()
	if err := stream.acceptOpen(); err != nil {
		return
	}
	defer stream.Close()
	pipeStream(stream, conn)
}

func (r *exitRuntime) serveUDPStream(ctx context.Context, stream *muxStream) {
	candidates := r.selectBackendOrder()
	var socket *net.UDPConn
	var lastErr error
	for _, addr := range candidates {
		backend, err := net.ResolveUDPAddr("udp", addr)
		if err != nil {
			lastErr = err
			r.markBackendFailure(addr)
			continue
		}
		attemptSocket, err := net.DialUDP("udp", nil, backend)
		if err != nil {
			lastErr = err
			r.markBackendFailure(addr)
			continue
		}
		r.markBackendSuccess(addr)
		socket = attemptSocket
		break
	}
	if socket == nil {
		if lastErr == nil {
			lastErr = errors.New("no backend configured")
		}
		stream.rejectOpen("backend dial failed: " + lastErr.Error())
		return
	}
	if err := stream.acceptOpen(); err != nil {
		_ = socket.Close()
		return
	}
	done := make(chan struct{}, 2)
	go func() {
		defer func() { done <- struct{}{} }()
		copyStreamToConn(stream, socket)
	}()
	go func() {
		defer func() { done <- struct{}{} }()
		buf := make([]byte, muxMaxPayload)
		for {
			_ = socket.SetReadDeadline(time.Now().Add(r.cfg.UDPIdleTimeout))
			n, readErr := socket.Read(buf)
			if n > 0 {
				if _, writeErr := stream.Write(buf[:n]); writeErr != nil {
					return
				}
			}
			if readErr != nil {
				return
			}
			if ctx.Err() != nil {
				return
			}
		}
	}()
	<-done
	_ = socket.Close()
	_ = stream.Close()
	<-done
}

// tunnelOnlyMaterialProvider adapts the tunnel PKI facade to the relay
// TLSMaterialProvider contract. Channel relay hops authenticate with the host
// tunnel PKI, so legacy managed-certificate material is never consulted.
type tunnelOnlyMaterialProvider struct {
	tunnel relay.TunnelCredentialProvider
}

func (p tunnelOnlyMaterialProvider) ServerCertificate(context.Context, int) (*tls.Certificate, error) {
	return nil, errors.New("managed certificate material is unavailable for channel relay hops")
}

func (p tunnelOnlyMaterialProvider) TrustedCAPool(context.Context, []int) (*x509.CertPool, error) {
	return nil, errors.New("managed certificate material is unavailable for channel relay hops")
}

func (p tunnelOnlyMaterialProvider) InstallTunnelCertificate(ctx context.Context, storageIdentity string, config *tls.Config) (relay.TunnelCredentialMetadata, error) {
	return p.tunnel.InstallTunnelCertificate(ctx, storageIdentity, config)
}

func (p tunnelOnlyMaterialProvider) LoadTunnelCredential(ctx context.Context, storageIdentity string) (relay.TunnelCredentialMetadata, error) {
	return p.tunnel.LoadTunnelCredential(ctx, storageIdentity)
}

func (p tunnelOnlyMaterialProvider) LoadTunnelSecurity(ctx context.Context) (relay.TunnelSecurityState, error) {
	return p.tunnel.LoadTunnelSecurity(ctx)
}

func (p tunnelOnlyMaterialProvider) TunnelTransportMode() pkicrypto.TransportMode {
	if provider, ok := p.tunnel.(interface {
		TunnelTransportMode() pkicrypto.TransportMode
	}); ok {
		return provider.TunnelTransportMode()
	}
	return ""
}
