//go:build !integration

package relay

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
)

func TestBondParallelWrongPeerDoesNotFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("real physical relay handshakes")
	}
	p := testBondPKI(t)
	l, h := bondTestListener(t, 71, ListenerTransportModeQUIC, true)
	l.AllowTransportFallback = true
	h.Listener = l
	s, err := Start(t.Context(), []Listener{l}, p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	h.Listener.AgentID = "wrong-peer"
	target, count, _ := bondCountedTarget(t)
	oldDial := relayDialContext
	var tcpDials atomic.Int64
	relayDialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		tcpDials.Add(1)
		return oldDial(ctx, network, addr)
	}
	defer func() { relayDialContext = oldDial }()
	if c, err := Dial(t.Context(), "tcp", target, []Hop{h}, p); err == nil {
		c.Close()
		t.Fatal("wrong identity accepted")
	} else if errors.Is(err, ErrOpenCommitted) {
		t.Fatal("wrong identity reached commit")
	}
	if tcpDials.Load() != 0 || count.Load() != 0 {
		t.Fatalf("TCP fallback dials %d, target accepts %d", tcpDials.Load(), count.Load())
	}
}

func TestBondParallelPreparationCancellation(t *testing.T) {
	if testing.Short() {
		t.Skip("real physical relay handshakes")
	}
	p := testBondPKI(t)
	_, h := bondTestListener(t, 71, ListenerTransportModeTLSTCP, true)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	h.Address = ln.Addr().String()
	target, count, _ := bondCountedTarget(t)
	begun := make(chan struct{}, 2)
	closed := make(chan struct{}, 2)
	go func() {
		for range 2 {
			c, e := ln.Accept()
			if e != nil {
				return
			}
			begun <- struct{}{}
			go func() { defer c.Close(); io.Copy(io.Discard, c); closed <- struct{}{} }()
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		c, err := Dial(ctx, "tcp", target, []Hop{h}, p)
		if c != nil {
			c.Close()
		}
		done <- err
	}()
	for range 2 {
		select {
		case <-begun:
		case <-ctx.Done():
			t.Fatal("two physical handshakes did not overlap")
		}
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) || errors.Is(err, ErrOpenCommitted) {
		t.Fatalf("wrong precommit error %v", err)
	}
	for range 2 {
		select {
		case <-closed:
		case <-time.After(time.Second):
			t.Fatal("physical lane leaked after cancel")
		}
	}
	if count.Load() != 0 {
		t.Fatalf("target accepts %d", count.Load())
	}
}

// One real TLS handshake finishes before the second peer presents the wrong
// listener identity. Neither physical connection may receive a target or a
// prepare operation, and both must be released when authentication fails.
func TestBondPartialAuthenticationReleasesBothLanes(t *testing.T) {
	if testing.Short() {
		t.Skip("real TLS and PKI")
	}
	p := testBondPKI(t)
	l, h := bondTestListener(t, 71, ListenerTransportModeTLSTCP, true)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	h.Address = ln.Addr().String()
	config, err := serverTLSConfig(t.Context(), p, l)
	if err != nil {
		t.Fatal(err)
	}
	config.NextProtos = []string{relayBondALPNv2}
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	validDone := make(chan struct{})
	bad := config.Clone()
	bad.GetCertificate = func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
		select {
		case <-validDone:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		cert := p.certs["listener-72"]
		return &cert, nil
	}
	type observation struct {
		valid                             bool
		handshakeErr, errorAfterHandshake error
		n                                 int64
	}
	results := make(chan observation, 2)
	go func() {
		for i, cfg := range []*tls.Config{config, bad} {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				secure := tls.Server(c, cfg)
				_ = secure.SetDeadline(time.Now().Add(3 * time.Second))
				handshakeErr := secure.HandshakeContext(ctx)
				if i == 0 {
					close(validDone)
				}
				var n int64
				var readErr error
				if handshakeErr == nil {
					n, readErr = io.Copy(io.Discard, secure)
				}
				results <- observation{i == 0, handshakeErr, readErr, n}
			}()
		}
	}()
	target, accepts, _ := bondCountedTarget(t)
	c, _, err := DialWithResult(ctx, "tcp", target, []Hop{h}, p)
	if err == nil || errors.Is(err, ErrOpenCommitted) {
		if c != nil {
			c.Close()
		}
		t.Fatalf("expected pre-commit authentication rejection, got %v", err)
	}
	for range 2 {
		select {
		case r := <-results:
			if r.valid && (r.handshakeErr != nil || r.errorAfterHandshake != nil || r.n != 0) {
				t.Fatalf("valid lane not released cleanly before prepare: %+v", r)
			}
			if !r.valid && r.handshakeErr == nil {
				t.Fatal("invalid peer authenticated")
			}
		case <-ctx.Done():
			t.Fatal("failed handshake pair leaked a connection")
		}
	}
	if accepts.Load() != 0 {
		t.Fatalf("target accepts %d", accepts.Load())
	}
}

// A completed TLS handshake can precede its peer's dial or handshake. Only
// the first operation waits for the pair; the body of a join is a control frame.
func TestBondLanePreparationBudget(t *testing.T) {
	if testing.Short() {
		t.Skip("real TLS and PKI")
	}
	restore := ConfigureTimeouts(TimeoutConfig{
		DialTimeout: time.Second, HandshakeTimeout: time.Second,
		FrameTimeout: 100 * time.Millisecond, IdleTimeout: time.Second,
	})
	defer restore()
	for _, mode := range []string{ListenerTransportModeTLSTCP, ListenerTransportModeQUIC} {
		t.Run(mode, func(t *testing.T) { testBondLanePreparationBudget(t, mode) })
	}
}

func testBondLanePreparationBudget(t *testing.T, mode string) {
	t.Helper()
	p := testBondPKI(t)
	listener, hop := bondTestListener(t, 71, mode, true)
	server, err := Start(t.Context(), []Listener{listener}, p)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	target, accepts, _ := bondCountedTarget(t)
	t.Run("asymmetric handshakes", func(t *testing.T) {
		delaySecondPhysicalDial(t, mode, 300*time.Millisecond)
		conn, err := Dial(t.Context(), "tcp", target, []Hop{hop}, p)
		if err != nil {
			t.Fatalf("two healthy lanes within their dial budgets: %v", err)
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := conn.Write([]byte("ok")); err != nil {
			t.Fatal(err)
		}
		var body [2]byte
		if _, err := io.ReadFull(conn, body[:]); err != nil || string(body[:]) != "ok" || accepts.Load() != 1 {
			t.Fatalf("echo %q, accepts %d: %v", body, accepts.Load(), err)
		}
	})
	t.Run("join body still expires", func(t *testing.T) {
		before := accepts.Load()
		conn, err := dialBondLane(t.Context(), mode, hop, p, DialOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if _, err := conn.Write([]byte{bondJoin}); err != nil {
			t.Fatal(err)
		}
		_ = conn.SetReadDeadline(time.Now().Add(time.Second))
		var b [1]byte
		_, err = conn.Read(b[:])
		var ne net.Error
		if err == nil || (errors.As(err, &ne) && ne.Timeout()) {
			t.Fatalf("partial join exceeded its control-frame budget: %v", err)
		}
		if accepts.Load() != before {
			t.Fatalf("partial join opened a target: %d", accepts.Load())
		}
	})
}

func delaySecondPhysicalDial(t *testing.T, mode string, delay time.Duration) {
	t.Helper()
	var dials atomic.Int32
	wait := func(ctx context.Context) error {
		if dials.Add(1) != 2 {
			return nil
		}
		select {
		case <-time.After(delay):
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if mode == ListenerTransportModeQUIC {
		original := quicDialAddr
		t.Cleanup(func() { quicDialAddr = original })
		quicDialAddr = func(ctx context.Context, address string, cfg *tls.Config, qc *quic.Config) (*quic.Conn, error) {
			if err := wait(ctx); err != nil {
				return nil, err
			}
			return original(ctx, address, cfg, qc)
		}
		return
	}
	original := relayDialContext
	t.Cleanup(func() { relayDialContext = original })
	relayDialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if err := wait(ctx); err != nil {
			return nil, err
		}
		return original(ctx, network, address)
	}
}
