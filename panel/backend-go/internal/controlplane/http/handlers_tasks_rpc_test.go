//go:build !integration

package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
)

func TestPluginCallStreamCancelAndLateResponse(t *testing.T) {
	if testing.Short() {
		t.Skip("HTTP/2 task stream")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	tasks := service.NewTaskService(service.TaskServiceConfig{})
	defer tasks.Close()
	deps := Dependencies{AgentService: taskStreamAuthAgentService{}, TaskService: tasks}
	server := httptest.NewUnstartedServer(http.HandlerFunc(deps.handleAgentTaskStream))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()
	reader, writer := io.Pipe()
	defer writer.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL, reader)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Agent-Token", "fixture")
	go func() { _, _ = io.WriteString(writer, "{\"type\":\"hello\"}\n") }()
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	dec := json.NewDecoder(resp.Body)
	frame := func(want string) string {
		t.Helper()
		type envelope struct {
			ID string `json:"task_id"`
		}
		var msg struct {
			Type         string
			Task, Cancel envelope
		}
		if err := dec.Decode(&msg); err != nil || msg.Type != want {
			t.Fatalf("expected %s, got %v (%v)", want, msg, err)
		}
		if want == "cancel" {
			return msg.Cancel.ID
		}
		return msg.Task.ID
	}
	frame("ping")
	first, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { _, err := tasks.CallPlugin(first, "edge-a", nil); done <- err }()
	id := frame("task")
	stop()
	if got := frame("cancel"); got != id || id == "" {
		t.Fatalf("cancel id %q for %q", got, id)
	}
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error: %v", err)
	}
	const large = "9007199254740993"
	go func() {
		result, err := tasks.CallPlugin(ctx, "edge-a", nil)
		payload, _ := result["payload"].(json.RawMessage)
		if err == nil && string(payload) != large {
			err = errors.New("plugin response lost precision or matched the wrong call")
		}
		done <- err
	}()
	next := frame("task")
	for _, reply := range []struct{ id, value string }{{id, "0"}, {next, large}} {
		if _, err := fmt.Fprintf(writer, "{\"type\":\"update\",\"update\":{\"task_id\":%q,\"state\":\"completed\",\"result\":{\"payload\":%s}}}\n", reply.id, reply.value); err != nil {
			t.Fatal(err)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestStreamWaitingWriterHonorsCancellation(t *testing.T) {
	writer := &blockingDeadlineWriter{header: make(http.Header), writeStarted: make(chan struct{}), releaseWrite: make(chan struct{})}
	session := newNDJSONTaskSession(writer, writer, func() {}, nil)
	done := make(chan error, 1)
	go func() { done <- session.SendPingContext(t.Context(), time.Now()) }()
	<-writer.writeStarted
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	err := session.SendTaskContext(ctx, service.TaskEnvelope{ID: "abandoned"})
	close(writer.releaseWrite)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("blocked write: %v", err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
