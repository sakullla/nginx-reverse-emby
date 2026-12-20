package l4

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

const udpPacketBufferSize = 64 * 1024

// udpMaxConcurrentPackets bounds how many per-packet goroutines the UDP read
// loops may run concurrently. Beyond this, incoming packets are dropped and
// counted rather than spawning another goroutine, so a packet flood cannot grow
// the goroutine population without limit (R6). The cap is a generous constant so
// normal bursty UDP traffic is not throttled while still preventing unbounded
// memory/goroutine growth.
const udpMaxConcurrentPackets = 1024

type udpSession struct {
	key                   string
	peer                  *net.UDPAddr
	listener              udpListener
	upstream              udpUpstream
	lastActive            time.Time
	targetAddr            string
	directUDPPath         bool
	backoffKey            string
	markBackoffOnFailure  bool
	backendObservationKey string
	replySource           string
	proxyUDPEntry         bool
	associationTarget     string
	ruleID                int
	sessionHandle         *l4TrackedSession
	pendingReplies        int
	awaitingSince         time.Time
	pendingReplyTimes     []time.Time
	ready                 chan struct{}
	initErr               error
	writeMu               sync.Mutex
	trafficRecorder       *traffic.Recorder
	listenAddr            string
	accessLogEnabled      *bool
	bytesIn               atomic.Int64
	bytesOut              atomic.Int64
	startedAt             time.Time
	metricsStarted        bool
	replyLoopStarted      bool
	finishMetricsOnce     sync.Once
	idleTimeout           time.Duration
	releaseLimit          func()
}

func (u *udpSession) finishObservability() {
	if u == nil || !u.metricsStarted {
		return
	}
	u.finishMetricsOnce.Do(func() {
		outcome := "ok"
		errMsg := ""
		if u.initErr != nil {
			outcome = "error"
			errMsg = u.initErr.Error()
		}
		recordL4Access("udp", u.ruleID, u.accessLogEnabled, u.peer, u.listenAddr, u.targetAddr, outcome, errMsg, u.bytesIn.Load(), u.bytesOut.Load(), time.Since(u.startedAt))
	})
}

type udpUpstream interface {
	Close() error
	SetReadDeadline(time.Time) error
	SetWriteDeadline(time.Time) error
	ReadPacket() (udpUpstreamPacket, error)
	WritePacket([]byte) error
}

type udpUpstreamPacket struct {
	payload []byte
	source  string
}

type udpListener interface {
	net.PacketConn
	ReadFromUDP([]byte) (int, *net.UDPAddr, error)
	WriteToUDP([]byte, *net.UDPAddr) (int, error)
}

type packetUDPListener struct {
	net.PacketConn
}

func (l packetUDPListener) ReadFromUDP(buf []byte) (int, *net.UDPAddr, error) {
	n, addr, err := l.ReadFrom(buf)
	if err != nil {
		return n, nil, err
	}
	udpAddr, ok := addr.(*net.UDPAddr)
	if !ok {
		return n, nil, fmt.Errorf("unexpected udp peer address type %T", addr)
	}
	return n, udpAddr, nil
}

func (l packetUDPListener) WriteToUDP(buf []byte, addr *net.UDPAddr) (int, error) {
	return l.WriteTo(buf, addr)
}

type directUDPUpstream struct {
	conn    *net.UDPConn
	readBuf []byte
}

func (u *directUDPUpstream) Close() error                       { return u.conn.Close() }
func (u *directUDPUpstream) SetReadDeadline(t time.Time) error  { return u.conn.SetReadDeadline(t) }
func (u *directUDPUpstream) SetWriteDeadline(t time.Time) error { return u.conn.SetWriteDeadline(t) }
func (u *directUDPUpstream) ReadPacket() (udpUpstreamPacket, error) {
	if u.readBuf == nil {
		u.readBuf = make([]byte, udpPacketBufferSize)
	}
	n, err := u.conn.Read(u.readBuf)
	if err != nil {
		return udpUpstreamPacket{}, err
	}
	return udpUpstreamPacket{payload: u.readBuf[:n]}, nil
}
func (u *directUDPUpstream) WritePacket(payload []byte) error {
	_, err := u.conn.Write(payload)
	return err
}

func (u *directUDPUpstream) directUDPScored() {}

type directUDPScoreUpstream interface {
	directUDPScored()
}

type relayUDPUpstream struct {
	conn     net.Conn
	reader   relay.UOTReader
	writeBuf []byte
}

func (u *relayUDPUpstream) Close() error                       { return u.conn.Close() }
func (u *relayUDPUpstream) SetReadDeadline(t time.Time) error  { return u.conn.SetReadDeadline(t) }
func (u *relayUDPUpstream) SetWriteDeadline(t time.Time) error { return u.conn.SetWriteDeadline(t) }
func (u *relayUDPUpstream) ReadPacket() (udpUpstreamPacket, error) {
	payload, err := u.reader.ReadPacket(u.conn)
	if err != nil {
		return udpUpstreamPacket{}, err
	}
	return udpUpstreamPacket{payload: payload}, nil
}
func (u *relayUDPUpstream) WritePacket(payload []byte) error {
	var err error
	u.writeBuf, err = relay.WriteUOTPacketInto(u.conn, u.writeBuf, payload)
	return err
}

type connUDPUpstream struct {
	conn    net.Conn
	readBuf []byte
}

func (u *connUDPUpstream) Close() error                       { return u.conn.Close() }
func (u *connUDPUpstream) SetReadDeadline(t time.Time) error  { return u.conn.SetReadDeadline(t) }
func (u *connUDPUpstream) SetWriteDeadline(t time.Time) error { return u.conn.SetWriteDeadline(t) }
func (u *connUDPUpstream) ReadPacket() (udpUpstreamPacket, error) {
	if u.readBuf == nil {
		u.readBuf = make([]byte, udpPacketBufferSize)
	}
	n, err := u.conn.Read(u.readBuf)
	if err != nil {
		return udpUpstreamPacket{}, err
	}
	return udpUpstreamPacket{payload: u.readBuf[:n]}, nil
}
func (u *connUDPUpstream) WritePacket(payload []byte) error {
	_, err := u.conn.Write(payload)
	return err
}

type finalHopUDPUpstream struct {
	peer relay.UDPPacketPeer
}

func (u *finalHopUDPUpstream) Close() error { return u.peer.Close() }
func (u *finalHopUDPUpstream) SetReadDeadline(t time.Time) error {
	return u.peer.SetReadDeadline(t)
}
func (u *finalHopUDPUpstream) SetWriteDeadline(t time.Time) error {
	return u.peer.SetWriteDeadline(t)
}
func (u *finalHopUDPUpstream) ReadPacket() (udpUpstreamPacket, error) {
	payload, err := u.peer.ReadPacket()
	if err != nil {
		return udpUpstreamPacket{}, err
	}
	return udpUpstreamPacket{payload: payload}, nil
}
func (u *finalHopUDPUpstream) WritePacket(payload []byte) error {
	return u.peer.WritePacket(payload)
}

type proxyUDPUpstream struct {
	association *model.UDPAssociation
	target      string
}

func (u *proxyUDPUpstream) Close() error { return u.association.Close() }
func (u *proxyUDPUpstream) SetReadDeadline(t time.Time) error {
	return u.association.SetReadDeadline(t)
}
func (u *proxyUDPUpstream) SetWriteDeadline(t time.Time) error {
	return u.association.SetWriteDeadline(t)
}
func (u *proxyUDPUpstream) ReadPacket() (udpUpstreamPacket, error) {
	source, payload, err := u.association.ReadPacket()
	if err != nil {
		return udpUpstreamPacket{}, err
	}
	if !proxyUDPReplySourceMatches(u.target, source) {
		return udpUpstreamPacket{}, fmt.Errorf("SOCKS5 UDP reply source %q does not match target %q", source, u.target)
	}
	return udpUpstreamPacket{payload: payload, source: source}, nil
}
func (u *proxyUDPUpstream) WritePacket(payload []byte) error {
	return u.association.WritePacket(u.target, payload)
}

type egressUDPUpstream struct {
	conn   model.UDPPacketConn
	target string
}

func (u *egressUDPUpstream) Close() error { return u.conn.Close() }
func (u *egressUDPUpstream) SetReadDeadline(t time.Time) error {
	return u.conn.SetReadDeadline(t)
}
func (u *egressUDPUpstream) SetWriteDeadline(t time.Time) error {
	return u.conn.SetWriteDeadline(t)
}
func (u *egressUDPUpstream) ReadPacket() (udpUpstreamPacket, error) {
	source, payload, err := u.conn.ReadPacket()
	if err != nil {
		return udpUpstreamPacket{}, err
	}
	if strings.TrimSpace(source) != "" && !proxyUDPReplySourceMatches(u.target, source) {
		return udpUpstreamPacket{}, fmt.Errorf("UDP egress reply source %q does not match target %q", source, u.target)
	}
	return udpUpstreamPacket{payload: payload, source: source}, nil
}
func (u *egressUDPUpstream) WritePacket(payload []byte) error {
	return u.conn.WritePacket(u.target, payload)
}

type directEgressUDPUpstream struct {
	egressUDPUpstream
}

func (u *directEgressUDPUpstream) directUDPScored() {}

func proxyUDPReplySourceMatches(expected string, source string) bool {
	expectedHost, expectedPort, expectedErr := net.SplitHostPort(strings.TrimSpace(expected))
	sourceHost, sourcePort, sourceErr := net.SplitHostPort(strings.TrimSpace(source))
	if expectedErr != nil || sourceErr != nil {
		return strings.EqualFold(strings.TrimSpace(expected), strings.TrimSpace(source))
	}
	if expectedPort != sourcePort {
		return false
	}
	expectedIP := net.ParseIP(expectedHost)
	sourceIP := net.ParseIP(sourceHost)
	if expectedIP != nil {
		return sourceIP != nil && expectedIP.Equal(sourceIP)
	}
	if sourceIP != nil {
		ips, err := net.LookupIP(expectedHost)
		if err != nil {
			return false
		}
		for _, ip := range ips {
			if ip.Equal(sourceIP) {
				return true
			}
		}
		return false
	}
	return strings.EqualFold(expectedHost, sourceHost)
}

func (s *Server) startUDPListener(rule model.L4Rule) error {
	addrStr := l4ListenAddress(rule)
	conn, err := s.listenUDP(rule, addrStr)
	if err != nil {
		return err
	}
	s.startUDPListenerOn(conn, rule)
	return nil
}

func (s *Server) startUDPListenerOn(conn udpListener, rule model.L4Rule) {
	s.udpConns = append(s.udpConns, conn)

	s.wg.Add(1)
	go s.udpReadLoop(conn, rule)
}

func (s *Server) listenUDP(rule model.L4Rule, addrStr string) (udpListener, error) {
	addr, err := net.ResolveUDPAddr("udp", addrStr)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return nil, err
	}
	model.TuneUDPBuffers(conn)
	return conn, nil
}

// tryAcquireUDPPacketSlot performs a non-blocking acquire of a per-packet
// worker slot. It returns true when a slot is acquired, in which case the caller
// MUST release it via releaseUDPPacketSlot once the packet has been handled.
// When the concurrency cap (udpMaxConcurrentPackets) is reached it returns
// false, the packet is dropped, and the drop counter is incremented — bounding
// goroutine growth under packet floods (R6) without blocking the read loop or
// its per-read deadlines.
func (s *Server) tryAcquireUDPPacketSlot() bool {
	select {
	case s.udpPacketSem <- struct{}{}:
		return true
	default:
		s.udpDroppedPackets.Add(1)
		return false
	}
}

// releaseUDPPacketSlot returns a per-packet worker slot acquired via
// tryAcquireUDPPacketSlot.
func (s *Server) releaseUDPPacketSlot() {
	<-s.udpPacketSem
}

func (s *Server) udpReadLoop(conn udpListener, rule model.L4Rule) {
	defer s.wg.Done()
	buf := make([]byte, udpPacketBufferSize)

	for {
		if err := conn.SetReadDeadline(time.Now().Add(250 * time.Millisecond)); err != nil {
			return
		}
		n, peer, err := conn.ReadFromUDP(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				if s.ctx.Err() != nil {
					return
				}
				continue
			}
			return
		}

		// Acquire the concurrency slot before copying the datagram so packets
		// dropped because the cap is reached do not allocate a fresh buffer (up
		// to 64 KiB each) and add GC pressure under packet floods.
		if !s.tryAcquireUDPPacketSlot() {
			continue
		}
		packet := append([]byte(nil), buf[:n]...)
		s.wg.Add(1)
		go func(payload []byte, peerAddr *net.UDPAddr) {
			defer s.wg.Done()
			defer s.releaseUDPPacketSlot()
			s.proxyUDPPacket(conn, rule, payload, peerAddr)
		}(packet, peer)
	}
}

func (s *Server) proxyUDPPacket(listener udpListener, rule model.L4Rule, payload []byte, peer *net.UDPAddr) {
	if !s.allowClientIP(rule, peer, nil) {
		return
	}
	if isProxyEntryRule(rule) && strings.EqualFold(rule.Protocol, "udp") {
		s.proxySOCKS5UDPPacket(listener, rule, payload, peer)
		return
	}
	session, err := s.policyCheckedUDPSession(rule, listener, peer, "", payload)
	if err != nil || session == nil {
		return
	}
	if err := s.writeUDPSessionPacket(session, payload); err != nil {
		s.observeCandidateFailure(l4Candidate{
			address:               session.targetAddr,
			backoffKey:            session.backoffKey,
			markBackoffOnFailure:  session.markBackoffOnFailure,
			backendObservationKey: session.backendObservationKey,
		})
		s.closeUDPSessionIfCurrent(session.key, session)
		return
	}
	session.trafficRecorder.Add(int64(len(payload)), 0)
	session.trafficRecorder.FlushIfPendingBelow(32 * 1024)
	session.bytesIn.Add(int64(len(payload)))
	s.markUDPSessionWrite(session)
}

func (s *Server) proxySOCKS5UDPPacket(listener udpListener, rule model.L4Rule, payload []byte, peer *net.UDPAddr) {
	packet, err := model.ParseSOCKS5UDPPacket(payload)
	if err != nil {
		return
	}
	if peer == nil || peer.IP == nil || !s.hasProxyUDPAssociation(peer, listener.LocalAddr()) {
		return
	}
	session, err := s.policyCheckedUDPSession(rule, listener, peer, packet.Target, packet.Payload)
	if err != nil || session == nil {
		return
	}
	if err := s.writeUDPSessionPacket(session, packet.Payload); err != nil {
		s.observeCandidateFailure(l4Candidate{
			address:               session.targetAddr,
			backoffKey:            session.backoffKey,
			markBackoffOnFailure:  session.markBackoffOnFailure,
			backendObservationKey: session.backendObservationKey,
		})
		s.closeUDPSessionIfCurrent(session.key, session)
		return
	}
	session.trafficRecorder.Add(int64(len(packet.Payload)), 0)
	session.trafficRecorder.FlushIfPendingBelow(32 * 1024)
	session.bytesIn.Add(int64(len(packet.Payload)))
	s.markUDPSessionWrite(session)
}

func (s *Server) writeUDPSessionPacket(session *udpSession, payload []byte) error {
	session.writeMu.Lock()
	defer session.writeMu.Unlock()
	_ = session.upstream.SetWriteDeadline(s.currentTime().Add(s.udpReplyTimeoutForCandidate(l4Candidate{
		address:       session.targetAddr,
		directUDPPath: session.directUDPPath,
	})))
	return session.upstream.WritePacket(payload)
}

func (s *Server) sessionForUDPFlow(rule model.L4Rule, listener udpListener, peer *net.UDPAddr, target string) (*udpSession, error) {
	target = strings.TrimSpace(target)
	associationTarget := target
	hasTransparentTarget := target != ""
	reservationKey := udpSessionKey(listener, peer, target)

	s.admissionMu.RLock()
	if !s.ruleAdmissionAllowedLocked(rule.ID) {
		s.admissionMu.RUnlock()
		releaseUDPAssociation(listener, peer, associationTarget)
		return nil, errL4SessionAdmissionClosed
	}
	s.udpMu.Lock()
	blocked := s.currentTrafficBlockState().Blocked
	if existing := s.existingUDPSessionLocked(listener, peer, target); existing != nil {
		if blocked {
			key := existing.key
			s.udpMu.Unlock()
			s.admissionMu.RUnlock()
			s.closeUDPSessionIfCurrent(key, existing)
			return nil, nil
		}
		ready := existing.ready
		if ready == nil {
			existing.lastActive = s.currentTime()
			s.udpMu.Unlock()
			s.admissionMu.RUnlock()
			return existing, nil
		}
		s.udpMu.Unlock()
		s.admissionMu.RUnlock()
		<-ready
		if existing.initErr != nil {
			return nil, existing.initErr
		}
		return existing, nil
	}
	if blocked {
		s.udpMu.Unlock()
		s.admissionMu.RUnlock()
		releaseUDPAssociation(listener, peer, associationTarget)
		return nil, nil
	}
	releaseLimit, allowed := s.tryAcquireRuleConnection(rule)
	if !allowed {
		s.udpMu.Unlock()
		s.admissionMu.RUnlock()
		releaseUDPAssociation(listener, peer, associationTarget)
		return nil, nil
	}
	session := &udpSession{
		key:               reservationKey,
		peer:              cloneUDPAddr(peer),
		listener:          listener,
		lastActive:        s.currentTime(),
		ready:             make(chan struct{}),
		trafficRecorder:   traffic.NewL4RuleRecorder(rule.ID),
		proxyUDPEntry:     isProxyEntryRule(rule) && strings.EqualFold(rule.Protocol, "udp"),
		associationTarget: associationTarget,
		ruleID:            rule.ID,
		idleTimeout:       l4RuleIdleTimeout(rule),
		releaseLimit:      releaseLimit,
	}
	s.udpSessions[reservationKey] = session
	s.udpMu.Unlock()
	s.admissionMu.RUnlock()

	upstream, candidate, err := s.dialUDPUpstreamForTarget(rule, target)
	if err != nil {
		s.udpMu.Lock()
		if s.udpSessions[reservationKey] == session {
			delete(s.udpSessions, reservationKey)
		}
		failUDPSessionInitializationLocked(session, err)
		s.udpMu.Unlock()
		if session.releaseLimit != nil {
			session.releaseLimit()
		}
		releaseUDPAssociation(listener, peer, associationTarget)
		return nil, err
	}
	// The entry flow, not the selected backend, owns the session identity.
	// Retaining its reservation key makes ordinary (target-less) UDP lookup
	// constant-time and keeps concurrent packets pinned across a slow relay dial.
	key := reservationKey

	s.admissionMu.RLock()
	s.udpMu.Lock()
	if !s.ruleAdmissionAllowedLocked(rule.ID) || s.udpSessions[reservationKey] != session || session.initErr != nil {
		if s.udpSessions[reservationKey] == session {
			delete(s.udpSessions, reservationKey)
		}
		installErr := session.initErr
		if installErr == nil {
			installErr = errL4SessionAdmissionClosed
		}
		failUDPSessionInitializationLocked(session, installErr)
		s.udpMu.Unlock()
		s.admissionMu.RUnlock()
		_ = upstream.Close()
		if session.releaseLimit != nil {
			session.releaseLimit()
		}
		releaseUDPAssociation(listener, peer, associationTarget)
		return nil, installErr
	}
	session.upstream = upstream
	session.targetAddr = candidate.address
	session.directUDPPath = candidate.directUDPPath
	session.backoffKey = candidate.backoffKey
	session.markBackoffOnFailure = candidate.markBackoffOnFailure
	session.backendObservationKey = candidate.backendObservationKey
	if hasTransparentTarget {
		session.replySource = candidate.address
	}
	close(session.ready)
	session.ready = nil
	session.listenAddr = l4ListenAddress(rule)
	if rule.AccessLogEnabled != nil {
		v := *rule.AccessLogEnabled
		session.accessLogEnabled = &v
	}
	session.startedAt = time.Now()
	session.metricsStarted = true
	if rule.ID > 0 {
		observability.DefaultBusinessMetrics().ObserveL4Start(rule.ID, "udp")
	}
	s.udpSessions[key] = session
	s.udpMu.Unlock()
	s.admissionMu.RUnlock()

	handle, err := s.registerSession(rule.ID, "udp", l4UDPSession{server: s, key: key, session: session})
	if err != nil {
		s.closeUDPSessionIfCurrent(key, session)
		return nil, err
	}
	if handle != nil {
		s.udpMu.Lock()
		if s.udpSessions[key] == session {
			session.sessionHandle = handle
			handle = nil
		}
		s.udpMu.Unlock()
		if handle != nil {
			handle.Finish()
		}
	}

	s.udpMu.Lock()
	session.replyLoopStarted = true
	s.udpMu.Unlock()
	s.wg.Add(1)
	go s.pipeUDPReplies(session)
	return session, nil
}

func (s *Server) dialUDPUpstream(rule model.L4Rule) (udpUpstream, l4Candidate, error) {
	return s.dialUDPUpstreamForTarget(rule, "")
}

func (s *Server) dialUDPUpstreamForTarget(rule model.L4Rule, target string) (udpUpstream, l4Candidate, error) {
	if s.udpDialer != nil {
		return s.udpDialer(rule, target)
	}
	if target = strings.TrimSpace(target); target != "" {
		candidate := l4Candidate{
			address:       target,
			directUDPPath: s.usesLocalDirectUDPEgress(rule),
		}
		upstream, err := s.dialTargetUDPUpstream(rule, candidate)
		if err != nil {
			return nil, l4Candidate{}, err
		}
		return upstream, candidate, nil
	}

	candidates, err := l4Candidates(s.ctx, s.cache, rule)
	if err != nil {
		return nil, l4Candidate{}, err
	}

	var lastErr error
	for _, candidate := range candidates {
		upstream, err := s.dialUDPUpstreamCandidate(rule, candidate)
		if err != nil {
			s.observeCandidateFailure(candidate)
			lastErr = err
			continue
		}
		candidate.directUDPPath = s.usesLocalDirectUDPEgress(rule)
		return upstream, candidate, nil
	}
	if lastErr != nil {
		return nil, l4Candidate{}, lastErr
	}
	return nil, l4Candidate{}, fmt.Errorf("all backends failed for %s:%d", rule.ListenHost, rule.ListenPort)
}

func (s *Server) dialTargetUDPUpstream(rule model.L4Rule, candidate l4Candidate) (udpUpstream, error) {
	if ruleUsesRelay(rule) {
		conn, err := s.dialRelayPath("udp", candidate.address, rule, relay.DialOptions{
			TrafficClass:    model.TrafficClassBulk,
			EgressProfileID: rule.EgressProfileID,
		})
		if err != nil {
			return nil, err
		}
		return &relayUDPUpstream{conn: conn}, nil
	}
	return s.dialUDPUpstreamCandidate(rule, candidate)
}

func (s *Server) dialUDPUpstreamCandidate(rule model.L4Rule, candidate l4Candidate) (udpUpstream, error) {
	targetAddress := candidate.address
	if !ruleUsesRelay(rule) {
		if rule.EgressProfileID != nil && *rule.EgressProfileID > 0 {
			if s.finalHopDialer != nil {
				peer, err := s.finalHopDialer.OpenUDP(s.ctx, targetAddress, rule.EgressProfileID)
				if err != nil {
					return nil, err
				}
				return &finalHopUDPUpstream{peer: peer}, nil
			}
			conn, err := s.egressDialer.DialUDP(s.ctx, targetAddress, rule.EgressProfileID)
			if err != nil {
				return nil, err
			}
			if s.usesLocalDirectUDPEgress(rule) {
				return &directEgressUDPUpstream{egressUDPUpstream{conn: conn, target: targetAddress}}, nil
			}
			return &egressUDPUpstream{conn: conn, target: targetAddress}, nil
		}
		addr, err := net.ResolveUDPAddr("udp", targetAddress)
		if err != nil {
			return nil, err
		}
		upstream, err := net.DialUDP("udp", nil, addr)
		if err != nil {
			return nil, err
		}
		model.TuneUDPBuffers(upstream)
		return &directUDPUpstream{conn: upstream}, nil
	}

	upstream, err := s.dialRelayPath("udp", targetAddress, rule, relay.DialOptions{
		TrafficClass:    model.TrafficClassBulk,
		EgressProfileID: rule.EgressProfileID,
	})
	if err != nil {
		return nil, err
	}
	return &relayUDPUpstream{conn: upstream}, nil
}

func (s *Server) usesLocalDirectUDPEgress(rule model.L4Rule) bool {
	if ruleUsesRelay(rule) {
		return false
	}
	if rule.EgressProfileID == nil || *rule.EgressProfileID <= 0 {
		return true
	}
	profile, _, err := s.egressDialer.Resolver.Resolve(rule.EgressProfileID, "udp")
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(profile.Type), "direct")
}

func (s *Server) existingUDPSessionLocked(listener udpListener, peer *net.UDPAddr, target string) *udpSession {
	return s.udpSessions[udpSessionKey(listener, peer, strings.TrimSpace(target))]
}

func udpSessionKey(listener udpListener, peer *net.UDPAddr, target string) string {
	return listener.LocalAddr().String() + "|" + peer.String() + "|" + target
}

func (s *Server) pipeUDPReplies(session *udpSession) {
	defer s.wg.Done()
	defer session.finishObservability()
	defer s.closeUDPSessionIfCurrent(session.key, session)
	defer session.trafficRecorder.Flush()

	for {
		if err := session.upstream.SetReadDeadline(s.currentTime().Add(250 * time.Millisecond)); err != nil {
			return
		}
		reply, err := session.upstream.ReadPacket()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				if s.shouldFailUDPSession(session) {
					if _, ok := session.upstream.(directUDPScoreUpstream); ok && s.upstreamScore != nil {
						s.upstreamScore.ObserveFailure(
							model.PathKey{Family: model.PathFamilyDirectUDP, Address: session.targetAddr},
							model.FailureTimeout,
						)
					}
					s.observeCandidateFailure(l4Candidate{
						address:               session.targetAddr,
						backoffKey:            session.backoffKey,
						markBackoffOnFailure:  session.markBackoffOnFailure,
						backendObservationKey: session.backendObservationKey,
					})
					return
				}
				if s.shouldExpireUDPSession(session) {
					return
				}
				if s.ctx.Err() != nil {
					return
				}
				continue
			}
			return
		}
		payload := reply.payload
		replyDuration := s.udpReplyDuration(session)
		s.markUDPSessionReply(session)
		if _, ok := session.upstream.(directUDPScoreUpstream); ok && s.upstreamScore != nil {
			s.upstreamScore.ObserveProbeSuccess(
				model.PathKey{Family: model.PathFamilyDirectUDP, Address: session.targetAddr},
				0,
				replyDuration,
				int64(len(payload)),
			)
		}
		s.observeCandidateSuccess(l4Candidate{
			address:               session.targetAddr,
			backoffKey:            session.backoffKey,
			markBackoffOnFailure:  session.markBackoffOnFailure,
			backendObservationKey: session.backendObservationKey,
		}, replyDuration)
		if session.proxyUDPEntry {
			replyTarget := session.targetAddr
			if strings.TrimSpace(reply.source) != "" {
				replyTarget = reply.source
			}
			payload, err = model.BuildSOCKS5UDPPacket(replyTarget, payload)
			if err != nil {
				return
			}
		}
		replySource := session.replySource
		if strings.TrimSpace(reply.source) != "" {
			replySource = reply.source
		}
		if replySource != "" {
			if sourceWriter, ok := session.listener.(interface {
				WriteToUDPFrom([]byte, *net.UDPAddr, string) (int, error)
			}); ok {
				if _, err := sourceWriter.WriteToUDPFrom(payload, session.peer, replySource); err != nil {
					return
				}
			} else if _, err := session.listener.WriteToUDP(payload, session.peer); err != nil {
				return
			}
		} else if _, err := session.listener.WriteToUDP(payload, session.peer); err != nil {
			return
		}
		session.trafficRecorder.Add(0, int64(len(payload)))
		session.trafficRecorder.FlushIfPendingBelow(32 * 1024)
		session.bytesOut.Add(int64(len(payload)))
	}
}

func (s *Server) markUDPSessionWrite(expected *udpSession) {
	s.udpMu.Lock()
	defer s.udpMu.Unlock()
	if session := s.udpSessions[expected.key]; session == expected {
		now := s.currentTime()
		session.lastActive = now
		session.pendingReplyTimes = append(session.pendingReplyTimes, now)
		session.pendingReplies = len(session.pendingReplyTimes)
		session.awaitingSince = session.pendingReplyTimes[0]
	}
}

func (s *Server) markUDPSessionReply(expected *udpSession) {
	s.udpMu.Lock()
	defer s.udpMu.Unlock()
	if session := s.udpSessions[expected.key]; session == expected {
		now := s.currentTime()
		session.lastActive = now
		if len(session.pendingReplyTimes) > 0 {
			session.pendingReplyTimes = session.pendingReplyTimes[1:]
		}
		session.pendingReplies = len(session.pendingReplyTimes)
		if session.pendingReplies > 0 {
			session.awaitingSince = session.pendingReplyTimes[0]
		} else {
			session.awaitingSince = time.Time{}
		}
	}
}

func (s *Server) shouldFailUDPSession(expected *udpSession) bool {
	s.udpMu.Lock()
	defer s.udpMu.Unlock()
	session := s.udpSessions[expected.key]
	if session != expected || session.pendingReplies == 0 || session.awaitingSince.IsZero() {
		return false
	}
	return s.currentTime().Sub(session.awaitingSince) >= s.udpReplyTimeoutForCandidate(l4Candidate{
		address:       session.targetAddr,
		directUDPPath: session.directUDPPath,
	})
}

func (s *Server) udpReplyDuration(expected *udpSession) time.Duration {
	s.udpMu.Lock()
	defer s.udpMu.Unlock()
	session := s.udpSessions[expected.key]
	if session != expected || session.awaitingSince.IsZero() {
		return 0
	}
	return s.currentTime().Sub(session.awaitingSince)
}

func (s *Server) udpReplyTimeoutForCandidate(candidate l4Candidate) time.Duration {
	replyTimeout, _ := s.currentUDPTimeouts()
	if replyTimeout != defaultUDPReplyTimeout {
		return replyTimeout
	}
	policy := model.UDPReplyTimeoutPolicy()
	// An unmeasured or relayed path may have seconds of RTT. Starting at the
	// one-second base would discard its first replies before it can be learned.
	if !candidate.directUDPPath {
		return defaultRelayedUDPReplyTimeout
	}
	if s.upstreamScore == nil {
		return policy.Ceiling
	}
	key := model.PathKey{Family: model.PathFamilyDirectUDP, Address: candidate.address}
	if s.upstreamScore.State(key).ConsecutiveHighSeverity > 0 {
		return policy.Ceiling
	}
	estimate := s.upstreamScore.FirstByteEstimate(key)
	if estimate <= 0 {
		return policy.Ceiling
	}
	return model.EstimateTimeout(policy, estimate)
}

func (s *Server) shouldExpireUDPSession(expected *udpSession) bool {
	s.udpMu.Lock()
	defer s.udpMu.Unlock()
	session := s.udpSessions[expected.key]
	if session != expected || session.pendingReplies > 0 {
		return false
	}
	_, idleTimeout := s.currentUDPTimeouts()
	if session.idleTimeout > 0 {
		idleTimeout = session.idleTimeout
	}
	return s.currentTime().Sub(session.lastActive) >= idleTimeout
}

func (s *Server) closeUDPSession(key string) {
	s.closeUDPSessionIfCurrent(key, nil)
}

func (s *Server) closeUDPSessionIfCurrent(key string, expected *udpSession) {
	s.udpMu.Lock()
	session := s.udpSessions[key]
	// A retired reader or generation handle can finish after the same tuple
	// has opened a replacement. It must not close that replacement.
	if expected != nil && session != expected {
		s.udpMu.Unlock()
		return
	}
	if session != nil {
		// Retire the routing association before exposing an absent session.
		// Closing an upstream may block; a packet arriving during that close
		// must already select the currently active generation.
		releaseUDPAssociation(session.listener, session.peer, session.associationTarget)
	}
	delete(s.udpSessions, key)
	if session != nil && session.ready != nil {
		failUDPSessionInitializationLocked(session, net.ErrClosed)
	}
	finishHere := session != nil && !session.replyLoopStarted
	s.udpMu.Unlock()

	if session != nil && session.upstream != nil {
		_ = session.upstream.Close()
	}
	if session != nil {
		if finishHere {
			session.finishObservability()
		}
		if session.releaseLimit != nil {
			session.releaseLimit()
		}
		if session.sessionHandle != nil {
			session.sessionHandle.Finish()
		}
	}
}

func (s *Server) closeUDPSessions() {
	s.udpMu.Lock()
	sessions := s.udpSessions
	finishHere := make(map[*udpSession]bool, len(sessions))
	for _, session := range sessions {
		if session != nil {
			finishHere[session] = !session.replyLoopStarted
			releaseUDPAssociation(session.listener, session.peer, session.associationTarget)
		}
		if session != nil && session.ready != nil {
			failUDPSessionInitializationLocked(session, net.ErrClosed)
		}
	}
	s.udpSessions = make(map[string]*udpSession)
	s.udpMu.Unlock()

	for _, session := range sessions {
		if session != nil && session.upstream != nil {
			_ = session.upstream.Close()
		}
		if session != nil {
			if finishHere[session] {
				session.finishObservability()
			}
			if session.releaseLimit != nil {
				session.releaseLimit()
			}
			if session.sessionHandle != nil {
				session.sessionHandle.Finish()
			}
		}
	}
}

func failUDPSessionInitializationLocked(session *udpSession, err error) {
	if session == nil {
		return
	}
	if err == nil {
		err = net.ErrClosed
	}
	if session.initErr == nil {
		session.initErr = err
	}
	if session.ready != nil {
		close(session.ready)
		session.ready = nil
	}
}

func releaseUDPAssociation(listener udpListener, peer *net.UDPAddr, target string) {
	if releaser, ok := listener.(interface {
		ReleaseAssociation(*net.UDPAddr, string)
	}); ok {
		releaser.ReleaseAssociation(peer, target)
	}
}

func cloneUDPAddr(addr *net.UDPAddr) *net.UDPAddr {
	if addr == nil {
		return nil
	}
	out := *addr
	if addr.IP != nil {
		out.IP = append(net.IP(nil), addr.IP...)
	}
	return &out
}
