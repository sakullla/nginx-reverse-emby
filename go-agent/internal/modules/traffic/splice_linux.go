//go:build linux

package traffic

import (
	"errors"
	"io"
	"net"
	"sync/atomic"
	"time"
)

const tcpSpliceChunkBytes int64 = 4 << 20 // 4 MiB

func tcpZeroCopySupported() bool {
	return true
}

// copyTCPZeroCopy transfers bytes from src to dst via Linux splice(2) in 4 MiB
// segments so long-lived streams periodically flush traffic counters and honor
// mid-stream quota block checks while keeping data movement in the kernel.
func copyTCPZeroCopy(dst *net.TCPConn, src *net.TCPConn, onCopied func(int64), shouldAbort func() bool) (int64, error) {
	tcpZeroCopyCalls.Add(1)
	var total int64
	lr := io.LimitedReader{R: src}
	for {
		if shouldAbort != nil && shouldAbort() {
			return total, ErrTrafficBlocked
		}
		lr.N = tcpSpliceChunkBytes
		n, err := dst.ReadFrom(&lr)
		if n > 0 {
			total += n
			if onCopied != nil {
				onCopied(n)
			}
		}
		if err != nil {
			return total, err
		}
		// ReadFrom(&lr) returns nil both on EOF and when lr.N reaches 0.
		// Remaining lr.N > 0 proves src reached EOF before filling the chunk.
		if lr.N > 0 {
			return total, nil
		}
	}
}

func copyTCPZeroCopyWithIdleTimeout(
	dst *net.TCPConn,
	src *net.TCPConn,
	idleTimeout time.Duration,
	lastActivity *atomic.Int64,
	onCopied func(int64),
	shouldAbort func() bool,
) (int64, error) {
	tcpZeroCopyCalls.Add(1)
	slice := spliceIdleSliceDuration(idleTimeout)
	var total int64
	lr := io.LimitedReader{R: src}
	for {
		if shouldAbort != nil && shouldAbort() {
			return total, ErrTrafficBlocked
		}
		now := time.Now()
		idleDeadline := time.Unix(0, lastActivity.Load()).Add(idleTimeout)
		if !idleDeadline.After(now) {
			idleDeadline = now.Add(time.Millisecond)
		}
		// Bound each splice read slice to a fraction of idleTimeout so active
		// low-bitrate/unidirectional streams refresh lastActivity and flush
		// counters before the reverse direction's idleTimeout fires, and silent
		// connections expire promptly without doubling idleTimeout.
		readDeadline := idleDeadline
		if sliceDeadline := now.Add(slice); slice > 0 && sliceDeadline.Before(readDeadline) {
			readDeadline = sliceDeadline
		}
		// Keep dst's write deadline strictly after readDeadline so a read slice
		// timeout always fires in spliceDrain (where the kernel pipe is empty)
		// and never races with splicePump, while a truly stalled dst still
		// aborts once writeDeadline elapses.
		writeDeadline := idleDeadline.Add(slice)
		if !writeDeadline.After(readDeadline) {
			writeDeadline = readDeadline.Add(50 * time.Millisecond)
		}
		_ = src.SetReadDeadline(readDeadline)
		_ = dst.SetWriteDeadline(writeDeadline)

		lr.N = tcpSpliceChunkBytes
		n, err := dst.ReadFrom(&lr)
		if n > 0 {
			total += n
			lastActivity.Store(time.Now().UnixNano())
			if onCopied != nil {
				onCopied(n)
			}
		}
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				checkNow := time.Now()
				// Only retry when the timeout fired before dst's writeDeadline
				// (proving spliceDrain timed out with an empty pipe) and
				// idleTimeout has not elapsed.
				if checkNow.Before(writeDeadline) &&
					checkNow.Sub(time.Unix(0, lastActivity.Load())) < idleTimeout {
					continue
				}
			}
			return total, err
		}
		if lr.N > 0 {
			_ = src.SetReadDeadline(time.Time{})
			_ = dst.SetWriteDeadline(time.Time{})
			return total, nil
		}
	}
}
