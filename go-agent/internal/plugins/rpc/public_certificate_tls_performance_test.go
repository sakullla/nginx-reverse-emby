package rpc

import (
	"context"
	"net"
	"testing"
	"time"

	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type smallTLSReadConn struct{ net.Conn }

func (smallTLSReadConn) Read(p []byte) (int, error) { return copy(p, "small response"), nil }

func (smallTLSReadConn) SetReadDeadline(time.Time) error { return nil }

func BenchmarkTerminatedSmallRead(b *testing.B) {
	stream := newTerminatedStream(nil, "", "", smallTLSReadConn{})
	request := sdk.ManagedNetworkRequest{MaxBytes: sdk.ManagedNetworkMaxChunkBytes, WaitMS: 30000}
	b.ReportAllocs()
	for b.Loop() {
		response, err := stream.read(context.Background(), request)
		if err != nil || string(response.Data) != "small response" {
			b.Fatalf("read = %q, %v", response.Data, err)
		}
	}
}
