//go:build !integration

package app

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/control"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/modules/relay"
)

type measuredDownload struct {
	net.Conn
	read *atomic.Int64
}

func (c measuredDownload) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.read.Add(int64(n))
	return n, err
}

func TestPanelDownloadRelayUsesRealMTLSListener(t *testing.T) {
	if testing.Short() {
		t.Skip("opens a real mTLS relay and panel listener")
	}
	fixture := newLifecycleRelayMTLSFixture(t)
	listener := fixture.listener(lifecyclePickFreeTCPPort(t))
	const asset = "/panel-api/public/agent-assets/nre-agent-linux-amd64"
	panel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/agents/heartbeat":
			_ = json.NewEncoder(w).Encode(map[string]any{"sync": map[string]any{
				"download_relay": listener, "version_package": asset, "has_update": false,
			}})
		case asset:
			if r.Header.Get("X-Agent-Token") != "" {
				t.Error("public package carried a control token")
			}
			_, _ = io.WriteString(w, "panel update")
		default:
			http.NotFound(w, r)
		}
	}))
	defer panel.Close()
	server, err := relay.Start(t.Context(), []model.RelayListener{listener}, fixture.provider)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	var relayedBytes atomic.Int64
	dial := downloadRelayDialer(fixture.provider)
	client := control.NewSyncClient(control.SyncClientConfig{
		AgentID: "edge", MasterURL: panel.URL, AgentToken: "fixture",
		DownloadRelayDial: func(ctx context.Context, route model.RelayListener, address string) (net.Conn, error) {
			if route.ID != listener.ID || address != panel.Listener.Addr().String() {
				t.Errorf("unexpected download route %d -> %s", route.ID, address)
			}
			conn, err := dial(ctx, route, address)
			if err != nil {
				t.Errorf("relay connection failed: %v", err)
				return nil, err
			}
			return measuredDownload{conn, &relayedBytes}, nil
		},
	}, nil)
	defer client.RefreshConnections()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	if _, err := client.Sync(ctx, control.SyncRequest{RevisionMode: true}); err != nil {
		t.Fatal(err)
	}
	if relayedBytes.Load() != 0 {
		t.Fatal("heartbeat used the download relay")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, panel.URL+asset, nil)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := client.PackageHTTPClient().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, err := io.ReadAll(resp.Body)
	if err != nil || string(got) != "panel update" || relayedBytes.Load() < int64(len(got)) {
		t.Fatalf("package = %q, relayed bytes = %d, err = %v", got, relayedBytes.Load(), err)
	}
}
