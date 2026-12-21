package channel

import (
	"bytes"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

type muxIdleDeadlineConn struct {
	net.Conn
	timeout time.Duration
}

type failedMuxWriter struct{ net.Conn }

func (failedMuxWriter) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestMuxResetWriteFailureReleasesStream(t *testing.T) {
	left, right := net.Pipe()
	defer right.Close()
	tunnel := newMuxOpener(failedMuxWriter{left}, 0, 0)
	stream := newMuxStream(tunnel, 1, muxProtocolTCP)
	tunnel.mu.Lock()
	tunnel.streams[stream.id] = stream
	tunnel.mu.Unlock()
	finished := make(chan struct{})
	go func() {
		_ = stream.Close()
		close(finished)
	}()
	select {
	case <-finished:
		if !errors.Is(tunnel.Err(), io.ErrClosedPipe) {
			t.Fatalf("mux error = %v, want injected write failure", tunnel.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("stream close blocked after RST write failure")
	}
}

type observableHalfClose struct {
	net.Conn
	halfClosed chan struct{}
}

func (conn observableHalfClose) CloseWrite() error {
	close(conn.halfClosed)
	return nil
}

func TestChannelResetAfterFINReleasesIdleRawConnection(t *testing.T) {
	tunnelSide, peer := net.Pipe()
	defer peer.Close()
	tunnel := newMuxOpener(tunnelSide, 0, 0)
	defer tunnel.Close()
	stream := newMuxStream(tunnel, 1, muxProtocolTCP)
	tunnel.mu.Lock()
	tunnel.streams[stream.id] = stream
	tunnel.mu.Unlock()
	raw, backend := net.Pipe()
	defer backend.Close()
	halfClosed := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		pipeStream(stream, observableHalfClose{raw, halfClosed})
		close(finished)
	}()
	stream.closeRead()
	select {
	case <-halfClosed:
	case <-time.After(time.Second):
		t.Fatal("channel FIN did not reach the raw connection")
	}
	_ = tunnel.Close()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("idle raw connection outlived a reset following FIN")
	}
}

type blockedRawConn struct {
	net.Conn
	readStarted  chan struct{}
	writeStarted chan struct{}
	drain        chan time.Time
	readEOF      bool
}

func (c *blockedRawConn) Read(p []byte) (int, error) {
	select {
	case c.readStarted <- struct{}{}:
	default:
	}
	if c.readEOF {
		return 0, io.EOF
	}
	return c.Conn.Read(p)
}

func (c *blockedRawConn) Write(p []byte) (int, error) {
	select {
	case c.writeStarted <- struct{}{}:
	default:
	}
	return c.Conn.Write(p)
}

func (c *blockedRawConn) SetWriteDeadline(deadline time.Time) error {
	if err := c.Conn.SetWriteDeadline(deadline); err != nil {
		return err
	}
	c.drain <- deadline
	return nil
}

func TestBlockedRawSocketDuringChannelShutdown(t *testing.T) {
	for _, mode := range []string{"reset", "tunnel-loss", "fin-tail", "fin-tail-timeout"} {
		t.Run(mode, func(t *testing.T) {
			wait := func(ch <-chan struct{}, event string) {
				t.Helper()
				select {
				case <-ch:
				case <-time.After(time.Second):
					t.Fatalf("timed out waiting for %s", event)
				}
			}
			left, right := net.Pipe()
			opener := newMuxOpener(left, 0, 0)
			defer opener.Close()
			acceptor := newMuxAcceptor(right, 0, 0, false)
			defer acceptor.Close()
			// Both mux readers are live; all DATA, FIN and RST events below
			// cross the wire for this already open stream.
			register := func(m *mux) *muxStream {
				m.mu.Lock()
				defer m.mu.Unlock()
				stream := newMuxStream(m, 1, muxProtocolTCP)
				m.streams[stream.id] = stream
				return stream
			}
			stream, remote := register(opener), register(acceptor)
			raw, backend := net.Pipe()
			defer backend.Close()
			tail := mode == "fin-tail" || mode == "fin-tail-timeout"
			probe := &blockedRawConn{Conn: raw, readStarted: make(chan struct{}, 1), writeStarted: make(chan struct{}, 1), drain: make(chan time.Time, 1), readEOF: tail}
			finished := make(chan struct{})
			go func() {
				pipeStream(stream, probe)
				close(finished)
			}()
			wait(probe.readStarted, "raw read")
			if tail {
				wait(remote.readEOF, "outbound FIN")
			}
			first, second := []byte("first frame"), []byte("queued tail")
			if _, err := remote.Write(first); err != nil {
				t.Fatal(err)
			}
			wait(probe.writeStarted, "blocked raw write")
			if mode == "tunnel-loss" {
				_ = acceptor.Close()
			} else {
				if tail {
					if _, err := remote.Write(second); err != nil {
						t.Fatal(err)
					}
					_ = remote.CloseWrite()
				}
				_ = remote.Close()
			}
			if tail {
				select {
				case deadline := <-probe.drain:
					if delay := time.Until(deadline); delay <= 0 || delay > muxWriteTimeout {
						t.Fatalf("unexpected tail drain deadline %v", deadline)
					}
				case <-time.After(time.Second):
					t.Fatal("blocked write did not get a drain deadline")
				}
				if mode == "fin-tail" {
					want := append(first, second...)
					got := make([]byte, len(want))
					_ = backend.SetReadDeadline(time.Now().Add(time.Second))
					if _, err := io.ReadFull(backend, got); err != nil || !bytes.Equal(want, got) {
						t.Fatalf("queued tail = %q, error %v, want %q", got, err, want)
					}
				} else {
					// Advance the socket deadline without waiting a full drain period.
					_ = raw.SetWriteDeadline(time.Now())
				}
			}
			wait(finished, "bridge cleanup")
		})
	}
}

func (conn *muxIdleDeadlineConn) Read(payload []byte) (int, error) {
	if err := conn.Conn.SetReadDeadline(time.Now().Add(conn.timeout)); err != nil {
		return 0, err
	}
	return conn.Conn.Read(payload)
}

func (conn *muxIdleDeadlineConn) Write(payload []byte) (int, error) {
	if err := conn.Conn.SetWriteDeadline(time.Now().Add(conn.timeout)); err != nil {
		return 0, err
	}
	return conn.Conn.Write(payload)
}

func TestMuxKeepaliveSurvivesBidirectionalIdleDeadline(t *testing.T) {
	left, right := net.Pipe()
	idleTimeout := 100 * time.Millisecond
	keepaliveInterval := 10 * time.Millisecond
	keepaliveTimeout := 50 * time.Millisecond
	opener := newMuxOpener(&muxIdleDeadlineConn{Conn: left, timeout: idleTimeout}, keepaliveInterval, keepaliveTimeout)
	acceptor := newMuxAcceptor(&muxIdleDeadlineConn{Conn: right, timeout: idleTimeout}, keepaliveInterval, keepaliveTimeout, false)
	t.Cleanup(func() {
		_ = opener.Close()
		_ = acceptor.Close()
	})

	observation := time.NewTimer(5 * idleTimeout)
	defer observation.Stop()
	select {
	case <-opener.Done():
		t.Fatalf("opener closed while idle keepalives were active: %v", opener.Err())
	case <-acceptor.Done():
		t.Fatalf("acceptor closed while idle keepalives were active: %v", acceptor.Err())
	case <-observation.C:
	}
}

func TestMuxKeepaliveClosesUnresponsivePeer(t *testing.T) {
	left, right := net.Pipe()
	defer right.Close()
	go func() {
		_, _ = io.Copy(io.Discard, right)
	}()

	muxConn := newMuxAcceptor(left, 10*time.Millisecond, 30*time.Millisecond, false)
	t.Cleanup(func() { _ = muxConn.Close() })
	select {
	case <-muxConn.Done():
		if !errors.Is(muxConn.Err(), errMuxKeepalive) {
			t.Fatalf("mux error = %v, want keepalive timeout", muxConn.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("mux did not close after its peer ignored keepalive pings")
	}
}

func TestChannelKeepaliveIntervalHasCPUSafetyFloor(t *testing.T) {
	cfg := (Config{KeepaliveInterval: time.Nanosecond}).withDefaults()
	if cfg.KeepaliveInterval != minimumKeepaliveInterval {
		t.Fatalf("keepalive interval = %s, want safety floor %s", cfg.KeepaliveInterval, minimumKeepaliveInterval)
	}
}

func TestMuxTelemetrySubMillisecondRTTFloor(t *testing.T) {
	m := &mux{}
	m.rttNS.Store(-1)
	if _, _, _, rttMS, _ := m.telemetry(); rttMS != 0 {
		t.Fatalf("unmeasured rttMS = %d, want 0", rttMS)
	}
	m.rttNS.Store(0)
	if _, _, _, rttMS, _ := m.telemetry(); rttMS != 1 {
		t.Fatalf("sub-tick 0ns measured rttMS = %d, want 1", rttMS)
	}
	m.rttNS.Store(int64(2500 * time.Microsecond))
	if _, _, _, rttMS, _ := m.telemetry(); rttMS != 2 {
		t.Fatalf("2.5ms measured rttMS = %d, want 2", rttMS)
	}
}
