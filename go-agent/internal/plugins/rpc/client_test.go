//go:build !integration

package rpc

import (
	"testing"
	"time"
)

func BenchmarkNewPluginClient(b *testing.B) {
	conn := &recordingPluginCallConn{}
	b.ReportAllocs()
	for b.Loop() {
		client, err := NewClient(conn, "test-only", time.Second)
		if err != nil || client == nil {
			b.Fatal(err)
		}
	}
}
