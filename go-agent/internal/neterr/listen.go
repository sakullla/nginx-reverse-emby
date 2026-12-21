package neterr

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
)

const (
	// CodeWinPortReservedOrDenied indicates Windows WSAEACCES (10013) while
	// binding a socket (e.g., Hyper-V/WinNAT excluded port range or missing
	// Administrator privileges).
	CodeWinPortReservedOrDenied = "win_port_reserved_or_denied"

	// CodeWinPortInUseHTTPSys indicates Windows WSAEADDRINUSE (10048) on
	// port 80 or 443, commonly held by HTTP.sys (System PID 4) or IIS.
	CodeWinPortInUseHTTPSys = "win_port_in_use_http_sys"

	// CodeWinPortInUse indicates Windows WSAEADDRINUSE (10048) on a port
	// already occupied by another process.
	CodeWinPortInUse = "win_port_in_use"

	// CodePortInUse indicates a non-Windows EADDRINUSE bind failure.
	CodePortInUse = "port_in_use"

	// CodePermissionDenied indicates a non-Windows EACCES bind failure.
	CodePermissionDenied = "permission_denied"
)

const (
	// WinWSAEACCES is the Winsock error code for permission denied / reserved port range.
	WinWSAEACCES uint32 = 10013
	// WinWSAEADDRINUSE is the Winsock error code for address already in use.
	WinWSAEADDRINUSE uint32 = 10048
)

// ListenError wraps a listener bind error with a stable classification code,
// actionable troubleshooting guidance, and a diagnostic command while
// preserving the original underlying error via Unwrap.
type ListenError struct {
	Code    string
	Network string
	Address string
	Port    int
	Hint    string
	Command string
	Err     error
}

func (e *ListenError) Error() string {
	if e == nil {
		return ""
	}
	netPart := strings.TrimSpace(e.Network)
	addrPart := strings.TrimSpace(e.Address)
	prefix := "listen"
	if netPart != "" {
		prefix += " " + netPart
	}
	if addrPart != "" {
		prefix += " " + addrPart
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s failed [%s]: %s", prefix, e.Code, e.Hint)
	if e.Command != "" {
		fmt.Fprintf(&b, " Inspect with: %s", e.Command)
	}
	if e.Err != nil {
		fmt.Fprintf(&b, " (cause: %v)", e.Err)
	}
	return b.String()
}

func (e *ListenError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// WrapListenError classifies err for the current platform and returns a
// *ListenError when a known port-conflict or permission failure is detected.
// Unclassified errors are returned unchanged, and already-wrapped *ListenError
// values are returned as-is.
func WrapListenError(network, address string, err error) error {
	if err == nil {
		return nil
	}
	var existing *ListenError
	if errors.As(err, &existing) {
		return err
	}
	if classified := ClassifyListenError(network, address, err); classified != nil {
		return classified
	}
	return err
}

// ClassifyListenError inspects err (including wrapped *ListenError values and
// OS-level syscall errors) and returns a structured *ListenError when known.
func ClassifyListenError(network, address string, err error) *ListenError {
	if err == nil {
		return nil
	}
	var existing *ListenError
	if errors.As(err, &existing) {
		return existing
	}
	return classifyPlatformListenError(network, address, err)
}

// ClassifyWindowsErrno classifies a Winsock error code (WSAEACCES=10013 or
// WSAEADDRINUSE=10048) into a structured *ListenError. This helper is
// platform-independent so unit tests and cross-platform diagnostics can verify
// Windows classification deterministically on any OS.
func ClassifyWindowsErrno(network, address string, winErrno uint32, cause error) *ListenError {
	port := extractPort(address)
	if port == 0 && cause != nil {
		port = extractPortFromMessage(cause.Error())
	}
	proto := excludedPortProtocol(network)

	switch winErrno {
	case WinWSAEACCES:
		cmd := fmt.Sprintf("netsh interface ipv4 show excludedportrange protocol=%s", proto)
		hint := "Windows blocked binding this port (WSAEACCES / 10013): the port may fall inside a Hyper-V/WinNAT excluded port range or require Administrator privileges. Choose another port or run as Administrator."
		if port == 80 || port == 443 {
			hint = fmt.Sprintf("Windows blocked binding port %d (WSAEACCES / 10013): port %d may require Administrator privileges or fall inside a Hyper-V/WinNAT excluded port range. Run as Administrator or choose another port.", port, port)
		}
		return &ListenError{
			Code:    CodeWinPortReservedOrDenied,
			Network: network,
			Address: address,
			Port:    port,
			Hint:    hint,
			Command: cmd,
			Err:     cause,
		}
	case WinWSAEADDRINUSE:
		if port == 80 || port == 443 {
			return &ListenError{
				Code:    CodeWinPortInUseHTTPSys,
				Network: network,
				Address: address,
				Port:    port,
				Hint:    fmt.Sprintf("Port %d is already in use on Windows (WSAEADDRINUSE / 10048), commonly occupied by HTTP.sys (System PID 4), IIS, or another web server. Stop the conflicting service or choose another port.", port),
				Command: fmt.Sprintf("netstat -ano | findstr :%d", port),
				Err:     cause,
			}
		}
		cmd := "netstat -ano"
		if port > 0 {
			cmd = fmt.Sprintf("netstat -ano | findstr :%d", port)
		}
		hint := "The port is already in use by another process on Windows (WSAEADDRINUSE / 10048). Check the owning PID or switch to a free port."
		if port > 0 {
			hint = fmt.Sprintf("Port %d is already in use by another process on Windows (WSAEADDRINUSE / 10048). Check the owning PID or switch to a free port.", port)
		}
		return &ListenError{
			Code:    CodeWinPortInUse,
			Network: network,
			Address: address,
			Port:    port,
			Hint:    hint,
			Command: cmd,
			Err:     cause,
		}
	default:
		return nil
	}
}

// ClassifyWindowsMessage classifies a Windows listen error based on its text
// representation when the underlying syscall.Errno is unavailable (for example,
// wrapped strings or localized/synthetic errors).
func ClassifyWindowsMessage(network, address string, cause error) *ListenError {
	if cause == nil {
		return nil
	}
	lower := strings.ToLower(cause.Error())
	switch {
	case strings.Contains(lower, "wsaeacces") ||
		strings.Contains(lower, "forbidden by its access permissions") ||
		strings.Contains(lower, "win_port_reserved_or_denied"):
		return ClassifyWindowsErrno(network, address, WinWSAEACCES, cause)
	case strings.Contains(lower, "wsaeaddrinuse") ||
		strings.Contains(lower, "only one usage of each socket address") ||
		strings.Contains(lower, "win_port_in_use"):
		return ClassifyWindowsErrno(network, address, WinWSAEADDRINUSE, cause)
	default:
		return nil
	}
}

func excludedPortProtocol(network string) string {
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(network)), "udp") {
		return "udp"
	}
	return "tcp"
}

func extractPort(address string) int {
	addr := strings.TrimSpace(address)
	if addr == "" {
		return 0
	}
	_, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return 0
	}
	return port
}

func extractPortFromMessage(msg string) int {
	for _, field := range strings.Fields(msg) {
		token := strings.TrimLeft(field, `("'`)
		token = strings.TrimRight(token, `):,;"'.`)
		if token == "" || !strings.Contains(token, ":") {
			continue
		}
		if port := extractPort(token); port > 0 {
			return port
		}
	}
	return 0
}
