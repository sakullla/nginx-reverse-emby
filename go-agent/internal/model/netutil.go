package model

import (
	"net"
	"net/url"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultUDPSocketBufferBytes        = 4 << 20
	DefaultTCPKeepAlivePeriod          = 30 * time.Second
	DefaultWindowsTCPSocketBufferBytes = 1 << 20
	DefaultDarwinTCPSocketBufferBytes  = 512 << 10
)

type UDPBufferTuner interface {
	SetReadBuffer(bytes int) error
	SetWriteBuffer(bytes int) error
}

func TuneUDPBuffers(conn UDPBufferTuner) {
	if conn == nil || DefaultUDPSocketBufferBytes <= 0 {
		return
	}
	_ = conn.SetReadBuffer(DefaultUDPSocketBufferBytes)
	_ = conn.SetWriteBuffer(DefaultUDPSocketBufferBytes)
}

// DefaultTCPSocketBufferBytesForOS returns the recommended explicit TCP socket
// buffer size for the target operating system. Linux returns 0 so the kernel's
// dynamic TCP autotuning (tcp_rmem/tcp_wmem) remains active.
func DefaultTCPSocketBufferBytesForOS(goos string) int {
	switch goos {
	case "windows":
		return DefaultWindowsTCPSocketBufferBytes
	case "darwin":
		return DefaultDarwinTCPSocketBufferBytes
	default:
		return 0
	}
}

// TuneTCPConn applies consistent TCP_NODELAY, KeepAlive, and platform-appropriate
// socket buffer tuning to direct TCP connections.
func TuneTCPConn(conn net.Conn) {
	tuneTCPConnForOS(conn, runtime.GOOS)
}

func tuneTCPConnForOS(conn net.Conn, goos string) {
	if conn == nil {
		return
	}
	if noDelay, ok := conn.(interface{ SetNoDelay(bool) error }); ok {
		_ = noDelay.SetNoDelay(true)
	}
	if keepAlive, ok := conn.(interface{ SetKeepAlive(bool) error }); ok {
		_ = keepAlive.SetKeepAlive(true)
	}
	if keepAlivePeriod, ok := conn.(interface{ SetKeepAlivePeriod(time.Duration) error }); ok && DefaultTCPKeepAlivePeriod > 0 {
		_ = keepAlivePeriod.SetKeepAlivePeriod(DefaultTCPKeepAlivePeriod)
	}
	if bufBytes := DefaultTCPSocketBufferBytesForOS(goos); bufBytes > 0 {
		if tuner, ok := conn.(UDPBufferTuner); ok {
			_ = tuner.SetReadBuffer(bufBytes)
			_ = tuner.SetWriteBuffer(bufBytes)
		}
	}
}

func NormalizeHost(value string) string {
	host := strings.TrimSpace(value)
	if host == "" {
		return ""
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.ToLower(strings.Trim(host, "[]"))
}

func DefaultPort(scheme string) int {
	switch strings.ToLower(strings.TrimSpace(scheme)) {
	case "https":
		return 443
	default:
		return 80
	}
}

func DefaultPortString(scheme string) string {
	port := DefaultPort(scheme)
	if port <= 0 {
		return ""
	}
	return strconv.Itoa(port)
}

func URLAuthority(target *url.URL) string {
	if target == nil {
		return ""
	}
	host := NormalizeHost(target.Hostname())
	if host == "" {
		return ""
	}
	port := target.Port()
	if port == "" {
		port = DefaultPortString(target.Scheme)
	}
	if port == "" {
		return host
	}
	return net.JoinHostPort(host, port)
}

func PortWithDefault(target *url.URL) int {
	if target == nil {
		return 0
	}
	if target.Port() != "" {
		port, _ := strconv.Atoi(target.Port())
		return port
	}
	return DefaultPort(target.Scheme)
}

func AddressWithDefaultPort(target *url.URL) string {
	if target == nil {
		return ""
	}
	if target.Port() != "" {
		return target.Host
	}
	return net.JoinHostPort(target.Hostname(), strconv.Itoa(DefaultPort(target.Scheme)))
}

func ClientIP(remoteAddr string) string {
	if remoteAddr == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(remoteAddr); err == nil {
		return host
	}
	return remoteAddr
}

func RelayListenerDialEndpoint(listener RelayListener) (string, int) {
	host := strings.TrimSpace(listener.PublicHost)
	if host == "" {
		for _, bindHost := range listener.BindHosts {
			if trimmed := strings.TrimSpace(bindHost); trimmed != "" {
				host = trimmed
				break
			}
		}
	}
	if host == "" {
		host = strings.TrimSpace(listener.ListenHost)
	}

	port := listener.PublicPort
	if port <= 0 {
		port = listener.ListenPort
	}
	return host, port
}
