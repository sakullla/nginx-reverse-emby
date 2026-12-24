//go:build !integration

package control

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTaskStreamPluginCallBypassesBusyDiagnostics(t *testing.T) {
	if testing.Short() {
		t.Skip("HTTP/2 stream")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	started := make(chan struct{}, maxConcurrentTaskExecutions)
	release := make(chan struct{})
	observed := make(chan time.Duration, 1)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		decoder := json.NewDecoder(r.Body)
		var hello Message
		if decoder.Decode(&hello) != nil || hello.Type != "hello" {
			t.Error("missing hello")
			return
		}
		w.Header().Set("Content-Type", "application/x-ndjson")
		enc := json.NewEncoder(w)
		send := func(id, kind string, payload map[string]any) {
			if err := enc.Encode(Message{Type: "task", Task: &TaskMessage{TaskID: id, TaskType: kind, RawPayload: payload}}); err != nil {
				t.Error(err)
			}
			w.(http.Flusher).Flush()
		}
		for i := range maxConcurrentTaskExecutions {
			send(fmt.Sprint(i), "diagnose_http_rule", nil)
		}
		for range maxConcurrentTaskExecutions {
			select {
			case <-started:
			case <-ctx.Done():
				return
			}
		}
		before := time.Now()
		send("interactive", TaskTypePluginCall, map[string]any{"plugin_id": "example.plugin", "name": "engine.report"})
		for {
			var msg Message
			if decoder.Decode(&msg) != nil {
				return
			}
			if u := msg.Update; u != nil && u.TaskID == "interactive" && u.State == "completed" {
				observed <- time.Since(before)
				return
			}
		}
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	client := NewTaskClient(TaskClientConfig{
		MasterURL: server.URL, AgentID: "edge", HTTPClient: server.Client(),
		PluginCaller: &recordingPluginCaller{},
		Handler: TaskHandlerFunc(func(ctx context.Context, task TaskMessage) (map[string]any, error) {
			started <- struct{}{}
			select {
			case <-release:
			case <-ctx.Done():
			}
			return nil, nil
		}),
	})
	client.streamSupported.Store(true)
	done := make(chan error, 1)
	go func() { done <- client.runStreamSession(ctx, func(string) {}) }()
	select {
	case elapsed := <-observed:
		t.Logf("interactive round trip with four occupied workers: %v", elapsed)
	case <-ctx.Done():
		t.Error("plugin call blocked behind diagnostics")
	}
	cancel()
	close(release)
	<-done
}
