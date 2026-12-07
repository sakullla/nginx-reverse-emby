package channel

import (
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
