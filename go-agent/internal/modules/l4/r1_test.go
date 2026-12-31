package l4

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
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
