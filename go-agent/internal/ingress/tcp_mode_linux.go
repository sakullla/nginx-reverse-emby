//go:build linux

package ingress

import (
	"context"
	"fmt"
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

func listenerSocket(ln net.Listener, call func(int) error) error {
	socket, ok := ln.(syscall.Conn)
	if !ok {
		return fmt.Errorf("TCP listener %T does not expose a socket", ln)
	}
	raw, err := socket.SyscallConn()
	if err != nil {
		return err
	}
	var result error
	if err := raw.Control(func(fd uintptr) { result = call(int(fd)) }); err != nil {
		return err
	}
	return result
}

// PrepareTCPMode uses the exact physical address to avoid a close/bind gap.
// Only a changed L4 binding takes this path. On failure the original listener
// is still accepting. A new kernel backlog is held only until cutover/abort.
func (b *StreamBroker) PrepareTCPMode(ctx context.Context, multipath bool) (*TCPListenerChange, error) {
	gate := b.listener.(*processStreamListener)
	old := gate.physical()
	var reuse int
	var changed bool
	if err := listenerSocket(old, func(fd int) error {
		protocol, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_PROTOCOL)
		if err != nil {
			return err
		}
		changed = (protocol == unix.IPPROTO_MPTCP) != multipath
		if !changed {
			return nil
		}
		reuse, err = unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_REUSEPORT)
		if err != nil {
			return err
		}
		return unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_REUSEPORT, 1)
	}); err != nil {
		return nil, err
	}
	if !changed {
		return nil, nil
	}
	restore := func(ln net.Listener) {
		_ = listenerSocket(ln, func(fd int) error { return unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_REUSEPORT, reuse) })
	}
	cfg := net.ListenConfig{Control: func(_, _ string, conn syscall.RawConn) error {
		var result error
		err := conn.Control(func(fd uintptr) { result = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, unix.SO_REUSEPORT, 1) })
		if err != nil {
			return err
		}
		return result
	}}
	cfg.SetMultipathTCP(multipath)
	next, err := cfg.Listen(ctx, "tcp", old.Addr().String())
	if err != nil {
		restore(old)
		return nil, fmt.Errorf("prepare replacement TCP listener %s: %w", old.Addr(), err)
	}
	return &TCPListenerChange{broker: b, old: old, next: next, restore: restore}, nil
}
