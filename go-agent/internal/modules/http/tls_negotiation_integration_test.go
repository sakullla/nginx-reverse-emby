//go:build integration

package http

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/quic-go/quic-go"
	"github.com/quic-go/quic-go/http3"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/pkicrypto"
)

func TestIntegrationPublicHTTPSAndHTTP3Negotiation(t *testing.T) {
	if testing.Short() {
		t.Skip("requires real TCP and QUIC listeners")
	}
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "proxied")
	}))
	defer backend.Close()
	const host = "public-tls.example.test"
	certificate := mustIssueProxyTLSCertificate(t, host)
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(leaf)
	port := pickFreeTCPUDPPort(t)
	address := fmt.Sprintf("127.0.0.1:%d", port)
	url := fmt.Sprintf("https://%s:%d/", host, port)
	provider := &testTLSProvider{certificates: map[string]tls.Certificate{host: certificate}}
	runtime, err := StartWithResources(context.Background(), []model.HTTPRule{{
		FrontendURL: url, Backends: []model.HTTPBackend{{URL: backend.URL}},
	}}, nil, Providers{TLS: provider}, nil, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()

	for _, useQUIC := range []bool{false, true} {
		t.Run(map[bool]string{false: "https", true: "http3"}[useQUIC], func(t *testing.T) {
			get := func(config *tls.Config) (*http.Response, error) {
				var transport http.RoundTripper
				if useQUIC {
					h3 := &http3.Transport{
						TLSClientConfig: config,
						Dial: func(ctx context.Context, _ string, tlsConfig *tls.Config, quicConfig *quic.Config) (*quic.Conn, error) {
							return quic.DialAddrEarly(ctx, address, tlsConfig, quicConfig)
						},
					}
					defer h3.Close()
					transport = h3
				} else {
					tcp := &http.Transport{
						TLSClientConfig: config,
						DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
							return (&net.Dialer{}).DialContext(ctx, network, address)
						},
						DisableKeepAlives: true,
					}
					defer tcp.CloseIdleConnections()
					transport = tcp
				}
				response, err := (&http.Client{Transport: transport, Timeout: 4 * time.Second}).Get(url)
				if err != nil {
					return nil, err
				}
				defer response.Body.Close()
				body, err := io.ReadAll(response.Body)
				if err != nil || response.StatusCode != http.StatusOK || string(body) != "proxied" {
					t.Fatalf("public proxy returned status=%d body=%q err=%v", response.StatusCode, body, err)
				}
				return response, nil
			}
			base := &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS13}
			for _, hybrid := range []bool{true, false} {
				config := base.Clone()
				if !hybrid {
					config.CurvePreferences = []tls.CurveID{tls.X25519}
				}
				response, err := get(config)
				if err != nil {
					t.Fatal(err)
				}
				wantProtocol := 1
				if useQUIC {
					wantProtocol = 3
				}
				if response.ProtoMajor != wantProtocol || response.TLS == nil || len(response.TLS.VerifiedChains) == 0 {
					t.Fatalf("public proxy protocol=%s verified TLS=%+v", response.Proto, response.TLS)
				}
				assertPublicTLSNegotiation(t, *response.TLS, hybrid, x509.ECDSAWithSHA256)
			}
			for _, config := range []*tls.Config{
				{RootCAs: roots, ServerName: "unbound.example.test", MinVersion: tls.VersionTLS13},
				{RootCAs: x509.NewCertPool(), MinVersion: tls.VersionTLS13},
			} {
				if _, err := get(config); err == nil {
					t.Fatalf("public endpoint accepted unbound SNI or an untrusted certificate: %+v", config)
				}
			}
		})
	}
}

func TestIntegrationHTTPSUpstreamNegotiation(t *testing.T) {
	if testing.Short() {
		t.Skip("requires real TCP and TLS listeners")
	}
	for _, hybrid := range []bool{true, false} {
		t.Run(fmt.Sprintf("hybrid=%t", hybrid), func(t *testing.T) {
			backend := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = io.WriteString(w, "authenticated upstream")
			}))
			backend.TLS = &tls.Config{MinVersion: tls.VersionTLS13}
			if !hybrid {
				backend.TLS.CurvePreferences = []tls.CurveID{tls.X25519}
			}
			backend.StartTLS()
			defer backend.Close()
			roots := x509.NewCertPool()
			roots.AddCert(backend.Certificate())
			for _, security := range []string{"valid", "wrong_name", "unknown_ca"} {
				t.Run(security, func(t *testing.T) {
					shared := NewSharedTransport()
					states := make(chan tls.ConnectionState, 1)
					shared.TLSClientConfig = &tls.Config{RootCAs: roots, VerifyConnection: func(state tls.ConnectionState) error {
						select {
						case states <- state:
						default:
						}
						return nil
					}}
					switch security {
					case "wrong_name":
						shared.TLSClientConfig.ServerName = "wrong-upstream.example.test"
					case "unknown_ca":
						shared.TLSClientConfig.RootCAs = x509.NewCertPool()
					}
					frontendURL := fmt.Sprintf("http://127.0.0.1:%d/", pickFreePort(t))
					runtime, err := StartWithResources(context.Background(), []model.HTTPRule{{
						FrontendURL: frontendURL, Backends: []model.HTTPBackend{{URL: backend.URL}},
					}}, nil, Providers{}, nil, shared, false)
					if err != nil {
						t.Fatal(err)
					}
					defer runtime.Close()
					response, err := (&http.Client{Timeout: 4 * time.Second}).Get(frontendURL)
					if err != nil {
						t.Fatal(err)
					}
					defer response.Body.Close()
					if security != "valid" {
						if response.StatusCode != http.StatusBadGateway {
							t.Fatalf("invalid HTTPS upstream returned %s", response.Status)
						}
						return
					}
					body, err := io.ReadAll(response.Body)
					if response.StatusCode != http.StatusOK || string(body) != "authenticated upstream" || err != nil {
						t.Fatalf("HTTPS upstream returned status=%d body=%q err=%v", response.StatusCode, body, err)
					}
					select {
					case state := <-states:
						assertPublicTLSNegotiation(t, state, hybrid, backend.Certificate().SignatureAlgorithm)
					default:
						t.Fatal("missing HTTPS upstream TLS state")
					}
				})
			}
		})
	}
}

func assertPublicTLSNegotiation(t *testing.T, state tls.ConnectionState, hybrid bool, signature x509.SignatureAlgorithm) {
	t.Helper()
	if state.Version != tls.VersionTLS13 || pkicrypto.IsHybridGroup(state.CurveID) != hybrid ||
		(!hybrid && state.CurveID != tls.X25519) || len(state.VerifiedChains) == 0 || len(state.PeerCertificates) == 0 || state.PeerCertificates[0].SignatureAlgorithm != signature {
		t.Fatalf("unexpected public TLS state: version=%x group=%v validated chains=%d peers=%d", state.Version, state.CurveID, len(state.VerifiedChains), len(state.PeerCertificates))
	}
	t.Logf("TLS version %x, group %s, certificate signature %s", state.Version, state.CurveID, signature)
}
