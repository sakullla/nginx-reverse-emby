package relay

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

var (
	relayTimeoutMu               sync.RWMutex
	relayTimeoutNextID           uint64
	relayTimeoutOverrides        []relayTimeoutOverride
	relayDialTimeout             = 5 * time.Second
	relayHandshakeTimeout        = 5 * time.Second
	relayFrameTimeout            = 15 * time.Second
	relayIdleTimeout             = 2 * time.Minute
	defaultRelayDialTimeout      = 5 * time.Second
	defaultRelayHandshakeTimeout = 5 * time.Second
	defaultRelayFrameTimeout     = 15 * time.Second
	defaultRelayIdleTimeout      = 2 * time.Minute
)

const relayBulkSocketBufferBytes = 0

type relayTimeoutOverride struct {
	id  uint64
	cfg TimeoutConfig
}

type TimeoutConfig struct {
	DialTimeout      time.Duration
	HandshakeTimeout time.Duration
	FrameTimeout     time.Duration
	IdleTimeout      time.Duration
}

type relayTCPBufferTuner interface {
	SetReadBuffer(bytes int) error
	SetWriteBuffer(bytes int) error
}

type relayTCPNoDelayTuner interface {
	SetNoDelay(noDelay bool) error
}

type relayDialContextFunc func(ctx context.Context, network, address string) (net.Conn, error)

var relayDialContext relayDialContextFunc = func(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := newRelayTCPDialer()
	return dialer.DialContext(ctx, network, address)
}

var relayHopCache = model.NewCache(model.BackendCacheConfig{})

func newRelayTCPDialer() net.Dialer {
	var dialer net.Dialer
	dialer.SetMultipathTCP(true)
	return dialer
}

func newRelayTCPListenConfig() net.ListenConfig {
	var listenConfig net.ListenConfig
	listenConfig.SetMultipathTCP(true)
	return listenConfig
}

func ConfigureTimeouts(cfg TimeoutConfig) func() {
	relayTimeoutMu.Lock()
	relayTimeoutNextID++
	overrideID := relayTimeoutNextID
	relayTimeoutOverrides = append(relayTimeoutOverrides, relayTimeoutOverride{id: overrideID, cfg: cfg})
	applyRelayTimeoutOverridesLocked()
	relayTimeoutMu.Unlock()

	return func() {
		relayTimeoutMu.Lock()
		for i, override := range relayTimeoutOverrides {
			if override.id != overrideID {
				continue
			}
			relayTimeoutOverrides = append(relayTimeoutOverrides[:i], relayTimeoutOverrides[i+1:]...)
			break
		}
		applyRelayTimeoutOverridesLocked()
		relayTimeoutMu.Unlock()
	}
}

func applyRelayTimeoutOverridesLocked() {
	relayDialTimeout = defaultRelayDialTimeout
	relayHandshakeTimeout = defaultRelayHandshakeTimeout
	relayFrameTimeout = defaultRelayFrameTimeout
	relayIdleTimeout = defaultRelayIdleTimeout
	for _, override := range relayTimeoutOverrides {
		if override.cfg.DialTimeout > 0 {
			relayDialTimeout = override.cfg.DialTimeout
		}
		if override.cfg.HandshakeTimeout > 0 {
			relayHandshakeTimeout = override.cfg.HandshakeTimeout
		}
		if override.cfg.FrameTimeout > 0 {
			relayFrameTimeout = override.cfg.FrameTimeout
		}
		if override.cfg.IdleTimeout > 0 {
			relayIdleTimeout = override.cfg.IdleTimeout
		}
	}
}

func dialTCP(ctx context.Context, address string) (net.Conn, error) {
	return dialTCPWithTuning(ctx, address, false)
}

func dialRelayTCP(ctx context.Context, address string) (net.Conn, error) {
	return dialTCPWithTuning(ctx, address, true)
}

func dialTCPWithTuning(ctx context.Context, address string, tuneBuffers bool) (net.Conn, error) {
	dialTimeout := getRelayDialTimeout()
	dialCtx, cancel := context.WithTimeout(ctx, dialTimeout)
	defer cancel()

	var (
		conn net.Conn
		err  error
	)
	if tuneBuffers {
		conn, err = dialRelayHopTCP(dialCtx, address)
	} else {
		conn, err = relayDialContext(dialCtx, "tcp", address)
	}
	if err != nil {
		return nil, err
	}
	if tuneBuffers {
		tuneBulkRelayConn(conn)
	}
	return conn, nil
}

func dialRelayHopTCP(ctx context.Context, address string) (net.Conn, error) {
	candidates, err := resolveRelayHopCandidates(ctx, address)
	if err != nil {
		return nil, err
	}
	candidates = relayHopCandidatesAvailableForDial(candidates)

	var lastErr error
	for i, candidate := range candidates {
		attemptCtx, cancel := relayHopAttemptContext(ctx, len(candidates)-i)
		start := time.Now()
		conn, err := relayDialContext(attemptCtx, "tcp", candidate.Address)
		cancel()
		if err != nil {
			// Judge cancellation against the caller context: a per-candidate
			// sub-timeout expiring while the caller is still waiting is a real
			// candidate failure and must feed backoff, otherwise a blackholed
			// address (e.g. broken IPv6 behind a domain) is retried first on
			// every new tunnel dial.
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

// relayHopAttemptContext splits the remaining dial budget evenly across the
// candidates that have not been tried yet, so one stalled candidate cannot
// consume the entire window and starve the rest.
func relayHopAttemptContext(ctx context.Context, remainingCandidates int) (context.Context, context.CancelFunc) {
	if remainingCandidates <= 1 {
		return context.WithCancel(ctx)
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return context.WithCancel(ctx)
	}
	share := time.Until(deadline) / time.Duration(remainingCandidates)
	if share <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, share)
}

func relayHopCandidatesAvailableForDial(candidates []model.Candidate) []model.Candidate {
	if len(candidates) <= 1 {
		return candidates
	}
	available := make([]model.Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if !relayHopCandidateInBackoff(candidate.Address) {
			available = append(available, candidate)
		}
	}
	if len(available) == 0 {
		return candidates
	}
	return available
}

func resolveRelayHopCandidates(ctx context.Context, address string) ([]model.Candidate, error) {
	cache := relayHopCache
	if cache == nil {
		return []model.Candidate{{Address: address}}, nil
	}

	host, portText, err := net.SplitHostPort(address)
	if err != nil {
		return []model.Candidate{{Address: address}}, nil
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port <= 0 || port > 65535 {
		return []model.Candidate{{Address: address}}, nil
	}

	candidates, err := cache.Resolve(ctx, model.Endpoint{Host: host, Port: port})
	if err != nil {
		return nil, err
	}
	return cache.PreferResolvedCandidatesLatencyOnly(candidates), nil
}

func relayHopCandidateInBackoff(address string) bool {
	cache := relayHopCache
	return cache != nil && cache.IsInBackoff(address)
}

func relayHopMarkFailure(address string) {
	if cache := relayHopCache; cache != nil {
		cache.MarkFailure(address)
	}
}

func relayHopObserveSuccess(address string, latency time.Duration) {
	if cache := relayHopCache; cache != nil {
		cache.ObserveTransferSuccess(address, latency, 0, 0)
	}
}

func handshakeTLS(ctx context.Context, conn *tls.Conn) error {
	handshakeTimeout := getRelayHandshakeTimeout()
	handshakeCtx, cancel := context.WithTimeout(ctx, handshakeTimeout)
	defer cancel()

	return withConnDeadline(conn, handshakeTimeout, func() error {
		return conn.HandshakeContext(handshakeCtx)
	})
}

func withFrameDeadline(conn net.Conn, fn func() error) error {
	return withConnDeadline(conn, getRelayFrameTimeout(), fn)
}

// Opening a path waits for downstream TCP/TLS handshakes and their open
// acknowledgements as well as the first hop's acknowledgement. A single frame
// budget cannot cover a cold multi-hop path on a high-latency network.
func relayOpenTimeout(remainingHops int) time.Duration {
	relayTimeoutMu.RLock()
	defer relayTimeoutMu.RUnlock()
	return relayFrameTimeout + time.Duration(remainingHops)*(relayDialTimeout+relayHandshakeTimeout+relayFrameTimeout)
}

func withWriteDeadline(conn net.Conn, timeout time.Duration, fn func() error) error {
	if timeout <= 0 {
		return fn()
	}
	if conn != nil {
		_ = conn.SetWriteDeadline(time.Now().Add(timeout))
		defer conn.SetWriteDeadline(time.Time{})
	}
	return fn()
}

func withConnDeadline(conn net.Conn, timeout time.Duration, fn func() error) error {
	if timeout <= 0 {
		return fn()
	}
	if conn != nil {
		_ = conn.SetDeadline(time.Now().Add(timeout))
		defer conn.SetDeadline(time.Time{})
	}
	return fn()
}

func wrapIdleConn(conn net.Conn) net.Conn {
	idleTimeout := getRelayIdleTimeout()
	if idleTimeout <= 0 || conn == nil {
		return conn
	}
	return &idleDeadlineConn{Conn: conn, timeout: idleTimeout}
}

type idleDeadlineConn struct {
	net.Conn
	timeout time.Duration
}

func (c *idleDeadlineConn) Read(p []byte) (int, error) {
	_ = c.Conn.SetReadDeadline(time.Now().Add(c.timeout))
	return c.Conn.Read(p)
}

func (c *idleDeadlineConn) Write(p []byte) (int, error) {
	_ = c.Conn.SetWriteDeadline(time.Now().Add(c.timeout))
	return c.Conn.Write(p)
}

func (c *idleDeadlineConn) ReadFrom(r io.Reader) (int64, error) {
	return c.ReadFromWithProgress(r, nil)
}

func (c *idleDeadlineConn) ReadFromWithProgress(r io.Reader, onWritten func(int64)) (int64, error) {
	if stream, ok := c.Conn.(*tlsTCPLogicalStream); ok {
		// Ordinary Write set an absolute inactivity deadline. The streaming
		// writer now renews its own idle budget on every record of progress.
		_ = stream.SetWriteDeadline(time.Time{})
		return stream.ReadFromWithProgress(r, onWritten)
	}

	buf := tlsTCPBulkBufferPool.Get().([]byte)
	defer tlsTCPBulkBufferPool.Put(buf)

	var total int64
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			written, writeErr := c.Write(buf[:n])
			total += int64(written)
			if written > 0 && onWritten != nil {
				onWritten(int64(written))
			}
			if writeErr != nil {
				return total, writeErr
			}
			if written != n {
				return total, io.ErrShortWrite
			}
		}
		if readErr == io.EOF {
			return total, nil
		}
		if readErr != nil {
			return total, readErr
		}
	}
}

func (c *idleDeadlineConn) WriteTo(w io.Writer) (int64, error) {
	if stream, ok := c.Conn.(*tlsTCPLogicalStream); ok {
		return stream.WriteTo(w)
	}
	if dst, ok := w.(*idleDeadlineConn); ok {
		if _, ok := dst.Conn.(*tlsTCPLogicalStream); ok {
			return dst.ReadFromWithProgress(c, nil)
		}
	}

	buf := tlsTCPBulkBufferPool.Get().([]byte)
	defer tlsTCPBulkBufferPool.Put(buf)

	var total int64
	for {
		n, readErr := c.Read(buf)
		if n > 0 {
			written, writeErr := w.Write(buf[:n])
			total += int64(written)
			if writeErr != nil {
				return total, writeErr
			}
			if written != n {
				return total, io.ErrShortWrite
			}
		}
		if readErr == io.EOF {
			return total, nil
		}
		if readErr != nil {
			return total, readErr
		}
	}
}

func (c *idleDeadlineConn) CloseWrite() error {
	if closer, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return c.Conn.Close()
}

func (c *idleDeadlineConn) CloseRead() error {
	if closer, ok := c.Conn.(interface{ CloseRead() error }); ok {
		return closer.CloseRead()
	}
	return nil
}

func getRelayDialTimeout() time.Duration {
	relayTimeoutMu.RLock()
	defer relayTimeoutMu.RUnlock()
	return relayDialTimeout
}

func getRelayHandshakeTimeout() time.Duration {
	relayTimeoutMu.RLock()
	defer relayTimeoutMu.RUnlock()
	return relayHandshakeTimeout
}

func getRelayFrameTimeout() time.Duration {
	relayTimeoutMu.RLock()
	defer relayTimeoutMu.RUnlock()
	return relayFrameTimeout
}

func getRelayIdleTimeout() time.Duration {
	relayTimeoutMu.RLock()
	defer relayTimeoutMu.RUnlock()
	return relayIdleTimeout
}

func tuneBulkRelayConn(conn any) {
	if tuner, ok := conn.(relayTCPNoDelayTuner); ok {
		_ = tuner.SetNoDelay(true)
	}
	if relayBulkSocketBufferBytes <= 0 {
		return
	}
	tuner, ok := conn.(relayTCPBufferTuner)
	if !ok {
		return
	}
	_ = tuner.SetReadBuffer(relayBulkSocketBufferBytes)
	_ = tuner.SetWriteBuffer(relayBulkSocketBufferBytes)
}
