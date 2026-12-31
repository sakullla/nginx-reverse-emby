package control

import (
	"bytes"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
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
