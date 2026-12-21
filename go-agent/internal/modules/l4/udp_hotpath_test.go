package l4

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
)

func TestL4UDPDirectHotPathConcurrentAndJumboDatagrams(t *testing.T) {
	traffic.Reset()
	traffic.SetEnabled(true)
	t.Cleanup(traffic.Reset)

	backend, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP backend: %v", err)
	}
	defer backend.Close()
	model.TuneUDPBuffers(backend)

	go func() {
		buf := make([]byte, udpPacketBufferSize)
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
		ID:         7701,
		Protocol:   "udp",
		ListenHost: "127.0.0.1",
		ListenPort: 0,
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: backend.LocalAddr().(*net.UDPAddr).Port}},
		Enabled:    true,
	}}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	listenAddr := srv.udpConns[0].LocalAddr().(*net.UDPAddr)

	// 1. Multiple concurrent clients exercising established fast path with zero cross-session corruption.
	const clients = 6
	const packetsPerClient = 40
	var wg sync.WaitGroup
	errCh := make(chan error, clients)
	for c := 0; c < clients; c++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			conn, err := net.DialUDP("udp", nil, listenAddr)
			if err != nil {
				errCh <- err
				return
			}
			defer conn.Close()
			buf := make([]byte, 2048)
			for i := 0; i < packetsPerClient; i++ {
				msg := []byte(fmt.Sprintf("client-%d-seq-%04d", id, i))
				if _, err := conn.Write(msg); err != nil {
					errCh <- err
					return
				}
				_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
				n, err := conn.Read(buf)
				if err != nil {
					errCh <- fmt.Errorf("client %d seq %d read: %w", id, i, err)
					return
				}
				if !bytes.Equal(buf[:n], msg) {
					errCh <- fmt.Errorf("client %d seq %d mismatch: got %q want %q", id, i, buf[:n], msg)
					return
				}
			}
		}(c)
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		if err != nil {
			t.Fatal(err)
		}
	}

	// 2. Jumbo datagram near max UDP payload (65000 bytes).
	jumboClient, err := net.DialUDP("udp", nil, listenAddr)
	if err != nil {
		t.Fatalf("DialUDP jumbo: %v", err)
	}
	defer jumboClient.Close()
	model.TuneUDPBuffers(jumboClient)

	jumbo := make([]byte, 65000)
	if _, err := rand.Read(jumbo); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	if _, err := jumboClient.Write(jumbo); err != nil {
		t.Fatalf("jumbo write: %v", err)
	}
	_ = jumboClient.SetReadDeadline(time.Now().Add(2 * time.Second))
	gotJumbo := make([]byte, 65535)
	n, err := jumboClient.Read(gotJumbo)
	if err != nil {
		t.Fatalf("jumbo read: %v", err)
	}
	if !bytes.Equal(gotJumbo[:n], jumbo) {
		t.Fatalf("jumbo mismatch: got len %d want len %d", n, len(jumbo))
	}
}

func TestL4UDPReplyTimeoutTightensFromLongIdleDeadline(t *testing.T) {
	backend, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP backend: %v", err)
	}
	defer backend.Close()

	// Reply to the first packet only; drop all subsequent packets.
	go func() {
		buf := make([]byte, 1024)
		replied := false
		for {
			n, peer, err := backend.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if !replied {
				replied = true
				_, _ = backend.WriteToUDP(buf[:n], peer)
			}
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := NewServer(ctx, []model.L4Rule{{
		ID:         7702,
		Protocol:   "udp",
		ListenHost: "127.0.0.1",
		ListenPort: 0,
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: backend.LocalAddr().(*net.UDPAddr).Port}},
		Enabled:    true,
	}}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()
	// Long idle timeout (30s) paired with short reply timeout (80ms).
	srv.setUDPTimeoutsForTest(80*time.Millisecond, 30*time.Second)

	client, err := net.DialUDP("udp", nil, srv.udpConns[0].LocalAddr().(*net.UDPAddr))
	if err != nil {
		t.Fatalf("DialUDP: %v", err)
	}
	defer client.Close()

	if _, err := client.Write([]byte("first")); err != nil {
		t.Fatal(err)
	}
	_ = client.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 64)
	if n, err := client.Read(buf); err != nil || string(buf[:n]) != "first" {
		t.Fatalf("first reply = (%q, %v)", buf[:n], err)
	}
	// Let pipeUDPReplies enter the 30s idle sleep.
	time.Sleep(20 * time.Millisecond)

	// Send second packet (which backend drops). Session should expire near 80ms, not 30s.
	started := time.Now()
	if _, err := client.Write([]byte("second-dropped")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if srv.udpSessionCount() == 0 {
			if elapsed := time.Since(started); elapsed > time.Second {
				t.Fatalf("session expired too slowly: %v", elapsed)
			}
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("session did not expire via tightened replyTimeout; count=%d", srv.udpSessionCount())
}

func TestL4UDPSlowPathFloodRespectsConcurrencyCapAndDrops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := NewServer(ctx, nil, nil, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	// Fill all 1024 slow-path slots to verify drop accounting.
	for i := 0; i < udpMaxConcurrentPackets; i++ {
		if !srv.tryAcquireUDPPacketSlot() {
			t.Fatalf("slot %d failed to acquire", i)
		}
	}
	if srv.tryAcquireUDPPacketSlot() {
		t.Fatal("expected acquire above cap to fail")
	}
	if got := srv.udpDroppedPackets.Load(); got != 1 {
		t.Fatalf("udpDroppedPackets = %d, want 1", got)
	}
	for i := 0; i < udpMaxConcurrentPackets; i++ {
		srv.releaseUDPPacketSlot()
	}
}

func TestL4TCPDirectMidStreamTrafficBlockAborts(t *testing.T) {
	backendLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer backendLn.Close()
	go func() {
		for {
			c, err := backendLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := NewServer(ctx, []model.L4Rule{{
		ID:         7703,
		Protocol:   "tcp",
		ListenHost: "127.0.0.1",
		ListenPort: 0,
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: backendLn.Addr().(*net.TCPAddr).Port}},
		Enabled:    true,
	}}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	conn, err := net.DialTimeout("tcp", srv.tcpListeners[0].Addr().String(), time.Second)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	if _, err := conn.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 64)
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := io.ReadFull(conn, buf[:5]); err != nil {
		t.Fatalf("initial echo failed: %v", err)
	}

	// Block traffic mid-stream and send data: proxy must abort the connection.
	srv.SetTrafficBlockState(TrafficBlockState{Blocked: true, Reason: "quota exceeded"})
	_, _ = conn.Write(bytes.Repeat([]byte("Z"), 8192))
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		_, err := conn.Read(buf)
		if err != nil {
			// Connection aborted/closed as expected (must not be a read timeout).
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				t.Fatalf("expected connection abort on mid-stream traffic block, got timeout")
			}
			return
		}
	}
}
