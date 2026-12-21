package l4

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
)

func BenchmarkL4TCPIdleTimeoutCopy(b *testing.B) {
	const transferSize = 1 << 20
	payload := bytes.Repeat([]byte("X"), transferSize)
	recorder := traffic.NewL4RuleRecorder(9902)

	b.SetBytes(transferSize)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		src, dst := net.Pipe()
		var lastActivity atomic.Int64
		lastActivity.Store(time.Now().UnixNano())
		done := make(chan error, 1)
		go func() {
			_, err := io.Copy(io.Discard, dst)
			done <- err
		}()
		n, err := copyL4TCPWithIdleTimeout(src, src, bytes.NewReader(payload), true, recorder, 5*time.Second, &lastActivity)
		_ = src.Close()
		drainErr := <-done
		_ = dst.Close()
		if err != nil || drainErr != nil || n != transferSize {
			b.Fatalf("copyL4TCPWithIdleTimeout = (%d, %v, drain=%v)", n, err, drainErr)
		}
	}
}

func BenchmarkL4UDPDirectHotPath(b *testing.B) {
	for _, pktSize := range []int{128, 1400} {
		b.Run(fmt.Sprintf("bytes_%d", pktSize), func(b *testing.B) {
			backend, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
			if err != nil {
				b.Fatalf("ListenUDP backend: %v", err)
			}
			defer backend.Close()
			model.TuneUDPBuffers(backend)

			go func() {
				buf := make([]byte, 64*1024)
				for {
					n, peer, err := backend.ReadFromUDP(buf)
					if err != nil {
						return
					}
					_, _ = backend.WriteToUDP(buf[:n], peer)
				}
			}()

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			srv, err := NewServer(ctx, []model.L4Rule{{
				ID:         9903,
				Protocol:   "udp",
				ListenHost: "127.0.0.1",
				ListenPort: 0,
				Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: backend.LocalAddr().(*net.UDPAddr).Port}},
				Enabled:    true,
			}}, nil, nil)
			if err != nil {
				b.Fatalf("NewServer: %v", err)
			}
			defer srv.Close()

			client, err := net.DialUDP("udp", nil, srv.udpConns[0].LocalAddr().(*net.UDPAddr))
			if err != nil {
				b.Fatalf("DialUDP client: %v", err)
			}
			defer client.Close()
			model.TuneUDPBuffers(client)

			payload := bytes.Repeat([]byte("U"), pktSize)
			reply := make([]byte, pktSize+64)
			// Warm up the UDP session so benchmark measures established hot path.
			if _, err := client.Write(payload); err != nil {
				b.Fatalf("warmup write: %v", err)
			}
			_ = client.SetReadDeadline(time.Now().Add(2 * time.Second))
			if _, err := client.Read(reply); err != nil {
				b.Fatalf("warmup read: %v", err)
			}
			_ = client.SetReadDeadline(time.Time{})

			b.SetBytes(int64(pktSize))
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := client.Write(payload); err != nil {
					b.Fatalf("client write: %v", err)
				}
				if _, err := client.Read(reply); err != nil {
					b.Fatalf("client read: %v", err)
				}
			}
			b.StopTimer()
		})
	}
}
