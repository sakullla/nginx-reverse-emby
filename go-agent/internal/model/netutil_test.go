package model

import (
	"io"
	"net"
	"testing"
	"time"
)

type fakeTunableTCPConn struct {
	noDelayCalled bool
	noDelay       bool
	keepAlive     bool
	keepAliveDur  time.Duration
	readBuf       int
	writeBuf      int
}

func (c *fakeTunableTCPConn) Read(_ []byte) (int, error)         { return 0, io.EOF }
func (c *fakeTunableTCPConn) Write(p []byte) (int, error)        { return len(p), nil }
func (c *fakeTunableTCPConn) Close() error                       { return nil }
func (c *fakeTunableTCPConn) LocalAddr() net.Addr                { return nil }
func (c *fakeTunableTCPConn) RemoteAddr() net.Addr               { return nil }
func (c *fakeTunableTCPConn) SetDeadline(_ time.Time) error      { return nil }
func (c *fakeTunableTCPConn) SetReadDeadline(_ time.Time) error  { return nil }
func (c *fakeTunableTCPConn) SetWriteDeadline(_ time.Time) error { return nil }
func (c *fakeTunableTCPConn) SetNoDelay(v bool) error {
	c.noDelayCalled = true
	c.noDelay = v
	return nil
}
func (c *fakeTunableTCPConn) SetKeepAlive(v bool) error {
	c.keepAlive = v
	return nil
}
func (c *fakeTunableTCPConn) SetKeepAlivePeriod(d time.Duration) error {
	c.keepAliveDur = d
	return nil
}
func (c *fakeTunableTCPConn) SetReadBuffer(bytes int) error {
	c.readBuf = bytes
	return nil
}
func (c *fakeTunableTCPConn) SetWriteBuffer(bytes int) error {
	c.writeBuf = bytes
	return nil
}

func TestTuneTCPConnCrossPlatform(t *testing.T) {
	t.Parallel()

	TuneTCPConn(nil)

	linuxConn := &fakeTunableTCPConn{}
	tuneTCPConnForOS(linuxConn, "linux")
	if !linuxConn.noDelayCalled || !linuxConn.noDelay {
		t.Fatalf("linux SetNoDelay = (%v, %v), want (true, true)", linuxConn.noDelayCalled, linuxConn.noDelay)
	}
	if !linuxConn.keepAlive || linuxConn.keepAliveDur != DefaultTCPKeepAlivePeriod {
		t.Fatalf("linux keepalive = (%v, %v), want (true, %v)", linuxConn.keepAlive, linuxConn.keepAliveDur, DefaultTCPKeepAlivePeriod)
	}
	if linuxConn.readBuf != 0 || linuxConn.writeBuf != 0 {
		t.Fatalf("linux buffers = (%d, %d), want (0, 0) to preserve kernel autotuning", linuxConn.readBuf, linuxConn.writeBuf)
	}

	winConn := &fakeTunableTCPConn{}
	tuneTCPConnForOS(winConn, "windows")
	if !winConn.noDelay || !winConn.keepAlive || winConn.keepAliveDur != DefaultTCPKeepAlivePeriod {
		t.Fatalf("windows tuning = %+v", winConn)
	}
	if winConn.readBuf != DefaultWindowsTCPSocketBufferBytes || winConn.writeBuf != DefaultWindowsTCPSocketBufferBytes {
		t.Fatalf("windows buffers = (%d, %d), want (%d, %d)", winConn.readBuf, winConn.writeBuf, DefaultWindowsTCPSocketBufferBytes, DefaultWindowsTCPSocketBufferBytes)
	}

	darwinConn := &fakeTunableTCPConn{}
	tuneTCPConnForOS(darwinConn, "darwin")
	if darwinConn.readBuf != DefaultDarwinTCPSocketBufferBytes || darwinConn.writeBuf != DefaultDarwinTCPSocketBufferBytes {
		t.Fatalf("darwin buffers = (%d, %d), want (%d, %d)", darwinConn.readBuf, darwinConn.writeBuf, DefaultDarwinTCPSocketBufferBytes, DefaultDarwinTCPSocketBufferBytes)
	}
}
