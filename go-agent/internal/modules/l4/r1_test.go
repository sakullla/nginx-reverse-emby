package l4

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/generation"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/module"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
)

func pickFreeR1TCPPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen(tcp, 127.0.0.1:0): %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func generateTestTLSCert(t *testing.T, dnsNames ...string) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey() error = %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: dnsNames[0]},
		DNSNames:     dnsNames,
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("CreateCertificate() error = %v", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatalf("ParseCertificate() error = %v", err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  priv,
		Leaf:        cert,
	}, pool
}

func captureClientHelloBytes(t *testing.T, serverName string) []byte {
	t.Helper()
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()

	helloCh := make(chan []byte, 1)
	go func() {
		defer close(helloCh)
		var buf bytes.Buffer
		tmp := make([]byte, 4096)
		_ = c2.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _ := c2.Read(tmp)
		if n > 0 {
			buf.Write(tmp[:n])
		}
		helloCh <- buf.Bytes()
		_ = c2.Close()
	}()

	cfg := &tls.Config{
		InsecureSkipVerify: true,
		ServerName:         serverName,
	}
	tlsConn := tls.Client(c1, cfg)
	_ = tlsConn.SetDeadline(time.Now().Add(2 * time.Second))
	_ = tlsConn.Handshake()
	_ = tlsConn.Close()

	hello := <-helloCh
	if len(hello) < 5 {
		t.Fatalf("failed to capture ClientHello bytes (len=%d)", len(hello))
	}
	return hello
}

func fragmentTLSHandshakeRecord(raw []byte, chunkSize int) []byte {
	if len(raw) < 5 || raw[0] != 0x16 {
		return raw
	}
	verMajor, verMinor := raw[1], raw[2]
	recLen := int(binary.BigEndian.Uint16(raw[3:5]))
	payload := raw[5 : 5+recLen]
	var out bytes.Buffer
	for off := 0; off < len(payload); off += chunkSize {
		end := off + chunkSize
		if end > len(payload) {
			end = len(payload)
		}
		chunk := payload[off:end]
		out.WriteByte(0x16)
		out.WriteByte(verMajor)
		out.WriteByte(verMinor)
		var lenBuf [2]byte
		binary.BigEndian.PutUint16(lenBuf[:], uint16(len(chunk)))
		out.Write(lenBuf[:])
		out.Write(chunk)
	}
	return out.Bytes()
}

func TestPeekClientHelloSNI(t *testing.T) {
	// 1. Standard TLS ClientHello with SNI.
	raw := captureClientHelloBytes(t, "App.Example.COM")
	sni, peeked, isTLS, err := peekClientHelloSNI(bytes.NewReader(raw), maxTLSSNIPeekBytes)
	if err != nil || !isTLS || sni != "app.example.com" {
		t.Fatalf("peekClientHelloSNI() = (%q, isTLS=%v, err=%v), want (app.example.com, true, nil)", sni, isTLS, err)
	}
	if !bytes.Equal(peeked, raw) {
		t.Fatalf("peeked bytes len=%d did not match raw len=%d", len(peeked), len(raw))
	}

	// 2. Fragmented ClientHello across small TLS records.
	fragmented := fragmentTLSHandshakeRecord(raw, 17)
	sni, peeked, isTLS, err = peekClientHelloSNI(bytes.NewReader(fragmented), maxTLSSNIPeekBytes)
	if err != nil || !isTLS || sni != "app.example.com" {
		t.Fatalf("fragmented peekClientHelloSNI() = (%q, isTLS=%v, err=%v)", sni, isTLS, err)
	}
	if !bytes.Equal(peeked, fragmented) {
		t.Fatalf("fragmented peeked bytes mismatch")
	}

	// 3. ClientHello without SNI extension (e.g., IP ServerName omitted by crypto/tls).
	noSNIRaw := captureClientHelloBytes(t, "127.0.0.1")
	sni, peeked, isTLS, err = peekClientHelloSNI(bytes.NewReader(noSNIRaw), maxTLSSNIPeekBytes)
	if err != nil || !isTLS || sni != "" {
		t.Fatalf("no-SNI peekClientHelloSNI() = (%q, isTLS=%v, err=%v), want ('', true, nil)", sni, isTLS, err)
	}
	if !bytes.Equal(peeked, noSNIRaw) {
		t.Fatalf("no-SNI peeked bytes mismatch")
	}

	// 4. Plaintext non-TLS traffic.
	plain := []byte("GET / HTTP/1.1\r\nHost: example.com\r\n\r\n")
	sni, peeked, isTLS, err = peekClientHelloSNI(bytes.NewReader(plain), maxTLSSNIPeekBytes)
	if err != nil || isTLS || sni != "" || !bytes.Equal(peeked, []byte("G")) {
		t.Fatalf("non-TLS peekClientHelloSNI() = (%q, peeked=%q, isTLS=%v, err=%v)", sni, peeked, isTLS, err)
	}

	// 5. Oversized ClientHello rejected at limit.
	_, _, _, err = peekClientHelloSNI(bytes.NewReader(raw), 32)
	if !errors.Is(err, errTLSSNIPeekLimitExceeded) {
		t.Fatalf("expected errTLSSNIPeekLimitExceeded, got %v", err)
	}
}

func pickContiguousFreeTCPPorts(t *testing.T, count int, startAt ...int) int {
	t.Helper()
	baseStart := 28000
	if len(startAt) > 0 && startAt[0] > 0 {
		baseStart = startAt[0]
	}
	for base := baseStart; base < 60000; base += count + 7 {
		listeners := make([]net.Listener, 0, count)
		ok := true
		for i := 0; i < count; i++ {
			ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", base+i))
			if err != nil {
				ok = false
				break
			}
			listeners = append(listeners, ln)
		}
		for _, ln := range listeners {
			_ = ln.Close()
		}
		if ok {
			return base
		}
	}
	t.Fatalf("unable to find %d contiguous free TCP ports", count)
	return 0
}

func pickContiguousFreeUDPPorts(t *testing.T, count int, startAt ...int) int {
	t.Helper()
	baseStart := 32000
	if len(startAt) > 0 && startAt[0] > 0 {
		baseStart = startAt[0]
	}
	for base := baseStart; base < 60000; base += count + 7 {
		conns := make([]net.PacketConn, 0, count)
		ok := true
		for i := 0; i < count; i++ {
			pc, err := net.ListenPacket("udp", fmt.Sprintf("127.0.0.1:%d", base+i))
			if err != nil {
				ok = false
				break
			}
			conns = append(conns, pc)
		}
		for _, pc := range conns {
			_ = pc.Close()
		}
		if ok {
			return base
		}
	}
	t.Fatalf("unable to find %d contiguous free UDP ports", count)
	return 0
}

func startTCPEchoTagServer(t *testing.T, port int, tag string) {
	t.Helper()
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		t.Fatalf("listen backend tcp :%d: %v", port, err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				buf := make([]byte, 64)
				n, err := c.Read(buf)
				if err != nil {
					return
				}
				_, _ = c.Write([]byte(tag + ":" + string(buf[:n])))
			}(conn)
		}
	}()
}

func sendTCPRoundTrip(t *testing.T, port int, msg string) string {
	t.Helper()
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 2*time.Second)
	if err != nil {
		t.Fatalf("dial tcp :%d: %v", port, err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write([]byte(msg)); err != nil {
		t.Fatalf("write tcp :%d: %v", port, err)
	}
	reply := make([]byte, 128)
	n, err := conn.Read(reply)
	if err != nil {
		t.Fatalf("read tcp :%d: %v", port, err)
	}
	return string(reply[:n])
}

func TestIntegrationTCPPortRangeOffsetFixedAndRollback(t *testing.T) {
	ctx := context.Background()

	// Offset mapping: 3 contiguous listen ports -> 3 contiguous backend ports.
	listenBase := pickContiguousFreeTCPPorts(t, 3, 28100)
	backendBase := pickContiguousFreeTCPPorts(t, 3, listenBase+20)
	for i := 0; i < 3; i++ {
		startTCPEchoTagServer(t, backendBase+i, fmt.Sprintf("b%d", i))
	}

	// Fixed mapping: 2 contiguous listen ports -> 1 backend port.
	fixedListenBase := pickContiguousFreeTCPPorts(t, 2, backendBase+20)
	fixedBackendPort := pickFreeR1TCPPort(t)
	startTCPEchoTagServer(t, fixedBackendPort, "fixed")

	srv, err := NewServer(ctx, []model.L4Rule{
		{
			ID:              101,
			Protocol:        "tcp",
			ListenHost:      "127.0.0.1",
			ListenPort:      listenBase,
			ListenPortEnd:   listenBase + 2,
			BackendPortMode: "offset",
			ListenMode:      "tcp",
			Backends:        []model.L4Backend{{Host: "127.0.0.1", Port: backendBase}},
			Enabled:         true,
		},
		{
			ID:              102,
			Protocol:        "tcp",
			ListenHost:      "127.0.0.1",
			ListenPort:      fixedListenBase,
			ListenPortEnd:   fixedListenBase + 1,
			BackendPortMode: "fixed",
			ListenMode:      "tcp",
			Backends:        []model.L4Backend{{Host: "127.0.0.1", Port: fixedBackendPort}},
			Enabled:         true,
		},
	}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	defer srv.Close()

	for i := 0; i < 3; i++ {
		got := sendTCPRoundTrip(t, listenBase+i, "ping")
		want := fmt.Sprintf("b%d:ping", i)
		if got != want {
			t.Fatalf("offset port +%d got %q, want %q", i, got, want)
		}
	}
	for i := 0; i < 2; i++ {
		got := sendTCPRoundTrip(t, fixedListenBase+i, "hi")
		if got != "fixed:hi" {
			t.Fatalf("fixed port +%d got %q, want fixed:hi", i, got)
		}
	}

	// Rollback on partial bind failure: occupy middle port so start succeeds then middle fails.
	rollbackBase := pickContiguousFreeTCPPorts(t, 3, fixedListenBase+20)
	blocker, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", rollbackBase+1))
	if err != nil {
		t.Fatalf("blocker listen: %v", err)
	}
	defer blocker.Close()

	_, err = NewServer(ctx, []model.L4Rule{{
		ID:              103,
		Protocol:        "tcp",
		ListenHost:      "127.0.0.1",
		ListenPort:      rollbackBase,
		ListenPortEnd:   rollbackBase + 2,
		BackendPortMode: "fixed",
		ListenMode:      "tcp",
		Backends:        []model.L4Backend{{Host: "127.0.0.1", Port: fixedBackendPort}},
		Enabled:         true,
	}}, nil, nil)
	if err == nil {
		t.Fatalf("expected NewServer() to fail when middle range port is occupied")
	}
	// First port in failed range must have been rolled back and freed.
	probe, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", rollbackBase))
	if err != nil {
		t.Fatalf("expected rollbackBase port %d to be released after failed range bind: %v", rollbackBase, err)
	}
	_ = probe.Close()
}

func TestIntegrationUDPPortRangeOffset(t *testing.T) {
	ctx := context.Background()
	listenBase := pickContiguousFreeUDPPorts(t, 2, 32100)
	backendBase := pickContiguousFreeUDPPorts(t, 2, listenBase+20)

	for i := 0; i < 2; i++ {
		tag := fmt.Sprintf("udp-b%d", i)
		pc, err := net.ListenPacket("udp", fmt.Sprintf("127.0.0.1:%d", backendBase+i))
		if err != nil {
			t.Fatalf("listen backend udp :%d: %v", backendBase+i, err)
		}
		t.Cleanup(func() { _ = pc.Close() })
		go func(conn net.PacketConn, label string) {
			buf := make([]byte, 1024)
			for {
				n, addr, err := conn.ReadFrom(buf)
				if err != nil {
					return
				}
				_, _ = conn.WriteTo([]byte(label+":"+string(buf[:n])), addr)
			}
		}(pc, tag)
	}

	srv, err := NewServer(ctx, []model.L4Rule{{
		ID:              104,
		Protocol:        "udp",
		ListenHost:      "127.0.0.1",
		ListenPort:      listenBase,
		ListenPortEnd:   listenBase + 1,
		BackendPortMode: "offset",
		ListenMode:      "tcp",
		Backends:        []model.L4Backend{{Host: "127.0.0.1", Port: backendBase}},
		Enabled:         true,
	}}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer() UDP range error = %v", err)
	}
	defer srv.Close()

	for i := 0; i < 2; i++ {
		conn, err := net.Dial("udp", fmt.Sprintf("127.0.0.1:%d", listenBase+i))
		if err != nil {
			t.Fatalf("dial udp +%d: %v", i, err)
		}
		_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
		if _, err := conn.Write([]byte("hello")); err != nil {
			_ = conn.Close()
			t.Fatalf("write udp +%d: %v", i, err)
		}
		buf := make([]byte, 128)
		n, err := conn.Read(buf)
		_ = conn.Close()
		if err != nil {
			t.Fatalf("read udp +%d: %v", i, err)
		}
		want := fmt.Sprintf("udp-b%d:hello", i)
		if string(buf[:n]) != want {
			t.Fatalf("udp range +%d got %q, want %q", i, string(buf[:n]), want)
		}
	}
}

func startTLSBackendServer(t *testing.T, cert tls.Certificate, label string) int {
	t.Helper()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{cert},
	})
	if err != nil {
		t.Fatalf("tls.Listen() error = %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				tlsConn := c.(*tls.Conn)
				if err := tlsConn.Handshake(); err != nil {
					return
				}
				state := tlsConn.ConnectionState()
				_, _ = tlsConn.Write([]byte(label + ":" + state.ServerName))
			}(conn)
		}
	}()
	_, portStr, _ := net.SplitHostPort(ln.Addr().String())
	port, _ := strconv.Atoi(portStr)
	return port
}

func dialTLSPassthrough(t *testing.T, listenPort int, serverName string, rootPool *x509.CertPool) (string, error) {
	t.Helper()
	conn, err := tls.DialWithDialer(&net.Dialer{Timeout: 2 * time.Second}, "tcp", fmt.Sprintf("127.0.0.1:%d", listenPort), &tls.Config{
		ServerName: serverName,
		RootCAs:    rootPool,
	})
	if err != nil {
		return "", err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	data, err := io.ReadAll(conn)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func TestIntegrationTCPTLSSNIPassthroughRouting(t *testing.T) {
	ctx := context.Background()
	certAlpha, poolAlpha := generateTestTLSCert(t, "alpha.example.com")
	certWildcard, poolWildcard := generateTestTLSCert(t, "*.media.example.com")
	certDefault, poolDefault := generateTestTLSCert(t, "exact.media.example.com", "unknown.example.org")

	portAlpha := startTLSBackendServer(t, certAlpha, "alpha")
	portWildcard := startTLSBackendServer(t, certWildcard, "wildcard")
	portDefault := startTLSBackendServer(t, certDefault, "default")

	sharedPort := pickFreeR1TCPPort(t)
	srv, err := NewServer(ctx, []model.L4Rule{
		{
			ID:         201,
			Protocol:   "tcp",
			ListenHost: "127.0.0.1",
			ListenPort: sharedPort,
			ListenMode: "tls_sni",
			SNIHosts:   []string{"alpha.example.com"},
			Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: portAlpha}},
			Enabled:    true,
		},
		{
			ID:         202,
			Protocol:   "tcp",
			ListenHost: "127.0.0.1",
			ListenPort: sharedPort,
			ListenMode: "tls_sni",
			SNIHosts:   []string{"*.media.example.com"},
			Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: portWildcard}},
			Enabled:    true,
		},
		{
			ID:         203,
			Protocol:   "tcp",
			ListenHost: "127.0.0.1",
			ListenPort: sharedPort,
			ListenMode: "tls_sni",
			SNIHosts:   []string{"exact.media.example.com"},
			SNIDefault: true,
			Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: portDefault}},
			Enabled:    true,
		},
	}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer() tls_sni error = %v", err)
	}
	defer srv.Close()

	// Exact match -> alpha backend (TLS verified end-to-end against alpha cert!).
	got, err := dialTLSPassthrough(t, sharedPort, "alpha.example.com", poolAlpha)
	if err != nil || got != "alpha:alpha.example.com" {
		t.Fatalf("alpha SNI route = (%q, %v), want (alpha:alpha.example.com, nil)", got, err)
	}

	// Wildcard match -> wildcard backend.
	got, err = dialTLSPassthrough(t, sharedPort, "vod.media.example.com", poolWildcard)
	if err != nil || got != "wildcard:vod.media.example.com" {
		t.Fatalf("wildcard SNI route = (%q, %v), want (wildcard:vod.media.example.com, nil)", got, err)
	}

	// Exact match takes precedence over wildcard *.media.example.com!
	got, err = dialTLSPassthrough(t, sharedPort, "exact.media.example.com", poolDefault)
	if err != nil || got != "default:exact.media.example.com" {
		t.Fatalf("exact over wildcard SNI route = (%q, %v), want (default:exact.media.example.com, nil)", got, err)
	}

	// Unmatched SNI falls back to sni_default rule.
	got, err = dialTLSPassthrough(t, sharedPort, "unknown.example.org", poolDefault)
	if err != nil || got != "default:unknown.example.org" {
		t.Fatalf("default fallback SNI route = (%q, %v), want (default:unknown.example.org, nil)", got, err)
	}
}

func TestIntegrationTCPTLSSNIUnmatchedAndPeekTimeout(t *testing.T) {
	ctx := context.Background()
	certAlpha, _ := generateTestTLSCert(t, "alpha.example.com")
	portAlpha := startTLSBackendServer(t, certAlpha, "alpha")
	sharedPort := pickFreeR1TCPPort(t)

	srv, err := NewServer(ctx, []model.L4Rule{{
		ID:         204,
		Protocol:   "tcp",
		ListenHost: "127.0.0.1",
		ListenPort: sharedPort,
		ListenMode: "tls_sni",
		SNIHosts:   []string{"alpha.example.com"},
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: portAlpha}},
		Enabled:    true,
	}}, nil, nil)
	if err != nil {
		t.Fatalf("NewServer() error = %v", err)
	}
	defer srv.Close()
	srv.setSNIPeekTimeoutForTest(150 * time.Millisecond)

	// Unmatched SNI without default rule must fail handshake/close connection.
	if _, err := dialTLSPassthrough(t, sharedPort, "other.example.com", nil); err == nil {
		t.Fatalf("expected unmatched SNI without default rule to fail")
	}

	// Silent client must be disconnected once peek timeout expires.
	idleConn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", sharedPort), time.Second)
	if err != nil {
		t.Fatalf("dial idle conn: %v", err)
	}
	defer idleConn.Close()
	_ = idleConn.SetReadDeadline(time.Now().Add(time.Second))
	one := make([]byte, 1)
	if _, err := idleConn.Read(one); err == nil {
		t.Fatalf("expected silent connection to be closed after SNI peek timeout")
	}
}

type recordingSNIPolicyEvaluator struct {
	mu          sync.Mutex
	allow       bool
	lastSource  string
	lastBodyLen int
}

func (e *recordingSNIPolicyEvaluator) Evaluate(_ context.Context, _ *model.PolicyRef, input policy.Input) policy.Decision {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.lastSource = input.Metadata().Source().Addr().String()
	e.lastBodyLen = len(input.Body().Prefix())
	if e.allow {
		return policy.Decision{Action: policy.ActionAllow}
	}
	return policy.Decision{Action: policy.ActionDeny}
}

func TestIntegrationTCPTLSSNIProxyProtocolTrustedPeersAndPolicy(t *testing.T) {
	ctx := context.Background()
	certAlpha, poolAlpha := generateTestTLSCert(t, "secure.example.com")
	portAlpha := startTLSBackendServer(t, certAlpha, "secure")
	sharedPort := pickFreeR1TCPPort(t)

	eval := &recordingSNIPolicyEvaluator{allow: true}
	srv, err := newServerWithOptions(ctx, []model.L4Rule{{
		ID:         205,
		Protocol:   "tcp",
		ListenHost: "127.0.0.1",
		ListenPort: sharedPort,
		ListenMode: "tls_sni",
		SNIHosts:   []string{"secure.example.com"},
		Backends:   []model.L4Backend{{Host: "127.0.0.1", Port: portAlpha}},
		Tuning: model.L4Tuning{
			ProxyProtocol: model.L4ProxyProtocolTuning{
				Decode:       true,
				TrustedPeers: []string{"127.0.0.1/32"},
			},
		},
		PolicyRef: &model.PolicyRef{ID: "ip-policy"},
		Enabled:   true,
	}}, nil, nil, serverOptions{
		policyEvaluator: eval,
	})
	if err != nil {
		t.Fatalf("newServerWithOptions() error = %v", err)
	}
	defer srv.Close()

	// Send PROXY v1 header followed by real TLS handshake.
	rawConn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", sharedPort), 2*time.Second)
	if err != nil {
		t.Fatalf("dial raw tcp: %v", err)
	}
	defer rawConn.Close()
	if _, err := rawConn.Write([]byte("PROXY TCP4 203.0.113.42 127.0.0.1 54321 443\r\n")); err != nil {
		t.Fatalf("write proxy header: %v", err)
	}
	tlsConn := tls.Client(rawConn, &tls.Config{
		ServerName: "secure.example.com",
		RootCAs:    poolAlpha,
	})
	_ = tlsConn.SetDeadline(time.Now().Add(2 * time.Second))
	if err := tlsConn.Handshake(); err != nil {
		t.Fatalf("tls handshake over proxy protocol + SNI failed: %v", err)
	}
	data, err := io.ReadAll(tlsConn)
	if err != nil || string(data) != "secure:secure.example.com" {
		t.Fatalf("got (%q, %v), want (secure:secure.example.com, nil)", string(data), err)
	}

	eval.mu.Lock()
	gotSource, gotBodyLen := eval.lastSource, eval.lastBodyLen
	eval.mu.Unlock()
	if gotSource != "203.0.113.42" || gotBodyLen == 0 {
		t.Fatalf("policy evaluator saw source=%q bodyLen=%d, want 203.0.113.42 and >0", gotSource, gotBodyLen)
	}

	// Now deny via policy and verify TLS handshake fails.
	eval.mu.Lock()
	eval.allow = false
	eval.mu.Unlock()
	if _, err := dialTLSPassthrough(t, sharedPort, "secure.example.com", poolAlpha); err == nil {
		t.Fatalf("expected denied policy to reject tls_sni connection")
	}
}

type r1NoopSessionRegistrar struct{}

func (r1NoopSessionRegistrar) RegisterSession(string, generation.EntityKey, string, generation.Session) (*generation.SessionHandle, error) {
	return nil, nil
}

func prepareR1GenerationCandidate(t *testing.T, registry *module.Registry, previous, next model.Snapshot) module.PreparedGeneration {
	t.Helper()
	genCtx, err := module.NewGenerationContext(previous, next)
	if err != nil {
		t.Fatalf("NewGenerationContext() error = %v", err)
	}
	candidate, err := registry.PrepareGeneration(context.Background(), genCtx)
	if err != nil {
		t.Fatalf("PrepareGeneration() error = %v", err)
	}
	if err := candidate.Ready(context.Background()); err != nil {
		t.Fatalf("Ready() error = %v", err)
	}
	return candidate
}

func TestIntegrationGenerationReloadSNIAndPortRange(t *testing.T) {
	ctx := context.Background()
	certA, poolA := generateTestTLSCert(t, "a.gen.example.com")
	certB, poolB := generateTestTLSCert(t, "b.gen.example.com")
	portA := startTLSBackendServer(t, certA, "gen-a")
	portB := startTLSBackendServer(t, certB, "gen-b")
	sharedPort := pickFreeR1TCPPort(t)

	rangeBase := pickContiguousFreeTCPPorts(t, 2, 29100)
	rangeBackend := pickFreeR1TCPPort(t)
	startTCPEchoTagServer(t, rangeBackend, "gen-range")

	registry := module.NewRegistry()
	mod := NewModule(Config{
		AgentID:                "local",
		GenerationSelector:     registry,
		SessionRegistrar:       r1NoopSessionRegistrar{},
		ExternalDrainLifecycle: true,
	})
	if err := registry.Register(mod); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	defer mod.Close()

	snapV1 := model.Snapshot{
		Revision: 1,
		L4Rules: []model.L4Rule{
			{
				ID: 301, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: sharedPort, ListenMode: "tls_sni",
				SNIHosts: []string{"a.gen.example.com"}, Backends: []model.L4Backend{{Host: "127.0.0.1", Port: portA}}, Enabled: true,
			},
			{
				ID: 302, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: rangeBase, ListenPortEnd: rangeBase + 1,
				BackendPortMode: "fixed", ListenMode: "tcp", Backends: []model.L4Backend{{Host: "127.0.0.1", Port: rangeBackend}}, Enabled: true,
			},
		},
	}
	candV1 := prepareR1GenerationCandidate(t, registry, model.Snapshot{}, snapV1)
	viewV1, _ := candV1.Publish()
	defer viewV1.Destroy(ctx)

	got, err := dialTLSPassthrough(t, sharedPort, "a.gen.example.com", poolA)
	if err != nil || got != "gen-a:a.gen.example.com" {
		t.Fatalf("gen1 sni a = (%q, %v)", got, err)
	}
	if got := sendTCPRoundTrip(t, rangeBase+1, "ok"); !strings.HasPrefix(got, "gen-range:") {
		t.Fatalf("gen1 range port+1 got %q", got)
	}

	// Reload generation 2: add b.gen.example.com on same shared SNI port, shrink range to single port.
	snapV2 := model.Snapshot{
		Revision: 2,
		L4Rules: []model.L4Rule{
			snapV1.L4Rules[0],
			{
				ID: 303, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: sharedPort, ListenMode: "tls_sni",
				SNIHosts: []string{"b.gen.example.com"}, Backends: []model.L4Backend{{Host: "127.0.0.1", Port: portB}}, Enabled: true,
			},
			{
				ID: 302, Protocol: "tcp", ListenHost: "127.0.0.1", ListenPort: rangeBase, ListenPortEnd: 0,
				ListenMode: "tcp", Backends: []model.L4Backend{{Host: "127.0.0.1", Port: rangeBackend}}, Enabled: true,
			},
		},
	}
	candV2 := prepareR1GenerationCandidate(t, registry, snapV1, snapV2)
	viewV2, _ := candV2.Publish()
	defer viewV2.Destroy(ctx)

	got, err = dialTLSPassthrough(t, sharedPort, "b.gen.example.com", poolB)
	if err != nil || got != "gen-b:b.gen.example.com" {
		t.Fatalf("gen2 sni b = (%q, %v)", got, err)
	}
	// Retired port rangeBase+1 must no longer be bound.
	probe, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", rangeBase+1))
	if err != nil {
		t.Fatalf("expected retired port %d to be released after generation reload: %v", rangeBase+1, err)
	}
	_ = probe.Close()
}
