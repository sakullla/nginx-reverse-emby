package l4

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/observability"
)

func TestL4AccessLogsBytesUpstreamUDPHostAndProxyErrorOutcome(t *testing.T) {
	store, err := observability.NewAccessLogStore(observability.AccessLogConfig{
		Enabled:      true,
		RingCapacity: 64,
	})
	if err != nil {
		t.Fatalf("NewAccessLogStore: %v", err)
	}
	prev := observability.SetDefaultAccessLogStore(store)
	defer observability.SetDefaultAccessLogStore(prev)

	// 1. Start a TCP echo backend.
	tcpBackend, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen tcp backend: %v", err)
	}
	defer tcpBackend.Close()
	go func() {
		for {
			c, err := tcpBackend.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()
	tcpBackendAddr := tcpBackend.Addr().(*net.TCPAddr)

	// 2. Start a UDP echo backend.
	udpBackend, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("listen udp backend: %v", err)
	}
	defer udpBackend.Close()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, addr, err := udpBackend.ReadFromUDP(buf)
			if err != nil {
				return
			}
			_, _ = udpBackend.WriteToUDP(buf[:n], addr)
		}
	}()
	udpBackendAddr := udpBackend.LocalAddr().(*net.UDPAddr)

	tcpPort := reserveFreePort(t, "tcp")
	tcpSilentPort := reserveFreePort(t, "tcp")
	proxyPort := reserveFreePort(t, "tcp")
	udpPort := reserveFreePort(t, "udp")

	disabled := false
	srv, err := NewServer(context.Background(), []model.L4Rule{
		{
			ID: 401, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: tcpPort,
			Backends: []model.L4Backend{{Host: "127.0.0.1", Port: tcpBackendAddr.Port}}, Enabled: true,
		},
		{
			ID: 402, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: tcpSilentPort,
			Backends: []model.L4Backend{{Host: "127.0.0.1", Port: tcpBackendAddr.Port}}, AccessLogEnabled: &disabled, Enabled: true,
		},
		{
			ID: 403, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: proxyPort,
			ListenMode: "proxy", Enabled: true,
		},
		{
			ID: 404, Protocol: "udp", ListenHost: "127.0.0.1", ListenPort: udpPort,
			Backends: []model.L4Backend{{Host: "127.0.0.1", Port: udpBackendAddr.Port}}, Enabled: true,
		},
	}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	// Test TCP logged rule (401) -> bytes_in & bytes_out > 0.
	c1, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", tcpPort), time.Second)
	if err != nil {
		t.Fatalf("dial tcp 401: %v", err)
	}
	payload := []byte("hello-l4-tcp")
	_, _ = c1.Write(payload)
	_ = c1.(*net.TCPConn).CloseWrite()
	reply, _ := io.ReadAll(c1)
	_ = c1.Close()
	if string(reply) != string(payload) {
		t.Fatalf("unexpected tcp echo %q", string(reply))
	}

	// Test TCP silent rule (402) -> access log suppressed, metrics still recorded.
	c2, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", tcpSilentPort), time.Second)
	if err != nil {
		t.Fatalf("dial tcp 402: %v", err)
	}
	_, _ = c2.Write([]byte("silent"))
	_ = c2.(*net.TCPConn).CloseWrite()
	_, _ = io.ReadAll(c2)
	_ = c2.Close()

	// Test proxy entry rule (403) with malformed request -> outcome must be "error", not "ok".
	c3, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", proxyPort), time.Second)
	if err != nil {
		t.Fatalf("dial proxy 403: %v", err)
	}
	_, _ = c3.Write([]byte("NOT_A_VALID_PROXY_HEADER\r\n\r\n"))
	_ = c3.SetReadDeadline(time.Now().Add(time.Second))
	if _, readErr := io.ReadAll(c3); readErr != nil {
		var netErr net.Error
		if errors.As(readErr, &netErr) && netErr.Timeout() {
			t.Fatalf("timed out waiting for proxy rule 403 to reject connection: %v", readErr)
		}
	}
	_ = c3.Close()

	// Test UDP rule (404) -> listen host:port & bytes recorded when server closes session.
	uConn, err := net.DialUDP("udp", nil, &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: udpPort})
	if err != nil {
		t.Fatalf("dial udp 404: %v", err)
	}
	udpMsg := []byte("ping-udp")
	_, _ = uConn.Write(udpMsg)
	_ = uConn.SetReadDeadline(time.Now().Add(time.Second))
	udpBuf := make([]byte, 64)
	n, err := uConn.Read(udpBuf)
	_ = uConn.Close()
	if err != nil || string(udpBuf[:n]) != string(udpMsg) {
		t.Fatalf("unexpected udp echo n=%d err=%v", n, err)
	}

	// Close server so UDP session finishes and flushes its access log.
	srv.Close()

	res401 := store.Query(observability.AccessLogQuery{ServiceID: 401})
	if res401.Total == 0 {
		t.Fatalf("expected access log for rule 401")
	}
	if res401.Entries[0].BytesIn < int64(len(payload)) || res401.Entries[0].BytesOut < int64(len(payload)) {
		t.Fatalf("expected rule 401 bytes_in/bytes_out >= %d, got in=%d out=%d", len(payload), res401.Entries[0].BytesIn, res401.Entries[0].BytesOut)
	}

	res402 := store.Query(observability.AccessLogQuery{ServiceID: 402})
	if res402.Total != 0 {
		t.Fatalf("expected rule 402 access log suppressed when access_log_enabled=false, got %#v", res402)
	}

	res403 := store.Query(observability.AccessLogQuery{ServiceID: 403})
	if res403.Total == 0 {
		t.Fatalf("expected access log for rule 403")
	}
	if res403.Entries[0].Outcome != "error" {
		t.Fatalf("expected failed proxy entry rule 403 to have outcome=error, got %q (err=%q)", res403.Entries[0].Outcome, res403.Entries[0].Error)
	}

	res404 := store.Query(observability.AccessLogQuery{ServiceID: 404})
	if res404.Total == 0 {
		t.Fatalf("expected access log for udp rule 404")
	}
	wantHost := fmt.Sprintf("127.0.0.1:%d", udpPort)
	if res404.Entries[0].Host != wantHost {
		t.Fatalf("expected udp rule 404 host %q, got %q", wantHost, res404.Entries[0].Host)
	}
	if res404.Entries[0].BytesIn < int64(len(udpMsg)) || res404.Entries[0].BytesOut < int64(len(udpMsg)) {
		t.Fatalf("expected udp rule 404 bytes >= %d, got in=%d out=%d", len(udpMsg), res404.Entries[0].BytesIn, res404.Entries[0].BytesOut)
	}
}

func reserveFreePort(t *testing.T, network string) int {
	t.Helper()
	if network == "udp" {
		pc, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
		if err != nil {
			t.Fatalf("reserve udp port: %v", err)
		}
		port := pc.LocalAddr().(*net.UDPAddr).Port
		_ = pc.Close()
		return port
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve tcp port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}
