package traffic

import (
	"bytes"
	"io"
	"net"
	"testing"
)

func tcpLoopbackPair(tb testing.TB) (*net.TCPConn, *net.TCPConn) {
	tb.Helper()
	ln, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		tb.Fatalf("ListenTCP: %v", err)
	}
	defer ln.Close()

	accepted := make(chan *net.TCPConn, 1)
	acceptErr := make(chan error, 1)
	go func() {
		conn, err := ln.AcceptTCP()
		if err != nil {
			acceptErr <- err
			return
		}
		accepted <- conn
	}()

	client, err := net.DialTCP("tcp", nil, ln.Addr().(*net.TCPAddr))
	if err != nil {
		tb.Fatalf("DialTCP: %v", err)
	}
	select {
	case err := <-acceptErr:
		_ = client.Close()
		tb.Fatalf("AcceptTCP: %v", err)
		return nil, nil
	case server := <-accepted:
		return client, server
	}
}

func BenchmarkCopyTCPTrafficWriterLoopback(b *testing.B) {
	const transferSize = 4 << 20
	payload := bytes.Repeat([]byte("A"), 64*1024)
	recorder := NewL4RuleRecorder(9901)

	b.SetBytes(transferSize)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		srcClient, srcServer := tcpLoopbackPair(b)
		dstClient, dstServer := tcpLoopbackPair(b)

		writeErr := make(chan error, 1)
		go func() {
			remaining := transferSize
			for remaining > 0 {
				chunk := payload
				if len(chunk) > remaining {
					chunk = chunk[:remaining]
				}
				if _, err := srcClient.Write(chunk); err != nil {
					writeErr <- err
					return
				}
				remaining -= len(chunk)
			}
			writeErr <- srcClient.CloseWrite()
		}()

		drainErr := make(chan error, 1)
		go func() {
			_, err := io.Copy(io.Discard, dstServer)
			drainErr <- err
		}()

		writer := NewTrafficWriterFlushBelow(dstClient, DirectionRX, recorder, 32*1024)
		n, err := CopyPreferReaderFrom(writer, srcServer)
		_ = dstClient.CloseWrite()
		if err != nil || n != transferSize {
			b.Fatalf("CopyPreferReaderFrom = (%d, %v), want (%d, nil)", n, err, transferSize)
		}
		if err := <-writeErr; err != nil {
			b.Fatalf("source write: %v", err)
		}
		if err := <-drainErr; err != nil {
			b.Fatalf("sink drain: %v", err)
		}
		_ = srcClient.Close()
		_ = srcServer.Close()
		_ = dstClient.Close()
		_ = dstServer.Close()
	}
}

func BenchmarkCopyGenericBulk(b *testing.B) {
	const transferSize = 1 << 20
	payload := bytes.Repeat([]byte("B"), transferSize)
	b.SetBytes(transferSize)
	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		n, err := CopyGeneric(io.Discard, bytes.NewReader(payload))
		if err != nil || n != transferSize {
			b.Fatalf("CopyGeneric = (%d, %v)", n, err)
		}
	}
}
