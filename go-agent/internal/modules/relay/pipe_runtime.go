package relay

import (
	"net"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/traffic"
)

func pipeBothWays(left, right net.Conn, recorder *traffic.Recorder) {
	pipeBothWaysWithInitialRelayRX(left, right, 0, recorder)
}

func pipeBothWaysWithInitialRelayRX(left, right net.Conn, initialRX int64, recorder *traffic.Recorder) {
	done := make(chan struct{})
	recorder = relayRecorderOrAggregate(recorder)
	recorder.Add(initialRX, 0)
	recorder.Flush()
	copySide := func(dst, src net.Conn, inbound bool) {
		_, err := copyRelayTraffic(dst, src, inbound, recorder)
		if err == nil {
			err = closeWrite(dst)
		}
		if err != nil {
			AbortTCP(left)
			AbortTCP(right)
			return
		}
		closeRead(src)
	}
	go func() { copySide(right, left, true); close(done) }()
	copySide(left, right, false)
	<-done
	recorder.Flush()
}

// AbortTCP propagates truncation across the actual transport. A normal FIN
// on an otherwise complete prefix would turn a failed transfer into EOF.
func AbortTCP(c net.Conn) {
	switch v := c.(type) {
	case *idleDeadlineConn:
		AbortTCP(v.Conn)
	case *tlsTCPLogicalStream:
		v.reset(true)
	case *quicStreamConn:
		v.stream.CancelWrite(1)
		v.stream.CancelRead(1)
	default:
		if socket, ok := c.(interface{ SetLinger(int) error }); ok {
			_ = socket.SetLinger(0)
		}
		_ = c.Close()
	}
}

func relayRecorderOrAggregate(recorder *traffic.Recorder) *traffic.Recorder {
	if recorder != nil {
		return recorder
	}
	return traffic.NewRelayRecorder()
}

func closeWrite(conn net.Conn) error {
	if conn == nil {
		return nil
	}
	if closer, ok := conn.(interface{ CloseWrite() error }); ok {
		return closer.CloseWrite()
	}
	return conn.Close()
}

func closeRead(conn net.Conn) {
	if conn == nil {
		return
	}
	if closer, ok := conn.(interface{ CloseRead() error }); ok {
		_ = closer.CloseRead()
	}
}
