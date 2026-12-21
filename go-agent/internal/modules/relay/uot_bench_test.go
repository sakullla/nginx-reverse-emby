package relay

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"testing"
	"time"
)

type discardNetConn struct{}

func (discardNetConn) Read(_ []byte) (int, error)         { return 0, io.EOF }
func (discardNetConn) Write(p []byte) (int, error)        { return len(p), nil }
func (discardNetConn) Close() error                       { return nil }
func (discardNetConn) LocalAddr() net.Addr                { return nil }
func (discardNetConn) RemoteAddr() net.Addr               { return nil }
func (discardNetConn) SetDeadline(_ time.Time) error      { return nil }
func (discardNetConn) SetReadDeadline(_ time.Time) error  { return nil }
func (discardNetConn) SetWriteDeadline(_ time.Time) error { return nil }

func BenchmarkUDPStreamPeerWritePacket(b *testing.B) {
	for _, size := range []int{128, 1400} {
		b.Run(fmt.Sprintf("bytes_%d", size), func(b *testing.B) {
			peer := newUDPStreamPeer(discardNetConn{})
			payload := bytes.Repeat([]byte("P"), size)
			// Warm up any reusable buffer.
			if err := peer.WritePacket(payload); err != nil {
				b.Fatalf("warmup WritePacket: %v", err)
			}
			b.SetBytes(int64(size))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if err := peer.WritePacket(payload); err != nil {
					b.Fatalf("WritePacket: %v", err)
				}
			}
		})
	}
}

type noopWriteCloser struct{ io.Writer }

func (noopWriteCloser) Close() error { return nil }

func BenchmarkObfsConnReadFromWriteTo(b *testing.B) {
	const transferSize = 256 * 1024
	payload := bytes.Repeat([]byte("O"), transferSize)

	b.Run("ReadFrom", func(b *testing.B) {
		conn := &obfsConn{
			Conn:   discardNetConn{},
			reader: bytes.NewReader(nil),
			writer: noopWriteCloser{Writer: io.Discard},
		}
		b.SetBytes(transferSize)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			n, err := conn.ReadFrom(bytes.NewReader(payload))
			if err != nil || n != transferSize {
				b.Fatalf("ReadFrom = (%d, %v)", n, err)
			}
		}
	})

	b.Run("WriteTo", func(b *testing.B) {
		b.SetBytes(transferSize)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			conn := &obfsConn{
				Conn:   discardNetConn{},
				reader: bytes.NewReader(payload),
				writer: noopWriteCloser{Writer: io.Discard},
			}
			n, err := conn.WriteTo(io.Discard)
			if err != nil || n != transferSize {
				b.Fatalf("WriteTo = (%d, %v)", n, err)
			}
		}
	})
}
