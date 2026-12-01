package relay

import (
	"context"
	"fmt"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"net"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type finalHopSelectorConfig struct {
	Resolver       model.Resolver
	Now            func() time.Time
	RandomIntn     func(int) int
	FinalHopDialer FinalHopDialer
}

type finalHopSelector struct {
	cache          *model.Cache
	now            func() time.Time
	finalHopDialer FinalHopDialer
}

func newFinalHopSelector(cfg finalHopSelectorConfig) *finalHopSelector {
	cache := model.NewCache(model.BackendCacheConfig{
		Resolver:   cfg.Resolver,
		Now:        cfg.Now,
		RandomIntn: cfg.RandomIntn,
	})
	nowFn := cfg.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	return &finalHopSelector{cache: cache, now: nowFn, finalHopDialer: cfg.FinalHopDialer}
}

func (s *finalHopSelector) resolvedCandidates(ctx context.Context, target string) ([]model.Candidate, error) {
	host, portText, err := net.SplitHostPort(target)
	if err != nil {
		return nil, fmt.Errorf("invalid relay target %q: %w", target, err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		return nil, fmt.Errorf("invalid relay target %q: %w", target, err)
	}
	var resolved []model.Candidate
	if literal, address := literalHostCandidate(host, port); literal {
		resolved = []model.Candidate{{Address: address}}
	} else {
		resolved, err = s.cache.Resolve(ctx, model.Endpoint{Host: host, Port: port})
		if err != nil {
			return nil, err
		}
		resolved = s.cache.PreferResolvedCandidatesLatencyOnly(resolved)
	}

	filtered := make([]model.Candidate, 0, len(resolved))
	for _, candidate := range resolved {
		if s.cache.IsInBackoff(candidate.Address) {
			continue
		}
		filtered = append(filtered, candidate)
	}
	if len(filtered) == 0 {
		return nil, fmt.Errorf("no healthy relay target candidates for %s", target)
	}
	return filtered, nil
}

func literalHostCandidate(host string, port int) (bool, string) {
	trimmedHost := strings.TrimSpace(host)
	if ip := net.ParseIP(trimmedHost); ip != nil {
		return true, net.JoinHostPort(ip.String(), strconv.Itoa(port))
	}
	if zoneIndex := strings.LastIndex(trimmedHost, "%"); zoneIndex > 0 {
		if ip := net.ParseIP(trimmedHost[:zoneIndex]); ip != nil && ip.To4() == nil {
			return true, net.JoinHostPort(trimmedHost, strconv.Itoa(port))
		}
	}
	return false, ""
}

func (s *finalHopSelector) dialTCP(ctx context.Context, target string, options DialOptions) (net.Conn, string, error) {
	if s.finalHopDialer == nil {
		if err := rejectUnresolvedEgressProfile(options); err != nil {
			return nil, "", err
		}
	}
	candidates, err := s.resolvedCandidates(ctx, target)
	if err != nil {
		return nil, "", err
	}

	var lastErr error
	lastAddress := ""
	for _, candidate := range candidates {
		start := s.now()
		lastAddress = candidate.Address
		conn, err := s.dialFinalHopTCP(ctx, candidate.Address, options)
		if err != nil {
			s.cache.MarkFailure(candidate.Address)
			lastErr = err
			continue
		}
		s.cache.ObserveTransferSuccess(candidate.Address, s.now().Sub(start), 0, 0)
		return conn, candidate.Address, nil
	}
	return nil, lastAddress, lastErr
}

func (s *finalHopSelector) dialFinalHopTCP(ctx context.Context, address string, options DialOptions) (net.Conn, error) {
	if options.EgressProfileID != nil && *options.EgressProfileID > 0 {
		if s.finalHopDialer == nil {
			return nil, rejectUnresolvedEgressProfile(options)
		}
		return s.finalHopDialer.DialTCP(ctx, address, options.EgressProfileID)
	}
	if options.SingleOpen && runtime.GOOS == "linux" {
		// A Linux MPTCP meta-socket can report EOF on the final subflow
		// reset. This leg is an ordinary single target TCP connection.
		var dialer net.Dialer
		dialer.SetMultipathTCP(false)
		ctx, cancel := context.WithTimeout(ctx, getRelayDialTimeout())
		defer cancel()
		return dialer.DialContext(ctx, "tcp", address)
	}
	return dialTCP(ctx, address)
}

type observedUDPPeer struct {
	udpPacketPeer
	selector          *finalHopSelector
	address           string
	openedAt          time.Time
	firstReplyTimeout time.Duration
	success           sync.Once
	failure           sync.Once
	hasSucceeded      atomic.Bool
	localClosed       atomic.Bool
}

func (p *observedUDPPeer) Close() error {
	p.localClosed.Store(true)
	return p.udpPacketPeer.Close()
}

func (p *observedUDPPeer) WritePacket(payload []byte) error {
	if !p.hasSucceeded.Load() && p.firstReplyTimeout > 0 {
		_ = p.udpPacketPeer.SetReadDeadline(time.Now().Add(p.firstReplyTimeout))
	}
	if err := p.udpPacketPeer.WritePacket(payload); err != nil {
		p.failure.Do(func() { p.selector.cache.MarkFailure(p.address) })
		return err
	}
	return nil
}

func (p *observedUDPPeer) ReadPacket() ([]byte, error) {
	payload, err := p.udpPacketPeer.ReadPacket()
	if err != nil {
		if !p.hasSucceeded.Load() && !p.localClosed.Load() {
			p.failure.Do(func() { p.selector.cache.MarkFailure(p.address) })
		}
		return nil, err
	}
	p.hasSucceeded.Store(true)
	if p.firstReplyTimeout > 0 {
		_ = p.udpPacketPeer.SetReadDeadline(time.Time{})
	}
	p.success.Do(func() {
		p.selector.cache.ObserveTransferSuccess(p.address, p.selector.now().Sub(p.openedAt), 0, 0)
	})
	return payload, nil
}

func (s *finalHopSelector) openUDPPeer(ctx context.Context, target string, options DialOptions) (udpPacketPeer, string, error) {
	if s.finalHopDialer == nil {
		if err := rejectUnresolvedEgressProfile(options); err != nil {
			return nil, "", err
		}
	}
	candidates, err := s.resolvedCandidates(ctx, target)
	if err != nil {
		return nil, "", err
	}

	var lastErr error
	for _, candidate := range candidates {
		peer, err := s.openFinalHopUDPPeer(ctx, candidate.Address, options)
		if err != nil {
			s.cache.MarkFailure(candidate.Address)
			lastErr = err
			continue
		}
		return &observedUDPPeer{
			udpPacketPeer:     peer,
			selector:          s,
			address:           candidate.Address,
			openedAt:          s.now(),
			firstReplyTimeout: getRelayFrameTimeout(),
		}, candidate.Address, nil
	}
	return nil, "", lastErr
}

func (s *finalHopSelector) openFinalHopUDPPeer(ctx context.Context, address string, options DialOptions) (udpPacketPeer, error) {
	if options.EgressProfileID != nil && *options.EgressProfileID > 0 {
		if s.finalHopDialer == nil {
			return nil, rejectUnresolvedEgressProfile(options)
		}
		return s.finalHopDialer.OpenUDP(ctx, address, options.EgressProfileID)
	}
	addr, err := net.ResolveUDPAddr("udp", address)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return nil, err
	}
	model.TuneUDPBuffers(conn)
	return newUDPSocketPeer(conn), nil
}

func rejectUnresolvedEgressProfile(options DialOptions) error {
	if options.EgressProfileID == nil || *options.EgressProfileID <= 0 {
		return nil
	}
	return fmt.Errorf("egress profile %d resolver is not wired for relay final hop", *options.EgressProfileID)
}
