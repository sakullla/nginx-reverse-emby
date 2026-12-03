//go:build linux

package platform

import (
	"golang.org/x/sys/unix"
	"net"
	"testing"
)

func TestExportTCPListenerPreservesFlagsAndDescriptorLifetime(t *testing.T) {
	if testing.Short() {
		t.Skip("real listening descriptor")
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	raw, err := l.(*net.TCPListener).SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	for range 32 {
		f, err := ListenerFile(l)
		if err != nil {
			t.Fatal(err)
		}
		// ExtraFiles and the import path can both request Fd.
		fd := f.Fd()
		flags, err := unix.FcntlInt(fd, unix.F_GETFD, 0)
		if err != nil || flags&unix.FD_CLOEXEC == 0 {
			t.Fatalf("export fd flags %d, %v", flags, err)
		}
		var original int
		if err := raw.Control(func(u uintptr) { original = int(u); flags, err = unix.FcntlInt(u, unix.F_GETFL, 0) }); err != nil {
			t.Fatal(err)
		}
		if err != nil || flags&unix.O_NONBLOCK == 0 || int(fd) == original {
			t.Fatalf("export changed original flags/lifetime: %d, %v", flags, err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := l.(*net.TCPListener).SyscallConn(); err != nil {
		t.Fatal(err)
	}
}
