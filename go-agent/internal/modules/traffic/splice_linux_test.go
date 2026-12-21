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
}
