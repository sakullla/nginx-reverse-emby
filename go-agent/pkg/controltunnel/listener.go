package controltunnel

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"
)

// Listener accepts raw connections submitted by its HTTP handler.
// Serve the returned connections with TLS before dispatching Agent requests.
type Listener struct {
	mu       sync.Mutex
	sessions map[string]*session
	capacity int
	incoming chan net.Conn
	done     chan struct{}
}

type sequence struct {
	next   uint64
	busy   bool
	waiter chan struct{}
}

type exchangeResult int

const (
	exchangeFailed exchangeResult = iota
	exchangeDelivered
	exchangeWriteInterrupted
)

type session struct {
	id          string
	inner       net.Conn
	wire        net.Conn
	done        chan struct{}
	timer       *time.Timer
	idleAt      time.Time
	closed      bool
	maxFragment int

	read, write sequence
}

func (s *session) fragmentLimit() int {
	if s.maxFragment <= 0 {
		return maxFragment
	}
	return s.maxFragment
}

type acceptedConn struct {
	net.Conn
	remote net.Addr
	close  func()
}

func (c *acceptedConn) Close() error {
	c.close()
	return nil
}

func (c *acceptedConn) RemoteAddr() net.Addr { return c.remote }

var (
	readBuffers      = sync.Pool{New: func() any { return new([maxFragment]byte) }}
	largeReadBuffers = sync.Pool{New: func() any { return new([maxNegotiatedFragment]byte) }}
)

// NewListener allocates a bounded carrier. Close it when the inner server stops.
func NewListener() *Listener {
	return &Listener{
		sessions: make(map[string]*session),
		capacity: defaultCapacity,
		incoming: make(chan net.Conn),
		done:     make(chan struct{}),
	}
}

// SetCapacity bounds total established and pending sessions. The caller can
// size it for the registered nodes and concurrent reconnects. Lowering it
// leaves existing connections in service. Nonpositive values use the default.
func (l *Listener) SetCapacity(capacity int) {
	if capacity <= 0 {
		capacity = defaultCapacity
	}
	l.mu.Lock()
	l.capacity = capacity
	l.mu.Unlock()
}

func (l *Listener) Addr() net.Addr { return tunnelAddr("agent control") }

func (l *Listener) Accept() (net.Conn, error) {
	select {
	case conn := <-l.incoming:
		return conn, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *Listener) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	select {
	case <-l.done:
		return nil
	default:
		close(l.done)
	}
	for _, s := range l.sessions {
		l.removeLocked(s)
	}
	return nil
}

// ServeHTTP handles one request to a registered Agent API tunnel path. The
// response writer must expose deadlines and flushing to http.ResponseController.
func (l *Listener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	op := r.Header.Get(operationHeader)
	limit := openTimeout
	if op == readOperation || op == writeOperation {
		limit = exchangeLimit
	}
	deadline := time.Now().Add(limit)
	controller := http.NewResponseController(w)
	readErr := controller.SetReadDeadline(deadline)
	writeErr := controller.SetWriteDeadline(deadline)
	if readErr != nil || writeErr != nil {
		if r.ProtoMajor == 1 {
			w.Header().Set("Connection", "close")
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	// Keep these deadlines in force through net/http's final flush and any
	// cleanup of rejected request bodies.
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if op != writeOperation && !emptyBody(r) {
		if r.ProtoMajor == 1 {
			w.Header().Set("Connection", "close")
		}
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	id := r.Header.Get(sessionHeader)
	switch op {
	case openOperation:
		if id != "" || r.Header.Get(sequenceHeader) != "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		l.open(w, r, controller, deadline)
	case readOperation, writeOperation:
		l.exchange(w, r, controller, deadline, id, op)
	case closeOperation:
		l.mu.Lock()
		if s := l.sessions[id]; s != nil {
			l.removeLocked(s)
		}
		l.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

func emptyBody(r *http.Request) bool {
	if r.ContentLength >= 0 {
		return r.ContentLength == 0
	}
	// Some buffering proxies send an empty body with chunked transfer.
	var b [1]byte
	n, err := io.ReadFull(r.Body, b[:])
	return n == 0 && errors.Is(err, io.EOF)
}

func (l *Listener) open(w http.ResponseWriter, r *http.Request, controller *http.ResponseController, deadline time.Time) {
	var randomID [sessionBytes]byte
	if _, err := rand.Read(randomID[:]); err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	id := base64.RawURLEncoding.EncodeToString(randomID[:])
	l.mu.Lock()
	select {
	case <-l.done:
		l.mu.Unlock()
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	default:
	}
	if len(l.sessions) >= l.capacity || l.sessions[id] != nil {
		l.mu.Unlock()
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	inner, wire := net.Pipe()
	limit := negotiatedFragmentLimit(r.Header.Get(maxFragmentHeader))
	s := &session{id: id, inner: inner, wire: wire, done: make(chan struct{}), idleAt: time.Now().Add(handshakeIdle), maxFragment: limit}
	s.timer = time.AfterFunc(handshakeIdle, func() { l.expire(s) })
	l.sessions[id] = s
	l.mu.Unlock()

	ctx, cancel := context.WithDeadline(r.Context(), deadline)
	defer cancel()
	conn := &acceptedConn{Conn: inner, remote: tunnelAddr(r.RemoteAddr), close: func() { l.closeInner(s) }}
	select {
	case l.incoming <- conn:
		w.Header().Set(sessionHeader, id)
		if limit > maxFragment {
			w.Header().Set(maxFragmentHeader, strconv.Itoa(limit))
		}
		w.Header().Set("Content-Length", "0")
		w.WriteHeader(http.StatusCreated)
		if err := controller.Flush(); err != nil {
			l.remove(s)
		}
	case <-ctx.Done():
		l.remove(s)
		w.WriteHeader(http.StatusServiceUnavailable)
	case <-l.done:
		l.remove(s)
		w.WriteHeader(http.StatusServiceUnavailable)
	}
}

func (l *Listener) closeInner(s *session) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sessions[s.id] != s || s.closed {
		return
	}
	// Reads that already copied the last bytes can still deliver them.
	// The next read observes EOF. Keep a shorter grace period if it never comes.
	s.closed = true
	if until := time.Now().Add(exchangeLimit); until.Before(s.idleAt) {
		s.idleAt = until
		s.timer.Reset(time.Until(until))
	}
	_ = s.inner.Close()
}

func (l *Listener) expire(s *session) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sessions[s.id] != s {
		return
	}
	if delay := time.Until(s.idleAt); delay > 0 {
		s.timer.Reset(delay)
		return
	}
	l.removeLocked(s)
}

func (l *Listener) remove(s *session) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sessions[s.id] == s {
		l.removeLocked(s)
	}
}

func (l *Listener) removeLocked(s *session) {
	delete(l.sessions, s.id)
	close(s.done)
	s.timer.Stop()
	_ = s.inner.Close()
	_ = s.wire.Close()
}

func (l *Listener) exchange(w http.ResponseWriter, r *http.Request, controller *http.ResponseController, deadline time.Time, id, op string) {
	number, err := strconv.ParseUint(r.Header.Get(sequenceHeader), 10, 64)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	l.mu.Lock()
	s := l.sessions[id]
	if s == nil {
		l.mu.Unlock()
		w.WriteHeader(http.StatusGone)
		return
	}
	seq := &s.read
	if op == writeOperation {
		if s.closed {
			l.mu.Unlock()
			w.WriteHeader(http.StatusGone)
			return
		}
		seq = &s.write
	}
	if seq.busy && number == seq.next+1 && seq.waiter == nil {
		// A peer can receive the previous response before Flush returns. Only
		// one successor can wait, and it cannot consume any bytes yet.
		ready := make(chan struct{})
		seq.waiter = ready
		l.mu.Unlock()
		ctx, cancel := context.WithDeadline(r.Context(), deadline)
		select {
		case <-ready:
		case <-s.done:
		case <-ctx.Done():
		}
		err := ctx.Err()
		cancel()
		l.mu.Lock()
		if l.sessions[id] != s || err != nil {
			if l.sessions[id] == s {
				l.removeLocked(s)
			}
			l.mu.Unlock()
			w.WriteHeader(http.StatusGone)
			return
		}
		seq.waiter = nil
		if seq.next != number {
			l.mu.Unlock()
			w.WriteHeader(http.StatusGone)
			return
		}
	} else if seq.busy || seq.waiter != nil || seq.next != number {
		// The two ends can no longer agree on which bytes were delivered.
		// A fresh connection is required instead of replaying an exchange.
		l.removeLocked(s)
		l.mu.Unlock()
		w.WriteHeader(http.StatusConflict)
		return
	}
	seq.busy = true
	l.mu.Unlock()

	// Only interrupt blocked pipe I/O on cancellation. A client may retire
	// its HTTP connection as soon as it reads the complete response, before
	// Write or Flush returns here. Their results decide delivery at that point.
	result := exchangeFailed
	defer func() { l.finish(s, seq, result) }()
	if op == writeOperation {
		result = l.receive(w, r, s, deadline)
	} else {
		result = l.transmit(w, r, s, deadline)
	}
	if result == exchangeDelivered && controller.Flush() != nil {
		result = exchangeFailed
	}
}

func (l *Listener) receive(w http.ResponseWriter, r *http.Request, s *session, deadline time.Time) exchangeResult {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, int64(s.fragmentLimit())))
	if err != nil || len(body) == 0 || r.Context().Err() != nil {
		w.WriteHeader(http.StatusBadRequest)
		return exchangeFailed
	}
	_ = s.wire.SetWriteDeadline(earlier(deadline, time.Now().Add(writeTimeout)))
	stop := context.AfterFunc(r.Context(), func() { l.remove(s) })
	n, err := s.wire.Write(body)
	stop()
	if err != nil || n != len(body) {
		w.WriteHeader(http.StatusGone)
		return exchangeWriteInterrupted
	}
	if !l.progress(s, true) {
		w.WriteHeader(http.StatusGone)
		return exchangeFailed
	}
	w.WriteHeader(http.StatusNoContent)
	return exchangeDelivered
}

func (l *Listener) transmit(w http.ResponseWriter, r *http.Request, s *session, deadline time.Time) exchangeResult {
	limit := min(s.fragmentLimit(), negotiatedFragmentLimit(r.Header.Get(maxFragmentHeader)))
	var buf []byte
	if limit <= maxFragment {
		pooled := readBuffers.Get().(*[maxFragment]byte)
		defer readBuffers.Put(pooled)
		buf = pooled[:limit]
	} else {
		pooled := largeReadBuffers.Get().(*[maxNegotiatedFragment]byte)
		defer largeReadBuffers.Put(pooled)
		buf = pooled[:limit]
	}
	_ = s.wire.SetReadDeadline(earlier(deadline, time.Now().Add(pollTimeout)))
	stop := context.AfterFunc(r.Context(), func() { l.remove(s) })
	n, err := s.wire.Read(buf)
	stop()
	if (n == 0 && err != nil && !errors.Is(err, os.ErrDeadlineExceeded)) || !l.progress(s, n != 0) {
		w.WriteHeader(http.StatusGone)
		return exchangeFailed
	}
	if n == 0 {
		w.WriteHeader(http.StatusNoContent)
		return exchangeDelivered
	}
	total := n
	for total < len(buf) && err == nil && r.Context().Err() == nil {
		coalesceDeadline := earlier(deadline, time.Now().Add(readCoalesceTimeout))
		if !time.Now().Before(coalesceDeadline) {
			break
		}
		_ = s.wire.SetReadDeadline(coalesceDeadline)
		more, readErr := s.wire.Read(buf[total:])
		total += more
		if readErr != nil {
			break
		}
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(total))
	written, err := w.Write(buf[:total])
	if err != nil || written != total {
		return exchangeFailed
	}
	return exchangeDelivered
}

func (l *Listener) progress(s *session, activity bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sessions[s.id] != s {
		return false
	}
	if activity && !s.closed {
		s.idleAt = time.Now().Add(sessionIdle)
	}
	return true
}

func (l *Listener) finish(s *session, seq *sequence, result exchangeResult) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// A normal inner close can interrupt a concurrent write while the last
	// read response is still in flight. Let that output drain before removal.
	if result == exchangeDelivered {
		seq.next++
	} else if l.sessions[s.id] == s && !(result == exchangeWriteInterrupted && s.closed) {
		l.removeLocked(s)
	}
	seq.busy = false
	if seq.waiter != nil {
		close(seq.waiter)
	}
}

func earlier(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}
