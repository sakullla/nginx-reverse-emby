package relay

import (
	"io"
	"sync"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay/bond"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
)

const relayTrafficFlushThreshold uint64 = 32 * 1024

var relayBondCopyBuffers = sync.Pool{New: func() any { return new([256 << 10]byte) }}

func copyRelayTraffic(dst io.Writer, src io.Reader, rxDirection bool, recorder *traffic.Recorder) (int64, error) {
	direction := traffic.DirectionTX
	if rxDirection {
		direction = traffic.DirectionRX
	}
	writer := traffic.NewTrafficWriterFlushBelow(dst, direction, recorder, relayTrafficFlushThreshold)
	var n int64
	var err error
	if shouldUseRelayDestinationReadFrom(dst) {
		n, err = writer.ReadFrom(src)
	} else if isBondCopyEndpoint(dst) || isBondCopyEndpoint(src) {
		buf := relayBondCopyBuffers.Get().(*[256 << 10]byte)
		n, err = io.CopyBuffer(writer, src, buf[:])
		relayBondCopyBuffers.Put(buf)
	} else {
		n, err = traffic.CopyPreferReaderFrom(writer, src)
	}
	writer.FlushTraffic()
	return n, err
}

func isBondCopyEndpoint(v any) bool {
	switch conn := v.(type) {
	case *bond.Conn:
		return true
	case *idleDeadlineConn:
		_, ok := conn.Conn.(*bond.Conn)
		return ok
	default:
		return false
	}
}

func shouldUseRelayDestinationReadFrom(dst io.Writer) bool {
	switch conn := dst.(type) {
	case *tlsTCPLogicalStream:
		return true
	case *idleDeadlineConn:
		_, ok := conn.Conn.(*tlsTCPLogicalStream)
		return ok
	default:
		return false
	}
}
