package channel

import (
	"bytes"
	"fmt"
	"io"
	"net"
	"testing"
)

var channelLoads = []struct {
	name   string
	frames int
	size   int
}{
	{"short", 1, 1024},
	{"bulk", 32, 32 * 1024},
}

type discardConn struct{ net.Conn }

func (discardConn) Write(payload []byte) (int, error) { return io.Discard.Write(payload) }

// BenchmarkChannelReceive isolates the path from queued frames to a socket write.
func BenchmarkChannelReceive(b *testing.B) {
	for _, load := range channelLoads {
		b.Run(load.name, func(b *testing.B) {
			payload := bytes.Repeat([]byte{0xa5}, load.size)
			b.SetBytes(int64(load.frames * load.size))
			b.ReportAllocs()
			for b.Loop() {
				stream := newMuxStream(&mux{done: make(chan struct{})}, 1, muxProtocolTCP)
				for i := 0; i < load.frames; i++ {
					stream.incoming <- payload
				}
				stream.closeRead()
				if !copyStreamToConn(stream, discardConn{}) {
					b.Fatal("stream reset during receive")
				}
			}
		})
	}
}

type countingConn struct {
	net.Conn
	written int
}

func (sink *countingConn) Write(payload []byte) (int, error) {
	sink.written += len(payload)
	return len(payload), nil
}

// BenchmarkChannelLoopback includes stream open, payload frames, FIN and receipt
// of every byte over an established TCP mux. TLS and backend latency are excluded.
func BenchmarkChannelLoopback(b *testing.B) {
	for _, load := range channelLoads {
		b.Run(load.name, func(b *testing.B) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				b.Fatal(err)
			}
			defer listener.Close()
			left, err := net.Dial("tcp", listener.Addr().String())
			if err != nil {
				b.Fatal(err)
			}
			defer left.Close()
			right, err := listener.Accept()
			if err != nil {
				b.Fatal(err)
			}
			opener := newMuxOpener(left, 0, 0)
			defer opener.Close()
			acceptor := newMuxAcceptor(right, 0, 0, false)
			defer acceptor.Close()
			received := make(chan error, 1)
			total := load.frames * load.size
			go func() {
				for {
					stream, err := acceptor.AcceptStream()
					if err != nil {
						return
					}
					sink := &countingConn{}
					if err = stream.acceptOpen(); err == nil {
						if !copyStreamToConn(stream, sink) || sink.written != total {
							err = fmt.Errorf("received %d bytes, want %d", sink.written, total)
						}
					}
					_ = stream.Close()
					received <- err
				}
			}()
			payload := bytes.Repeat([]byte{0xa5}, load.size)
			b.SetBytes(int64(total))
			b.ReportAllocs()
			for b.Loop() {
				stream, err := opener.OpenStream(b.Context(), false)
				if err != nil {
					b.Fatal(err)
				}
				for i := 0; i < load.frames; i++ {
					if _, err := stream.Write(payload); err != nil {
						b.Fatal(err)
					}
				}
				_ = stream.CloseWrite()
				if err := <-received; err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
