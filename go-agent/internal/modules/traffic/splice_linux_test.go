//go:build linux

package traffic

import (
	"errors"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"
)

func TestLinuxTCPZeroCopySegmentedSplicePathAndIdleTimeout(t *testing.T) {
	Reset()
	SetEnabled(true)
	t.Cleanup(Reset)

	if !TCPZeroCopySupported() {
		t.Fatal("expected TCPZeroCopySupported() == true on linux")
	}

	// 1. Exact multiple of 4 MiB exercises chunk boundary + EOF detection.
	const exactSize = 8 << 20
	srcClient, srcServer := tcpLoopbackPair(t)
	dstClient, dstServer := tcpLoopbackPair(t)
	defer srcClient.Close()
	defer srcServer.Close()
	defer dstClient.Close()
	defer dstServer.Close()

	before := TCPZeroCopyCountForTest()
	go func() {
		chunk := make([]byte, 128*1024)
		for rem := exactSize; rem > 0; rem -= len(chunk) {
			if _, err := srcClient.Write(chunk); err != nil {
				return
			}
		}
		_ = srcClient.CloseWrite()
	}()
	sinkDone := make(chan int64, 1)
	go func() {
		n, _ := io.Copy(io.Discard, dstServer)
		sinkDone <- n
	}()

	recorder := NewL4RuleRecorder(710)
	writer := NewTrafficWriterFlushBelow(dstClient, DirectionRX, recorder, 32*1024)
	n, err := CopyPreferReaderFrom(writer, srcServer)
	_ = dstClient.CloseWrite()
	if err != nil || n != exactSize {
		t.Fatalf("linux splice copy = (%d, %v), want (%d, nil)", n, err, exactSize)
	}
	if got := <-sinkDone; got != exactSize {
		t.Fatalf("sink got %d, want %d", got, exactSize)
	}
	if TCPZeroCopyCountForTest() <= before {
		t.Fatalf("expected TCPZeroCopyCountForTest() to increment on linux native TCPConn")
	}

	// 2. Idle timeout path enters splice and times out when idle.
	idleSrcClient, idleSrcServer := tcpLoopbackPair(t)
	idleDstClient, idleDstServer := tcpLoopbackPair(t)
	defer idleSrcClient.Close()
	defer idleSrcServer.Close()
	defer idleDstClient.Close()
	defer idleDstServer.Close()

	var lastActivity atomic.Int64
	lastActivity.Store(time.Now().UnixNano())
	beforeIdle := TCPZeroCopyCountForTest()
	idleWriter := NewTrafficWriterFlushBelow(idleDstClient, DirectionRX, NewL4RuleRecorder(711), 32*1024)
	_, err = CopyTCPZeroCopyWithIdleTimeout(idleDstClient, idleSrcServer, 100*time.Millisecond, &lastActivity, idleWriter, nil)
	if err == nil {
		t.Fatal("expected idle timeout error on silent connection")
	}
	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("idle error = %v, want net.Error timeout", err)
	}
	if TCPZeroCopyCountForTest() <= beforeIdle {
		t.Fatalf("expected idle-timeout copy to enter linux zero-copy path")
	}

	// 3. Active low-bitrate unidirectional stream (< 4 MiB per idleTimeout) must
	// refresh shared lastActivity via bounded splice slices so the silent reverse
	// direction does not falsely abort the connection.
	uniA1, uniA2 := tcpLoopbackPair(t)
	uniB1, uniB2 := tcpLoopbackPair(t)
	defer uniA1.Close()
	defer uniA2.Close()
	defer uniB1.Close()
	defer uniB2.Close()

	var sharedActivity atomic.Int64
	sharedActivity.Store(time.Now().UnixNano())
	const idleTimeout = 300 * time.Millisecond

	revErrCh := make(chan error, 1)
	go func() {
		revWriter := NewTrafficWriterFlushBelow(uniA2, DirectionTX, NewL4RuleRecorder(712), 32*1024)
		_, err := CopyTCPZeroCopyWithIdleTimeout(uniA2, uniB1, idleTimeout, &sharedActivity, revWriter, nil)
		_ = uniA2.CloseWrite()
		revErrCh <- err
	}()

	fwdErrCh := make(chan error, 1)
	go func() {
		fwdWriter := NewTrafficWriterFlushBelow(uniB1, DirectionRX, NewL4RuleRecorder(712), 32*1024)
		_, err := CopyTCPZeroCopyWithIdleTimeout(uniB1, uniA2, idleTimeout, &sharedActivity, fwdWriter, nil)
		_ = uniB1.CloseWrite()
		fwdErrCh <- err
	}()

	sinkCount := make(chan int64, 1)
	go func() {
		n, _ := io.Copy(io.Discard, uniB2)
		sinkCount <- n
	}()

	// Trickle 1 KiB every 60ms for 480ms (> 300ms idleTimeout) while reverse is silent.
	chunk := make([]byte, 1024)
	for i := 0; i < 8; i++ {
		if _, err := uniA1.Write(chunk); err != nil {
			t.Fatalf("trickle write %d failed: %v", i, err)
		}
		time.Sleep(60 * time.Millisecond)
	}
	_ = uniA1.CloseWrite()
	_ = uniB2.CloseWrite()

	if err := <-fwdErrCh; err != nil {
		t.Fatalf("forward low-bitrate splice error = %v, want nil", err)
	}
	if err := <-revErrCh; err != nil {
		t.Fatalf("reverse silent splice falsely aborted: %v", err)
	}
	if got := <-sinkCount; got != 8*1024 {
		t.Fatalf("sink received %d bytes, want %d", got, 8*1024)
	}
}
