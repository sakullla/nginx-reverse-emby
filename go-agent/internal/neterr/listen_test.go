package neterr

import (
	"errors"
	"fmt"
	"net"
	"runtime"
	"strings"
	"testing"
)

func TestClassifyWindowsErrnoWSAEACCES(t *testing.T) {
	t.Parallel()

	cause := errors.New("listen tcp 0.0.0.0:18080: bind: An attempt was made to access a socket in a way forbidden by its access permissions.")
	got := ClassifyWindowsErrno("tcp", "0.0.0.0:18080", WinWSAEACCES, cause)
	if got == nil {
		t.Fatal("expected classified ListenError for WSAEACCES, got nil")
	}
	if got.Code != CodeWinPortReservedOrDenied {
		t.Fatalf("Code = %q, want %q", got.Code, CodeWinPortReservedOrDenied)
	}
	if got.Port != 18080 {
		t.Fatalf("Port = %d, want 18080", got.Port)
	}
	if !strings.Contains(got.Command, "excludedportrange protocol=tcp") {
		t.Fatalf("Command = %q, want excludedportrange protocol=tcp", got.Command)
	}
	if !strings.Contains(got.Error(), "[win_port_reserved_or_denied]") || !strings.Contains(got.Error(), "Hyper-V/WinNAT") {
		t.Fatalf("Error() = %q, missing expected code or hint", got.Error())
	}
	if !errors.Is(got, cause) {
		t.Fatalf("Unwrap did not preserve original cause")
	}

	udpGot := ClassifyWindowsErrno("udp", "0.0.0.0:5353", WinWSAEACCES, cause)
	if udpGot == nil || !strings.Contains(udpGot.Command, "protocol=udp") {
		t.Fatalf("UDP WSAEACCES command = %+v, want protocol=udp", udpGot)
	}
}

func TestClassifyWindowsErrnoWSAEADDRINUSE(t *testing.T) {
	t.Parallel()

	t.Run("port 80 suggests HTTP.sys", func(t *testing.T) {
		cause := errors.New("listen tcp 0.0.0.0:80: bind: Only one usage of each socket address (protocol/network address/port) is normally permitted.")
		got := ClassifyWindowsErrno("tcp", "0.0.0.0:80", WinWSAEADDRINUSE, cause)
		if got == nil {
			t.Fatal("expected ListenError, got nil")
		}
		if got.Code != CodeWinPortInUseHTTPSys {
			t.Fatalf("Code = %q, want %q", got.Code, CodeWinPortInUseHTTPSys)
		}
		if got.Port != 80 {
			t.Fatalf("Port = %d, want 80", got.Port)
		}
		if !strings.Contains(got.Hint, "HTTP.sys") || !strings.Contains(got.Hint, "PID 4") || !strings.Contains(got.Hint, "IIS") {
			t.Fatalf("Hint = %q, expected HTTP.sys / PID 4 / IIS guidance", got.Hint)
		}
		if got.Command != "netstat -ano | findstr :80" {
			t.Fatalf("Command = %q, want netstat -ano | findstr :80", got.Command)
		}
	})

	t.Run("port 443 suggests HTTP.sys", func(t *testing.T) {
		got := ClassifyWindowsErrno("tcp", "[::]:443", WinWSAEADDRINUSE, errors.New("in use"))
		if got == nil || got.Code != CodeWinPortInUseHTTPSys || got.Port != 443 {
			t.Fatalf("got = %+v, want CodeWinPortInUseHTTPSys on port 443", got)
		}
		if got.Command != "netstat -ano | findstr :443" {
			t.Fatalf("Command = %q, want netstat -ano | findstr :443", got.Command)
		}
	})

	t.Run("non-http port uses generic win_port_in_use", func(t *testing.T) {
		got := ClassifyWindowsErrno("tcp", "0.0.0.0:9443", WinWSAEADDRINUSE, errors.New("in use"))
		if got == nil || got.Code != CodeWinPortInUse || got.Port != 9443 {
			t.Fatalf("got = %+v, want CodeWinPortInUse on port 9443", got)
		}
		if got.Command != "netstat -ano | findstr :9443" {
			t.Fatalf("Command = %q, want netstat -ano | findstr :9443", got.Command)
		}
	})
}

func TestClassifyWindowsMessageFallback(t *testing.T) {
	t.Parallel()

	accesErr := errors.New("listen tcp 0.0.0.0:7000: bind: An attempt was made to access a socket in a way forbidden by its access permissions.")
	got := ClassifyWindowsMessage("tcp", "", accesErr)
	if got == nil || got.Code != CodeWinPortReservedOrDenied || got.Port != 7000 {
		t.Fatalf("ClassifyWindowsMessage(WSAEACCES) = %+v", got)
	}

	inUseErr := errors.New("listen tcp 0.0.0.0:443: bind: Only one usage of each socket address (protocol/network address/port) is normally permitted.")
	got = ClassifyWindowsMessage("tcp", "", inUseErr)
	if got == nil || got.Code != CodeWinPortInUseHTTPSys || got.Port != 443 {
		t.Fatalf("ClassifyWindowsMessage(WSAEADDRINUSE 443) = %+v", got)
	}

	if got := ClassifyWindowsMessage("tcp", "0.0.0.0:8080", errors.New("unrelated failure")); got != nil {
		t.Fatalf("expected nil for unrelated error, got %+v", got)
	}
}

func TestWrapListenErrorNilIdempotentAndUnclassified(t *testing.T) {
	t.Parallel()

	if err := WrapListenError("tcp", "0.0.0.0:80", nil); err != nil {
		t.Fatalf("WrapListenError(nil) = %v, want nil", err)
	}

	plain := errors.New("some unexpected error")
	if got := WrapListenError("tcp", "0.0.0.0:8080", plain); got != plain {
		t.Fatalf("unclassified error was modified: got %v, want %v", got, plain)
	}

	already := ClassifyWindowsErrno("tcp", "0.0.0.0:80", WinWSAEADDRINUSE, plain)
	wrappedAgain := WrapListenError("tcp", "0.0.0.0:80", fmt.Errorf("outer: %w", already))
	if !strings.HasPrefix(wrappedAgain.Error(), "outer: ") {
		t.Fatalf("already-classified error should not be double-wrapped: %v", wrappedAgain)
	}
}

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
