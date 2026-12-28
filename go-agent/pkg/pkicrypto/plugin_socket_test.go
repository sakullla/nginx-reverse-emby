package pkicrypto

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestPluginSocketDialerRechecksPolicyAfterRefusedConnection(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a loopback TCP socket")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	revoked := errors.New("policy changed while starting")
	checks := 0
	dial := PluginSocketDialer("tcp", address, func() error {
		checks++
		if checks > 1 {
			return revoked
		}
		return nil
	})
	conn, err := dial(ctx, "")
	if conn != nil {
		conn.Close()
		t.Fatal("unexpected connection to closed listener")
	}
	if !errors.Is(err, revoked) || checks != 2 {
		t.Fatalf("after refused connection: checks=%d error=%v", checks, err)
	}
}
