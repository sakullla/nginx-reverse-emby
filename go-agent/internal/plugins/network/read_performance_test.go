package network

import (
	"context"
	"net"
	"testing"
	"time"

	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type smallReadConn struct{ net.Conn }

func (smallReadConn) Read(p []byte) (int, error) { return copy(p, "small response"), nil }

func (smallReadConn) SetReadDeadline(time.Time) error { return nil }

func BenchmarkManagedSmallRead(b *testing.B) {
	r := &resource{conn: smallReadConn{}, readGate: make(chan struct{}, 1), done: make(chan struct{})}
	request := sdk.ManagedNetworkRequest{MaxBytes: sdk.ManagedNetworkMaxChunkBytes, WaitMS: 30000}
	b.ReportAllocs()
	for b.Loop() {
		response, err := r.read(context.Background(), request)
		if err != nil || string(response.Data) != "small response" {
			b.Fatalf("read = %q, %v", response.Data, err)
		}
	}
}
