package control

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/pkg/controltunnel"
)

func TestPanelDownloadRelayHeartbeatAndResume(t *testing.T) {
	if testing.Short() {
		t.Skip("uses local TLS and HTTP listeners")
	}
	var relayDials, heartbeats, artifactGets atomic.Int32
	panel := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Agent-Token") != "fixture" {
			t.Error("missing agent credential at panel")
		}
		switch r.URL.Path {
		case "/mount/api/agents/heartbeat":
			if heartbeats.Add(1) == 1 {
				_, _ = io.WriteString(w, `{"sync":{"has_update":false,"download_relay":{"id":9,"agent_id":"other","enabled":true}}}`)
			} else {
				_, _ = io.WriteString(w, `{"sync":{"has_update":false}}`)
			}
		case "/mount/api/agent-plugin-artifacts/plugin", "/mount/api/agent-dataset-artifacts/dataset":
			artifactGets.Add(1)
			if r.Header.Get("Range") != "bytes=2-" || r.URL.Query().Get("revision") != "7" {
				t.Error("download lost revision or resume offset")
			}
			w.Header().Set("Content-Range", "bytes 2-5/6")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = io.WriteString(w, "data")
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer panel.Close()
	packages := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Agent-Token") != "" {
			t.Error("credential leaked to public asset host")
		}
		_, _ = io.WriteString(w, "update")
	}))
	defer packages.Close()
	client := NewSyncClient(SyncClientConfig{
		AgentID: "edge", AgentToken: "fixture", MasterURL: panel.URL + "/mount/api", PublicMasterURL: packages.URL + "/mount",
		DownloadRelayDial: func(ctx context.Context, listener model.RelayListener, target string) (net.Conn, error) {
			if listener.ID != 9 || (target != panel.Listener.Addr().String() && target != packages.Listener.Addr().String()) {
				t.Errorf("unexpected route %d -> %s", listener.ID, target)
			}
			relayDials.Add(1)
			return new(net.Dialer).DialContext(ctx, "tcp", target)
		},
	}, panel.Client())
	defer client.RefreshDownloadConnections()
	updater := client.PackageHTTPClient()
	for round := range 2 {
		if _, err := client.Sync(t.Context(), SyncRequest{RevisionMode: true}); err != nil {
			t.Fatal(err)
		}
		for _, asset := range []string{"plugin-artifacts/plugin", "dataset-artifacts/dataset"} {
			var got bytes.Buffer
			endpoint := panel.URL + "/mount/api/agent-" + asset + "?revision=7"
			if err := client.downloadPluginArtifactRange(t.Context(), endpoint, &got, 2, 6, "application/octet-stream", time.Second*5); err != nil || got.String() != "data" {
				t.Fatalf("round %d %s: got %q, err=%v", round, asset, got.String(), err)
			}
		}
		resp, err := updater.Get(packages.URL + "/mount/panel-api/public/agent-assets/linux")
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || string(b) != "update" {
			t.Fatalf("package=%q err=%v", b, err)
		}
		if got := relayDials.Load(); got != 2 {
			t.Fatalf("round %d: %d relay dials, want one artifact and one package connection in first round only", round, got)
		}
	}
	if heartbeats.Load() != 2 || artifactGets.Load() != 4 {
		t.Fatalf("heartbeat=%d downloads=%d", heartbeats.Load(), artifactGets.Load())
	}
}

type downloadRoundTrip func(*http.Request) (*http.Response, error)

func (f downloadRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestPanelDownloadRelayBoundaries(t *testing.T) {
	const base = "https://panel.test/mount"
	const artifact = base + "/api/agent-plugin-artifacts/one"
	var direct, relayed int
	client := NewSyncClient(SyncClientConfig{AgentID: "edge", MasterURL: base}, nil)
	rt := panelDownloadTransport{client: client, direct: downloadRoundTrip(func(*http.Request) (*http.Response, error) {
		direct++
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})}
	route := &downloadRoute{artifacts: downloadRoundTrip(func(r *http.Request) (*http.Response, error) {
		relayed++
		if r.URL.RawQuery == "denied" {
			return &http.Response{StatusCode: http.StatusForbidden, Body: http.NoBody}, nil
		}
		return nil, errors.New("relay offline")
	})}
	client.download.Store(route)
	for _, endpoint := range []string{
		base + "/api/agents/heartbeat", base + "/api/agent-revisions/pull", base + "/api/agent-plugin-artifacts/../keys",
		"https://elsewhere.test/mount/api/agent-plugin-artifacts/one", "https://panel.test/mount-other/api/agent-plugin-artifacts/one",
	} {
		if _, err := rt.RoundTrip(httptest.NewRequest(http.MethodGet, endpoint, nil)); err != nil {
			t.Fatal(err)
		}
	}
	if relayed != 0 || direct != 5 {
		t.Fatalf("unrelated requests sent via relay: %d", relayed)
	}
	if resp, err := rt.RoundTrip(httptest.NewRequest(http.MethodGet, artifact+"?denied", nil)); err != nil || resp.StatusCode != http.StatusForbidden || direct != 5 {
		t.Fatal("authorization failure was retried")
	}
	for range 2 {
		if _, err := rt.RoundTrip(httptest.NewRequest(http.MethodGet, artifact, nil)); err != nil {
			t.Fatal(err)
		}
	}
	if relayed != 2 || direct != 7 {
		t.Fatalf("expected one transport failure and direct fallback during cooldown: relay=%d direct=%d", relayed, direct)
	}
	client.cfg.MasterURL = strings.Replace(base, "https:", "http:", 1)
	if rt.relayTransport(httptest.NewRequest(http.MethodGet, client.cfg.MasterURL+"/api/agent-plugin-artifacts/one", nil), route) != nil {
		t.Fatal("plaintext authenticated artifact routed through a third party")
	}
}

func TestPanelDownloadRelayKeepsAdoptedControlTunnel(t *testing.T) {
	if testing.Short() {
		t.Skip("uses loopback TLS and a real POST tunnel")
	}
	listener := controltunnel.NewListener()
	carrier := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodPost || req.URL.Path != "/api"+controltunnel.Path || req.Header.Get("X-Agent-Token") != "" {
			t.Error("artifact request escaped the inner TLS session")
		}
		listener.ServeHTTP(w, req)
	}))
	defer carrier.Close()
	defer listener.Close()
	// Use the httptest certificate for both sides of this isolated tunnel.
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	defer fixture.Close()
	inner := &http.Server{
		TLSConfig: &tls.Config{Certificates: fixture.TLS.Certificates, ClientAuth: tls.RequireAnyClientCert},
		Handler: http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if req.ProtoMajor != 1 || req.TLS.NegotiatedProtocol != "http/1.1" {
				t.Errorf("bulk request negotiated %q", req.TLS.NegotiatedProtocol)
			}
			if req.Header.Get("X-Agent-Token") != "fixture" || req.Host != innerAgentControlHost ||
				req.URL.Path != "/api/agent-plugin-artifacts/one" || len(req.TLS.PeerCertificates) == 0 {
				t.Error("inner request lost its authentication, origin or path")
			}
			_, _ = io.WriteString(w, "encrypted")
		}),
	}
	go func() { _ = inner.ServeTLS(listener, "", "") }()
	defer inner.Close()
	tunnel, err := NewAgentPOSTTunnel(carrier.URL, HTTPTransportConfig{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	transport := tunnel.Transport(carrier.URL, func() bool { return true }, nil, func() *tls.Config {
		cfg := fixture.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
		cfg.ServerName = "127.0.0.1"
		cfg.Certificates = fixture.TLS.Certificates
		return cfg
	})
	var sockets atomic.Int32
	client := NewSyncClient(SyncClientConfig{
		AgentID: "edge", AgentToken: "fixture", MasterURL: carrier.URL, AgentTransport: transport,
		DownloadRelayDial: func(ctx context.Context, _ model.RelayListener, address string) (net.Conn, error) {
			if address != carrier.Listener.Addr().String() {
				t.Errorf("wrong carrier destination %s", address)
			}
			sockets.Add(1)
			return new(net.Dialer).DialContext(ctx, "tcp", address)
		},
	}, nil)
	defer client.RefreshConnections()
	client.setDownloadRelay(&model.RelayListener{ID: 9, AgentID: "bridge", Enabled: true})
	var got bytes.Buffer
	err = client.downloadPluginArtifactRange(t.Context(), carrier.URL+"/api/agent-plugin-artifacts/one", &got, 0, 9, "application/octet-stream", 8*time.Second)
	if err != nil || got.String() != "encrypted" || sockets.Load() == 0 || client.download.Load().retryAt.Load() != 0 {
		t.Fatalf("tunneled download=%q relay sockets=%d err=%v", got.String(), sockets.Load(), err)
	}
	relayed := client.download.Load().artifacts.(*AgentControlTransport)
	if relayed.artifacts == nil || relayed.inner != nil {
		t.Fatal("plugin transfer did not use a separate pool")
	}
	client.RefreshDownloadConnections()
	if relayed.artifacts != nil {
		t.Fatal("stale plugin connections survived transport rotation")
	}
}

func TestPanelDownloadRelayPublicAssetBoundaries(t *testing.T) {
	const base = "http://panel.test/prefix"
	const asset = base + "/panel-api/public/agent-assets/nre-agent-linux-amd64"
	client := NewSyncClient(SyncClientConfig{AgentID: "edge", MasterURL: base, DownloadRelayDial: func(context.Context, model.RelayListener, string) (net.Conn, error) {
		return nil, errors.New("unexpected dial")
	}}, nil)
	listener := model.RelayListener{ID: 2, AgentID: "bridge", Enabled: true}
	client.setDownloadRelay(&listener)
	defer client.RefreshConnections()
	route := client.download.Load()
	rt := panelDownloadTransport{client: client, public: true}
	check := func(url, header string, want bool) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, url, nil)
		if header != "" {
			req.Header.Set(header, "fixture")
		}
		if got := rt.relayTransport(req, route) != nil; got != want {
			t.Fatalf("relay %s header=%s: got %v, want %v", url, header, got, want)
		}
	}
	check(asset, "", true)
	check(asset+"?token=fixture", "", false)
	check(asset, "Authorization", false)
	check(asset, "Cookie", false)
	check(asset, "X-Agent-Token", false)
	check(base+"/api/agents", "", false)
	check(strings.Replace(asset, "panel.test", "cdn.test", 1), "", false)
	check(strings.Replace(asset, "http:", "https:", 1), "", false)
	client.setDownloadRelay(&listener)
	if client.download.Load() != route {
		t.Error("identical heartbeat replaced the active download pool")
	}
	listener.PublicPort = 9443
	client.setDownloadRelay(&listener)
	if client.download.Load() == route {
		t.Error("listener changes did not retire the download pool")
	}
	listener.AgentID = "edge"
	client.setDownloadRelay(&listener)
	if client.download.Load() != nil {
		t.Error("self route was accepted")
	}
}

func TestPanelDownloadRelayRejectsPlaintextRedirect(t *testing.T) {
	if testing.Short() {
		t.Skip("uses a loopback HTTP server")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			t.Error("followed an untrusted redirect")
		}
		http.Redirect(w, r, "/redirect", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	client := NewSyncClient(SyncClientConfig{AgentID: "edge", MasterURL: server.URL, DownloadRelayDial: func(ctx context.Context, _ model.RelayListener, address string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "tcp", address)
	}}, nil)
	client.setDownloadRelay(&model.RelayListener{ID: 7, AgentID: "bridge", Enabled: true})
	defer client.RefreshConnections()
	resp, err := client.PackageHTTPClient().Get(server.URL + "/api/public/agent-assets/update")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusTemporaryRedirect || resp.Header.Get("Location") != "" {
		t.Fatalf("unexpected redirect response %s", resp.Status)
	}
}
