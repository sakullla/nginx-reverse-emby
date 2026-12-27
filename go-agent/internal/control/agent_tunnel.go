package control

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/controltunnel"
)

const (
	innerAgentControlHost        = "agent-control-tunnel.invalid"
	minTunnelTLSHandshakeTimeout = 20 * time.Second
)

type tunneledAgentRequest struct{}

// AgentPOSTTunnel keeps the panel address separate from the HTTP origin carried
// inside TLS. The outer transport only sees protocol frames.
type AgentPOSTTunnel struct {
	base            *url.URL
	configuredURL   string
	endpoint        string
	transportConfig HTTPTransportConfig
	outer           *http.Transport
}

func NewAgentPOSTTunnel(configuredURL string, cfg HTTPTransportConfig, outerTLS *tls.Config) (*AgentPOSTTunnel, error) {
	configuredURL = strings.TrimRight(strings.TrimSpace(configuredURL), "/")
	original, err := url.Parse(configuredURL)
	if err != nil || (original.Scheme != "http" && original.Scheme != "https") || original.Hostname() == "" ||
		original.User != nil || original.Opaque != "" || original.ForceQuery || original.RawQuery != "" || original.Fragment != "" {
		return nil, errors.New("Agent control tunnel requires an HTTP or HTTPS panel address")
	}
	base, err := url.Parse(normalizeMasterBaseURL(configuredURL))
	if err != nil {
		return nil, err
	}
	carrierURL := original
	if base.Path == original.Path {
		carrierURL, err = url.Parse(base.String() + "/api")
		if err != nil {
			return nil, err
		}
	}
	return &AgentPOSTTunnel{
		base: base, configuredURL: original.String(), endpoint: carrierURL.String() + controltunnel.Path,
		transportConfig: cfg, outer: newHTTPTransport(cfg, outerTLS),
	}, nil
}

func (t *AgentPOSTTunnel) BaseURL() string { return t.configuredURL }

func (t *AgentPOSTTunnel) RequestURL(path string) string { return t.base.String() + path }

func (t *AgentPOSTTunnel) CloseIdleConnections() { t.outer.CloseIdleConnections() }

func (t *AgentPOSTTunnel) Client(cfg func() *tls.Config) *http.Client {
	return &http.Client{
		Transport:     &AgentControlTransport{tunnel: t, requestBase: t.base, selected: func() bool { return true }, innerTLS: cfg},
		CheckRedirect: disallowControlRedirects,
	}
}

// AgentControlTransport keeps bulk transfers separate from control traffic. Switching or
// replacing a pool leaves in-flight responses on their original connection.
type AgentControlTransport struct {
	config      HTTPTransportConfig
	tunnel      *AgentPOSTTunnel
	requestBase *url.URL
	selected    func() bool
	directTLS   func() *tls.Config
	innerTLS    func() *tls.Config
	directDial  func(context.Context, string, string) (net.Conn, error)

	mu        sync.Mutex
	direct    *http.Transport
	inner     *http.Transport
	artifacts *http.Transport
}

func (t *AgentPOSTTunnel) Transport(requestBase string, selected func() bool, directTLS, innerTLS func() *tls.Config) *AgentControlTransport {
	base, _ := url.Parse(normalizeMasterBaseURL(requestBase))
	return &AgentControlTransport{
		config: t.transportConfig, tunnel: t, requestBase: base, selected: selected, directTLS: directTLS, innerTLS: innerTLS,
	}
}

func (t *AgentControlTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	useTunnel := t.selected()
	if useTunnel {
		var err error
		if req, err = innerAgentControlRequest(t.requestBase, req); err != nil {
			return nil, err
		}
	}
	t.mu.Lock()
	artifact := useTunnel && req.Method == http.MethodGet && strings.HasPrefix(req.URL.Path, "/api/agent-plugin-artifacts/")
	transport := t.poolLocked(useTunnel, artifact)
	t.mu.Unlock()
	return transport.RoundTrip(req)
}

func (t *AgentControlTransport) checkRedirect(request *http.Request, via []*http.Request) error {
	if t.directTLS != nil || t.selected() || tunneledAgentResponse(request.Response) {
		return http.ErrUseLastResponse
	}
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	return nil
}

func (t *AgentControlTransport) poolLocked(useTunnel, artifact bool) *http.Transport {
	if !useTunnel {
		if t.direct == nil {
			var tlsConfig *tls.Config
			if t.directTLS != nil {
				tlsConfig = t.directTLS()
			}
			t.direct = newHTTPTransport(t.config, tlsConfig)
			if t.directDial != nil {
				t.direct.DialContext = t.directDial
			}
		}
		return t.direct
	}
	pool := &t.inner
	if artifact {
		// Each inner HTTP/2 WINDOW_UPDATE must complete a carrier POST.
		// Stream bulk GETs on their own HTTP/1.1 connection so downloads
		// don't block heartbeats or wait for window updates over a relay.
		pool = &t.artifacts
	}
	if *pool == nil {
		tr := newHTTPTransport(t.tunnel.transportConfig, &tls.Config{})
		tr.DialTLSContext = t.tunnel.dialTLS(t.innerTLS, artifact)
		*pool = tr
	}
	return *pool
}

// RotateConnections retires all pools. This also makes a new TLS trust or
// policy generation effective for a long-lived HTTP/2 task stream.
func (t *AgentControlTransport) RotateConnections() {
	t.mu.Lock()
	direct, inner, artifacts := t.direct, t.inner, t.artifacts
	t.direct, t.inner, t.artifacts = nil, nil, nil
	t.mu.Unlock()
	if direct != nil {
		direct.CloseIdleConnections()
	}
	if inner != nil {
		inner.CloseIdleConnections()
	}
	if artifacts != nil {
		artifacts.CloseIdleConnections()
	}
	if t.tunnel != nil {
		t.tunnel.CloseIdleConnections()
	}
}

func (t *AgentControlTransport) CloseIdleConnections() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.direct != nil {
		t.direct.CloseIdleConnections()
	}
	if t.inner != nil {
		t.inner.CloseIdleConnections()
	}
	if t.artifacts != nil {
		t.artifacts.CloseIdleConnections()
	}
}

func innerAgentControlRequest(base *url.URL, req *http.Request) (*http.Request, error) {
	path, hasPrefix := strings.CutPrefix(req.URL.Path, base.Path)
	escapedPath, hasEscapedPrefix := strings.CutPrefix(req.URL.EscapedPath(), base.EscapedPath())
	if req.URL.Scheme != base.Scheme || req.URL.Host != base.Host || req.URL.User != nil || req.URL.Opaque != "" ||
		!hasPrefix || !hasEscapedPrefix || (!strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/panel-api/")) {
		if req.Body != nil {
			_ = req.Body.Close()
		}
		return nil, errors.New("Agent control request does not belong to the configured panel")
	}
	inner := req.Clone(context.WithValue(req.Context(), tunneledAgentRequest{}, true))
	inner.URL.Scheme, inner.URL.Host = "https", innerAgentControlHost
	inner.URL.Path, inner.URL.RawPath = path, escapedPath
	inner.Host = innerAgentControlHost
	return inner, nil
}

func tunneledAgentResponse(response *http.Response) bool {
	return response != nil && response.TLS != nil && response.TLS.HandshakeComplete && response.Request != nil &&
		response.Request.Context().Value(tunneledAgentRequest{}) == true
}

func (t *AgentPOSTTunnel) dialTLS(makeConfig func() *tls.Config, artifact bool) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, _, address string) (net.Conn, error) {
		if address != innerAgentControlHost+":443" {
			return nil, errors.New("invalid internal Agent control destination")
		}
		cfg := resolvedHTTPTransportConfig(t.transportConfig)
		handshakeTimeout := cfg.TLSHandshakeTimeout
		if handshakeTimeout < minTunnelTLSHandshakeTimeout {
			handshakeTimeout = minTunnelTLSHandshakeTimeout
		}
		ctx, cancel := context.WithTimeout(ctx, handshakeTimeout)
		defer cancel()
		carrier, err := controltunnel.DialContext(ctx, t.endpoint, t.outer)
		if err != nil {
			return nil, err
		}
		tlsConfig := makeConfig()
		tlsConfig.NextProtos = []string{"h2", "http/1.1"}
		if artifact {
			tlsConfig.NextProtos = []string{"http/1.1"}
		}
		getCertificate := tlsConfig.GetClientCertificate
		var sentCertificate bool
		if getCertificate != nil {
			tlsConfig.GetClientCertificate = func(request *tls.CertificateRequestInfo) (*tls.Certificate, error) {
				certificate, err := getCertificate(request)
				sentCertificate = err == nil && certificate != nil && len(certificate.Certificate) != 0
				return certificate, err
			}
		}
		conn := tls.Client(carrier, tlsConfig)
		if err := conn.HandshakeContext(ctx); err != nil {
			_ = carrier.Close()
			return nil, err
		}
		if getCertificate != nil && !sentCertificate {
			_ = carrier.Close()
			return nil, errors.New("inner Agent control TLS did not authenticate the client credential")
		}
		return conn, nil
	}
}
