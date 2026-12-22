package l4

import (
	"context"
	"fmt"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	moduleegress "github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/egress"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/relayplan"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
	"net"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	relayInitialPayloadMax = 32 * 1024
	defaultUDPReplyTimeout = time.Second
	// UOT traverses reliable streams: large datagrams can need several RTTs
	// during TCP slow start or while sharing a multi-hop tunnel with bulk data.
	defaultRelayedUDPReplyTimeout = 30 * time.Second
)

type RelayMaterialProvider interface {
	relay.TLSMaterialProvider
}

type serverOptions struct {
	cache             *model.Cache
	egressResolver    moduleegress.ProfileResolver
	finalHopDialer    relay.FinalHopDialer
	egressProfiles    []model.EgressProfile
	generationID      string
	ingress           *l4IngressManager
	sessionRegistrar  L4SessionRegistrar
	registrationReady bool
	lifetimeContext   context.Context
	policyEvaluator   policy.Evaluator
}

type Server struct {
	health observability.HealthGroup
	ctx    context.Context
	cancel context.CancelFunc

	wg sync.WaitGroup

	cache            *model.Cache
	now              func() time.Time
	runtimeOptionsMu sync.RWMutex

	tcpListeners          []net.Listener
	udpConns              []udpListener
	bindingKeys           []string
	udpMu                 sync.RWMutex
	udpSessions           map[string]*udpSession
	udpFastSessions       map[udpFastKey]*udpSession
	udpAssociations       map[string]udpProxyAssociation
	udpPolicyLocksMu      sync.Mutex
	udpPolicyLocks        map[string]*udpPolicyFlowLock
	udpReplyTimeout       time.Duration
	udpSessionIdleTimeout time.Duration
	sniPeekTimeout        time.Duration
	upstreamScore         *model.ScoreStore

	// udpPacketSem bounds the number of concurrently in-flight per-packet
	// goroutines spawned by the UDP read loops. When full, incoming packets are
	// dropped and udpDroppedPackets is incremented, preventing unbounded goroutine
	// growth under packet floods (R6) without blocking the read loop deadlines.
	udpPacketSem      chan struct{}
	udpDroppedPackets atomic.Int64
	policyRequestSeq  atomic.Uint64

	relayListenersByID map[int]model.RelayListener
	relayProvider      RelayMaterialProvider
	relayPathDialer    relayplan.Dialer
	finalHopDialer     relay.FinalHopDialer
	egressDialer       moduleegress.Dialer
	tcpDialer          func(context.Context, string, string) (net.Conn, error)
	udpDialer          func(model.L4Rule, string) (udpUpstream, l4Candidate, error)
	policyEvaluator    policy.Evaluator

	tcpMu           sync.Mutex
	tcpConns        map[net.Conn]int
	ruleLimitMu     sync.Mutex
	ruleConnCounts  map[string]*atomic.Int64
	closing         bool
	generationID    string
	sessions        *l4SessionTracker
	closeOnce       sync.Once
	drainOnce       sync.Once
	admissionMu     sync.RWMutex
	admissionClosed bool
	revokedRules    map[int]struct{}

	trafficBlockState trafficBlockStateValue

	ingressMu     sync.Mutex
	ingressLeases []*l4IngressLease
}

func NewServer(
	ctx context.Context,
	rules []model.L4Rule,
	relayListeners []model.RelayListener,
	relayProvider RelayMaterialProvider,
) (*Server, error) {
	return NewServerWithResources(ctx, rules, relayListeners, relayProvider, nil)
}

func NewServerWithEgressProfiles(
	ctx context.Context,
	rules []model.L4Rule,
	relayListeners []model.RelayListener,
	relayProvider RelayMaterialProvider,
	egressProfiles []model.EgressProfile,
) (*Server, error) {
	return newServerWithOptions(ctx, rules, relayListeners, relayProvider, serverOptions{egressProfiles: egressProfiles})
}

func NewServerWithResources(
	ctx context.Context,
	rules []model.L4Rule,
	relayListeners []model.RelayListener,
	relayProvider RelayMaterialProvider,
	cache *model.Cache,
) (*Server, error) {
	return newServerWithOptions(ctx, rules, relayListeners, relayProvider, serverOptions{cache: cache})
}

func newServerWithOptions(
	ctx context.Context,
	rules []model.L4Rule,
	relayListeners []model.RelayListener,
	relayProvider RelayMaterialProvider,
	options serverOptions,
) (*Server, error) {
	lifetimeContext := ctx
	if options.lifetimeContext != nil {
		lifetimeContext = options.lifetimeContext
	}
	runtimeCtx, cancel := context.WithCancel(lifetimeContext)
	relayListenersByID := make(map[int]model.RelayListener, len(relayListeners))
	for _, listener := range relayListeners {
		relayListenersByID[listener.ID] = listener
	}
	if options.cache == nil {
		options.cache = model.NewCache(model.BackendCacheConfig{})
	}
	if options.egressResolver == nil {
		options.egressResolver = moduleegress.NewResolver(options.egressProfiles)
	}
	s := &Server{
		ctx:                   runtimeCtx,
		cancel:                cancel,
		cache:                 options.cache,
		now:                   time.Now,
		tcpConns:              make(map[net.Conn]int),
		udpConns:              nil,
		udpSessions:           make(map[string]*udpSession),
		udpFastSessions:       make(map[udpFastKey]*udpSession),
		udpAssociations:       make(map[string]udpProxyAssociation),
		udpPolicyLocks:        make(map[string]*udpPolicyFlowLock),
		udpReplyTimeout:       defaultUDPReplyTimeout,
		udpSessionIdleTimeout: 30 * time.Second,
		upstreamScore:         model.NewScoreStore(time.Now),
		udpPacketSem:          make(chan struct{}, udpMaxConcurrentPackets),
		tcpListeners:          nil,
		relayListenersByID:    relayListenersByID,
		relayProvider:         relayProvider,
		relayPathDialer:       relayPathDialer{provider: relayProvider},
		finalHopDialer:        options.finalHopDialer,
		egressDialer:          moduleegress.Dialer{Resolver: options.egressResolver},
		tcpDialer:             (&net.Dialer{KeepAlive: model.DefaultTCPKeepAlivePeriod}).DialContext,
		generationID:          options.generationID,
		policyEvaluator:       options.policyEvaluator,
		revokedRules:          make(map[int]struct{}),
	}
	s.sessions = newL4SessionTracker(options.generationID, options.sessionRegistrar, options.registrationReady)
	for _, rule := range rules {
		if err := ValidateRule(rule); err != nil {
			s.Close()
			return nil, err
		}
		if err := s.validateLocalEgressProfile(rule); err != nil {
			s.Close()
			return nil, err
		}
		if err := s.validateRelayChain(rule); err != nil {
			s.Close()
			return nil, err
		}
	}
	if err := validateL4RuleConflicts(rules); err != nil {
		s.Close()
		return nil, err
	}

	if err := s.registerHealth(rules); err != nil {
		s.Close()
		return nil, err
	}
	sniGroupOrder := make([]string, 0)
	sniGroups := make(map[string][]model.L4Rule)
	for _, rule := range rules {
		if isTLSSNIRule(rule) {
			key := l4BindingKey(rule)
			if _, exists := sniGroups[key]; !exists {
				sniGroupOrder = append(sniGroupOrder, key)
			}
			sniGroups[key] = append(sniGroups[key], rule)
			continue
		}

		for _, expanded := range expandL4RulePorts(rule) {
			if options.ingress != nil {
				if err := s.startGenerationRule(ctx, options.generationID, options.ingress, expanded); err != nil {
					s.Close()
					return nil, err
				}
				s.bindingKeys = append(s.bindingKeys, l4BindingKey(expanded))
				continue
			}

			switch strings.ToLower(expanded.Protocol) {
			case "tcp":
				if err := s.startTCPListener(expanded); err != nil {
					s.Close()
					return nil, err
				}
				s.bindingKeys = append(s.bindingKeys, l4BindingKey(expanded))
			case "udp":
				if err := s.startUDPListener(expanded); err != nil {
					s.Close()
					return nil, err
				}
				s.bindingKeys = append(s.bindingKeys, l4BindingKey(expanded))
			default:
				s.Close()
				return nil, fmt.Errorf("unsupported protocol %q", expanded.Protocol)
			}
		}
	}

	for _, key := range sniGroupOrder {
		router, err := buildSNIRouter(sniGroups[key], s.requiresSingleTCP)
		if err != nil {
			s.Close()
			return nil, err
		}
		if options.ingress != nil {
			if err := s.startGenerationSNIRouter(ctx, options.generationID, options.ingress, router); err != nil {
				s.Close()
				return nil, err
			}
		} else {
			if err := s.startSNITCPListener(router); err != nil {
				s.Close()
				return nil, err
			}
		}
		s.bindingKeys = append(s.bindingKeys, router.key)
	}
	if options.ingress == nil {
		s.health.Start(nil)
	}
	return s, nil
}

func (s *Server) currentTrafficBlockState() TrafficBlockState {
	if s == nil {
		return TrafficBlockState{}
	}
	return s.trafficBlockState.Load()
}

func (s *Server) SetTrafficBlockState(state TrafficBlockState) {
	if s == nil {
		return
	}
	normalized := state.Normalized()
	s.trafficBlockState.Store(normalized)
	if normalized.Blocked {
		s.abortActiveTCPConns()
	}
}

func (s *Server) abortActiveTCPConns() {
	s.tcpMu.Lock()
	if len(s.tcpConns) == 0 {
		s.tcpMu.Unlock()
		return
	}
	conns := make([]net.Conn, 0, len(s.tcpConns))
	for conn := range s.tcpConns {
		conns = append(conns, conn)
	}
	s.tcpMu.Unlock()

	for _, conn := range conns {
		relay.AbortTCP(conn)
	}
}

func (s *Server) BindingKeys() []string {
	if s == nil {
		return nil
	}
	return append([]string(nil), s.bindingKeys...)
}

func (s *Server) Close() error {
	if s == nil {
		return nil
	}
	s.closeOnce.Do(func() {
		s.health.Stop()
		s.admissionMu.Lock()
		s.admissionClosed = true
		s.admissionMu.Unlock()
		if s.cancel != nil {
			s.cancel()
		}

		s.tcpMu.Lock()
		s.closing = true
		s.tcpMu.Unlock()

		for _, ln := range s.tcpListeners {
			_ = ln.Close()
		}
		s.closeTCPConns()
		s.closeUDPSessions()
		for _, conn := range s.udpConns {
			_ = conn.Close()
		}
		s.ingressMu.Lock()
		leases := s.ingressLeases
		s.ingressLeases = nil
		s.ingressMu.Unlock()
		for _, lease := range leases {
			_ = lease.release()
		}
		s.wg.Wait()
	})
	return nil
}

func (s *Server) ruleAdmissionAllowedLocked(ruleID int) bool {
	if s == nil || s.admissionClosed {
		return false
	}
	_, revoked := s.revokedRules[ruleID]
	return !revoked
}

func (s *Server) revokeRuleAdmissions(entities map[string]struct{}) {
	if s == nil || len(entities) == 0 {
		return
	}
	s.admissionMu.Lock()
	if s.revokedRules == nil {
		s.revokedRules = make(map[int]struct{})
	}
	for entity := range entities {
		if ruleID, err := strconv.Atoi(entity); err == nil {
			s.revokedRules[ruleID] = struct{}{}
		}
	}
	s.admissionMu.Unlock()
}

func (s *Server) BeginDrain() {
	if s == nil {
		return
	}
	s.drainOnce.Do(func() {
		go func() { _ = s.Close() }()
	})
}

func (s *Server) currentTime() time.Time {
	s.runtimeOptionsMu.RLock()
	now := s.now
	s.runtimeOptionsMu.RUnlock()
	if now == nil {
		return time.Now()
	}
	return now()
}

func (s *Server) setNowForTest(now func() time.Time) {
	s.runtimeOptionsMu.Lock()
	s.now = now
	s.runtimeOptionsMu.Unlock()
}

func (s *Server) currentTCPDialer() func(context.Context, string, string) (net.Conn, error) {
	s.runtimeOptionsMu.RLock()
	dialer := s.tcpDialer
	s.runtimeOptionsMu.RUnlock()
	return dialer
}

func (s *Server) setTCPDialerForTest(dialer func(context.Context, string, string) (net.Conn, error)) {
	s.runtimeOptionsMu.Lock()
	s.tcpDialer = dialer
	s.runtimeOptionsMu.Unlock()
}

func (s *Server) currentUDPTimeouts() (time.Duration, time.Duration) {
	s.runtimeOptionsMu.RLock()
	replyTimeout := s.udpReplyTimeout
	idleTimeout := s.udpSessionIdleTimeout
	s.runtimeOptionsMu.RUnlock()
	return replyTimeout, idleTimeout
}

func (s *Server) setUDPTimeoutsForTest(replyTimeout, idleTimeout time.Duration) {
	s.runtimeOptionsMu.Lock()
	if replyTimeout > 0 {
		s.udpReplyTimeout = replyTimeout
	}
	if idleTimeout > 0 {
		s.udpSessionIdleTimeout = idleTimeout
	}
	s.runtimeOptionsMu.Unlock()
}

func (s *Server) udpSessionCount() int {
	s.udpMu.RLock()
	defer s.udpMu.RUnlock()
	return len(s.udpSessions)
}

func (s *Server) trackTCPConn(conn net.Conn, ruleID int) {
	if conn == nil {
		return
	}
	s.tcpMu.Lock()
	if s.tcpConns == nil {
		s.tcpConns = make(map[net.Conn]int)
	}
	closing := s.closing
	if !closing {
		s.tcpConns[conn] = ruleID
	}
	s.tcpMu.Unlock()

	if closing {
		conn.Close()
	}
}

func (s *Server) untrackTCPConn(conn net.Conn) {
	if conn == nil {
		return
	}
	s.tcpMu.Lock()
	defer s.tcpMu.Unlock()
	delete(s.tcpConns, conn)
}

func (s *Server) closeTCPConns() {
	s.tcpMu.Lock()
	conns := s.tcpConns
	s.tcpConns = nil
	s.tcpMu.Unlock()

	for conn := range conns {
		conn.Close()
	}
}
