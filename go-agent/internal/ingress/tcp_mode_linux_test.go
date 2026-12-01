//go:build linux

package ingress

import (
	"context"
	"net"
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
