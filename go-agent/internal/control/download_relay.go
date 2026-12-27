package control

import (
	"context"
	"log"
	"net"
	"net/http"
	"net/url"
	"path"
	"reflect"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

const DownloadRelayCapability = "panel_download_relay_v1"

type DownloadRelayDialer func(context.Context, model.RelayListener, string) (net.Conn, error)

// Keep bulk transfers in their own pools. Heartbeats and task streams must
// remain usable when a listener is down or the operator changes it.
type downloadRoute struct {
	listener  model.RelayListener
	artifacts http.RoundTripper
	packages  *http.Transport
	retryAt   atomic.Int64
}

func (r *downloadRoute) closeIdleConnections() {
	if r == nil {
		return
	}
	if r.packages != nil {
		r.packages.CloseIdleConnections()
	}
	switch t := r.artifacts.(type) {
	case *AgentControlTransport:
		t.RotateConnections()
	case *http.Transport:
		t.CloseIdleConnections()
	}
}

func (c *SyncClient) RefreshDownloadConnections() {
	c.download.Load().closeIdleConnections()
}

func (c *SyncClient) setDownloadRelay(listener *model.RelayListener) {
	if listener == nil || listener.ID <= 0 || !listener.Enabled || listener.AgentID == "" ||
		listener.AgentID == c.cfg.AgentID || c.cfg.DownloadRelayDial == nil {
		c.download.Swap(nil).closeIdleConnections()
		return
	}
	if current := c.download.Load(); current != nil && reflect.DeepEqual(current.listener, *listener) {
		return
	}
	route := &downloadRoute{listener: *listener}
	dial := func(ctx context.Context, _, address string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		return c.cfg.DownloadRelayDial(ctx, route.listener, address)
	}
	route.packages = newHTTPTransport(c.cfg.HTTPTransport, nil)
	route.packages.DialContext = dial
	switch transport := c.client.Transport.(type) {
	case *AgentControlTransport:
		// Preserve the adopted mTLS carrier. Only its outer socket goes via
		// the relay. The inner request, host binding and TLS policy are unchanged.
		tunnel := *transport.tunnel
		tunnel.outer = transport.tunnel.outer.Clone()
		tunnel.outer.DialContext = dial
		route.artifacts = &AgentControlTransport{
			config: transport.config, tunnel: &tunnel, requestBase: transport.requestBase,
			selected: transport.selected, directTLS: transport.directTLS, innerTLS: transport.innerTLS,
			directDial: dial,
		}
	case *http.Transport:
		t := transport.Clone()
		t.Proxy = nil
		t.DialContext = dial
		route.artifacts = t
	}
	c.download.Swap(route).closeIdleConnections()
}

// PackageHTTPClient preserves the updater's normal client behavior for
// external URLs and uses the public panel origin for bundled packages.
func (c *SyncClient) PackageHTTPClient() *http.Client {
	client := *http.DefaultClient
	client.Transport = panelDownloadTransport{client: c, direct: client.Transport, public: true}
	return &client
}

type panelDownloadTransport struct {
	client *SyncClient
	direct http.RoundTripper
	public bool
}

func (t panelDownloadTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	direct := t.direct
	if direct == nil {
		direct = http.DefaultTransport
	}
	route := t.client.download.Load()
	if route == nil || time.Now().UnixNano() < route.retryAt.Load() ||
		req.Method != http.MethodGet || (req.Body != nil && req.Body != http.NoBody) || req.Response != nil {
		return direct.RoundTrip(req)
	}
	via := t.relayTransport(req, route)
	if via == nil {
		return direct.RoundTrip(req)
	}
	resp, err := via.RoundTrip(req.Clone(req.Context()))
	// A relay can observe public HTTP responses. Do not let it redirect the
	// updater to another destination. The updater will reject the 3xx status.
	if t.public && req.URL.Scheme == "http" && resp != nil && resp.StatusCode/100 == 3 {
		resp.Header.Del("Location")
	}
	if err == nil || req.Context().Err() != nil || resp != nil {
		return resp, err
	}
	// Only retry a bodyless GET before receiving a response. HTTP status,
	// range validation, partial bodies and digest errors stay authoritative.
	route.retryAt.Store(time.Now().Add(30 * time.Second).UnixNano())
	log.Printf("[agent] download relay %d unavailable, retrying panel download directly", route.listener.ID)
	return direct.RoundTrip(req)
}

func (t panelDownloadTransport) relayTransport(req *http.Request, route *downloadRoute) http.RoundTripper {
	raw := t.client.cfg.MasterURL
	if t.public {
		raw = t.client.cfg.PublicMasterURL
	}
	base, err := url.Parse(raw)
	u := req.URL
	if err != nil || base.Hostname() == "" || base.Scheme != u.Scheme || !strings.EqualFold(base.Host, u.Host) ||
		u.User != nil || u.Opaque != "" || (req.Host != "" && !strings.EqualFold(req.Host, u.Host)) ||
		path.Clean(u.Path) != u.Path || strings.Contains(u.Path, "\\") {
		return nil
	}
	p, ok := strings.CutPrefix(u.Path, strings.TrimRight(base.Path, "/"))
	if !ok || !strings.HasPrefix(p, "/") {
		return nil
	}
	if t.public {
		if u.Scheme == "https" {
			return route.packages
		}
		// Plain HTTP may only carry the panel's public, digest-checked assets.
		if u.Scheme == "http" && u.RawQuery == "" && req.Header.Get("Authorization") == "" &&
			req.Header.Get("Cookie") == "" && req.Header.Get("X-Agent-Token") == "" &&
			(strings.HasPrefix(p, "/panel-api/public/agent-assets/") || strings.HasPrefix(p, "/api/public/agent-assets/")) {
			return route.packages
		}
		return nil
	}
	if !strings.HasPrefix(p, "/api/agent-plugin-artifacts/") && !strings.HasPrefix(p, "/api/agent-dataset-artifacts/") {
		return nil
	}
	if u.Scheme != "https" {
		tunnel, ok := route.artifacts.(*AgentControlTransport)
		if !ok || !tunnel.selected() {
			return nil
		}
	}
	return route.artifacts
}
