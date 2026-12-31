package http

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
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/quic-go/quic-go/http3"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/policy"
	"golang.org/x/crypto/bcrypt"
)

type staticTestTLSProvider struct {
	cert *tls.Certificate
}

func (p staticTestTLSProvider) ServerCertificateForHost(context.Context, string) (*tls.Certificate, error) {
	return p.cert, nil
}

func makeSelfSignedCertForTest(t *testing.T, hosts ...string) *tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "test.local"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	cert := &tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  key,
	}
	return cert
}

func boolPtrTest(v bool) *bool { return &v }

func pickFreeTCPUDPPort(t *testing.T) int {
	t.Helper()

	var lastErr error
	for attempt := 0; attempt < 100; attempt++ {
		if attempt%2 == 0 {
			ln, err := net.Listen("tcp", "0.0.0.0:0")
			if err != nil {
				lastErr = err
				continue
			}
			port := ln.Addr().(*net.TCPAddr).Port
			packet, err := net.ListenPacket("udp", fmt.Sprintf("0.0.0.0:%d", port))
			if err != nil {
				lastErr = err
				_ = ln.Close()
				continue
			}
			_ = ln.Close()
			_ = packet.Close()
			return port
		}

		packet, err := net.ListenPacket("udp", "0.0.0.0:0")
		if err != nil {
			lastErr = err
			continue
		}
		port := packet.LocalAddr().(*net.UDPAddr).Port
		ln, err := net.Listen("tcp", fmt.Sprintf("0.0.0.0:%d", port))
		if err != nil {
			lastErr = err
			_ = packet.Close()
			continue
		}
		_ = ln.Close()
		_ = packet.Close()
		return port
	}

	t.Fatalf("failed to pick free TCP/UDP port after 100 attempts: %v", lastErr)
	return 0
}

func TestPerRuleHTTP3QUICAndAltSvc(t *testing.T) {
	httpsPort := fmt.Sprint(pickFreeTCPUDPPort(t))
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("h3-ok"))
	}))
	defer backend.Close()

	cert := makeSelfSignedCertForTest(t, "127.0.0.1", "localhost")
	// Global http3Enabled is false, but per-rule HTTP3Enabled is true!
	rt, err := StartWithResourcesAndOptions(t.Context(), []model.HTTPRule{
		{
			ID:           20,
			Enabled:      true,
			FrontendURL:  fmt.Sprintf("https://127.0.0.1:%s/", httpsPort),
			Backends:     []model.HTTPBackend{{URL: backend.URL}},
			HTTP3Enabled: boolPtrTest(true),
		},
	}, nil, Providers{TLS: staticTestTLSProvider{cert: cert}}, nil, nil, false, StreamResilienceOptions{})
	if err != nil {
		t.Fatalf("StartWithResourcesAndOptions() error = %v", err)
	}
	defer rt.Close()

	// 1. Verify HTTPS TCP response carries Alt-Svc header.
	h2Client := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
		},
	}
	resp, err := h2Client.Get(fmt.Sprintf("https://127.0.0.1:%s/hello", httpsPort))
	if err != nil {
		t.Fatalf("HTTPS GET error = %v", err)
	}
	_, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	wantAltSvc := fmt.Sprintf(`h3=":%s"; ma=86400`, httpsPort)
	if got := resp.Header.Get("Alt-Svc"); got != wantAltSvc {
		t.Fatalf("Alt-Svc = %q, want %q", got, wantAltSvc)
	}

	// 2. Verify actual HTTP/3 QUIC request succeeds!
	h3Transport := &http3.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}
	defer h3Transport.Close()
	h3Client := &http.Client{Transport: h3Transport, Timeout: 5 * time.Second}
	h3Resp, err := h3Client.Get(fmt.Sprintf("https://127.0.0.1:%s/quic", httpsPort))
	if err != nil {
		t.Fatalf("HTTP/3 GET error = %v", err)
	}
	body, _ := io.ReadAll(h3Resp.Body)
	_ = h3Resp.Body.Close()
	if h3Resp.ProtoMajor != 3 || string(body) != "h3-ok" {
		t.Fatalf("HTTP/3 response proto=%s body=%q, want HTTP/3 h3-ok", h3Resp.Proto, string(body))
	}
}

type stubPolicyEvaluator struct {
	calls    atomic.Int32
	decision policy.Decision
}

func (s *stubPolicyEvaluator) Evaluate(_ context.Context, _ *model.PolicyRef, _ policy.Input) policy.Decision {
	s.calls.Add(1)
	return s.decision
}

func TestBasicAuthRunsAfterPolicyAndSkipsCORSPreflight(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte("s3cr3t"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt hash: %v", err)
	}
	upstreamHits := atomic.Int32{}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits.Add(1)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("protected-ok"))
	}))
	defer backend.Close()

	rule := model.HTTPRule{
		ID:          30,
		Enabled:     true,
		FrontendURL: "https://secure.example.com/",
		Backends:    []model.HTTPBackend{{URL: backend.URL}},
		PolicyRef:   &model.PolicyRef{ID: "official:waf:default"},
		BasicAuth: &model.HTTPBasicAuth{
			Enabled: true,
			Realm:   "Admin Area",
			Users: []model.HTTPBasicAuthUser{
				{Username: "alice", PasswordHash: string(hash)},
			},
		},
		CORS: &model.HTTPCORSConfig{
			Enabled:          true,
			AllowOrigins:     []string{"https://spa.example.com"},
			AllowMethods:     []string{"GET", "POST", "OPTIONS"},
			AllowHeaders:     []string{"Authorization", "Content-Type"},
			AllowCredentials: true,
			MaxAge:           600,
		},
	}

	// Case 1: Policy denies -> must return policy 403 BEFORE Basic Auth 401.
	denyEval := &stubPolicyEvaluator{decision: policy.Decision{Action: policy.ActionDeny, StatusCode: http.StatusForbidden}}
	srvDeny, err := newServer(model.HTTPListener{Rules: []model.HTTPRule{rule}}, nil, Providers{PolicyEvaluator: denyEval}, model.NewCache(model.BackendCacheConfig{}), NewSharedTransport())
	if err != nil {
		t.Fatalf("newServer() error = %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "https://secure.example.com/secret", nil)
	rec := httptest.NewRecorder()
	srvDeny.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("policy-denied status = %d, want 403 (policy must run before Basic Auth)", rec.Code)
	}
	if denyEval.calls.Load() != 1 {
		t.Fatalf("policy calls = %d, want 1", denyEval.calls.Load())
	}

	// Case 2: Policy allows -> Basic Auth enforces credentials, while CORS OPTIONS preflight skips Basic Auth.
	allowEval := &stubPolicyEvaluator{decision: policy.Decision{Action: policy.ActionAllow}}
	srvAllow, err := newServer(model.HTTPListener{Rules: []model.HTTPRule{rule}}, nil, Providers{PolicyEvaluator: allowEval}, model.NewCache(model.BackendCacheConfig{}), NewSharedTransport())
	if err != nil {
		t.Fatalf("newServer() error = %v", err)
	}

	// Unauthenticated GET -> 401 + WWW-Authenticate
	recNoAuth := httptest.NewRecorder()
	srvAllow.ServeHTTP(recNoAuth, httptest.NewRequest(http.MethodGet, "https://secure.example.com/secret", nil))
	if recNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("no-auth status = %d, want 401", recNoAuth.Code)
	}
	if got := recNoAuth.Header().Get("WWW-Authenticate"); !strings.Contains(got, `Basic realm="Admin Area"`) {
		t.Fatalf("WWW-Authenticate = %q", got)
	}

	// Wrong password -> 401
	reqWrong := httptest.NewRequest(http.MethodGet, "https://secure.example.com/secret", nil)
	reqWrong.SetBasicAuth("alice", "wrong")
	recWrong := httptest.NewRecorder()
	srvAllow.ServeHTTP(recWrong, reqWrong)
	if recWrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong-pass status = %d, want 401", recWrong.Code)
	}

	// CORS OPTIONS preflight (with Origin + Access-Control-Request-Method) without credentials -> 204
	reqPreflight := httptest.NewRequest(http.MethodOptions, "https://secure.example.com/secret", nil)
	reqPreflight.Header.Set("Origin", "https://spa.example.com")
	reqPreflight.Header.Set("Access-Control-Request-Method", "POST")
	recPreflight := httptest.NewRecorder()
	srvAllow.ServeHTTP(recPreflight, reqPreflight)
	if recPreflight.Code != http.StatusNoContent {
		t.Fatalf("preflight status = %d, want 204", recPreflight.Code)
	}
	if got := recPreflight.Header().Get("Access-Control-Allow-Origin"); got != "https://spa.example.com" {
		t.Fatalf("ACAO = %q, want https://spa.example.com", got)
	}
	if got := recPreflight.Header().Get("Access-Control-Allow-Credentials"); got != "true" {
		t.Fatalf("ACAC = %q, want true", got)
	}
	if got := recPreflight.Header().Get("Access-Control-Max-Age"); got != "600" {
		t.Fatalf("ACMA = %q, want 600", got)
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("upstream should not be called yet, hits=%d", upstreamHits.Load())
	}

	// Non-preflight OPTIONS request with Origin but WITHOUT Access-Control-Request-Method
	// must NOT bypass Basic Auth and must proxy to upstream once authenticated.
	reqNonPreflightUnauth := httptest.NewRequest(http.MethodOptions, "https://secure.example.com/secret", nil)
	reqNonPreflightUnauth.Header.Set("Origin", "https://spa.example.com")
	recNonPreflightUnauth := httptest.NewRecorder()
	srvAllow.ServeHTTP(recNonPreflightUnauth, reqNonPreflightUnauth)
	if recNonPreflightUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("non-preflight OPTIONS without auth status = %d, want 401", recNonPreflightUnauth.Code)
	}
	if upstreamHits.Load() != 0 {
		t.Fatalf("upstream must not be called for unauthenticated non-preflight OPTIONS, hits=%d", upstreamHits.Load())
	}

	reqNonPreflightAuth := httptest.NewRequest(http.MethodOptions, "https://secure.example.com/secret", nil)
	reqNonPreflightAuth.Header.Set("Origin", "https://spa.example.com")
	reqNonPreflightAuth.SetBasicAuth("alice", "s3cr3t")
	recNonPreflightAuth := httptest.NewRecorder()
	srvAllow.ServeHTTP(recNonPreflightAuth, reqNonPreflightAuth)
	if recNonPreflightAuth.Code != http.StatusOK || recNonPreflightAuth.Body.String() != "protected-ok" {
		t.Fatalf("authenticated non-preflight OPTIONS status=%d body=%q, want 200 protected-ok", recNonPreflightAuth.Code, recNonPreflightAuth.Body.String())
	}
	if upstreamHits.Load() != 1 {
		t.Fatalf("expected authenticated non-preflight OPTIONS to hit upstream once, hits=%d", upstreamHits.Load())
	}

	// Valid Basic Auth -> 200
	reqOK := httptest.NewRequest(http.MethodGet, "https://secure.example.com/secret", nil)
	reqOK.SetBasicAuth("alice", "s3cr3t")
	reqOK.Header.Set("Origin", "https://spa.example.com")
	recOK := httptest.NewRecorder()
	srvAllow.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK || recOK.Body.String() != "protected-ok" {
		t.Fatalf("valid auth status=%d body=%q", recOK.Code, recOK.Body.String())
	}
	if got := recOK.Header().Get("Access-Control-Allow-Origin"); got != "https://spa.example.com" {
		t.Fatalf("response ACAO = %q", got)
	}
}

func TestPerRuleUpstreamTLSSNITimeoutsAndTransportPooling(t *testing.T) {
	var seenSNI atomic.Value
	upstreamCert := makeSelfSignedCertForTest(t, "sni-override.internal")
	tlsBackend := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			time.Sleep(250 * time.Millisecond)
		}
		if r.TLS != nil {
			seenSNI.Store(r.TLS.ServerName)
		}
		_, _ = w.Write([]byte("tls-ok"))
	}))
	tlsBackend.TLS = &tls.Config{
		Certificates: []tls.Certificate{*upstreamCert},
	}
	tlsBackend.StartTLS()
	defer tlsBackend.Close()

	shared := NewSharedTransport()
	srv, err := newServer(model.HTTPListener{
		Rules: []model.HTTPRule{
			{
				ID:          50,
				Enabled:     true,
				FrontendURL: "http://default.example.com/",
				Backends:    []model.HTTPBackend{{URL: tlsBackend.URL}},
			},
			{
				ID:          51,
				Enabled:     true,
				FrontendURL: "http://custom-a.example.com/",
				Backends:    []model.HTTPBackend{{URL: tlsBackend.URL}},
				UpstreamTLS: &model.HTTPUpstreamTLS{
					InsecureSkipVerify: true,
					ServerName:         "sni-override.internal",
				},
				Timeouts: &model.HTTPTimeouts{
					ResponseHeaderMs: 80,
				},
			},
			{
				ID:          52,
				Enabled:     true,
				FrontendURL: "http://custom-b.example.com/",
				Backends:    []model.HTTPBackend{{URL: tlsBackend.URL}},
				UpstreamTLS: &model.HTTPUpstreamTLS{
					InsecureSkipVerify: true,
					ServerName:         "sni-override.internal",
				},
				Timeouts: &model.HTTPTimeouts{
					ResponseHeaderMs: 80,
				},
			},
		},
	}, nil, Providers{}, model.NewCache(model.BackendCacheConfig{}), shared)
	if err != nil {
		t.Fatalf("newServer() error = %v", err)
	}

	// Verify pooling: default rule reuses sharedTransport; custom-a and custom-b share one derived transport.
	eDefault := srv.routeFor("default.example.com", "/")
	eA := srv.routeFor("custom-a.example.com", "/")
	eB := srv.routeFor("custom-b.example.com", "/")
	if eDefault.transport != shared {
		t.Fatalf("expected default rule to reuse sharedTransport")
	}
	if eA.transport == shared {
		t.Fatalf("expected custom rule to derive a transport")
	}
	if eA.transport != eB.transport {
		t.Fatalf("expected identical custom rules to pool the same derived *http.Transport")
	}

	// Default rule fails against self-signed upstream (502).
	recFail := httptest.NewRecorder()
	srv.ServeHTTP(recFail, httptest.NewRequest(http.MethodGet, "http://default.example.com/fast", nil))
	if recFail.Code != http.StatusBadGateway {
		t.Fatalf("default rule against self-signed upstream status = %d, want 502", recFail.Code)
	}

	// Custom rule with InsecureSkipVerify + SNI override succeeds and sends overridden SNI.
	recOK := httptest.NewRecorder()
	srv.ServeHTTP(recOK, httptest.NewRequest(http.MethodGet, "http://custom-a.example.com/fast", nil))
	if recOK.Code != http.StatusOK || recOK.Body.String() != "tls-ok" {
		t.Fatalf("custom rule status=%d body=%q", recOK.Code, recOK.Body.String())
	}
	if got, _ := seenSNI.Load().(string); got != "sni-override.internal" {
		t.Fatalf("upstream SNI = %q, want sni-override.internal", got)
	}

	// Custom rule ResponseHeaderMs=80 times out on /slow (250ms).
	recSlow := httptest.NewRecorder()
	srv.ServeHTTP(recSlow, httptest.NewRequest(http.MethodGet, "http://custom-a.example.com/slow", nil))
	if recSlow.Code != http.StatusBadGateway {
		t.Fatalf("slow upstream status = %d, want 502 timeout", recSlow.Code)
	}
}
