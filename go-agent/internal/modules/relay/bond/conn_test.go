package bond

import (
	"bytes"
	"io"
	"net"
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
			// Every frame held by the first lane must have reached the receiver via the second.
			replayed := p.lanes[1].seen()
			for offset := range p.lanes[0].seen() {
				if !replayed[offset] {
					t.Fatalf("missing replay at offset %d", offset)
				}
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
