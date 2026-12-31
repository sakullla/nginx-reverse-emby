package relay

import (
	"bytes"
	"io"
	"net"
	"os"
	"testing"
)

// deadlineFragmentConn injects a deadline after any chosen byte in the stream,
// including half of a frame header. No wall-clock sleeps are needed.
type deadlineFragmentConn struct {
	net.Conn
	data   []byte
	split  int
	paused bool
}

func (c *deadlineFragmentConn) Read(p []byte) (int, error) {
	if !c.paused {
		if c.split == 0 {
			c.paused = true
			return 0, os.ErrDeadlineExceeded
		}
		if len(p) > c.split {
			p = p[:c.split]
		}
	}
	if len(c.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, c.data)
	c.data = c.data[n:]
	if !c.paused {
		c.split -= n
	}
	return n, nil
}

func BenchmarkUDPStreamPeerFirstPacket(b *testing.B) {
	var wire bytes.Buffer
	if err := WriteUOTPacket(&wire, bytes.Repeat([]byte{7}, 128)); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		peer := newUDPStreamPeer(&deadlineFragmentConn{data: wire.Bytes(), paused: true})
		if _, err := peer.ReadPacket(); err != nil {
			b.Fatal(err)
		}
	}
}
