package control

import (
	"context"
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"
)

func TestIntegrationAgentControlTLSConfigIsolatedAcrossHTTP2Transports(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a loopback HTTP/2 TLS listener")
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 2 {
			http.Error(w, "HTTP/2 required", http.StatusBadRequest)
			return
		}
		if r.Method == http.MethodHead {
			w.Header().Set("Content-Type", "application/x-ndjson")
			return
		}
		_, _ = io.WriteString(w, "{}")
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()

	base := server.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	base.NextProtos = []string{"test-alpn"}
	syncClient := NewSyncClient(SyncClientConfig{MasterURL: server.URL, AgentTLS: base}, nil)
	defer syncClient.client.CloseIdleConnections()
	taskClient := NewTaskClient(TaskClientConfig{MasterURL: server.URL, AgentTLS: base})
	defer func() { taskClient.cfg.HTTPClient.CloseIdleConnections() }()
	probeClient := NewAgentControlClient(HTTPTransportConfig{}, base)
	defer probeClient.CloseIdleConnections()

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	start := make(chan struct{})
	done := make(chan error, 3)
	taskConfigs := []*tls.Config{taskClient.transport.TLSClientConfig}
	go func() {
		<-start
		for range 4 {
			syncClient.RefreshConnections()
			if _, err := syncClient.Sync(ctx, SyncRequest{}); err != nil {
				done <- fmt.Errorf("heartbeat: %w", err)
				return
			}
		}
		done <- nil
	}()
	go func() {
		<-start
		for i := range 4 {
			if i > 0 {
				taskClient.rotateTransport()
				taskConfigs = append(taskConfigs, taskClient.transport.TLSClientConfig)
			}
			if err := taskClient.probeStreamSession(ctx, "test-session"); err != nil {
				done <- fmt.Errorf("task stream probe: %w", err)
				return
			}
		}
		done <- nil
	}()
	go func() {
		<-start
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
		if err == nil {
			var response *http.Response
			response, err = probeClient.Do(req)
			if err == nil {
				_ = response.Body.Close()
				if response.StatusCode != http.StatusOK {
					err = fmt.Errorf("Agent control probe: %s", response.Status)
				}
			}
		}
		done <- err
	}()
	close(start)
	for range 3 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if !slices.Equal(base.NextProtos, []string{"test-alpn"}) {
		t.Errorf("transport initialization rewrote the shared TLS template to %v", base.NextProtos)
	}
	configs := append(taskConfigs, syncClient.transport.TLSClientConfig, probeClient.Transport.(*http.Transport).TLSClientConfig)
	seen := map[*tls.Config]bool{base: true}
	for _, config := range configs {
		if seen[config] {
			t.Error("independent transports share a TLS config")
		}
		seen[config] = true
	}
}
