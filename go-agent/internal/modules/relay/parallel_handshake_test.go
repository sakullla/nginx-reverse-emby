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
	config.NextProtos = []string{relayBondALPN}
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
