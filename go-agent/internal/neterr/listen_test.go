package neterr

import (
	"errors"
	"net"
	"runtime"
	"testing"
)

func TestWrapListenErrorRealPortConflict(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("initial net.Listen failed: %v", err)
	}
	defer ln.Close()

	addr := ln.Addr().String()
	_, secondErr := net.Listen("tcp", addr)
	if secondErr == nil {
		t.Skip("OS allowed duplicate bind on loopback; skipping conflict assertion")
	}

	wrapped := WrapListenError("tcp", addr, secondErr)
	var listenErr *ListenError
	if !errors.As(wrapped, &listenErr) {
		t.Fatalf("expected *ListenError from real port conflict, got %T: %v", wrapped, wrapped)
	}
	if !errors.Is(wrapped, secondErr) {
		t.Fatalf("wrapped error lost underlying cause")
	}
	if runtime.GOOS == "windows" {
		if listenErr.Code != CodeWinPortInUse && listenErr.Code != CodeWinPortReservedOrDenied {
			t.Fatalf("Windows conflict Code = %q, want %q or %q", listenErr.Code, CodeWinPortInUse, CodeWinPortReservedOrDenied)
		}
	} else {
		if listenErr.Code != CodePortInUse {
			t.Fatalf("non-Windows conflict Code = %q, want %q", listenErr.Code, CodePortInUse)
		}
	}
}
