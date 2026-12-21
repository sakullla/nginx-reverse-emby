package traffic

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestTrafficWriterCopyTCPExactAccountingAndIntegrity(t *testing.T) {
	Reset()
	SetEnabled(true)
	t.Cleanup(Reset)

	// 9 MiB spans multiple 4 MiB splice chunks plus a trailing partial chunk.
	const payloadSize = 9<<20 + 137
	payload := make([]byte, payloadSize)
	if _, err := rand.Read(payload); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	wantHash := sha256.Sum256(payload)

	srcClient, srcServer := tcpLoopbackPair(t)
	dstClient, dstServer := tcpLoopbackPair(t)
	defer srcClient.Close()
	defer srcServer.Close()
	defer dstClient.Close()
	defer dstServer.Close()

	writeErr := make(chan error, 1)
	go func() {
		_, err := srcClient.Write(payload)
		if err == nil {
			err = srcClient.CloseWrite()
		}
		writeErr <- err
	}()

	gotHashCh := make(chan [sha256.Size]byte, 1)
	readErr := make(chan error, 1)
	go func() {
		h := sha256.New()
		_, err := io.Copy(h, dstServer)
		if err != nil {
			readErr <- err
			return
		}
		var sum [sha256.Size]byte
		copy(sum[:], h.Sum(nil))
		gotHashCh <- sum
		readErr <- nil
	}()

	recorder := NewL4RuleRecorder(701)
	writer := NewTrafficWriterFlushBelow(dstClient, DirectionRX, recorder, 32*1024)
	copied, err := CopyPreferReaderFrom(writer, srcServer)
	_ = dstClient.CloseWrite()
	if err != nil {
		t.Fatalf("CopyPreferReaderFrom error = %v", err)
	}
	if copied != payloadSize {
		t.Fatalf("copied = %d, want %d", copied, payloadSize)
	}
	if err := <-writeErr; err != nil {
		t.Fatalf("source write error = %v", err)
	}
	if err := <-readErr; err != nil {
		t.Fatalf("sink read error = %v", err)
	}
	if gotHash := <-gotHashCh; gotHash != wantHash {
		t.Fatal("SHA-256 mismatch across TCP copy")
	}

	recorder.Flush()
	stats := Snapshot()["traffic"].(map[string]any)
	ruleStats := stats["l4_rules"].(map[string]map[string]uint64)["701"]
	if ruleStats["rx_bytes"] != payloadSize || ruleStats["tx_bytes"] != 0 {
		t.Fatalf("rule 701 stats = %+v, want rx=%d tx=0", ruleStats, payloadSize)
	}
}

func TestTrafficWriterFallbackForWrappedReaderAndMidStreamAbort(t *testing.T) {
	Reset()
	SetEnabled(true)
	t.Cleanup(Reset)

	srcClient, srcServer := tcpLoopbackPair(t)
	dstClient, dstServer := tcpLoopbackPair(t)
	defer srcClient.Close()
	defer srcServer.Close()
	defer dstClient.Close()
	defer dstServer.Close()

	beforeZeroCopy := TCPZeroCopyCountForTest()
	payload := make([]byte, 256*1024)
	for i := range payload {
		payload[i] = byte(i)
	}
	go func() {
		_, _ = srcClient.Write(payload)
		_ = srcClient.CloseWrite()
	}()
	sinkDone := make(chan int64, 1)
	go func() {
		n, _ := io.Copy(io.Discard, dstServer)
		sinkDone <- n
	}()

	// bufio.Reader simulates PROXY decode / TLS SNI prefix wrapper: must NOT enter zero-copy.
	wrappedSrc := bufio.NewReader(srcServer)
	recorder := NewL4RuleRecorder(702)
	writer := NewTrafficWriterFlushBelow(dstClient, DirectionTX, recorder, 32*1024)
	n, err := CopyPreferReaderFrom(writer, wrappedSrc)
	_ = dstClient.CloseWrite()
	if err != nil || n != int64(len(payload)) {
		t.Fatalf("wrapped fallback CopyPreferReaderFrom = (%d, %v), want (%d, nil)", n, err, len(payload))
	}
	if got := <-sinkDone; got != int64(len(payload)) {
		t.Fatalf("sink received %d, want %d", got, len(payload))
	}
	if TCPZeroCopyCountForTest() != beforeZeroCopy {
		t.Fatalf("wrapped reader unexpectedly entered zero-copy path")
	}

	// Verify mid-stream abort stops copying with ErrTrafficBlocked.
	a1, a2 := tcpLoopbackPair(t)
	b1, b2 := tcpLoopbackPair(t)
	defer a1.Close()
	defer a2.Close()
	defer b1.Close()
	defer b2.Close()

	var blocked atomic.Bool
	blocked.Store(true)
	abortWriter := NewTrafficWriterFlushBelow(b1, DirectionRX, NewL4RuleRecorder(703), 32*1024)
	abortWriter.SetShouldAbort(blocked.Load)
	_, err = CopyPreferReaderFrom(abortWriter, a2)
	if !errors.Is(err, ErrTrafficBlocked) {
		t.Fatalf("mid-stream abort error = %v, want ErrTrafficBlocked", err)
	}
}

type writerToRecorder struct {
	data         []byte
	writeToCalls int
}

func (r *writerToRecorder) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}

func (r *writerToRecorder) WriteTo(w io.Writer) (int64, error) {
	r.writeToCalls++
	n, err := w.Write(r.data)
	r.data = nil
	return int64(n), err
}

func TestCopyPreferReaderFromDispatchesNativeTCPPairDirectly(t *testing.T) {
	Reset()
	SetEnabled(true)
	t.Cleanup(Reset)

	// 1. Native *net.TCPConn -> *TrafficWriter(*net.TCPConn) must bypass Go 1.22+
	// (*net.TCPConn).WriteTo (which wraps src in net.tcpConnWithoutWriteTo) and
	// reach TrafficWriter.ReadFrom with the native *net.TCPConn intact.
	srcClient, srcServer := tcpLoopbackPair(t)
	dstClient, dstServer := tcpLoopbackPair(t)
	defer srcClient.Close()
	defer srcServer.Close()
	defer dstClient.Close()
	defer dstServer.Close()

	var (
		hookCalls int
		gotDst    *net.TCPConn
		gotSrc    *net.TCPConn
	)
	prevHook := onDirectTCPReadFromForTest
	onDirectTCPReadFromForTest = func(dst, src *net.TCPConn) {
		hookCalls++
		gotDst = dst
		gotSrc = src
	}
	t.Cleanup(func() { onDirectTCPReadFromForTest = prevHook })

	payload := []byte("native-tcp-direct-dispatch")
	go func() {
		_, _ = srcClient.Write(payload)
		_ = srcClient.CloseWrite()
	}()
	sinkDone := make(chan []byte, 1)
	go func() {
		data, _ := io.ReadAll(dstServer)
		sinkDone <- data
	}()

	writer := NewTrafficWriterFlushBelow(dstClient, DirectionRX, NewL4RuleRecorder(704), 32*1024)
	n, err := CopyPreferReaderFrom(writer, srcServer)
	_ = dstClient.CloseWrite()
	if err != nil || n != int64(len(payload)) {
		t.Fatalf("CopyPreferReaderFrom = (%d, %v), want (%d, nil)", n, err, len(payload))
	}
	if !bytes.Equal(<-sinkDone, payload) {
		t.Fatal("payload mismatch")
	}
	if hookCalls != 1 || gotDst != dstClient || gotSrc != srcServer {
		t.Fatalf("direct TCP hook = (calls=%d dst=%p src=%p), want (1, %p, %p)", hookCalls, gotDst, gotSrc, dstClient, srcServer)
	}

	// 2. Non-*net.TCPConn io.WriterTo sources must still prefer WriterTo.
	var out bytes.Buffer
	customSrc := &writerToRecorder{data: []byte("custom-writer-to")}
	nonTCPWriter := NewTrafficWriter(&out, DirectionTX, NewL4RuleRecorder(705), 0)
	if n, err := CopyPreferReaderFrom(nonTCPWriter, customSrc); err != nil || n != int64(len("custom-writer-to")) {
		t.Fatalf("WriterTo CopyPreferReaderFrom = (%d, %v)", n, err)
	}
	if customSrc.writeToCalls != 1 || out.String() != "custom-writer-to" {
		t.Fatalf("custom WriterTo calls=%d out=%q", customSrc.writeToCalls, out.String())
	}

	// 3. Verify spliceIdleSliceDuration clamping across short, medium, and long idle timeouts.
	cases := []struct {
		idle time.Duration
		want time.Duration
	}{
		{0, 0},
		{20 * time.Millisecond, 20 * time.Millisecond},
		{100 * time.Millisecond, 50 * time.Millisecond},
		{400 * time.Millisecond, 100 * time.Millisecond},
		{1 * time.Second, 250 * time.Millisecond},
		{10 * time.Second, 1 * time.Second},
		{60 * time.Second, 1 * time.Second},
	}
	for _, tc := range cases {
		if got := spliceIdleSliceDuration(tc.idle); got != tc.want {
			t.Fatalf("spliceIdleSliceDuration(%v) = %v, want %v", tc.idle, got, tc.want)
		}
	}
}
