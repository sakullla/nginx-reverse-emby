//go:build linux

package ingress

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"syscall"
	"time"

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

// PrepareTCPMode reserves an address without calling listen(2). Linux only
// includes listening sockets in its selection for new handshakes, so the old
// generation continues to receive every connection until actual cutover.
func (b *StreamBroker) PrepareTCPMode(ctx context.Context, multipath bool) (*TCPListenerChange, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	gate := b.listener.(*processStreamListener)
	if err := gate.waitRetirement(ctx); err != nil {
		return nil, err
	}
	old := gate.physical()
	var reuse int
	var file *os.File
	err := listenerSocket(old, func(fd int) error {
		protocol, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_PROTOCOL)
		if err != nil || (protocol == unix.IPPROTO_MPTCP) == multipath {
			return err
		}
		family, err := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_DOMAIN)
		if err != nil {
			return err
		}
		addr, err := unix.Getsockname(fd)
		if err != nil {
			return err
		}
		reuse, err = unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_REUSEPORT)
		if err != nil {
			return err
		}
		if reuse != 0 {
			return fmt.Errorf("cannot switch an externally shared TCP listener %s", old.Addr())
		}
		if _, err := listenerSYNs(fmt.Sprintf(":%04X", old.Addr().(*net.TCPAddr).Port), nil); err != nil {
			return fmt.Errorf("read pending TCP handshakes: %w", err)
		}
		proto := unix.IPPROTO_TCP
		if multipath {
			proto = unix.IPPROTO_MPTCP
		}
		next, err := unix.Socket(family, unix.SOCK_STREAM|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, proto)
		// Go's default listener falls back to ordinary TCP on a kernel
		// without MPTCP support. The existing TCP socket already supplies it.
		if multipath && (err == unix.EPROTONOSUPPORT || err == unix.ENOPROTOOPT || err == unix.EAFNOSUPPORT) {
			return nil
		}
		if err != nil {
			return err
		}
		f := os.NewFile(uintptr(next), "reserved L4 TCP listener")
		defer func() {
			if file == nil {
				_ = f.Close()
			}
		}()
		if family == unix.AF_INET6 {
			only, err := unix.GetsockoptInt(fd, unix.IPPROTO_IPV6, unix.IPV6_V6ONLY)
			if err != nil {
				return err
			}
			if err := unix.SetsockoptInt(next, unix.IPPROTO_IPV6, unix.IPV6_V6ONLY, only); err != nil {
				return err
			}
		}
		if err := unix.SetsockoptInt(next, unix.SOL_SOCKET, unix.SO_REUSEADDR, 1); err != nil {
			return err
		}
		if err := unix.SetsockoptInt(next, unix.SOL_SOCKET, unix.SO_REUSEPORT, 1); err != nil {
			return err
		}
		if err := unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_REUSEPORT, 1); err != nil {
			return err
		}
		if err := unix.Bind(next, addr); err != nil {
			_ = unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_REUSEPORT, reuse)
			return err
		}
		file = f
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("reserve TCP listener %s: %w", old.Addr(), err)
	}
	if file == nil {
		return nil, nil
	}
	restore := func(l net.Listener) {
		_ = listenerSocket(l, func(fd int) error { return unix.SetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_REUSEPORT, reuse) })
	}
	next, err := net.FileListener(file)
	if err != nil {
		_ = file.Close()
		restore(old)
		return nil, err
	}
	stage, err := net.FileListener(file)
	_ = file.Close()
	if err != nil {
		_ = next.Close()
		restore(old)
		return nil, err
	}
	return &TCPListenerChange{
		broker: b, old: old, next: next, stage: stage, restore: restore,
		listen: func() error {
			return listenerSocket(next, func(fd int) error { return unix.Listen(fd, unix.SOMAXCONN) })
		},
		retire: b.retireTCP,
		steer: func(toNew bool) error {
			// The original socket occupied slot zero before the port was
			// shared, the newly listening socket occupies slot one. Linux
			// falls back to its normal selection if the child closes and
			// only the parent's slot remains. The TCP member can install a
			// constant reuseport selector for the group; an MPTCP meta
			// socket does not expose this operation.
			plain := next
			if multipath {
				plain = old
			}
			return listenerSocket(plain, func(fd int) error {
				var slot uint32
				if toNew {
					slot = 1
				}
				rule := unix.SockFilter{Code: unix.BPF_RET | unix.BPF_K, K: slot}
				return unix.SetsockoptSockFprog(fd, unix.SOL_SOCKET, unix.SO_ATTACH_REUSEPORT_CBPF, &unix.SockFprog{Len: 1, Filter: &rule})
			})
		},
	}, nil
}

// Linux can reset clients still completing their last ACK if the selected
// listener disappears. After the reuseport steering change, only requests
// already in SYN_RECV can belong to the retiring socket. Follow that finite
// set, not future connections arriving on the same busy port.
func listenerSYNs(suffix string, known map[string]struct{}) (map[string]struct{}, error) {
	out := make(map[string]struct{})
	for _, path := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		f, err := os.Open(path)
		if os.IsNotExist(err) && path == "/proc/net/tcp6" {
			continue
		}
		if err != nil {
			return nil, err
		}
		scan := bufio.NewScanner(f)
		for scan.Scan() {
			fields := strings.Fields(scan.Text())
			if len(fields) < 4 || fields[3] != "03" || !strings.HasSuffix(fields[1], suffix) {
				continue
			}
			tuple := fields[1] + "/" + fields[2]
			if _, ok := known[tuple]; known == nil || ok {
				out[tuple] = struct{}{}
			}
		}
		_ = f.Close()
		if err := scan.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Drain completed handshakes. A shared parent descriptor stays listening
// for rollback. Dispatch runs outside the process gate lock, because the
// selector can consult broker addresses.
func (b *StreamBroker) retireTCP(l net.Listener, shutdown bool, restore func()) <-chan struct{} {
	done := make(chan struct{})
	b.wg.Add(1)
	go func() {
		defer b.wg.Done()
		defer close(done)
		defer restore()
		defer l.Close()
		suffix := fmt.Sprintf(":%04X", l.Addr().(*net.TCPAddr).Port)
		var pending map[string]struct{}
		for {
			next, err := listenerSYNs(suffix, pending)
			if err == nil {
				pending = next
			}
			finished := err == nil && len(pending) == 0
			b.drainCompletedTCP(l, shutdown && finished)
			if finished {
				return
			}
			delay := 10 * time.Millisecond
			if err != nil {
				delay = time.Second
			}
			select {
			case <-b.closed:
				return
			case <-time.After(delay):
			}
		}
	}()
	return done
}

func (b *StreamBroker) drainCompletedTCP(l net.Listener, shutdown bool) {
	var accepted []net.Conn
	_ = listenerSocket(l, func(fd int) error {
		for len(accepted) < unix.SOMAXCONN {
			peer, _, err := unix.Accept4(fd, unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC)
			if err == unix.EINTR || err == unix.ECONNABORTED {
				continue
			}
			if err != nil {
				break
			}
			f := os.NewFile(uintptr(peer), "accepted L4 TCP handoff")
			conn, err := net.FileConn(f)
			_ = f.Close()
			if err == nil {
				accepted = append(accepted, conn)
			}
		}
		if shutdown {
			return unix.Shutdown(fd, unix.SHUT_RD)
		}
		return nil
	})
	for _, conn := range accepted {
		b.accepted.Add(1)
		if err := b.deliverStream(conn); err != nil {
			b.dropped.Add(1)
			_ = conn.Close()
		}
	}
}
