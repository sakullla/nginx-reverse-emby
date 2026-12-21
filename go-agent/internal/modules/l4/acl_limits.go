package l4

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
)

const (
	maxL4IPACLCIDRs         = 64
	maxL4TrustedPeers       = 64
	maxL4ConnectionsLimit   = 1000000
	maxL4IdleTimeoutSeconds = 86400
)

func validateL4RuleTuning(tuning model.L4Tuning) error {
	if len(tuning.ProxyProtocol.TrustedPeers) > maxL4TrustedPeers {
		return fmt.Errorf("proxy_protocol trusted_peers exceeds limit of %d", maxL4TrustedPeers)
	}
	for _, entry := range tuning.ProxyProtocol.TrustedPeers {
		if _, err := parseL4CIDRPrefix(entry); err != nil {
			return fmt.Errorf("proxy_protocol trusted_peers: %w", err)
		}
	}
	if tuning.IPACL != nil {
		if len(tuning.IPACL.AllowCIDRs) > maxL4IPACLCIDRs {
			return fmt.Errorf("ip_acl allow_cidrs exceeds limit of %d", maxL4IPACLCIDRs)
		}
		if len(tuning.IPACL.DenyCIDRs) > maxL4IPACLCIDRs {
			return fmt.Errorf("ip_acl deny_cidrs exceeds limit of %d", maxL4IPACLCIDRs)
		}
		for _, entry := range tuning.IPACL.AllowCIDRs {
			if _, err := parseL4CIDRPrefix(entry); err != nil {
				return fmt.Errorf("ip_acl allow_cidrs: %w", err)
			}
		}
		for _, entry := range tuning.IPACL.DenyCIDRs {
			if _, err := parseL4CIDRPrefix(entry); err != nil {
				return fmt.Errorf("ip_acl deny_cidrs: %w", err)
			}
		}
	}
	if tuning.Limits != nil {
		if tuning.Limits.MaxConnections < 0 || tuning.Limits.MaxConnections > maxL4ConnectionsLimit {
			return fmt.Errorf("limits max_connections must be between 0 and %d", maxL4ConnectionsLimit)
		}
		if tuning.Limits.IdleTimeoutSeconds < 0 || tuning.Limits.IdleTimeoutSeconds > maxL4IdleTimeoutSeconds {
			return fmt.Errorf("limits idle_timeout_seconds must be between 0 and %d", maxL4IdleTimeoutSeconds)
		}
	}
	return nil
}

func parseL4CIDRPrefix(raw string) (netip.Prefix, error) {
	value := strings.TrimSpace(raw)
	if value == "" || strings.ContainsAny(value, "\r\n\x00 \t") {
		return netip.Prefix{}, fmt.Errorf("invalid IP/CIDR %q", raw)
	}
	if prefix, err := netip.ParsePrefix(value); err == nil {
		addr := prefix.Addr().Unmap()
		bits := prefix.Bits()
		if prefix.Addr().Is4In6() && bits >= 96 {
			bits -= 96
		}
		masked := netip.PrefixFrom(addr, bits).Masked()
		if !masked.IsValid() {
			return netip.Prefix{}, fmt.Errorf("invalid CIDR %q", raw)
		}
		return masked, nil
	}
	addr, err := netip.ParseAddr(value)
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("invalid IP/CIDR %q", raw)
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}

func extractNetIPAddr(addr net.Addr) (netip.Addr, bool) {
	if addr == nil {
		return netip.Addr{}, false
	}
	switch typed := addr.(type) {
	case *net.TCPAddr:
		if typed == nil || typed.IP == nil {
			return netip.Addr{}, false
		}
		parsed, ok := netip.AddrFromSlice(typed.IP)
		if !ok {
			return netip.Addr{}, false
		}
		return parsed.Unmap(), true
	case *net.UDPAddr:
		if typed == nil || typed.IP == nil {
			return netip.Addr{}, false
		}
		parsed, ok := netip.AddrFromSlice(typed.IP)
		if !ok {
			return netip.Addr{}, false
		}
		return parsed.Unmap(), true
	default:
		host, _, err := net.SplitHostPort(strings.TrimSpace(addr.String()))
		if err != nil {
			host = strings.TrimSpace(addr.String())
		}
		parsed, err := netip.ParseAddr(host)
		if err != nil {
			return netip.Addr{}, false
		}
		return parsed.Unmap(), true
	}
}

func (s *Server) allowClientIPAddrPort(rule model.L4Rule, peer netip.AddrPort) bool {
	acl := rule.Tuning.IPACL
	if acl == nil || (len(acl.AllowCIDRs) == 0 && len(acl.DenyCIDRs) == 0) {
		return true
	}
	if !peer.IsValid() {
		return false
	}
	clientIP := peer.Addr().Unmap()
	for _, raw := range acl.DenyCIDRs {
		prefix, err := parseL4CIDRPrefix(raw)
		if err != nil {
			return false
		}
		if prefix.Contains(clientIP) {
			return false
		}
	}
	if len(acl.AllowCIDRs) == 0 {
		return true
	}
	for _, raw := range acl.AllowCIDRs {
		prefix, err := parseL4CIDRPrefix(raw)
		if err != nil {
			return false
		}
		if prefix.Contains(clientIP) {
			return true
		}
	}
	return false
}

// allowClientIP evaluates inline IP ACL rules. Deny rules take precedence over
// Allow rules. When ProxyProtocol decode is enabled and the physical peer is in
// TrustedPeers, the decoded source IP is evaluated; otherwise the physical peer
// IP is evaluated. Unparseable source addresses fail closed when ACL is active.
func (s *Server) allowClientIP(rule model.L4Rule, physicalAddr net.Addr, proxyMetadata *proxyInfo) bool {
	acl := rule.Tuning.IPACL
	if acl == nil || (len(acl.AllowCIDRs) == 0 && len(acl.DenyCIDRs) == 0) {
		return true
	}

	effectiveAddr := physicalAddr
	if proxyMetadata != nil && proxyMetadata.Source != nil && rule.Tuning.ProxyProtocol.Decode {
		allowlist, err := policy.NewTrustedPeerAllowlist(rule.Tuning.ProxyProtocol.TrustedPeers)
		if err != nil {
			return false
		}
		if allowlist.Contains(physicalAddr) {
			effectiveAddr = proxyMetadata.Source
		}
	}

	clientIP, ok := extractNetIPAddr(effectiveAddr)
	if !ok {
		return false
	}

	for _, raw := range acl.DenyCIDRs {
		prefix, err := parseL4CIDRPrefix(raw)
		if err != nil {
			return false
		}
		if prefix.Contains(clientIP) {
			return false
		}
	}
	if len(acl.AllowCIDRs) == 0 {
		return true
	}
	for _, raw := range acl.AllowCIDRs {
		prefix, err := parseL4CIDRPrefix(raw)
		if err != nil {
			return false
		}
		if prefix.Contains(clientIP) {
			return true
		}
	}
	return false
}

func l4RuleLimitKey(rule model.L4Rule) string {
	if rule.ID > 0 {
		return "id:" + strconv.Itoa(rule.ID)
	}
	return l4BindingKey(rule)
}

func (s *Server) ruleConnCounter(rule model.L4Rule) *atomic.Int64 {
	key := l4RuleLimitKey(rule)
	s.ruleLimitMu.Lock()
	defer s.ruleLimitMu.Unlock()
	if s.ruleConnCounts == nil {
		s.ruleConnCounts = make(map[string]*atomic.Int64)
	}
	counter := s.ruleConnCounts[key]
	if counter == nil {
		counter = &atomic.Int64{}
		s.ruleConnCounts[key] = counter
	}
	return counter
}

func (s *Server) tryAcquireRuleConnection(rule model.L4Rule) (func(), bool) {
	if rule.Tuning.Limits == nil || rule.Tuning.Limits.MaxConnections <= 0 {
		return func() {}, true
	}
	limit := int64(rule.Tuning.Limits.MaxConnections)
	counter := s.ruleConnCounter(rule)
	for {
		current := counter.Load()
		if current >= limit {
			return nil, false
		}
		if counter.CompareAndSwap(current, current+1) {
			var once sync.Once
			return func() {
				once.Do(func() {
					counter.Add(-1)
				})
			}, true
		}
	}
}

func l4RuleIdleTimeout(rule model.L4Rule) time.Duration {
	if rule.Tuning.Limits == nil || rule.Tuning.Limits.IdleTimeoutSeconds <= 0 {
		return 0
	}
	return time.Duration(rule.Tuning.Limits.IdleTimeoutSeconds) * time.Second
}

func copyBidirectionalTCPFromWithIdleTimeout(client net.Conn, clientSource io.Reader, upstream net.Conn, recorder *traffic.Recorder, idleTimeout time.Duration) (int64, int64) {
	return copyBidirectionalTCPFromWithIdleTimeoutAndAbort(client, clientSource, upstream, recorder, idleTimeout, nil)
}

func copyBidirectionalTCPFromWithIdleTimeoutAndAbort(client net.Conn, clientSource io.Reader, upstream net.Conn, recorder *traffic.Recorder, idleTimeout time.Duration, shouldAbort func() bool) (int64, int64) {
	if idleTimeout <= 0 {
		return copyBidirectionalTCPFromWithAbort(client, clientSource, upstream, recorder, shouldAbort)
	}
	recorder = l4RecorderOrAggregate(recorder)
	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())

	copySide := func(dst, src net.Conn, reader io.Reader, inbound bool) int64 {
		n, err := copyL4TCPWithIdleTimeoutAndAbort(dst, src, reader, inbound, recorder, idleTimeout, &lastActivity, shouldAbort)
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

	done := make(chan struct{})
	var bytesIn, bytesOut int64
	go func() {
		bytesIn = copySide(upstream, client, clientSource, true)
		close(done)
	}()
	bytesOut = copySide(client, upstream, upstream, false)
	<-done
	recorder.Flush()
	return bytesIn, bytesOut
}

func copyL4TCPWithIdleTimeout(
	dst net.Conn,
	src net.Conn,
	reader io.Reader,
	rxDirection bool,
	recorder *traffic.Recorder,
	idleTimeout time.Duration,
	lastActivity *atomic.Int64,
) (int64, error) {
	return copyL4TCPWithIdleTimeoutAndAbort(dst, src, reader, rxDirection, recorder, idleTimeout, lastActivity, nil)
}

func copyL4TCPWithIdleTimeoutAndAbort(
	dst net.Conn,
	src net.Conn,
	reader io.Reader,
	rxDirection bool,
	recorder *traffic.Recorder,
	idleTimeout time.Duration,
	lastActivity *atomic.Int64,
	shouldAbort func() bool,
) (int64, error) {
	direction := traffic.DirectionTX
	if rxDirection {
		direction = traffic.DirectionRX
	}
	wrapped := traffic.NewTrafficWriterFlushBelow(dst, direction, l4RecorderOrAggregate(recorder), 32*1024)
	if reader == src && traffic.TCPZeroCopySupported() {
		if dstTCP, ok := dst.(*net.TCPConn); ok {
			if srcTCP, ok := src.(*net.TCPConn); ok {
				return traffic.CopyTCPZeroCopyWithIdleTimeout(dstTCP, srcTCP, idleTimeout, lastActivity, wrapped, shouldAbort)
			}
		}
	}

	bufPtr := traffic.GetCopyBuffer()
	defer traffic.PutCopyBuffer(bufPtr)
	buf := *bufPtr
	var total int64
	for {
		if shouldAbort != nil && shouldAbort() {
			return total, traffic.ErrTrafficBlocked
		}
		last := time.Unix(0, lastActivity.Load())
		deadline := last.Add(idleTimeout)
		if !deadline.After(time.Now()) {
			deadline = time.Now().Add(time.Millisecond)
		}
		_ = src.SetReadDeadline(deadline)
		n, readErr := reader.Read(buf)
		if n > 0 {
			if shouldAbort != nil && shouldAbort() {
				return total, traffic.ErrTrafficBlocked
			}
			lastActivity.Store(time.Now().UnixNano())
			_ = dst.SetWriteDeadline(time.Now().Add(idleTimeout))
			written, writeErr := wrapped.Write(buf[:n])
			total += int64(written)
			if writeErr != nil {
				return total, writeErr
			}
			if written != n {
				return total, io.ErrShortWrite
			}
			lastActivity.Store(time.Now().UnixNano())
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				_ = src.SetReadDeadline(time.Time{})
				_ = dst.SetWriteDeadline(time.Time{})
				wrapped.FlushTraffic()
				return total, nil
			}
			var netErr net.Error
			if errors.As(readErr, &netErr) && netErr.Timeout() {
				if time.Since(time.Unix(0, lastActivity.Load())) < idleTimeout {
					continue
				}
			}
			wrapped.FlushTraffic()
			return total, readErr
		}
	}
}
