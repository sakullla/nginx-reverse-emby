//go:build linux

package ingress

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

func serveModeEndpoint(t *testing.T, b *StreamBroker, label byte) {
	t.Helper()
	ep := b.NewEndpoint(string(label), 128)
	if _, err := b.Activate(ep); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			conn, err := ep.Accept()
			if err != nil {
				return
			}
			_, _ = conn.Write([]byte{label})
			_ = conn.Close()
		}
	}()
}

func dialModeEndpoint(t *testing.T, address string) net.Conn {
	t.Helper()
	var d net.Dialer
	d.SetMultipathTCP(false)
	d.Timeout = time.Second
	c, err := d.DialContext(t.Context(), "tcp4", address)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func requireModeReplies(t *testing.T, address string, label byte) {
	t.Helper()
	var n int
	for range 32 {
		c := dialModeEndpoint(t, address)
		_ = c.SetReadDeadline(time.Now().Add(250 * time.Millisecond))
		b := [1]byte{}
		_, err := io.ReadFull(c, b[:])
		_ = c.Close()
		if err == nil && b[0] == label {
			n++
		}
	}
	if n != 32 {
		t.Fatalf("active %c endpoint served %d/32 fresh clients", label, n)
	}
}

func newModeBroker(t *testing.T, r *ProcessStreamRegistry, id string) *StreamBroker {
	t.Helper()
	cfg := net.ListenConfig{}
	cfg.SetMultipathTCP(true)
	b, err := r.NewBroker(t.Context(), id, func(ctx context.Context) (net.Listener, error) { return cfg.Listen(ctx, "tcp4", "127.0.0.1:0") })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = b.Close() })
	return b
}

func TestInheritedActivationFailureLeavesEveryParentPortLive(t *testing.T) {
	if testing.Short() {
		t.Skip("real inherited listening descriptors")
	}
	parent, child := NewProcessStreamRegistry(), NewProcessStreamRegistry()
	defer parent.Close()
	defer child.Close()
	ids := []string{"one", "two"}
	var addresses []string
	for _, id := range ids {
		b := newModeBroker(t, parent, id)
		serveModeEndpoint(t, b, 'P')
		addresses = append(addresses, b.Addr().String())
	}
	exported, err := parent.Export()
	if err != nil {
		t.Fatal(err)
	}
	defer exported.Close()
	if _, err := child.Import(exported.Descriptors, exported.Files); err != nil {
		t.Fatal(err)
	}
	var changes []*TCPListenerChange
	for _, id := range ids {
		b, err := child.NewBroker(t.Context(), id, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = b.Close() })
		serveModeEndpoint(t, b, 'C')
		c, err := b.PrepareTCPMode(t.Context(), false)
		if err != nil {
			t.Fatal(err)
		}
		if c == nil {
			t.Skip("kernel is not using MPTCP")
		}
		if err := c.Publish(); err != nil {
			t.Fatal(err)
		}
		changes = append(changes, c)
	}
	for _, addr := range addresses {
		requireModeReplies(t, addr, 'P')
	}
	if err := parent.Pause(); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("second listener unavailable")
	changes[1].listen = func() error { return injected }
	if err := child.ActivateImported(); !errors.Is(err, injected) {
		t.Fatalf("cutover returned %v", err)
	}
	if err := child.ActivateImported(); err == nil {
		t.Fatal("failed child silently resumed the wrong listener")
	}
	if err := parent.Resume(); err != nil {
		t.Fatal(err)
	}
	for _, addr := range addresses {
		requireModeReplies(t, addr, 'P')
	}
}
