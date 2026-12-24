package pkicrypto

import (
	"context"
	"errors"
	"net"
	"os"
	"syscall"
	"time"
)

// PluginSocketDialer bridges the short race between launching a local plugin
// and binding its socket. Retry only missing/refused sockets, before TLS or
// any RPC has started. An authentication or lifecycle failure is definitive.
func PluginSocketDialer(network, address string, checkPolicy func() error) func(context.Context, string) (net.Conn, error) {
	return func(ctx context.Context, _ string) (net.Conn, error) {
		var dialer net.Dialer
		for delay := 10 * time.Millisecond; ; delay = min(2*delay, 100*time.Millisecond) {
			if err := checkPolicy(); err != nil {
				return nil, err
			}
			conn, err := dialer.DialContext(ctx, network, address)
			if !errors.Is(err, syscall.ECONNREFUSED) && !(network == "unix" && errors.Is(err, os.ErrNotExist)) {
				return conn, err
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(delay):
			}
		}
	}
}
