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
	incoming chan net.Conn
	done     chan struct{}
}

type sequence struct {
	next uint64
	busy bool
}

type session struct {
	id     string
	inner  net.Conn
	wire   net.Conn
	timer  *time.Timer
	idleAt time.Time

	read, write sequence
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

var readBuffers = sync.Pool{New: func() any { return new([maxFragment]byte) }}

// NewListener allocates a bounded carrier. Close it when the inner server stops.
func NewListener() *Listener {
	return &Listener{
		sessions: make(map[string]*session),
		incoming: make(chan net.Conn),
		done:     make(chan struct{}),
	}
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

// ServeHTTP handles one request to a registered Agent API tunnel path.
func (l *Listener) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	op := r.Header.Get(operationHeader)
	if op != writeOperation && !emptyBody(w, r) {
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
		l.open(w, r)
	case readOperation, writeOperation:
		l.exchange(w, r, id, op)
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

func emptyBody(w http.ResponseWriter, r *http.Request) bool {
	if r.ContentLength >= 0 {
		return r.ContentLength == 0
	}
	// Some buffering proxies send an empty body with chunked transfer.
	// Check it without letting an unauthenticated open wait indefinitely.
	controller := http.NewResponseController(w)
	if err := controller.SetReadDeadline(time.Now().Add(openTimeout)); err != nil {
		return false
	}
	defer controller.SetReadDeadline(time.Time{})
	var b [1]byte
	n, err := io.ReadFull(r.Body, b[:])
	return n == 0 && errors.Is(err, io.EOF)
}

func (l *Listener) open(w http.ResponseWriter, r *http.Request) {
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
	if len(l.sessions) >= maxSessions || l.sessions[id] != nil {
		l.mu.Unlock()
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	inner, wire := net.Pipe()
	s := &session{id: id, inner: inner, wire: wire, idleAt: time.Now().Add(handshakeIdle)}
	s.timer = time.AfterFunc(handshakeIdle, func() { l.expire(s) })
	l.sessions[id] = s
	l.mu.Unlock()

	ctx, cancel := context.WithTimeout(r.Context(), openTimeout)
	defer cancel()
	conn := &acceptedConn{Conn: inner, remote: tunnelAddr(r.RemoteAddr), close: func() { l.remove(s) }}
	select {
	case l.incoming <- conn:
		w.Header().Set(sessionHeader, id)
		w.WriteHeader(http.StatusCreated)
	case <-ctx.Done():
		l.remove(s)
		w.WriteHeader(http.StatusServiceUnavailable)
	case <-l.done:
		l.remove(s)
		w.WriteHeader(http.StatusServiceUnavailable)
	}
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
	s.timer.Stop()
	_ = s.inner.Close()
	_ = s.wire.Close()
}

func (l *Listener) exchange(w http.ResponseWriter, r *http.Request, id, op string) {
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
		seq = &s.write
	}
	if seq.busy || seq.next != number {
		// The two ends can no longer agree on which bytes were delivered.
		// A fresh connection is required instead of replaying an exchange.
		l.removeLocked(s)
		l.mu.Unlock()
		w.WriteHeader(http.StatusConflict)
		return
	}
	seq.busy = true
	l.mu.Unlock()

	stop := context.AfterFunc(r.Context(), func() { l.remove(s) })
	defer stop()
	if op == writeOperation {
		l.receive(w, r, s, seq)
		return
	}
	l.transmit(w, s, seq)
}

func (l *Listener) receive(w http.ResponseWriter, r *http.Request, s *session, seq *sequence) {
	// Limit both body intake and the time allowed for the inner peer to
	// consume the fragment. A partial write makes the whole tunnel unusable.
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(writeTimeout))
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxFragment))
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
	if err != nil || len(body) == 0 {
		l.remove(s)
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	_ = s.wire.SetWriteDeadline(time.Now().Add(writeTimeout))
	n, err := s.wire.Write(body)
	if err != nil || n != len(body) {
		l.remove(s)
		w.WriteHeader(http.StatusGone)
		return
	}
	if !l.advance(s, seq, true) {
		w.WriteHeader(http.StatusGone)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (l *Listener) transmit(w http.ResponseWriter, s *session, seq *sequence) {
	buf := readBuffers.Get().(*[maxFragment]byte)
	defer readBuffers.Put(buf)
	_ = s.wire.SetReadDeadline(time.Now().Add(pollTimeout))
	n, err := s.wire.Read(buf[:])
	if err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
		l.remove(s)
		w.WriteHeader(http.StatusGone)
		return
	}
	if !l.advance(s, seq, n != 0) {
		w.WriteHeader(http.StatusGone)
		return
	}
	if n == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	if written, err := w.Write(buf[:n]); err != nil || written != n {
		l.remove(s)
	}
}

func (l *Listener) advance(s *session, seq *sequence, progress bool) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sessions[s.id] != s {
		return false
	}
	seq.next++
	seq.busy = false
	if progress {
		s.idleAt = time.Now().Add(sessionIdle)
	}
	return true
}
