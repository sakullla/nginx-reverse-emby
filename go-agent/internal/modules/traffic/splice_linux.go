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
	var total int64
	lr := io.LimitedReader{R: src}
	for {
		if shouldAbort != nil && shouldAbort() {
			return total, ErrTrafficBlocked
		}
		now := time.Now()
		deadline := time.Unix(0, lastActivity.Load()).Add(idleTimeout)
		if !deadline.After(now) {
			deadline = now.Add(time.Millisecond)
		}
		_ = src.SetReadDeadline(deadline)
		_ = dst.SetWriteDeadline(deadline)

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
				if time.Since(time.Unix(0, lastActivity.Load())) < idleTimeout {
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
