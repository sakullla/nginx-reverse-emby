//go:build linux

package ingress

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestImportedTCPModeReplacementKeepsDescriptorIdentity(t *testing.T) {
	if testing.Short() {
		t.Skip("real listener and descriptor handoff")
	}
	parent, child := NewProcessStreamRegistry(), NewProcessStreamRegistry()
	defer parent.Close()
	defer child.Close()
	opts := net.ListenConfig{}
	opts.SetMultipathTCP(true)
	previous, err := parent.NewBroker(t.Context(), "l4:one", func(ctx context.Context) (net.Listener, error) { return opts.Listen(ctx, "tcp4", "127.0.0.1:0") })
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := parent.Export()
	if err != nil {
		t.Fatal(err)
	}
	defer bundle.Close()
	if _, err := child.Import(bundle.Descriptors, bundle.Files); err != nil {
		t.Fatal(err)
	}
	current, err := child.NewBroker(t.Context(), "l4:one", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer current.Close()
	endpoint := current.NewEndpoint("child", 2)
	if _, err := current.Activate(endpoint); err != nil {
		t.Fatal(err)
	}
	if err := parent.Pause(); err != nil {
		t.Fatal(err)
	}
	change, err := current.PrepareTCPMode(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	if change != nil {
		change.Publish()
	}
	if err := previous.Close(); err != nil {
		t.Fatal(err)
	}
	if err := child.ActivateImported(); err != nil {
		t.Fatal(err)
	}
	var dialer net.Dialer
	dialer.Timeout = time.Second
	dialer.SetMultipathTCP(true)
	c, err := dialer.DialContext(t.Context(), "tcp4", current.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	accepted, err := endpoint.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer accepted.Close()
	if m, err := c.(*net.TCPConn).MultipathTCP(); err != nil || m {
		t.Fatalf("client negotiated MPTCP: %v, %v", m, err)
	}
	exported, err := child.Export()
	if err != nil {
		t.Fatal(err)
	}
	defer exported.Close()
	if len(exported.Descriptors) != 1 || exported.Descriptors[0].ID != "l4:one" || exported.Descriptors[0].Address != bundle.Descriptors[0].Address {
		t.Fatalf("exported %+v", exported.Descriptors)
	}
	fd := int(exported.Files[0].Fd())
	proto, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_PROTOCOL)
	if err != nil || proto != unix.IPPROTO_TCP {
		t.Fatalf("exported protocol %d, %v", proto, err)
	}
}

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

func TestPreparedTCPModeKeepsFreshClientsOnActivePolicy(t *testing.T) {
	if testing.Short() {
		t.Skip("loopback kernel socket cutover")
	}
	for _, ending := range []string{"abort prepared", "abort activated", "failure before activation", "publish"} {
		t.Run(ending, func(t *testing.T) {
			r := NewProcessStreamRegistry()
			defer r.Close()
			b := newModeBroker(t, r, "live")
			serveModeEndpoint(t, b, 'A')
			addr := b.Addr().String()
			c, err := b.PrepareTCPMode(t.Context(), false)
			if err != nil {
				t.Fatal(err)
			}
			if c == nil {
				t.Skip("kernel is not using MPTCP")
			}
			defer c.Abort()
			requireModeReplies(t, addr, 'A')
			if ending == "abort prepared" {
				c.Abort()
				requireModeReplies(t, addr, 'A')
				return
			}
			if ending == "failure before activation" {
				_ = c.next.Close()
				if err := c.Activate(); err == nil {
					t.Fatal("closed reservation was activated")
				}
				c.Abort()
				requireModeReplies(t, addr, 'A')
				return
			}
			if err := c.Activate(); err != nil {
				t.Fatal(err)
			}
			// Exercise the window after listen but before the immutable view
			// is swapped, including abort due to a different module.
			requireModeReplies(t, addr, 'A')
			if ending == "abort activated" {
				c.Abort()
				requireModeReplies(t, addr, 'A')
				return
			}
			serveModeEndpoint(t, b, 'B')
			if err := c.Publish(); err != nil {
				t.Fatal(err)
			}
			requireModeReplies(t, addr, 'B')
		})
	}
}

func TestPausedChildDoesNotStealParentsNewClients(t *testing.T) {
	if testing.Short() {
		t.Skip("inherited listening descriptors")
	}
	parent, child := NewProcessStreamRegistry(), NewProcessStreamRegistry()
	defer parent.Close()
	defer child.Close()
	p := newModeBroker(t, parent, "shared")
	serveModeEndpoint(t, p, 'P')
	addr := p.Addr().String()
	bundle, err := parent.Export()
	if err != nil {
		t.Fatal(err)
	}
	defer bundle.Close()
	if _, err = child.Import(bundle.Descriptors, bundle.Files); err != nil {
		t.Fatal(err)
	}
	b, err := child.NewBroker(t.Context(), "shared", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	serveModeEndpoint(t, b, 'C')
	change, err := b.PrepareTCPMode(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	if change == nil {
		t.Skip("kernel is not using MPTCP")
	}
	defer change.Abort()
	requireModeReplies(t, addr, 'P')
	if err = change.Activate(); err != nil {
		t.Fatal(err)
	}
	if err = change.Publish(); err != nil {
		t.Fatal(err)
	}
	requireModeReplies(t, addr, 'P')
	if err = parent.Pause(); err != nil {
		t.Fatal(err)
	}
	queued := make([]net.Conn, 32)
	for i := range queued {
		queued[i] = dialModeEndpoint(t, addr)
		defer queued[i].Close()
	}
	if err = child.ActivateImported(); err != nil {
		t.Fatal(err)
	}
	for i, c := range queued {
		_ = c.SetReadDeadline(time.Now().Add(time.Second))
		var b [1]byte
		if _, err := io.ReadFull(c, b[:]); err != nil || b[0] != 'C' {
			t.Fatalf("handoff client %d: %q, %v", i, b, err)
		}
	}
	// The parent still owns a duplicate of the old listener.
	requireModeReplies(t, addr, 'C')
	// A later packet handoff / authority-transfer failure aborts the
	// child. The original parent descriptor is still valid for rollback.
	if err := b.Close(); err != nil {
		t.Fatal(err)
	}
	if err := parent.Resume(); err != nil {
		t.Fatal(err)
	}
	requireModeReplies(t, addr, 'P')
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

func TestConcurrentTCPClientsDuringGenerationCutover(t *testing.T) {
	if testing.Short() {
		t.Skip("real listener cutover")
	}
	for _, publish := range []bool{false, true} {
		t.Run(strconv.FormatBool(publish), func(t *testing.T) {
			r := NewProcessStreamRegistry()
			defer r.Close()
			b := newModeBroker(t, r, "busy")
			serveModeEndpoint(t, b, 'A')
			change, err := b.PrepareTCPMode(t.Context(), false)
			if err != nil {
				t.Fatal(err)
			}
			if change == nil {
				t.Skip("kernel is not using MPTCP")
			}
			defer change.Abort()
			address := b.Addr().String()
			const peers = 8
			const attempts = 32
			mid := make(chan struct{}, peers)
			results := make(chan int, peers)
			failures := make(chan string, peers*attempts)
			for range peers {
				go func() {
					var success int
					for i := range attempts {
						if i == 4 {
							mid <- struct{}{}
						}
						c, err := net.DialTimeout("tcp4", address, time.Second)
						if err != nil {
							failures <- err.Error()
							continue
						}
						_ = c.SetReadDeadline(time.Now().Add(time.Second))
						var v [1]byte
						_, err = io.ReadFull(c, v[:])
						_ = c.Close()
						if err == nil && (v[0] == 'A' || (publish && v[0] == 'B')) {
							success++
						} else {
							failures <- fmt.Sprintf("read %q: %v", v, err)
						}
					}
					results <- success
				}()
			}
			for range peers {
				<-mid
			}
			if err := change.Activate(); err != nil {
				t.Fatal(err)
			}
			if publish {
				serveModeEndpoint(t, b, 'B')
				change.Finalize()
			} else {
				change.Abort()
			}
			total := 0
			for range peers {
				total += <-results
			}
			if total != peers*attempts {
				close(failures)
				for why := range failures {
					t.Log(why)
				}
				t.Fatalf("served %d/%d connections through cutover", total, peers*attempts)
			}
		})
	}
}
