package bond

import (
	"bytes"
	"crypto/subtle"
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"
)

// Key identifies an already authenticated session on a particular relay.
type Key [32]byte

// LaneStats describes an active physical transport, including complete
// data-frame payloads transmitted in each direction. Retries count attempts
// after the first assignment of a frame offset, even if that attempt failed.
type LaneStats struct {
	LocalAddr, RemoteAddr                 string
	SentBytes, ReceivedBytes, ReplayBytes uint64
}

// Stats counts complete payloads written to physical transports. ReplayBytes
// is the subset sent after an earlier attempt at the same frame.
type Stats struct {
	DataBytes, ReplayBytes uint64
}

var (
	ErrJoin      = errors.New("relay bond join rejected")
	errLanesLost = errors.New("relay bond lost every transport")
)

const (
	ackCoalesceFrames = 8
	initialFrameSize  = 8 << 10
)

// Conn accepts a bounded window of frames in each direction. Two goroutines
// per lane move frames independently; no physical I/O holds the session lock.
type Conn struct {
	mu            sync.Mutex
	writeMu       sync.Mutex
	changed       *sync.Cond
	key           Key
	lanes         [MaxLanes]*lane
	laneCount     int
	local, remote net.Addr
	err           error
	done          chan struct{}

	tx                  [window]outgoing
	nextSeq, nextOffset uint64
	ackSeq, peerRead    uint64
	writeClosed         bool
	schedule            uint64
	stats               Stats
	retry               *time.Timer
	// Replays are reserved for transports that hold the oldest unacknowledged
	// frame without progress. Queueing on a healthy transport is not a stall.
	minRTT, rttHint time.Duration
	progressAt      time.Time
	// Smoothed wait and variation of the oldest frame between acknowledgement
	// advances: the quantity compared against the stall timeout. It absorbs
	// skew between transports queued behind one shared bottleneck.
	headWait, headVar time.Duration
	// frameLimit grows from initialFrameSize so the first bytes of a burst
	// fit in fresh congestion windows instead of waiting for a whole frame.
	frameLimit int

	rx                                [window]frame
	recvSeq, recvOffset, readSeq      uint64
	ackScheduledSeq, ackScheduledRead uint64
	ackSent                           uint64
	ackSchedule                       uint64
	ackNeeded                         bool
	readAt                            int
	recvFIN                           bool

	readDeadline, writeDeadline time.Time
	readTimer, writeTimer       *time.Timer
}

type outgoing struct {
	buf      *wireBuf
	copies   uint8 // bit per physical lane with this frame in flight
	sent     time.Time
	replayed bool
}

type lane struct {
	net.Conn
	bit        uint8
	busy       bool
	lastPick   uint64
	lastAck    uint64
	pending    int
	counts     LaneStats
	ackWire    [headerSize]byte
	stalledAt  time.Time // zero while the transport makes progress
	stalls     int
	probeAfter time.Time
}

var _ net.Conn = (*Conn)(nil)

// New takes ownership of first on success. Both peers must finish the
// external version, identity and session-key handshake before attaching it.
func New(key Key, first net.Conn) (*Conn, error) {
	if key == (Key{}) || first == nil {
		return nil, ErrJoin
	}
	c := &Conn{key: key, local: first.LocalAddr(), remote: first.RemoteAddr(), done: make(chan struct{})}
	c.changed = sync.NewCond(&c.mu)
	if err := c.Join(key, first); err != nil {
		return nil, err
	}
	return c, nil
}

// Join attaches an independently established physical connection. The caller
// retains it on error. Authentication and rule-generation binding belong to
// the relay listener, which must verify them before calling Join.
func (c *Conn) Join(key Key, transport net.Conn) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if subtle.ConstantTimeCompare(key[:], c.key[:]) != 1 || transport == nil || c.err != nil || c.laneCount >= MaxLanes {
		return ErrJoin
	}
	for i, l := range c.lanes {
		if l != nil {
			continue
		}
		l = &lane{Conn: transport, bit: 1 << i, counts: LaneStats{LocalAddr: transport.LocalAddr().String(), RemoteAddr: transport.RemoteAddr().String()}}
		c.lanes[i] = l
		c.laneCount++
		c.armRetryLocked()
		c.changed.Broadcast()
		go c.readLane(l)
		go c.writeLane(l)
		return nil
	}
	return ErrJoin
}

// SetRTTHint seeds stall detection before the first acknowledgement, using
// a round-trip time measured by the transport handshake. Smaller values win.
func (c *Conn) SetRTTHint(d time.Duration) {
	if d <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rttHint == 0 || d < c.rttHint {
		c.rttHint = d
		c.armRetryLocked()
	}
}

func (c *Conn) LaneStats() []LaneStats {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]LaneStats, 0, c.laneCount)
	for _, l := range c.lanes {
		if l != nil {
			out = append(out, l.counts)
		}
	}
	return out
}

func (c *Conn) Stats() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.stats
}

func (c *Conn) Done() <-chan struct{} { return c.done }
func (c *Conn) LocalAddr() net.Addr   { return c.local }
func (c *Conn) RemoteAddr() net.Addr  { return c.remote }

func (c *Conn) readLane(l *lane) {
	var header [headerSize]byte
	for {
		f, err := readFrame(l, &header)
		if err != nil {
			if errors.Is(err, errProtocol) {
				c.abort(err)
			} else {
				c.drop(l)
			}
			return
		}
		c.mu.Lock()
		if !c.liveLocked(l) {
			c.mu.Unlock()
			f.release()
			return
		}
		if f.kind == ackFrame {
			err = c.ackLocked(f)
		} else {
			received := len(f.body)
			err = c.receiveLocked(&f)
			if err == nil {
				l.counts.ReceivedBytes += uint64(received)
			}
		}
		f.release()
		if err != nil {
			lanes := c.abortLocked(err)
			c.mu.Unlock()
			closeLanes(lanes)
			return
		}
		c.changed.Broadcast()
		c.mu.Unlock()
	}
}

func (c *Conn) liveLocked(l *lane) bool {
	for _, live := range c.lanes {
		if live == l {
			return true
		}
	}
	return false
}

func (c *Conn) receiveLocked(f *frame) error {
	// A delayed duplicate of an already consumed frame needs no storage,
	// but the peer may have missed our ACK on a stalled lane: re-send it.
	if f.seq < c.readSeq {
		if c.recvSeq > 0 || c.readSeq > 0 {
			c.ackNeeded = true
		}
		return nil
	}
	if f.seq-c.readSeq >= window || f.seq == ^uint64(0) {
		return errProtocol
	}
	s := &c.rx[f.seq%window]
	if s.kind != 0 {
		if f.kind != s.kind || f.offset != s.offset || !bytes.Equal(f.body, s.body) {
			return errProtocol
		}
		if c.recvSeq > 0 || c.readSeq > 0 {
			c.ackNeeded = true
		}
		return nil
	}
	if c.recvFIN {
		return errProtocol
	}
	*s = *f
	*f = frame{}
	for {
		next := c.rx[c.recvSeq%window]
		if next.kind == 0 || next.seq != c.recvSeq {
			break
		}
		if c.recvFIN || next.offset != c.recvOffset || ^uint64(0)-next.offset < uint64(len(next.body)) {
			return errProtocol
		}
		c.recvSeq++
		c.recvOffset += uint64(len(next.body))
		if next.kind == finFrame {
			c.recvFIN = true
			for _, buffered := range c.rx {
				if buffered.kind != 0 && buffered.seq >= c.recvSeq {
					return errProtocol
				}
			}
			break
		}
	}
	return nil
}

func (c *Conn) ackLocked(f frame) error {
	if f.seq > c.nextSeq || f.offset > f.seq {
		return errProtocol
	}
	now := time.Now()
	if f.seq > c.ackSeq {
		if head := &c.tx[c.ackSeq%window]; !head.sent.IsZero() && !head.replayed {
			start := head.sent
			if c.progressAt.After(start) {
				start = c.progressAt
			}
			c.observeHeadWaitLocked(now.Sub(start))
		}
	}
	for seq := c.ackSeq; seq < f.seq; seq++ {
		s := &c.tx[seq%window]
		if s.sent.IsZero() {
			return errProtocol
		}
		for _, l := range c.lanes {
			if l == nil || s.copies&l.bit == 0 {
				continue
			}
			l.pending--
			// Only an unambiguous delivery proves this transport recovered.
			if s.copies == l.bit && !s.replayed {
				l.stalledAt = time.Time{}
				l.stalls = 0
				l.probeAfter = time.Time{}
			}
		}
		if !s.replayed {
			// The minimum excludes queueing behind earlier frames.
			if sample := now.Sub(s.sent); sample > 0 && (c.minRTT == 0 || sample < c.minRTT) {
				c.minRTT = sample
			}
		}
		if s.buf != nil {
			s.buf.refs--
			if s.buf.refs == 0 {
				s.buf.release()
			}
		}
		*s = outgoing{}
	}
	if f.seq > c.ackSeq {
		c.ackSeq = f.seq
		c.progressAt = now
		c.armRetryLocked()
	}
	c.peerRead = max(c.peerRead, f.offset)
	return nil
}

func (c *Conn) writeLane(l *lane) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for c.liveLocked(l) {
		wire, buf, ack, replay := c.nextWireLocked(l)
		if wire == nil {
			c.changed.Wait()
			continue
		}
		l.busy = true
		c.mu.Unlock()
		n, err := l.Write(wire)
		if err != nil || n != len(wire) {
			c.drop(l)
			c.mu.Lock()
			if buf != nil {
				buf.refs--
				if buf.refs == 0 {
					buf.release()
				}
			}
			return
		}
		c.mu.Lock()
		switch wire[0] {
		case ackFrame:
			c.ackSent = max(c.ackSent, ack)
		case dataFrame:
			n := uint64(len(wire) - headerSize)
			c.stats.DataBytes += n
			l.counts.SentBytes += n
			if replay {
				c.stats.ReplayBytes += n
				l.counts.ReplayBytes += n
			}
		}
		if buf != nil {
			buf.refs--
			if buf.refs == 0 {
				buf.release()
			}
		}
		l.busy = false
		c.changed.Broadcast()
	}
}

// A secondary copy is only needed when its original transport failed, or the
// oldest frame has stalled while an independent transport remains writable.
// Frames queued behind earlier data on a healthy transport are never copied:
// duplicates share the same bottleneck and reduce useful throughput.
const (
	defaultStallRTT = time.Second
	minStallTimeout = 750 * time.Millisecond
	maxStallTimeout = 12 * time.Second
)

// RFC 6298 style smoothing of the observed head-of-line wait.
func (c *Conn) observeHeadWaitLocked(sample time.Duration) {
	if sample < 0 {
		return
	}
	if c.headWait == 0 && c.headVar == 0 {
		c.headWait, c.headVar = sample, sample/2
		return
	}
	diff := c.headWait - sample
	if diff < 0 {
		diff = -diff
	}
	c.headVar = (3*c.headVar + diff) / 4
	c.headWait = (7*c.headWait + sample) / 8
}

func (c *Conn) stallTimeoutLocked() time.Duration {
	rtt := c.minRTT
	if rtt == 0 {
		rtt = c.rttHint
	}
	if rtt == 0 {
		rtt = defaultStallRTT
	}
	// Allow one loss-recovery round trip inside the transport, and the
	// usual variation of head-of-line waits seen on this session.
	timeout := max(2*rtt+500*time.Millisecond, c.headWait+4*c.headVar)
	return min(max(timeout, minStallTimeout), maxStallTimeout)
}

// The oldest unacknowledged frame stalls when neither it nor any earlier
// acknowledgement progressed within the timeout.
func (c *Conn) stallDeadlineLocked() time.Time {
	if c.laneCount < 2 || c.ackSeq == c.nextSeq {
		return time.Time{}
	}
	s := &c.tx[c.ackSeq%window]
	if s.sent.IsZero() || s.copies == 0 {
		return time.Time{}
	}
	start := s.sent
	if c.progressAt.After(start) {
		start = c.progressAt
	}
	return start.Add(c.stallTimeoutLocked())
}

func (c *Conn) markStallsLocked(now time.Time) {
	deadline := c.stallDeadlineLocked()
	if deadline.IsZero() || now.Before(deadline) {
		return
	}
	headFrame := &c.tx[c.ackSeq%window]
	head := headFrame.copies
	healthy := 0
	timeout := c.stallTimeoutLocked()
	for _, l := range c.lanes {
		if l == nil {
			continue
		}
		if head&l.bit != 0 && (l.stalledAt.IsZero() || headFrame.sent.After(l.stalledAt)) {
			l.stalledAt = now
			l.stalls++
			backoff := timeout << min(l.stalls-1, 3)
			l.probeAfter = now.Add(min(backoff, maxStallTimeout))
		}
		if l.stalledAt.IsZero() {
			healthy++
		}
	}
	if healthy == 0 {
		// Every transport looks stalled; restart observation instead of
		// cycling duplicates through equally blocked transports.
		for _, l := range c.lanes {
			if l != nil {
				l.stalledAt = time.Time{}
				l.stalls = 0
				l.probeAfter = time.Time{}
			}
		}
		c.progressAt = now
		c.armRetryLocked()
	}
}

// A frame may be copied when every transport carrying it had already stalled
// when the frame was assigned to it.
func (c *Conn) replayableLocked(s *outgoing) bool {
	for _, l := range c.lanes {
		if l == nil || s.copies&l.bit == 0 {
			continue
		}
		if l.stalledAt.IsZero() || s.sent.After(l.stalledAt) {
			return false
		}
	}
	return true
}

func (c *Conn) retryDeadlineLocked() time.Time {
	if deadline := c.stallDeadlineLocked(); !deadline.IsZero() {
		return deadline
	}
	// If the oldest unsent frame is waiting only because idle stalled lanes
	// are in probe cooldown, wake when the earliest cooldown expires.
	if c.ackSeq == c.nextSeq {
		return time.Time{}
	}
	if s := &c.tx[c.ackSeq%window]; s.copies != 0 {
		return time.Time{}
	}
	var earliest time.Time
	for _, l := range c.lanes {
		if l != nil && !l.busy && !l.probeAfter.IsZero() {
			if earliest.IsZero() || l.probeAfter.Before(earliest) {
				earliest = l.probeAfter
			}
		}
	}
	return earliest
}

func (c *Conn) armRetryLocked() {
	if c.retry != nil {
		c.retry.Stop()
	}
	deadline := c.retryDeadlineLocked()
	if deadline.IsZero() {
		return
	}
	delay := time.Until(deadline)
	if delay <= 0 {
		c.changed.Broadcast()
		return
	}
	if c.retry == nil {
		c.retry = time.AfterFunc(delay, c.wake)
	} else {
		c.retry.Reset(delay)
	}
}

func (c *Conn) wake() {
	c.mu.Lock()
	c.changed.Broadcast()
	c.mu.Unlock()
}

func (c *Conn) hasHealthyLaneLocked(exclude *lane) bool {
	for _, peer := range c.lanes {
		if peer != nil && peer != exclude && peer.stalledAt.IsZero() {
			return true
		}
	}
	return false
}

func (c *Conn) shouldAckLocked() bool {
	if c.ackNeeded && (c.recvSeq > 0 || c.readSeq > 0) {
		return true
	}
	if c.ackScheduledSeq == c.recvSeq && c.ackScheduledRead == c.readSeq {
		return false
	}
	if c.recvFIN || c.ackSeq == c.nextSeq || c.readSeq == c.recvSeq {
		return true
	}
	recvDelta := c.recvSeq - c.ackScheduledSeq
	readDelta := c.readSeq - c.ackScheduledRead
	return recvDelta >= ackCoalesceFrames || readDelta >= ackCoalesceFrames
}

func (c *Conn) shouldSendAckOnLocked(l *lane) bool {
	if !c.shouldAckLocked() {
		return false
	}
	stalled := !l.stalledAt.IsZero()
	if stalled && c.hasHealthyLaneLocked(l) {
		return false
	}
	for _, peer := range c.lanes {
		if peer != nil && peer != l && !peer.busy && peer.stalledAt.IsZero() && (stalled || peer.lastAck < l.lastAck) {
			return false
		}
	}
	return true
}

func (c *Conn) nextWireLocked(l *lane) ([]byte, *wireBuf, uint64, bool) {
	now := time.Now()
	if c.ackSeq < c.nextSeq {
		c.markStallsLocked(now)
	}
	if c.shouldSendAckOnLocked(l) {
		c.ackSchedule++
		l.lastAck = c.ackSchedule
		c.ackScheduledSeq = c.recvSeq
		c.ackScheduledRead = c.readSeq
		c.ackNeeded = false
		encodeHeader(l.ackWire[:], ackFrame, c.recvSeq, c.readSeq, 0)
		return l.ackWire[:], nil, c.recvSeq, false
	}
	if c.ackSeq == c.nextSeq {
		return nil, nil, 0, false
	}
	stalled := !l.stalledAt.IsZero()
	for seq := c.ackSeq; seq < c.nextSeq; seq++ {
		s := &c.tx[seq%window]
		if s.copies != 0 {
			if stalled || s.copies&l.bit != 0 || !c.replayableLocked(s) {
				continue
			}
		} else {
			// A stalled transport only takes a single probe frame after its
			// cooldown; its unambiguous acknowledgement clears the stall.
			if stalled {
				if l.pending > 0 {
					return nil, nil, 0, false
				}
				if c.hasHealthyLaneLocked(l) && now.Before(l.probeAfter) {
					c.armRetryLocked()
					return nil, nil, 0, false
				}
			}
			// Give each idle transport its turn. A slow write never prevents
			// new frames from being claimed by a ready transport.
			for _, peer := range c.lanes {
				if peer != nil && peer != l && !peer.busy && peer.stalledAt.IsZero() && (stalled || peer.pending < l.pending || (peer.pending == l.pending && peer.lastPick < l.lastPick)) {
					return nil, nil, 0, false
				}
			}
		}
		c.schedule++
		l.lastPick = c.schedule
		s.copies |= l.bit
		l.pending++
		replay := !s.sent.IsZero()
		if replay {
			s.replayed = true
		}
		// Copies restart stall timing for frames that are not yet old.
		s.sent = now
		if seq == c.ackSeq {
			c.armRetryLocked()
		}
		s.buf.refs++
		c.changed.Broadcast()
		return s.buf.wire, s.buf, 0, replay
	}
	return nil, nil, 0, false
}

func (c *Conn) Read(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for {
		if c.err != nil && c.err != errLanesLost {
			return 0, c.err
		}
		if !c.readDeadline.IsZero() && !time.Now().Before(c.readDeadline) {
			return 0, os.ErrDeadlineExceeded
		}
		if len(p) == 0 {
			return 0, nil
		}
		if c.readSeq < c.recvSeq {
			s := &c.rx[c.readSeq%window]
			if s.kind == finFrame {
				// Applications commonly Close immediately after EOF. Let the
				// sender finish CloseWrite before allowing that final Close.
				if c.ackSent < c.recvSeq && c.err == nil {
					c.changed.Wait()
					continue
				}
				return 0, io.EOF
			}
			n := copy(p, s.body[c.readAt:])
			c.readAt += n
			if c.readAt == len(s.body) {
				s.release()
				c.readSeq++
				c.readAt = 0
				c.changed.Broadcast()
			}
			return n, nil
		}
		if c.err != nil {
			return 0, c.err
		}
		c.changed.Wait()
	}
}

func (c *Conn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return 0, c.err
	}
	if c.writeClosed {
		return 0, net.ErrClosed
	}
	written := 0
	for len(p) > 0 {
		if err := c.waitCreditLocked(window - 1); err != nil {
			return written, err
		}
		// A new burst after the peer acknowledged everything restarts with
		// small frames: a receiver delivers nothing until a whole frame
		// arrives, and fresh congestion windows hold only a few packets.
		if c.ackSeq == c.nextSeq || c.frameLimit == 0 {
			c.frameLimit = initialFrameSize
		}
		n := min(len(p), c.frameLimit)
		c.frameLimit = min(2*c.frameLimit, payloadSize)
		c.enqueueLocked(dataFrame, p[:n])
		written += n
		p = p[n:]
	}
	return written, nil
}

// Reserve the last slot for FIN even when the application has not yet read
// its peer's complete data window.
func (c *Conn) waitCreditLocked(limit uint64) error {
	for {
		if c.err != nil {
			return c.err
		}
		if !c.writeDeadline.IsZero() && !time.Now().Before(c.writeDeadline) {
			return os.ErrDeadlineExceeded
		}
		if c.nextSeq-c.peerRead < limit {
			return nil
		}
		c.changed.Wait()
	}
}

func (c *Conn) enqueueLocked(kind byte, p []byte) {
	c.tx[c.nextSeq%window] = outgoing{buf: acquireWire(kind, c.nextSeq, c.nextOffset, p)}
	c.nextSeq++
	c.nextOffset += uint64(len(p))
	c.changed.Broadcast()
}

// CloseWrite delivers the final byte offset and waits for the peer transport
// to accept it. Application reads at the peer may still be pending. The
// write deadline also bounds this wait and can be reset for a later call.
func (c *Conn) CloseWrite() error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.writeClosed {
		if err := c.waitCreditLocked(window); err != nil {
			return err
		}
		c.writeClosed = true
		c.enqueueLocked(finFrame, nil)
	}
	for c.ackSeq < c.nextSeq {
		if c.err != nil {
			return c.err
		}
		if !c.writeDeadline.IsZero() && !time.Now().Before(c.writeDeadline) {
			return os.ErrDeadlineExceeded
		}
		c.changed.Wait()
	}
	return nil
}

func (c *Conn) Close() error { c.abort(net.ErrClosed); return nil }

func (c *Conn) drop(l *lane) {
	c.mu.Lock()
	for i, live := range c.lanes {
		if live != l {
			continue
		}
		c.lanes[i] = nil
		c.laneCount--
		for seq := c.ackSeq; seq < c.nextSeq; seq++ {
			c.tx[seq%window].copies &^= l.bit
		}
		// A dropped lane may have carried the only pending ACK update.
		c.ackScheduledSeq = c.ackSent
		c.ackScheduledRead = 0
		if c.recvSeq > 0 || c.readSeq > 0 {
			c.ackNeeded = true
		}
		if c.laneCount == 0 {
			c.finishLocked(errLanesLost)
		} else {
			c.armRetryLocked()
		}
		c.changed.Broadcast()
		break
	}
	c.mu.Unlock()
	_ = l.Close()
}

func (c *Conn) finishLocked(err error) {
	c.err = err
	for i := range c.tx {
		if c.tx[i].buf != nil {
			c.tx[i].buf.refs--
			if c.tx[i].buf.refs == 0 {
				c.tx[i].buf.release()
			}
			c.tx[i] = outgoing{}
		}
	}
	for i := range c.rx {
		if err != errLanesLost || c.rx[i].seq >= c.recvSeq {
			c.rx[i].release()
		}
	}
	for _, timer := range []*time.Timer{c.retry, c.readTimer, c.writeTimer} {
		if timer != nil {
			timer.Stop()
		}
	}
	close(c.done)
	c.changed.Broadcast()
}

func (c *Conn) abort(err error) {
	c.mu.Lock()
	lanes := c.abortLocked(err)
	c.mu.Unlock()
	closeLanes(lanes)
}

func (c *Conn) abortLocked(err error) [MaxLanes]*lane {
	lanes := c.lanes
	if c.err != nil {
		if err == net.ErrClosed {
			c.err = err
			for i := range c.rx {
				c.rx[i].release()
			}
			c.changed.Broadcast()
		}
		return lanes
	}
	c.lanes = [MaxLanes]*lane{}
	c.laneCount = 0
	c.finishLocked(err)
	return lanes
}

func closeLanes(lanes [MaxLanes]*lane) {
	for _, l := range lanes {
		if l != nil {
			_ = l.Close()
		}
	}
}

func (c *Conn) SetDeadline(t time.Time) error      { return c.setDeadline(t, true, true) }
func (c *Conn) SetReadDeadline(t time.Time) error  { return c.setDeadline(t, true, false) }
func (c *Conn) SetWriteDeadline(t time.Time) error { return c.setDeadline(t, false, true) }

func (c *Conn) setDeadline(t time.Time, read, write bool) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return c.err
	}
	update := func(d *time.Time, timer **time.Timer) {
		if *timer != nil {
			(*timer).Stop()
		}
		*d = t
		if delay := time.Until(t); !t.IsZero() && delay > 0 {
			if *timer == nil {
				*timer = time.AfterFunc(delay, c.wake)
			} else {
				(*timer).Reset(delay)
			}
		}
	}
	if read {
		update(&c.readDeadline, &c.readTimer)
	}
	if write {
		update(&c.writeDeadline, &c.writeTimer)
	}
	c.changed.Broadcast()
	return nil
}
