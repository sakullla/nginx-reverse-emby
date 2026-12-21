package relay

import (
	"bytes"
	"crypto/rand"
	"io"
	"testing"
	"time"
)

func TestRelayDefaultFrameTimeoutAndConfigureOverride(t *testing.T) {
	if got := getRelayFrameTimeout(); got != 15*time.Second {
		t.Fatalf("default getRelayFrameTimeout() = %v, want 15s", got)
	}

	restore := ConfigureTimeouts(TimeoutConfig{FrameTimeout: 42 * time.Millisecond})
	if got := getRelayFrameTimeout(); got != 42*time.Millisecond {
		restore()
		t.Fatalf("overridden getRelayFrameTimeout() = %v, want 42ms", got)
	}
	restore()

	if got := getRelayFrameTimeout(); got != 15*time.Second {
		t.Fatalf("restored getRelayFrameTimeout() = %v, want 15s", got)
	}
}

func TestNewRelayQUICConfigFlowControlWindows(t *testing.T) {
	cfg := newRelayQUICConfig()
	if cfg.InitialStreamReceiveWindow != relayQUICInitialStreamReceiveWindow {
		t.Fatalf("InitialStreamReceiveWindow = %d, want %d", cfg.InitialStreamReceiveWindow, relayQUICInitialStreamReceiveWindow)
	}
	if cfg.MaxStreamReceiveWindow != relayQUICMaxStreamReceiveWindow {
		t.Fatalf("MaxStreamReceiveWindow = %d, want %d", cfg.MaxStreamReceiveWindow, relayQUICMaxStreamReceiveWindow)
	}
	if cfg.InitialConnectionReceiveWindow != relayQUICInitialConnectionReceiveWindow {
		t.Fatalf("InitialConnectionReceiveWindow = %d, want %d", cfg.InitialConnectionReceiveWindow, relayQUICInitialConnectionReceiveWindow)
	}
	if cfg.MaxConnectionReceiveWindow != relayQUICMaxConnectionReceiveWindow {
		t.Fatalf("MaxConnectionReceiveWindow = %d, want %d", cfg.MaxConnectionReceiveWindow, relayQUICMaxConnectionReceiveWindow)
	}
}

type bufferNetConn struct {
	discardNetConn
	buf bytes.Buffer
}

func (c *bufferNetConn) Read(p []byte) (int, error)  { return c.buf.Read(p) }
func (c *bufferNetConn) Write(p []byte) (int, error) { return c.buf.Write(p) }

func TestUDPStreamPeerWritePacketReusesBufferSafely(t *testing.T) {
	t.Parallel()
	conn := &bufferNetConn{}
	peer := newUDPStreamPeer(conn)

	sizes := []int{0, 128, 1400, 65000, 32, 4096}
	payloads := make([][]byte, len(sizes))
	for i, size := range sizes {
		p := make([]byte, size)
		if size > 0 {
			_, _ = rand.Read(p)
		}
		payloads[i] = p
		if err := peer.WritePacket(p); err != nil {
			t.Fatalf("WritePacket[%d] (size=%d) error = %v", i, size, err)
		}
	}

	for i, want := range payloads {
		got, err := peer.ReadPacket()
		if err != nil {
			t.Fatalf("ReadPacket[%d] error = %v", i, err)
		}
		if !bytes.Equal(got, want) {
			t.Fatalf("packet[%d] mismatch: got len %d, want len %d", i, len(got), len(want))
		}
	}
}

func TestObfsConnPooledReadFromAndWriteTo(t *testing.T) {
	t.Parallel()
	const payloadSize = 192 * 1024
	payload := make([]byte, payloadSize)
	if _, err := rand.Read(payload); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}

	var dst bytes.Buffer
	writeConn := &obfsConn{
		Conn:   discardNetConn{},
		reader: bytes.NewReader(nil),
		writer: noopWriteCloser{Writer: &dst},
	}
	n, err := writeConn.ReadFrom(bytes.NewReader(payload))
	if err != nil || n != payloadSize {
		t.Fatalf("ReadFrom = (%d, %v), want (%d, nil)", n, err, payloadSize)
	}
	if !bytes.Equal(dst.Bytes(), payload) {
		t.Fatal("ReadFrom payload mismatch")
	}

	var out bytes.Buffer
	readConn := &obfsConn{
		Conn:   discardNetConn{},
		reader: bytes.NewReader(payload),
		writer: noopWriteCloser{Writer: io.Discard},
	}
	n, err = readConn.WriteTo(&out)
	if err != nil || n != payloadSize {
		t.Fatalf("WriteTo = (%d, %v), want (%d, nil)", n, err, payloadSize)
	}
	if !bytes.Equal(out.Bytes(), payload) {
		t.Fatal("WriteTo payload mismatch")
	}
}
