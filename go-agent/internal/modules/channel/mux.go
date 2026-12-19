package channel

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

const (
	muxFrameOpen       byte = 1
	muxFrameOpenResult byte = 2
	muxFrameData       byte = 3
	muxFrameFin        byte = 4
	muxFrameRst        byte = 5
	muxFramePing       byte = 6
	muxFramePong       byte = 7

	muxProtocolTCP byte = 1
	muxProtocolUDP byte = 2

	muxHeaderSize   = 9
	muxMaxPayload   = 64*1024 + 2
	muxStreamQueue  = 64
	muxWriteTimeout = 30 * time.Second
)

var (
	errMuxClosed    = errors.New("channel mux is closed")
	errMuxKeepalive = errors.New("channel mux keepalive timed out")
	errStreamClosed = errors.New("channel stream is closed")
	errStreamReset  = errors.New("channel stream was reset")
)

// mux multiplexes independent streams over one ordered connection. The opener
// side (the entry agent bridge) opens streams; the acceptor side (the exit
// agent) receives them. Either side may write data, half-close with FIN, or
// abort with RST.
type mux struct {
	peerConfirmed atomic.Bool
	identity      string
	strict        bool
	conn          net.Conn
	opener        bool

	writeMu sync.Mutex

	mu               sync.Mutex
	streams          map[uint32]*muxStream
	nextID           uint32
	readErr          error
	lastRead         atomic.Int64
	lastWrite        atomic.Int64
	activeStreams    atomic.Int64
	bytesIn          atomic.Int64
	bytesOut         atomic.Int64
	rttNS            atomic.Int64
	lastActiveUnixNS atomic.Int64

	acceptCh  chan *muxStream
	pongCh    chan uint64
	done      chan struct{}
	closeOnce sync.Once
}

func newMuxOpener(conn net.Conn, keepaliveInterval, keepaliveTimeout time.Duration) *mux {
	return newMux(conn, true, keepaliveInterval, keepaliveTimeout, false)
}

func newMuxAcceptor(conn net.Conn, keepaliveInterval, keepaliveTimeout time.Duration, probeOnConnect bool) *mux {
	return newMux(conn, false, keepaliveInterval, keepaliveTimeout, probeOnConnect)
}

func newMux(conn net.Conn, opener bool, keepaliveInterval, keepaliveTimeout time.Duration, probeOnConnect bool) *mux {
	m := &mux{
		conn:     conn,
		opener:   opener,
		streams:  make(map[uint32]*muxStream),
		nextID:   1,
		acceptCh: make(chan *muxStream, 16),
		pongCh:   make(chan uint64, 1),
		done:     make(chan struct{}),
	}
	now := time.Now().UnixNano()
	m.lastRead.Store(now)
	m.lastWrite.Store(now)
	m.rttNS.Store(-1)
	go m.readLoop()
	// The exit/acceptor side alone initiates probes. Each PING receives one
	// PONG, so a single bounded loop refreshes both directions without peers
	// producing a synchronized PING storm.
	if !opener && keepaliveInterval > 0 && keepaliveTimeout > 0 {
		go m.keepaliveLoop(keepaliveInterval, keepaliveTimeout, probeOnConnect)
	}
	return m
}

func (m *mux) keepaliveLoop(interval, timeout time.Duration, probeOnConnect bool) {
	initialDelay := jitterKeepalive(interval)
	if probeOnConnect {
		initialDelay = 0
	}
	timer := time.NewTimer(initialDelay)
	defer timer.Stop()
	var sequence uint64
	for {
		select {
		case <-timer.C:
		case <-m.done:
			return
		}
		now := time.Now()
		if !probeOnConnect && now.Sub(time.Unix(0, m.lastRead.Load())) < interval && now.Sub(time.Unix(0, m.lastWrite.Load())) < interval {
			timer.Reset(jitterKeepalive(interval))
			continue
		}
		probeOnConnect = false

		sequence++
		var payload [8]byte
		binary.BigEndian.PutUint64(payload[:], sequence)
		pingSentAt := time.Now()
		if err := m.writeFrame(muxFramePing, 0, payload[:]); err != nil {
			return
		}

		deadline := time.NewTimer(timeout)
		acknowledged := false
		for !acknowledged {
			select {
			case pong := <-m.pongCh:
				acknowledged = pong == sequence
				if acknowledged {
					rtt := time.Since(pingSentAt)
					if rtt < 0 {
						rtt = 0
					}
					m.rttNS.Store(rtt.Nanoseconds())
				}
			case <-deadline.C:
				m.closeWithError(errMuxKeepalive)
				return
			case <-m.done:
				if !deadline.Stop() {
					<-deadline.C
				}
				return
			}
		}
		if !deadline.Stop() {
			<-deadline.C
		}
		timer.Reset(jitterKeepalive(interval))
	}
}

func jitterKeepalive(interval time.Duration) time.Duration {
	spread := interval / 10
	if spread <= 0 {
		return interval
	}
	return interval - spread + time.Duration(rand.Int64N(int64(2*spread)+1))
}

func (m *mux) deliverPong(sequence uint64) {
	select {
	case m.pongCh <- sequence:
	default:
	}
}

func (m *mux) writeFrame(frameType byte, streamID uint32, payload []byte) error {
	if len(payload) > muxMaxPayload {
		return fmt.Errorf("channel mux payload exceeds %d bytes", muxMaxPayload)
	}
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	select {
	case <-m.done:
		return errMuxClosed
	default:
	}
	_ = m.conn.SetWriteDeadline(time.Now().Add(muxWriteTimeout))
	var header [muxHeaderSize]byte
	header[0] = frameType
	binary.BigEndian.PutUint32(header[1:5], streamID)
	binary.BigEndian.PutUint32(header[5:9], uint32(len(payload)))
	if _, err := m.conn.Write(header[:]); err != nil {
		m.closeWithError(err)
		return err
	}
	if len(payload) > 0 {
		if _, err := m.conn.Write(payload); err != nil {
			m.closeWithError(err)
			return err
		}
	}
	now := time.Now().UnixNano()
	m.lastWrite.Store(now)
	if frameType == muxFrameData && len(payload) > 0 {
		m.bytesOut.Add(int64(len(payload)))
		m.lastActiveUnixNS.Store(now)
	}
	_ = m.conn.SetWriteDeadline(time.Time{})
	return nil
}

func (m *mux) readLoop() {
	var readErr error
	defer func() {
		m.closeWithError(readErr)
	}()
	header := make([]byte, muxHeaderSize)
	for {
		if _, err := io.ReadFull(m.conn, header); err != nil {
			readErr = err
			return
		}
		frameType := header[0]
		streamID := binary.BigEndian.Uint32(header[1:5])
		size := binary.BigEndian.Uint32(header[5:9])
		if size > muxMaxPayload {
			readErr = fmt.Errorf("channel mux payload size %d is invalid", size)
			return
		}
		var payload []byte
		if size > 0 {
			payload = make([]byte, size)
			if _, err := io.ReadFull(m.conn, payload); err != nil {
				readErr = err
				return
			}
		}
		now := time.Now().UnixNano()
		m.lastRead.Store(now)
		switch frameType {
		case muxFrameOpen:
			if !m.handleOpen(streamID, payload) {
				readErr = errors.New("channel mux open frame is invalid")
				return
			}
		case muxFrameOpenResult:
			m.handleOpenResult(streamID, payload)
		case muxFrameData:
			if len(payload) > 0 {
				m.bytesIn.Add(int64(len(payload)))
				m.lastActiveUnixNS.Store(now)
			}
			if !m.handleData(streamID, payload) {
				readErr = fmt.Errorf("channel mux data frame for unknown stream %d", streamID)
				return
			}
		case muxFrameFin:
			m.handleFin(streamID)
		case muxFrameRst:
			m.handleRst(streamID)
		case muxFramePing:
			if streamID != 0 || len(payload) != 8 {
				readErr = errors.New("channel mux ping frame is invalid")
				return
			}
			if err := m.writeFrame(muxFramePong, 0, payload); err != nil {
				readErr = err
				return
			}
		case muxFramePong:
			if streamID != 0 || len(payload) != 8 {
				readErr = errors.New("channel mux pong frame is invalid")
				return
			}
			m.deliverPong(binary.BigEndian.Uint64(payload))
		default:
			readErr = fmt.Errorf("channel mux frame type %d is unsupported", frameType)
			return
		}
		if !m.peerConfirmed.Load() {
			m.peerConfirmed.Store(true)
		}
	}
}

func (m *mux) handleOpen(streamID uint32, payload []byte) bool {
	if m.opener || len(payload) != 1 || (payload[0] != muxProtocolTCP && payload[0] != muxProtocolUDP) {
		return false
	}
	stream := newMuxStream(m, streamID, payload[0])
	m.mu.Lock()
	if _, exists := m.streams[streamID]; exists {
		m.mu.Unlock()
		return false
	}
	m.streams[streamID] = stream
	m.activeStreams.Add(1)
	m.mu.Unlock()
	select {
	case m.acceptCh <- stream:
	case <-m.done:
	}
	return true
}

func (m *mux) handleOpenResult(streamID uint32, payload []byte) {
	m.mu.Lock()
	stream := m.streams[streamID]
	m.mu.Unlock()
	if stream == nil {
		return
	}
	var err error
	if len(payload) == 0 || payload[0] != 0 {
		message := ""
		if len(payload) > 1 {
			message = string(payload[1:])
		}
		if message == "" {
			message = "stream open was rejected"
		}
		err = errors.New(message)
	}
	stream.deliverOpenResult(err)
}

func (m *mux) handleData(streamID uint32, payload []byte) bool {
	m.mu.Lock()
	stream := m.streams[streamID]
	m.mu.Unlock()
	if stream == nil {
		// The peer may still flush data for a stream we closed; discard it.
		return true
	}
	select {
	case stream.incoming <- payload:
	case <-stream.done:
	case <-m.done:
	}
	return true
}

func (m *mux) handleFin(streamID uint32) {
	m.mu.Lock()
	stream := m.streams[streamID]
	m.mu.Unlock()
	if stream != nil {
		stream.closeRead()
	}
}

func (m *mux) handleRst(streamID uint32) {
	m.mu.Lock()
	stream, exists := m.streams[streamID]
	if exists {
		delete(m.streams, streamID)
		m.activeStreams.Add(-1)
	}
	m.mu.Unlock()
	if stream != nil {
		stream.reset()
	}
}

// OpenStream opens a new stream towards the acceptor and waits for it to be
// accepted. Only the opener side may call OpenStream.
func (m *mux) OpenStream(ctx context.Context, udp bool) (*muxStream, error) {
	if !m.opener {
		return nil, errors.New("only the channel opener may open streams")
	}
	protocol := muxProtocolTCP
	if udp {
		protocol = muxProtocolUDP
	}
	m.mu.Lock()
	id := m.nextID
	m.nextID++
	stream := newMuxStream(m, id, protocol)
	m.streams[id] = stream
	m.activeStreams.Add(1)
	m.mu.Unlock()

	if err := m.writeFrame(muxFrameOpen, id, []byte{protocol}); err != nil {
		m.removeStream(id)
		return nil, err
	}
	select {
	case err := <-stream.openResult:
		if err != nil {
			m.removeStream(id)
			return nil, err
		}
		return stream, nil
	case <-ctx.Done():
		_ = stream.Close()
		return nil, ctx.Err()
	case <-m.done:
		m.removeStream(id)
		return nil, errMuxClosed
	}
}

// AcceptStream returns the next stream opened by the peer. Only the acceptor
// side may call AcceptStream.
func (m *mux) AcceptStream() (*muxStream, error) {
	if m.opener {
		return nil, errors.New("only the channel acceptor may accept streams")
	}
	select {
	case stream := <-m.acceptCh:
		return stream, nil
	case <-m.done:
		return nil, errMuxClosed
	}
}

func (m *mux) removeStream(id uint32) {
	m.mu.Lock()
	if _, exists := m.streams[id]; exists {
		delete(m.streams, id)
		m.activeStreams.Add(-1)
	}
	m.mu.Unlock()
}

func (m *mux) closeWithError(err error) {
	m.closeOnce.Do(func() {
		if err == nil {
			err = errMuxClosed
		}
		m.mu.Lock()
		m.readErr = err
		streams := make([]*muxStream, 0, len(m.streams))
		for id, stream := range m.streams {
			streams = append(streams, stream)
			delete(m.streams, id)
		}
		m.activeStreams.Store(0)
		m.mu.Unlock()
		_ = m.conn.Close()
		close(m.done)
		for _, stream := range streams {
			stream.reset()
		}
	})
}

func (m *mux) telemetry() (active int64, bytesIn int64, bytesOut int64, rttMS int64, lastActiveNS int64) {
	if m == nil {
		return 0, 0, 0, 0, 0
	}
	active = m.activeStreams.Load()
	if active < 0 {
		active = 0
	}
	bytesIn = m.bytesIn.Load()
	bytesOut = m.bytesOut.Load()
	if rttNS := m.rttNS.Load(); rttNS >= 0 {
		rttMS = rttNS / int64(time.Millisecond)
		if rttNS > 0 && rttMS == 0 {
			rttMS = 1
		}
	}
	lastActiveNS = m.lastActiveUnixNS.Load()
	return active, bytesIn, bytesOut, rttMS, lastActiveNS
}

// Close terminates the mux and every open stream.
func (m *mux) Close() error {
	m.closeWithError(nil)
	return nil
}

// Err reports the terminal read error, if any.
func (m *mux) Err() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.readErr
}

// Done is closed when the mux terminates.
func (m *mux) Done() <-chan struct{} {
	return m.done
}

// muxStream is one logical stream. For UDP streams each nextFrame returns exactly
// one datagram and each Write carries exactly one datagram.
type muxStream struct {
	m        *mux
	id       uint32
	protocol byte

	incoming   chan []byte
	readEOF    chan struct{} // closed only by a peer FIN, not by a reset
	done       chan struct{}
	openResult chan error

	eofOnce   sync.Once
	finOnce   sync.Once
	closeOnce sync.Once

	writeMu sync.Mutex
}

func newMuxStream(m *mux, id uint32, protocol byte) *muxStream {
	return &muxStream{
		m:          m,
		id:         id,
		protocol:   protocol,
		incoming:   make(chan []byte, muxStreamQueue),
		readEOF:    make(chan struct{}),
		done:       make(chan struct{}),
		openResult: make(chan error, 1),
	}
}

func (s *muxStream) deliverOpenResult(err error) {
	select {
	case s.openResult <- err:
	default:
	}
}

// acceptOpen acknowledges a peer-opened stream on the acceptor side.
func (s *muxStream) acceptOpen() error {
	return s.m.writeFrame(muxFrameOpenResult, s.id, []byte{0})
}

// rejectOpen refuses a peer-opened stream on the acceptor side.
func (s *muxStream) rejectOpen(message string) {
	payload := append([]byte{1}, []byte(message)...)
	if err := s.m.writeFrame(muxFrameOpenResult, s.id, payload); err != nil {
		return
	}
	s.m.removeStream(s.id)
	s.reset()
}

func (s *muxStream) closeRead() {
	s.eofOnce.Do(func() { close(s.readEOF) })
}

func (s *muxStream) reset() {
	s.closeOnce.Do(func() {
		close(s.done)
		s.deliverOpenResult(errStreamReset)
	})
}

// nextFrame transfers ownership of a complete inbound frame to the reader.
func (s *muxStream) nextFrame() ([]byte, error) {
	select {
	case data := <-s.incoming:
		return data, nil
	case <-s.done:
	case <-s.readEOF:
	}
	select {
	case data := <-s.incoming:
		return data, nil
	default:
	}
	select {
	case <-s.done:
		return nil, errStreamReset
	default:
		return nil, io.EOF
	}
}

func (s *muxStream) Write(p []byte) (int, error) {
	if len(p) > muxMaxPayload {
		return 0, fmt.Errorf("channel stream write exceeds %d bytes", muxMaxPayload)
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	select {
	case <-s.done:
		return 0, errStreamClosed
	default:
	}
	if err := s.m.writeFrame(muxFrameData, s.id, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

// CloseWrite half-closes the stream: the peer observes EOF after draining all
// queued data.
func (s *muxStream) CloseWrite() error {
	s.finOnce.Do(func() {
		_ = s.m.writeFrame(muxFrameFin, s.id, nil)
	})
	return nil
}

// Close aborts the stream and releases it from the mux.
func (s *muxStream) Close() error {
	// A failed RST synchronously tears down the mux and resets its streams.
	// Complete the local transition before entering the transport.
	sendReset := false
	s.closeOnce.Do(func() {
		sendReset = true
		s.m.removeStream(s.id)
		close(s.done)
		s.deliverOpenResult(errStreamClosed)
	})
	if sendReset {
		_ = s.m.writeFrame(muxFrameRst, s.id, nil)
	}
	return nil
}
