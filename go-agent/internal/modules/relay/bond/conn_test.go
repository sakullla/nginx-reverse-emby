package bond

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

// observedLane records the original offsets carried by one physical transport.
type observedLane struct {
	net.Conn
	mu        sync.Mutex
	offsets   map[uint64]bool
	block     chan struct{}
	entered   chan struct{}
	once      sync.Once
	closed    chan struct{}
	closeOnce sync.Once
}

func observe(c net.Conn) *observedLane {
	return &observedLane{Conn: c, offsets: make(map[uint64]bool), entered: make(chan struct{}), closed: make(chan struct{})}
}
func (l *observedLane) Write(p []byte) (int, error) {
	var header [headerSize]byte
	f, err := readFrame(bytes.NewReader(p), &header)
	if err != nil {
		return 0, err
	}
	defer f.release()
	if f.kind == dataFrame {
		l.mu.Lock()
		l.offsets[f.offset] = true
		l.mu.Unlock()
		l.once.Do(func() { close(l.entered) })
		if l.block != nil {
			select {
			case <-l.block:
			case <-l.closed:
				return 0, net.ErrClosed
			}
		}
	}
	return l.Conn.Write(p)
}
func (l *observedLane) Close() error {
	l.closeOnce.Do(func() { close(l.closed) })
	return l.Conn.Close()
}
func (l *observedLane) seen() map[uint64]bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	v := make(map[uint64]bool)
	for k := range l.offsets {
		v[k] = true
	}
	return v
}

type pair struct {
	left, right *Conn
	lanes       [2]*observedLane
}

func newPair(t *testing.T, blocked bool) pair {
	t.Helper()
	key := Key{7}
	var p pair
	for i := range p.lanes {
		a, b := net.Pipe()
		l := observe(a)
		if blocked && i == 0 {
			l.block = make(chan struct{})
		}
		p.lanes[i] = l
		if i == 0 {
			var err error
			p.left, err = New(key, l)
			if err != nil {
				t.Fatal(err)
			}
			p.right, err = New(key, b)
			if err != nil {
				t.Fatal(err)
			}
		} else {
			if err := p.left.Join(key, l); err != nil {
				t.Fatal(err)
			}
			if err := p.right.Join(key, b); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Cleanup(func() { p.left.Close(); p.right.Close() })
	if err := p.left.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if err := p.right.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		t.Fatal(err)
	}
	return p
}

func patterned(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i*19 + i/payloadSize)
	}
	return b
}

func BenchmarkBondTransfer(b *testing.B) {
	transportA, transportB := net.Pipe()
	key := Key{7}
	sender, err := New(key, transportA)
	if err != nil {
		b.Fatal(err)
	}
	defer sender.Close()
	receiver, err := New(key, transportB)
	if err != nil {
		b.Fatal(err)
	}
	defer receiver.Close()
	extraA, extraB := net.Pipe()
	if err := sender.Join(key, extraA); err != nil {
		b.Fatal(err)
	}
	if err := receiver.Join(key, extraB); err != nil {
		b.Fatal(err)
	}
	payload := patterned(256 << 10)
	dst := make([]byte, len(payload))
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			if _, err := sender.Write(payload); err != nil {
				return
			}
		}
	}()
	b.Cleanup(func() { <-done })
	if _, err := io.ReadFull(receiver, dst); err != nil || !bytes.Equal(dst, payload) {
		b.Fatalf("warmup transfer: %v", err)
	}
	b.SetBytes(int64(len(payload)))
	b.ReportAllocs()
	for b.Loop() {
		if _, err := io.ReadFull(receiver, dst); err != nil {
			b.Fatal(err)
		}
	}
}

func send(c *Conn, b []byte) <-chan error {
	done := make(chan error, 1)
	go func() {
		n, err := c.Write(b)
		if err == nil && n != len(b) {
			err = io.ErrShortWrite
		}
		if err == nil {
			err = c.CloseWrite()
		}
		done <- err
	}()
	return done
}

func TestIndependentLanesAndHalfClose(t *testing.T) {
	p := newPair(t, false)
	b := patterned(20*payloadSize + 17)
	done := send(p.left, b)
	got, err := io.ReadAll(p.right)
	if err != nil || !bytes.Equal(got, b) {
		t.Fatalf("request bytes=%d err=%v", len(got), err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	first, second := p.lanes[0].seen(), p.lanes[1].seen()
	if len(first) == 0 || len(second) == 0 {
		t.Fatalf("lane payload frame counts %d, %d", len(first), len(second))
	}
	unique := 0
	for offset := range first {
		if !second[offset] {
			unique++
		}
	}
	secondUnique := 0
	for offset := range second {
		if !first[offset] {
			secondUnique++
		}
	}
	if unique == 0 || secondUnique == 0 {
		t.Fatal("missing distinct bytes per lane")
	}
	if _, err := p.left.Write([]byte{1}); !errors.Is(err, net.ErrClosed) {
		t.Fatal(err)
	}
	reply := []byte("response after receiving FIN")
	done = send(p.right, reply)
	got, err = io.ReadAll(p.left)
	if err != nil || !bytes.Equal(got, reply) {
		t.Fatalf("response=%q err=%v", got, err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSurvivesStalledOrFailedLane(t *testing.T) {
	for _, mode := range []string{"drop", "stall"} {
		t.Run(mode, func(t *testing.T) {
			p := newPair(t, true)
			b := patterned(40*payloadSize + 57)
			done := send(p.left, b)
			select {
			case <-p.lanes[0].entered:
			case <-time.After(2 * time.Second):
				t.Fatal("blocked lane carried no data")
			}
			select {
			case <-p.lanes[1].entered:
			case <-time.After(2 * time.Second):
				t.Fatal("other lane did not transmit concurrently")
			}
			if mode == "drop" {
				_ = p.lanes[0].Close()
			}
			got, err := io.ReadAll(p.right)
			if err != nil || !bytes.Equal(got, b) {
				t.Fatalf("bytes=%d error=%v", len(got), err)
			}
			if mode == "stall" {
				close(p.lanes[0].block)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
			if stats := p.left.Stats(); stats.ReplayBytes == 0 || stats.DataBytes < uint64(len(b)) {
				t.Fatalf("failover stats %+v", stats)
			}
			done = send(p.right, []byte("reverse direction"))
			got, err = io.ReadAll(p.left)
			if err != nil || string(got) != "reverse direction" {
				t.Fatalf("reply=%q error=%v", got, err)
			}
			if err := <-done; err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWindowUsesConsumedCreditsAndDeadline(t *testing.T) {
	p := newPair(t, false)
	// Use small frames. No reads at the peer means no additional credit,
	// even after it has acknowledged receipt of the entire window.
	for range window - 1 {
		if _, err := p.left.Write([]byte{1}); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 1)
	go func() { _, err := p.left.Write([]byte{2}); done <- err }()
	if err := p.left.SetWriteDeadline(time.Now().Add(25 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if err := <-done; !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal(err)
	}
	if err := p.left.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 1)
	if _, err := io.ReadFull(p.right, buf); err != nil || buf[0] != 1 {
		t.Fatalf("%v %v", buf, err)
	}
	if _, err := p.left.Write([]byte{3}); err != nil {
		t.Fatal(err)
	}
	if err := p.left.SetReadDeadline(time.Now().Add(time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.left.Read(buf); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatal(err)
	}
	if err := p.left.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.right.Write([]byte{4}); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadFull(p.left, buf); err != nil || buf[0] != 4 {
		t.Fatalf("%v %v", buf, err)
	}
}

func TestFailureClosesWaitersAndRejectsJoin(t *testing.T) {
	p := newPair(t, false)
	other, peer := net.Pipe()
	defer other.Close()
	defer peer.Close()
	if err := p.left.Join(Key{8}, other); !errors.Is(err, ErrJoin) {
		t.Fatal(err)
	}
	for _, l := range p.lanes {
		_ = l.Close()
	}
	select {
	case <-p.left.Done():
	case <-time.After(time.Second):
		t.Fatal("loss did not close session")
	}
	if _, err := p.left.Read(make([]byte, 1)); err == nil || errors.Is(err, io.EOF) {
		t.Fatalf("truncated stream returned %v", err)
	}
	if _, err := p.left.Write([]byte{1}); err == nil {
		t.Fatal("write after lane loss succeeded")
	}
	if err := p.left.Join(Key{7}, other); !errors.Is(err, ErrJoin) {
		t.Fatal(err)
	}
}

func TestWireOrderDuplicatesAndFinalOffset(t *testing.T) {
	a, b := net.Pipe()
	c, err := New(Key{1}, a)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	defer b.Close()
	if err := c.SetDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	go io.Copy(io.Discard, b)
	first := encode(dataFrame, 0, 0, []byte("ab"))
	second := encode(dataFrame, 1, 2, []byte("cd"))
	fin := encode(finFrame, 2, 4, nil)
	for _, wire := range [][]byte{fin, second, second, first} {
		if _, err := b.Write(wire); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := io.ReadAll(c)
	if err != nil || !slices.Equal(buf, []byte("abcd")) {
		t.Fatalf("read=%q err=%v", buf, err)
	}
}

func TestRejectsInvalidWire(t *testing.T) {
	for name, frames := range map[string][][]byte{
		"offset":                {encode(dataFrame, 0, 9, []byte("x"))},
		"ack":                   {encode(ackFrame, 1, 0, nil)},
		"window":                {encode(dataFrame, window, 0, []byte("x"))},
		"past-fin":              {encode(dataFrame, 1, 0, []byte("x")), encode(finFrame, 0, 0, nil)},
		"conflicting-duplicate": {encode(dataFrame, 1, 1, []byte("x")), encode(dataFrame, 1, 1, []byte("y"))},
	} {
		t.Run(name, func(t *testing.T) {
			a, b := net.Pipe()
			c, err := New(Key{1}, a)
			if err != nil {
				t.Fatal(err)
			}
			defer c.Close()
			defer b.Close()
			for _, f := range frames {
				if _, err := b.Write(f); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-c.Done():
			case <-time.After(time.Second):
				t.Fatal("invalid frame accepted")
			}
			if _, err := c.Write([]byte("x")); !errors.Is(err, errProtocol) {
				t.Fatal(err)
			}
		})
	}
}

func TestBothDirectionsCanHalfCloseAtFullWindow(t *testing.T) {
	p := newPair(t, false)
	for range window - 1 {
		if _, err := p.left.Write([]byte{1}); err != nil {
			t.Fatal(err)
		}
		if _, err := p.right.Write([]byte{2}); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 2)
	go func() { done <- p.left.CloseWrite() }()
	go func() { done <- p.right.CloseWrite() }()
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []*Conn{p.left, p.right} {
		got, err := io.ReadAll(c)
		if err != nil || len(got) != window-1 {
			t.Fatalf("read %d, %v", len(got), err)
		}
	}
}

func TestCloseCancelsConcurrentBlockedIO(t *testing.T) {
	p := newPair(t, false)
	for range window - 1 {
		if _, err := p.left.Write([]byte{1}); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan error, 2)
	go func() { _, err := p.left.Write([]byte{1}); done <- err }()
	go func() { _, err := p.left.Read(make([]byte, 1)); done <- err }()
	if err := p.left.Close(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case err := <-done:
			if !errors.Is(err, net.ErrClosed) {
				t.Fatal(err)
			}
		case <-time.After(time.Second):
			t.Fatal("Close left blocked IO")
		}
	}
}

func TestIndependentTCPTransports(t *testing.T) {
	if testing.Short() {
		t.Skip("requires loopback TCP sockets")
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	var left, right *Conn
	var lanes [2]*observedLane
	for i := range lanes {
		socket, err := net.DialTimeout("tcp4", listener.Addr().String(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { socket.Close() })
		peer, err := listener.Accept()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { peer.Close() })
		lanes[i] = observe(socket)
		if i == 0 {
			left, err = New(Key{9}, lanes[i])
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { left.Close() })
			right, err = New(Key{9}, peer)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { right.Close() })
		} else {
			if err := left.Join(Key{9}, lanes[i]); err != nil {
				t.Fatal(err)
			}
			if err := right.Join(Key{9}, peer); err != nil {
				t.Fatal(err)
			}
		}
	}
	if lanes[0].LocalAddr().String() == lanes[1].LocalAddr().String() {
		t.Fatal("expected distinct TCP connections")
	}
	deadline := time.Now().Add(5 * time.Second)
	if err := left.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if err := right.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	payload := patterned(3 << 20)
	done := send(left, payload)
	got, err := io.ReadAll(right)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("read %d, %v", len(got), err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if len(lanes[0].seen()) == 0 || len(lanes[1].seen()) == 0 {
		t.Fatal("one TCP connection carried no payload")
	}
}

func TestFourLanesTransferFullWindow(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, MaxLanes)
	go func() {
		for range MaxLanes {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepted <- c
		}
	}()
	var left, right *Conn
	for i := range MaxLanes {
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		peer := <-accepted
		if i == 0 {
			left, err = New(Key{11}, c)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { left.Close() })
			right, err = New(Key{11}, peer)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { right.Close() })
		} else {
			if err := left.Join(Key{11}, c); err != nil {
				t.Fatal(err)
			}
			if err := right.Join(Key{11}, peer); err != nil {
				t.Fatal(err)
			}
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	if err := left.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	if err := right.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	payload := patterned(72 << 20)
	done := send(left, payload)
	got, err := io.ReadAll(right)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("read %d, %v", len(got), err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	stats := left.LaneStats()
	if len(stats) != MaxLanes {
		t.Fatalf("expected %d lanes, got %d", MaxLanes, len(stats))
	}
	active := 0
	for _, s := range stats {
		if s.SentBytes > 0 {
			active++
		}
	}
	if active < 2 {
		t.Fatalf("expected multi-lane delivery, stats=%+v", stats)
	}
}

// delayedLane models a healthy long-haul transport: writes are buffered
// like a kernel socket and delivered in order after a one-way delay.
type delayedLane struct {
	net.Conn
	queue chan delayedWrite
	once  sync.Once
	done  chan struct{}
}

type delayedWrite struct {
	due  time.Time
	data []byte
}

func delay(c net.Conn) *delayedLane {
	l := &delayedLane{Conn: c, queue: make(chan delayedWrite, 4096), done: make(chan struct{})}
	go func() {
		for {
			select {
			case w := <-l.queue:
				time.Sleep(time.Until(w.due))
				if _, err := l.Conn.Write(w.data); err != nil {
					return
				}
			case <-l.done:
				return
			}
		}
	}()
	return l
}

func (l *delayedLane) write(p []byte, oneWay time.Duration) (int, error) {
	select {
	case <-l.done:
		return 0, net.ErrClosed
	case l.queue <- delayedWrite{due: time.Now().Add(oneWay), data: append([]byte(nil), p...)}:
		return len(p), nil
	}
}

func (l *delayedLane) Close() error {
	l.once.Do(func() { close(l.done) })
	return l.Conn.Close()
}

type oneWayLane struct {
	*delayedLane
	oneWay time.Duration
}

func (l oneWayLane) Write(p []byte) (int, error) { return l.write(p, l.oneWay) }

func TestHealthyLongRoundTripLanesDoNotReplay(t *testing.T) {
	const oneWay = 450 * time.Millisecond // RTT above the former fixed 750 ms retry
	key := Key{9}
	var left, right *Conn
	for i := range 2 {
		a, b := net.Pipe()
		la, lb := oneWayLane{delay(a), oneWay}, oneWayLane{delay(b), oneWay}
		if i == 0 {
			var err error
			if left, err = New(key, la); err != nil {
				t.Fatal(err)
			}
			if right, err = New(key, lb); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { left.Close(); right.Close() })
			continue
		}
		if err := left.Join(key, la); err != nil {
			t.Fatal(err)
		}
		if err := right.Join(key, lb); err != nil {
			t.Fatal(err)
		}
	}
	left.SetRTTHint(2 * oneWay)
	right.SetRTTHint(2 * oneWay)
	_ = left.SetDeadline(time.Now().Add(10 * time.Second))
	_ = right.SetDeadline(time.Now().Add(10 * time.Second))
	b := patterned(96*payloadSize + 5)
	done := send(left, b)
	got, err := io.ReadAll(right)
	if err != nil || !bytes.Equal(got, b) {
		t.Fatalf("bytes=%d err=%v", len(got), err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if stats := left.Stats(); stats.ReplayBytes != 0 || stats.DataBytes != uint64(len(b)) {
		t.Fatalf("healthy lanes duplicated payload: %+v", stats)
	}
	for i, lane := range left.LaneStats() {
		if lane.SentBytes == 0 {
			t.Fatalf("lane %d carried no payload", i)
		}
	}
}

func TestBurstStartsWithSmallFrames(t *testing.T) {
	p := newPair(t, false)
	b := patterned(4 * payloadSize)
	done := send(p.left, b)
	got, err := io.ReadAll(p.right)
	if err != nil || !bytes.Equal(got, b) {
		t.Fatalf("bytes=%d err=%v", len(got), err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	var offsets []uint64
	for _, l := range p.lanes {
		for offset := range l.seen() {
			offsets = append(offsets, offset)
		}
	}
	slices.Sort(offsets)
	if len(offsets) < 3 || offsets[1] != initialFrameSize || offsets[2] != 3*initialFrameSize {
		t.Fatalf("burst did not ramp frame sizes: %v", offsets[:min(len(offsets), 4)])
	}
}

type sinkWriteConn struct {
	net.Conn
	dropWrite bool
	closed    chan struct{}
	once      sync.Once
}

func newSinkWritePipe(bothWays bool) (*sinkWriteConn, *sinkWriteConn) {
	a, b := net.Pipe()
	return &sinkWriteConn{Conn: a, dropWrite: true, closed: make(chan struct{})},
		&sinkWriteConn{Conn: b, dropWrite: bothWays, closed: make(chan struct{})}
}

func (c *sinkWriteConn) Write(p []byte) (int, error) {
	if !c.dropWrite {
		return c.Conn.Write(p)
	}
	select {
	case <-c.closed:
		return 0, net.ErrClosed
	default:
		// Model a blackholed socket whose kernel send buffer still accepts writes.
		return len(p), nil
	}
}

func (c *sinkWriteConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return c.Conn.Close()
}

func TestStalledLaneProbeReplaysOnHealthyLane(t *testing.T) {
	a0, b0 := newSinkWritePipe(false)
	a1, b1 := net.Pipe()
	key := Key{12}
	left, err := New(key, a0)
	if err != nil {
		t.Fatal(err)
	}
	defer left.Close()
	right, err := New(key, b0)
	if err != nil {
		t.Fatal(err)
	}
	defer right.Close()
	if err := left.Join(key, a1); err != nil {
		t.Fatal(err)
	}
	if err := right.Join(key, b1); err != nil {
		t.Fatal(err)
	}
	left.SetRTTHint(50 * time.Millisecond)

	msg1 := []byte("first-frame-marks-lane-stalled")
	if _, err := left.Write(msg1); err != nil {
		t.Fatal(err)
	}
	got1 := make([]byte, len(msg1))
	_ = right.SetReadDeadline(time.Now().Add(4 * time.Second))
	if _, err := io.ReadFull(right, got1); err != nil || !bytes.Equal(got1, msg1) {
		t.Fatalf("first frame: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		left.mu.Lock()
		ready := left.ackSeq == left.nextSeq && !left.lanes[0].stalledAt.IsZero() && left.lanes[0].pending == 0
		left.mu.Unlock()
		if ready {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Expire the probe cooldown and let the stalled lane claim a second frame
	// while the healthy lane is momentarily busy, then release the healthy lane.
	left.mu.Lock()
	if left.lanes[0].stalledAt.IsZero() {
		left.mu.Unlock()
		t.Fatal("expected blackholed lane to be marked stalled")
	}
	left.lanes[0].probeAfter = time.Time{}
	left.lanes[1].busy = true
	left.mu.Unlock()

	msg2 := []byte("second-probe-frame-must-still-replay")
	if _, err := left.Write(msg2); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		left.mu.Lock()
		claimed := left.lanes[0].pending == 1
		left.mu.Unlock()
		if claimed {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	left.mu.Lock()
	left.lanes[1].busy = false
	left.changed.Broadcast()
	left.mu.Unlock()

	got2 := make([]byte, len(msg2))
	_ = right.SetReadDeadline(time.Now().Add(4 * time.Second))
	if _, err := io.ReadFull(right, got2); err != nil || !bytes.Equal(got2, msg2) {
		t.Fatalf("stalled probe frame never replayed on healthy lane: %v", err)
	}
}

func TestDuplicateFrameResendsLostAckOnHealthyLane(t *testing.T) {
	a0, b0 := newSinkWritePipe(true)
	a1, b1 := net.Pipe()
	key := Key{13}
	left, err := New(key, a0)
	if err != nil {
		t.Fatal(err)
	}
	defer left.Close()
	right, err := New(key, b0)
	if err != nil {
		t.Fatal(err)
	}
	defer right.Close()
	if err := left.Join(key, a1); err != nil {
		t.Fatal(err)
	}
	if err := right.Join(key, b1); err != nil {
		t.Fatal(err)
	}
	left.SetRTTHint(50 * time.Millisecond)
	right.SetRTTHint(50 * time.Millisecond)

	payload := []byte("ack-must-recover-across-healthy-lane")
	_ = left.SetWriteDeadline(time.Now().Add(5 * time.Second))
	_ = right.SetReadDeadline(time.Now().Add(5 * time.Second))
	done := send(left, payload)
	got, err := io.ReadAll(right)
	if err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("read payload=%q err=%v", got, err)
	}
	if err := <-done; err != nil {
		t.Fatalf("CloseWrite hung after lost ACK on blackholed lane: %v", err)
	}
}
