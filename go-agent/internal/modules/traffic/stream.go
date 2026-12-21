package traffic

import (
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"time"
)

type Direction int

const (
	DirectionRX Direction = iota
	DirectionTX
)

type FlushPolicy int

const (
	FlushAtOrAboveThreshold FlushPolicy = iota
	FlushAtOrBelowThreshold
)

const copyBufferSize = 64 * 1024

var ErrTrafficBlocked = errors.New("traffic blocked")

var tcpZeroCopyCalls atomic.Int64
var onDirectTCPReadFromForTest func(dst, src *net.TCPConn)

func spliceIdleSliceDuration(idleTimeout time.Duration) time.Duration {
	if idleTimeout <= 0 {
		return 0
	}
	slice := idleTimeout / 4
	const (
		minSlice = 50 * time.Millisecond
		maxSlice = time.Second
	)
	if slice < minSlice {
		slice = minSlice
	}
	if slice > maxSlice {
		slice = maxSlice
	}
	if slice > idleTimeout {
		slice = idleTimeout
	}
	return slice
}

var copyBufferPool = sync.Pool{
	New: func() any {
		buf := make([]byte, copyBufferSize)
		return &buf
	},
}

// GetCopyBuffer borrows a 64 KiB copy buffer from the shared pool.
func GetCopyBuffer() *[]byte {
	return copyBufferPool.Get().(*[]byte)
}

// PutCopyBuffer returns a buffer previously obtained from GetCopyBuffer.
func PutCopyBuffer(bufPtr *[]byte) {
	if bufPtr == nil || cap(*bufPtr) < copyBufferSize {
		return
	}
	*bufPtr = (*bufPtr)[:copyBufferSize]
	copyBufferPool.Put(bufPtr)
}

// TCPZeroCopySupported reports whether this platform supports segmented kernel
// splice zero-copy between two native *net.TCPConn endpoints.
func TCPZeroCopySupported() bool {
	return tcpZeroCopySupported()
}

// TCPZeroCopyCountForTest returns how many times the segmented TCP zero-copy
// path has been entered in this process.
func TCPZeroCopyCountForTest() int64 {
	return tcpZeroCopyCalls.Load()
}

// CopyTCPZeroCopyWithIdleTimeout copies between two native *net.TCPConn endpoints
// using segmented zero-copy while honoring shared bidirectional idle timeouts,
// traffic accounting, and optional mid-stream abort checks.
func CopyTCPZeroCopyWithIdleTimeout(
	dst *net.TCPConn,
	src *net.TCPConn,
	idleTimeout time.Duration,
	lastActivity *atomic.Int64,
	w *TrafficWriter,
	shouldAbort func() bool,
) (int64, error) {
	var onCopied func(int64)
	if w != nil {
		onCopied = w.recordCopied
	}
	n, err := copyTCPZeroCopyWithIdleTimeout(dst, src, idleTimeout, lastActivity, onCopied, shouldAbort)
	if w != nil {
		w.FlushTraffic()
	}
	return n, err
}

func CopyPreferReaderFrom(dst io.Writer, src io.Reader) (int64, error) {
	if trafficWriter, ok := dst.(*TrafficWriter); ok {
		// Since Go 1.22, *net.TCPConn implements io.WriterTo. Calling
		// srcTCP.WriteTo(trafficWriter) detours through net.genericWriteTo and
		// wraps srcTCP in unexported net.tcpConnWithoutWriteTo, hiding the
		// native *net.TCPConn from TrafficWriter.ReadFrom. Dispatch native TCP
		// pairs directly to TrafficWriter.ReadFrom so Linux splice(2) is reached.
		if isDirectTCPTrafficPair(trafficWriter, src) {
			return trafficWriter.ReadFrom(readerWithoutWriterTo{Reader: src})
		}
		if wt, ok := src.(io.WriterTo); ok {
			return wt.WriteTo(dst)
		}
	}
	if rf, ok := dst.(io.ReaderFrom); ok {
		return rf.ReadFrom(readerWithoutWriterTo{Reader: src})
	}
	return io.Copy(dst, src)
}

func isDirectTCPTrafficPair(w *TrafficWriter, src io.Reader) bool {
	if w == nil {
		return false
	}
	if _, ok := w.dst.(*net.TCPConn); !ok {
		return false
	}
	_, ok := unwrapTCPConnReader(src)
	return ok
}

func CopyGeneric(dst io.Writer, src io.Reader) (int64, error) {
	bufPtr := GetCopyBuffer()
	defer PutCopyBuffer(bufPtr)
	return io.CopyBuffer(writerWithoutReaderFrom{Writer: dst}, readerWithoutWriterTo{Reader: src}, *bufPtr)
}

func copyGenericWithAbort(dst io.Writer, src io.Reader, shouldAbort func() bool) (int64, error) {
	if shouldAbort == nil {
		return CopyGeneric(dst, src)
	}
	bufPtr := GetCopyBuffer()
	defer PutCopyBuffer(bufPtr)
	buf := *bufPtr
	var total int64
	for {
		if shouldAbort() {
			return total, ErrTrafficBlocked
		}
		n, readErr := src.Read(buf)
		if n > 0 {
			if shouldAbort() {
				return total, ErrTrafficBlocked
			}
			written, writeErr := dst.Write(buf[:n])
			total += int64(written)
			if writeErr != nil {
				return total, writeErr
			}
			if written != n {
				return total, io.ErrShortWrite
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				return total, nil
			}
			return total, readErr
		}
	}
}

func unwrapTCPConnReader(r io.Reader) (*net.TCPConn, bool) {
	for {
		switch typed := r.(type) {
		case *net.TCPConn:
			return typed, typed != nil
		case readerWithoutWriterTo:
			r = typed.Reader
		case *readerWithoutWriterTo:
			if typed == nil {
				return nil, false
			}
			r = typed.Reader
		default:
			return nil, false
		}
	}
}

type readerWithoutWriterTo struct {
	io.Reader
}

type writerWithoutReaderFrom struct {
	io.Writer
}

type readerFromWithProgress interface {
	ReadFromWithProgress(io.Reader, func(int64)) (int64, error)
}

type TrafficWriter struct {
	dst         io.Writer
	direction   Direction
	recorder    *Recorder
	threshold   uint64
	policy      FlushPolicy
	pending     uint64
	shouldAbort func() bool
}

func NewTrafficWriter(dst io.Writer, direction Direction, recorder *Recorder, threshold uint64) *TrafficWriter {
	return &TrafficWriter{dst: dst, direction: direction, recorder: recorder, threshold: threshold, policy: FlushAtOrAboveThreshold}
}

func NewTrafficWriterFlushBelow(dst io.Writer, direction Direction, recorder *Recorder, threshold uint64) *TrafficWriter {
	return &TrafficWriter{dst: dst, direction: direction, recorder: recorder, threshold: threshold, policy: FlushAtOrBelowThreshold}
}

func (w *TrafficWriter) SetShouldAbort(fn func() bool) {
	if w == nil {
		return
	}
	w.shouldAbort = fn
}

func (w *TrafficWriter) Write(p []byte) (int, error) {
	n, err := w.dst.Write(p)
	if n > 0 && w.recorder != nil {
		w.recordCopied(int64(n))
	}
	return n, err
}

func (w *TrafficWriter) ReadFrom(r io.Reader) (int64, error) {
	if dstTCP, ok := w.dst.(*net.TCPConn); ok {
		if srcTCP, ok := unwrapTCPConnReader(r); ok {
			if hook := onDirectTCPReadFromForTest; hook != nil {
				hook(dstTCP, srcTCP)
			}
			if tcpZeroCopySupported() {
				n, err := copyTCPZeroCopy(dstTCP, srcTCP, w.recordCopied, w.shouldAbort)
				w.FlushTraffic()
				return n, err
			}
		}
		n, err := copyGenericWithAbort(w, r, w.shouldAbort)
		w.FlushTraffic()
		return n, err
	}
	if rf, ok := w.dst.(readerFromWithProgress); ok {
		return rf.ReadFromWithProgress(r, w.recordCopied)
	}
	if rf, ok := w.dst.(io.ReaderFrom); ok {
		n, err := rf.ReadFrom(r)
		w.recordCopied(n)
		return n, err
	}
	return copyGenericWithAbort(w, r, w.shouldAbort)
}

func (w *TrafficWriter) FlushTraffic() {
	if w == nil || w.recorder == nil {
		return
	}
	if w.policy == FlushAtOrBelowThreshold {
		w.recorder.Flush()
		return
	}
	if w.pending == 0 {
		return
	}
	w.record(w.pending)
	w.recorder.Flush()
	w.pending = 0
}

func (w *TrafficWriter) recordCopied(n int64) {
	if n <= 0 || w.recorder == nil {
		return
	}
	if w.policy == FlushAtOrBelowThreshold {
		w.record(uint64(n))
		w.recorder.FlushIfPendingBelow(w.threshold)
		return
	}
	w.add(uint64(n))
}

func (w *TrafficWriter) add(bytes uint64) {
	w.pending += bytes
	if w.shouldFlush() {
		w.FlushTraffic()
	}
}

func (w *TrafficWriter) record(bytes uint64) {
	if w.direction == DirectionRX {
		w.recorder.Add(int64(bytes), 0)
	} else {
		w.recorder.Add(0, int64(bytes))
	}
}

func (w *TrafficWriter) shouldFlush() bool {
	if w.threshold == 0 {
		return true
	}
	switch w.policy {
	case FlushAtOrBelowThreshold:
		return w.pending <= w.threshold
	default:
		return w.pending >= w.threshold
	}
}

type TrafficReadCloser struct {
	io.ReadCloser
	direction Direction
	recorder  *Recorder
}

func NewTrafficReadCloser(delegate io.ReadCloser, direction Direction, recorder *Recorder) *TrafficReadCloser {
	return &TrafficReadCloser{ReadCloser: delegate, direction: direction, recorder: recorder}
}

func (c *TrafficReadCloser) Read(p []byte) (int, error) {
	n, err := c.ReadCloser.Read(p)
	if n > 0 && c.recorder != nil {
		if c.direction == DirectionRX {
			c.recorder.Add(int64(n), 0)
		} else {
			c.recorder.Add(0, int64(n))
		}
	}
	if err != nil && c.recorder != nil {
		c.recorder.Flush()
	}
	return n, err
}

func (c *TrafficReadCloser) Close() error {
	if c.recorder != nil {
		c.recorder.Flush()
	}
	return c.ReadCloser.Close()
}
