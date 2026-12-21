package l4

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net"
	"sync"
	"sync/atomic"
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

	// Block traffic mid-stream WITHOUT writing any more bytes: active tracked
	// TCP connections must be aborted immediately (even if blocked in Linux splice).
	srv.SetTrafficBlockState(TrafficBlockState{Blocked: true, Reason: "quota exceeded"})
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	for {
		_, err := conn.Read(buf)
		if err != nil {
			// Connection aborted/closed as expected (must not be a read timeout).
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				t.Fatalf("expected immediate connection abort on mid-stream traffic block, got timeout")
			}
			return
		}
	}
}

func TestL4UDPStartupDropExpiresAtReplyTimeoutNotIdleTimeout(t *testing.T) {
	// Regression test for P1 Finding 3: on a brand-new UDP session (where
	// pipeUDPReplies starts with readDeadlineUnixNano == 0 concurrently with the
	// first packet's markUDPSessionWrite), a dropped first packet must expire at
	// replyTimeout (60ms), never hang waiting for idleTimeout (30s).
	backend, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP backend: %v", err)
	}
	defer backend.Close()
	// Blackhole backend: never replies.

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := NewServer(ctx, []model.L4Rule{{
		ID:         7704,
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
	srv.setUDPTimeoutsForTest(60*time.Millisecond, 30*time.Second)

	// Run multiple independent sessions to exercise startup scheduling interleavings.
	for i := 0; i < 5; i++ {
		client, err := net.DialUDP("udp", nil, srv.udpConns[0].LocalAddr().(*net.UDPAddr))
		if err != nil {
			t.Fatalf("DialUDP[%d]: %v", i, err)
		}
		started := time.Now()
		if _, err := client.Write([]byte("blackholed-first-packet")); err != nil {
			_ = client.Close()
			t.Fatalf("Write[%d]: %v", i, err)
		}
		deadline := time.Now().Add(1500 * time.Millisecond)
		for time.Now().Before(deadline) {
			if srv.udpSessionCount() == 0 && time.Since(started) >= 40*time.Millisecond {
				break
			}
			time.Sleep(15 * time.Millisecond)
		}
		_ = client.Close()
		if srv.udpSessionCount() != 0 {
			t.Fatalf("iteration %d: session failed to expire at replyTimeout (likely stuck on 30s idleTimeout)", i)
		}
	}
}

type blockingWriteUDPUpstream struct {
	writeEntered chan struct{}
	releaseWrite chan struct{}
	closed       chan struct{}
	enterOnce    sync.Once
	closeOnce    sync.Once
	writeCount   atomic.Int32
}

func (u *blockingWriteUDPUpstream) Close() error {
	u.closeOnce.Do(func() { close(u.closed) })
	return nil
}
func (*blockingWriteUDPUpstream) SetReadDeadline(time.Time) error  { return nil }
func (*blockingWriteUDPUpstream) SetWriteDeadline(time.Time) error { return nil }
func (u *blockingWriteUDPUpstream) ReadPacket() (udpUpstreamPacket, error) {
	<-u.closed
	return udpUpstreamPacket{}, net.ErrClosed
}
func (u *blockingWriteUDPUpstream) WritePacket(payload []byte) error {
	if u.writeCount.Add(1) == 1 {
		// Allow warmup packet to succeed so the session becomes established/ready.
		return nil
	}
	u.enterOnce.Do(func() { close(u.writeEntered) })
	select {
	case <-u.releaseWrite:
		return nil
	case <-u.closed:
		return net.ErrClosed
	}
}

func TestL4UDPStalledRelaySessionDoesNotHeadOfLineBlockOtherClients(t *testing.T) {
	// Regression test for P1 Finding 4: an established non-direct UDP session
	// (e.g., stream-backed relay/egress) whose WritePacket blocks must NOT stall
	// udpReadLoop for other direct UDP clients sharing the same listener.
	fastBackend, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP fastBackend: %v", err)
	}
	defer fastBackend.Close()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, peer, err := fastBackend.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = fastBackend.WriteToUDP(buf[:n], peer)
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, err := NewServer(ctx, []model.L4Rule{{
		ID:         7705,
		Protocol:   "udp",
		ListenHost: "127.0.0.1",
		ListenPort: 0,
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: fastBackend.LocalAddr().(*net.UDPAddr).Port}},
		Enabled:    true,
	}}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	defer srv.Close()

	stalledUpstream := &blockingWriteUDPUpstream{
		writeEntered: make(chan struct{}),
		releaseWrite: make(chan struct{}),
		closed:       make(chan struct{}),
	}
	defer close(stalledUpstream.releaseWrite)

	var dialSeq atomic.Int32
	srv.udpDialer = func(_ model.L4Rule, _ string) (udpUpstream, l4Candidate, error) {
		if dialSeq.Add(1) == 1 {
			// First client gets a non-direct (stream-like) upstream that blocks on packet #2.
			return stalledUpstream, l4Candidate{address: "stalled-relay:9000", directUDPPath: false}, nil
		}
		// Second client gets a real directUDPUpstream to fastBackend.
		up, err := net.DialUDP("udp", nil, fastBackend.LocalAddr().(*net.UDPAddr))
		if err != nil {
			return nil, l4Candidate{}, err
		}
		return &directUDPUpstream{conn: up}, l4Candidate{address: fastBackend.LocalAddr().String(), directUDPPath: true}, nil
	}

	listenAddr := srv.udpConns[0].LocalAddr().(*net.UDPAddr)
	stalledClient, err := net.DialUDP("udp", nil, listenAddr)
	if err != nil {
		t.Fatalf("DialUDP stalledClient: %v", err)
	}
	defer stalledClient.Close()

	// Warm up stalledClient so its session is established/ready.
	if _, err := stalledClient.Write([]byte("warmup-stalled")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) && stalledUpstream.writeCount.Load() < 1 {
		time.Sleep(5 * time.Millisecond)
	}
	if stalledUpstream.writeCount.Load() < 1 {
		t.Fatal("stalledClient warmup packet did not reach upstream")
	}

	// Send packet #2 from stalledClient -> blocks inside stalledUpstream.WritePacket.
	if _, err := stalledClient.Write([]byte("stall-now")); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stalledUpstream.writeEntered:
	case <-time.After(time.Second):
		t.Fatal("stalledUpstream.WritePacket did not block as expected")
	}

	// While stalledClient's established non-direct session is blocked in WritePacket,
	// fastClient MUST still be served promptly over the same UDP listener.
	fastClient, err := net.DialUDP("udp", nil, listenAddr)
	if err != nil {
		t.Fatalf("DialUDP fastClient: %v", err)
	}
	defer fastClient.Close()

	reply := make([]byte, 64)
	for i := 0; i < 10; i++ {
		msg := []byte(fmt.Sprintf("fast-ping-%d", i))
		if _, err := fastClient.Write(msg); err != nil {
			t.Fatalf("fastClient write %d: %v", i, err)
		}
		_ = fastClient.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		n, err := fastClient.Read(reply)
		if err != nil {
			t.Fatalf("fastClient read %d blocked by stalled relay session: %v", i, err)
		}
		if !bytes.Equal(reply[:n], msg) {
			t.Fatalf("fastClient reply %d = %q, want %q", i, reply[:n], msg)
		}
	}
}
