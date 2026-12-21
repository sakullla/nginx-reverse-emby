//go:build !linux

package traffic

import (
	"errors"
	"net"
	"sync/atomic"
	"time"
)

var errTCPZeroCopyUnsupported = errors.New("tcp zero-copy splice is only supported on linux")

func tcpZeroCopySupported() bool {
	return false
}

func copyTCPZeroCopy(dst *net.TCPConn, src *net.TCPConn, onCopied func(int64), shouldAbort func() bool) (int64, error) {
	return 0, errTCPZeroCopyUnsupported
}

func copyTCPZeroCopyWithIdleTimeout(
	dst *net.TCPConn,
	src *net.TCPConn,
	idleTimeout time.Duration,
	lastActivity *atomic.Int64,
	onCopied func(int64),
	shouldAbort func() bool,
) (int64, error) {
	return 0, errTCPZeroCopyUnsupported
}
