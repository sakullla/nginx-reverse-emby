package ingress

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/moduleutil"
)

type StreamStats struct {
	Accepted uint64
	Dropped  uint64
}

type StreamEndpoint struct {
	generation string
	broker     *StreamBroker
	listener   *moduleutil.VirtualListener
	closeOnce  sync.Once
	closeErr   error

	dispatchMu      sync.Mutex
	dispatchIdle    *sync.Cond
	pendingDispatch int
	acknowledgeOnIO atomic.Bool
}

type pendingStreamConn struct {
	net.Conn
	endpoint *StreamEndpoint
	once     sync.Once
}

type StreamEndpointSelector func() *StreamEndpoint

type streamEndpointSelector struct {
	selectEndpoint StreamEndpointSelector
}

func (e *StreamEndpoint) Generation() string {
	if e == nil {
		return ""
	}
	return e.generation
}

func (e *StreamEndpoint) Accept() (net.Conn, error) {
	return e.listener.Accept()
}
func (e *StreamEndpoint) Addr() net.Addr { return e.listener.Addr() }

// WaitPendingDispatch waits until every physical connection already assigned
// to this generation has been accepted by its virtual listener.
func (e *StreamEndpoint) WaitPendingDispatch() bool {
	if e == nil {
		return false
	}
	e.dispatchMu.Lock()
	hadPending := e.pendingDispatch > 0
	for e.pendingDispatch > 0 {
		e.dispatchIdle.Wait()
	}
	e.dispatchMu.Unlock()
	return hadPending
}

// DeferDispatchAcknowledgement keeps dispatch ownership pending until the
// protocol server explicitly acknowledges the accepted connection.
func (e *StreamEndpoint) DeferDispatchAcknowledgement() {
	if e != nil {
		e.acknowledgeOnIO.Store(false)
	}
}

func (e *StreamEndpoint) trackDispatch(conn net.Conn) *pendingStreamConn {
	e.dispatchMu.Lock()
	e.pendingDispatch++
	e.dispatchMu.Unlock()
	return &pendingStreamConn{Conn: conn, endpoint: e}
}

func (e *StreamEndpoint) finishDispatch() {
	e.dispatchMu.Lock()
	if e.pendingDispatch > 0 {
		e.pendingDispatch--
		if e.pendingDispatch == 0 {
			e.dispatchIdle.Broadcast()
		}
	}
	e.dispatchMu.Unlock()
}

func (c *pendingStreamConn) accepted() {
	if c == nil {
		return
	}
	c.once.Do(func() {
		if c.endpoint != nil {
			c.endpoint.finishDispatch()
		}
	})
}

func (c *pendingStreamConn) AcknowledgeStreamDispatch() { c.accepted() }

// SyscallConn preserves queued TCP reads through generation dispatch. As with
// Read, taking ownership for socket I/O acknowledges dispatch unless deferred.
func (c *pendingStreamConn) SyscallConn() (syscall.RawConn, error) {
	socket, ok := c.Conn.(syscall.Conn)
	if !ok {
		return nil, errors.New("stream connection has no raw socket")
	}
	raw, err := socket.SyscallConn()
	if err == nil && (c.endpoint == nil || c.endpoint.acknowledgeOnIO.Load()) {
		c.accepted()
	}
	return raw, err
}

func (c *pendingStreamConn) Read(p []byte) (int, error) {
	if c.endpoint == nil || c.endpoint.acknowledgeOnIO.Load() {
		c.accepted()
	}
	return c.Conn.Read(p)
}

func (c *pendingStreamConn) Write(p []byte) (int, error) {
	if c.endpoint == nil || c.endpoint.acknowledgeOnIO.Load() {
		c.accepted()
	}
	return c.Conn.Write(p)
}

// Preserve the socket's directional close and abort semantics through the
// generation wrapper, including while dispatch acknowledgement is deferred.
func (c *pendingStreamConn) CloseWrite() error {
	if closer, ok := c.Conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return c.Close()
}

func (c *pendingStreamConn) CloseRead() error {
	if closer, ok := c.Conn.(interface{ CloseRead() error }); ok {
		return closer.CloseRead()
	}
	return nil
}

func (c *pendingStreamConn) SetLinger(seconds int) error {
	if socket, ok := c.Conn.(interface{ SetLinger(int) error }); ok {
		return socket.SetLinger(seconds)
	}
	return errors.ErrUnsupported
}

func (c *pendingStreamConn) Close() error {
	if c == nil {
		return nil
	}
	c.accepted()
	if c.Conn == nil {
		return nil
	}
	return c.Conn.Close()
}

func (e *StreamEndpoint) Close() error {
	if e == nil {
		return nil
	}
	e.closeOnce.Do(func() {
		if e.broker != nil {
			e.broker.removeEndpoint(e)
		}
		e.closeErr = e.listener.Close()
	})
	return e.closeErr
}

type StreamBroker struct {
	listener       net.Listener
	defaultBacklog int
	active         atomic.Pointer[StreamEndpoint]
	selector       atomic.Pointer[streamEndpointSelector]
	accepted       atomic.Uint64
	dropped        atomic.Uint64

	mu                  sync.Mutex
	endpoints           map[*StreamEndpoint]struct{}
	closed              chan struct{}
	shutdownOnce        sync.Once
	shutdownErr         error
	wg                  sync.WaitGroup
	beforeStreamDeliver func(*StreamEndpoint)
	processRegistry     *ProcessStreamRegistry
	processID           string
}

func ListenStream(ctx context.Context, network, address string, backlog int) (*StreamBroker, error) {
	listener, err := (&net.ListenConfig{}).Listen(ctx, network, address)
	if err != nil {
		return nil, err
	}
	broker := NewStreamBroker(listener)
	broker.defaultBacklog = normalizeBacklog(backlog)
	return broker, nil
}

func NewStreamBroker(listener net.Listener) *StreamBroker {
	return newStreamBroker(listener, true)
}

func newStreamBroker(listener net.Listener, active bool) *StreamBroker {
	if listener == nil {
		return nil
	}
	listener = newProcessStreamListener(listener, active)
	broker := &StreamBroker{
		listener:       listener,
		defaultBacklog: 1,
		endpoints:      make(map[*StreamEndpoint]struct{}),
		closed:         make(chan struct{}),
	}
	broker.wg.Add(1)
	go broker.acceptLoop()
	return broker
}

func (b *StreamBroker) NewEndpoint(generation string, backlog int) *StreamEndpoint {
	if b == nil {
		return nil
	}
	if backlog < 1 {
		backlog = b.defaultBacklog
	}
	endpoint := &StreamEndpoint{
		generation: generation,
		broker:     b,
		listener:   moduleutil.NewVirtualListener(b.Addr(), backlog),
	}
	endpoint.dispatchIdle = sync.NewCond(&endpoint.dispatchMu)
	endpoint.acknowledgeOnIO.Store(true)
	b.mu.Lock()
	select {
	case <-b.closed:
		b.mu.Unlock()
		_ = endpoint.listener.Close()
		return nil
	default:
	}
	b.endpoints[endpoint] = struct{}{}
	b.mu.Unlock()
	return endpoint
}

func normalizeBacklog(backlog int) int {
	if backlog < 1 {
		return 1
	}
	return backlog
}

func (b *StreamBroker) Activate(endpoint *StreamEndpoint) (*StreamEndpoint, error) {
	if b == nil || endpoint == nil || endpoint.broker != b {
		return nil, errors.New("stream endpoint does not belong to broker")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	select {
	case <-b.closed:
		return nil, net.ErrClosed
	default:
	}
	if _, ok := b.endpoints[endpoint]; !ok {
		return nil, net.ErrClosed
	}
	endpoint.listener.Activate()
	previous := b.active.Swap(endpoint)
	if previous != nil && previous != endpoint {
		previous.listener.Deactivate()
	}
	return previous, nil
}

// TCPListenerChange holds a same-address replacement until generation
// publication. Accepted connections and virtual endpoints stay on the broker.
type TCPListenerChange struct {
	broker    *StreamBroker
	old, next net.Listener
	// A separate file descriptor allows a cutover accept loop to be
	// interrupted without disturbing the new broker's read deadline.
	stage   net.Listener
	restore func(net.Listener)
	listen  func() error
	retire  func(net.Listener, bool, func()) <-chan struct{}
	steer   func(bool) error
	// The process listener's mutex protects the change throughout a
	// possible inherited-FD pause/resume.
	listening, published, aborted bool
}

func (c *TCPListenerChange) startLocked(g *processStreamListener) error {
	if c.aborted || g.closed || g.listener != c.old || (g.preparing != nil && g.preparing != c) {
		return net.ErrClosed
	}
	if c.listening {
		return nil
	}
	if err := c.listen(); err != nil {
		return fmt.Errorf("activate replacement TCP listener %s: %w", c.old.Addr(), err)
	}
	c.listening = true

	if g.active {
		// Another transaction can still fail before the view swap. During
		// that interval both listening sockets dispatch to the selected view.
		c.broker.wg.Add(1)
		go func() { defer c.broker.wg.Done(); c.serveStaged() }()
	}
	// Both sockets now have readers (or the parent is paused for takeover).
	// Direct subsequent handshakes to the winner before retiring either fd.
	if err := c.steer(true); err != nil {
		return err
	}
	return nil
}

func (c *TCPListenerChange) serveStaged() {
	for {
		conn, err := c.stage.Accept()
		if err != nil {
			return
		}
		c.broker.accepted.Add(1)
		if err := c.broker.deliverStream(conn); err != nil {
			c.broker.dropped.Add(1)
			_ = conn.Close()
		}
	}
}

func (c *TCPListenerChange) Activate() error {
	g := c.broker.listener.(*processStreamListener)
	g.mu.Lock()
	defer g.mu.Unlock()
	if c.published {
		return nil
	}
	if c.aborted || g.closed || g.listener != c.old || (g.pending != nil && g.pending != c) || (g.preparing != nil && g.preparing != c) {
		return net.ErrClosed
	}
	if g.active {
		if err := c.startLocked(g); err != nil {
			return err
		}
	}
	// Keep pause/resume from changing the ownership decision between
	// the global fallible activation and its infallible finalizer.
	g.preparing = c
	return nil
}

func (c *TCPListenerChange) installLocked(g *processStreamListener) {
	if g.preparing == c {
		g.preparing = nil
		g.cond.Broadcast()
	}
	g.listener = c.next
	g.pending = nil
	if !g.active {
		c.restore(c.old)
	}
	if old, ok := c.old.(processDeadlineListener); ok {
		_ = old.SetDeadline(time.Now())
	}
	_ = c.stage.Close()
	g.retiring = c.retire(c.old, g.active, func() { c.restore(c.next) })
}

// Finalize installs an activated reservation once the generation is visible.
// All socket creation, registration and activation checks have completed.
func (c *TCPListenerChange) Finalize() {
	if r := c.broker.processRegistry; r != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
	}
	g := c.broker.listener.(*processStreamListener)
	g.mu.Lock()
	defer g.mu.Unlock()
	if c.published || g.closed || c.aborted {
		return
	}
	if g.preparing != c {
		panic("ingress: listener published before activation")
	}
	if c.listening {
		c.installLocked(g)
	} else {
		g.pending = c
		g.preparing = nil
		g.cond.Broadcast()
	}
	c.published = true
}

func (c *TCPListenerChange) Publish() error {
	if err := c.Activate(); err != nil {
		return err
	}
	c.Finalize()
	return nil
}

func (c *TCPListenerChange) abortLocked() {
	if c.aborted {
		return
	}
	c.aborted = true
	g := c.broker.listener.(*processStreamListener)
	if g.preparing == c {
		g.preparing = nil
		g.cond.Broadcast()
	}
	if c.listening {
		_ = c.steer(false)
		_ = c.stage.Close()
		g.retiring = c.retire(c.next, true, func() { c.restore(c.old) })
	} else {
		_ = c.next.Close()
		_ = c.stage.Close()
		c.restore(c.old)
	}
}
func (c *TCPListenerChange) Abort() {
	g := c.broker.listener.(*processStreamListener)
	g.mu.Lock()
	defer g.mu.Unlock()
	if !c.published && !c.aborted {
		c.abortLocked()
	}
}

func (b *StreamBroker) Active() *StreamEndpoint {
	if b == nil {
		return nil
	}
	return b.active.Load()
}

// SetSelector overrides legacy Activate routing for newly accepted streams.
// Passing nil restores legacy routing through Active.
func (b *StreamBroker) SetSelector(selector StreamEndpointSelector) {
	if b == nil {
		return
	}
	if selector == nil {
		b.selector.Store(nil)
		return
	}
	b.selector.Store(&streamEndpointSelector{selectEndpoint: selector})
}

func (b *StreamBroker) Addr() net.Addr {
	if b == nil || b.listener == nil {
		return nil
	}
	return b.listener.Addr()
}

func (b *StreamBroker) Stats() StreamStats {
	if b == nil {
		return StreamStats{}
	}
	return StreamStats{Accepted: b.accepted.Load(), Dropped: b.dropped.Load()}
}

func (b *StreamBroker) Close() error {
	if b == nil {
		return nil
	}
	b.shutdown(nil)
	b.wg.Wait()
	if b.processRegistry != nil {
		b.processRegistry.remove(b.processID, b)
	}
	return b.shutdownErr
}

func (b *StreamBroker) shutdown(cause error) {
	b.shutdownOnce.Do(func() {
		close(b.closed)
		b.shutdownErr = errors.Join(cause, b.listener.Close())
		b.mu.Lock()
		endpoints := make([]*StreamEndpoint, 0, len(b.endpoints))
		for endpoint := range b.endpoints {
			endpoints = append(endpoints, endpoint)
		}
		b.mu.Unlock()
		for _, endpoint := range endpoints {
			b.shutdownErr = errors.Join(b.shutdownErr, endpoint.Close())
		}
	})
}

func (b *StreamBroker) Wait() { b.wg.Wait() }

func (b *StreamBroker) acceptLoop() {
	defer b.wg.Done()
	retryAttempt := 0
	for {
		conn, err := b.listener.Accept()
		if err != nil {
			select {
			case <-b.closed:
				return
			default:
			}
			if retryableNetworkError(err) {
				retryAttempt++
				if !waitNetworkRetry(b.closed, retryAttempt) {
					return
				}
				continue
			}
			b.shutdown(err)
			return
		}
		retryAttempt = 0
		b.accepted.Add(1)
		if b.deliverStream(conn) != nil {
			b.dropped.Add(1)
			_ = conn.Close()
		}
	}
}

func (b *StreamBroker) deliverStream(conn net.Conn) error {
	for {
		b.mu.Lock()
		select {
		case <-b.closed:
			b.mu.Unlock()
			return net.ErrClosed
		default:
		}
		endpoint := b.selectedEndpoint()
		if endpoint == nil || endpoint.broker != b {
			b.mu.Unlock()
			return net.ErrClosed
		}
		if _, ok := b.endpoints[endpoint]; !ok {
			b.mu.Unlock()
			return net.ErrClosed
		}
		pending := endpoint.trackDispatch(conn)
		if b.selectedEndpoint() != endpoint {
			pending.accepted()
			b.mu.Unlock()
			continue
		}
		endpoint.listener.Activate()
		if b.beforeStreamDeliver != nil {
			b.beforeStreamDeliver(endpoint)
		}
		err := endpoint.listener.Deliver(pending)
		if err != nil {
			pending.accepted()
		}
		b.mu.Unlock()
		return err
	}
}

func (b *StreamBroker) selectedEndpoint() *StreamEndpoint {
	if selector := b.selector.Load(); selector != nil {
		return selector.selectEndpoint()
	}
	return b.active.Load()
}

func retryableNetworkError(err error) bool {
	var networkErr net.Error
	return errors.As(err, &networkErr) && (networkErr.Timeout() || networkErr.Temporary())
}

func waitNetworkRetry(closed <-chan struct{}, attempt int) bool {
	if attempt > 8 {
		attempt = 8
	}
	delay := time.Millisecond << (attempt - 1)
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-closed:
		return false
	case <-timer.C:
		return true
	}
}

func (b *StreamBroker) removeEndpoint(endpoint *StreamEndpoint) {
	b.mu.Lock()
	delete(b.endpoints, endpoint)
	b.active.CompareAndSwap(endpoint, nil)
	b.mu.Unlock()
}

func (b *StreamBroker) String() string {
	if b == nil || b.Addr() == nil {
		return "stream-broker<closed>"
	}
	return fmt.Sprintf("stream-broker<%s>", b.Addr())
}

var _ net.Listener = (*StreamEndpoint)(nil)
