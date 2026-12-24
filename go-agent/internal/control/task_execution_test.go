//go:build !integration

package control

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestPluginQueueBoundCancellationAndManagementCapacity(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	started := make(chan string, maxConcurrentPluginCalls+taskQueueDepth+2)
	failed := make(chan string, 1)
	group := newTaskExecutionGroup(ctx, cancel, func(ctx context.Context, msg TaskMessage, _ taskUpdateFunc) error {
		started <- msg.TaskID
		<-ctx.Done()
		return ctx.Err()
	}, func(_ context.Context, id string, payload map[string]any) error {
		if payload["state"] != "failed" {
			t.Errorf("unexpected overflow state %v", payload)
		}
		failed <- id
		return nil
	})
	defer func() {
		cancel()
		if err := group.Wait(); err != nil {
			t.Error(err)
		}
	}()
	submit := func(id, kind string) {
		t.Helper()
		if err := group.submit(TaskMessage{TaskID: id, TaskType: kind}); err != nil {
			t.Fatal(err)
		}
	}
	checkStarted := func(want string) {
		t.Helper()
		select {
		case id := <-started:
			if id != want {
				t.Fatalf("got %q, want %q", id, want)
			}
		case <-ctx.Done():
			t.Fatalf("blocked %s", want)
		}
	}
	for i := range maxConcurrentPluginCalls {
		id := fmt.Sprint(i)
		submit(id, TaskTypePluginCall)
		checkStarted(id)
	}
	for i := range taskQueueDepth {
		submit(fmt.Sprintf("queued-%d", i), TaskTypePluginCall)
	}
	submit("overflow", TaskTypePluginCall)
	select {
	case id := <-failed:
		if id != "overflow" {
			t.Fatalf("failed %s", id)
		}
	default:
		t.Fatal("full queue failed to apply backpressure")
	}
	submit("revoke", TaskTypePluginGenerationRevoke)
	checkStarted("revoke")
	group.cancelCall("queued-0")
	group.cancelCall("0")
	checkStarted("queued-1")
}

func TestExpiredPluginCallDoesNotReachExecution(t *testing.T) {
	caller := &recordingPluginCaller{}
	client := NewTaskClient(TaskClientConfig{PluginCaller: caller})
	state := ""
	err := client.handleTaskMessage(t.Context(), TaskMessage{TaskID: "old", TaskType: TaskTypePluginCall, Deadline: "2000-01-01T00:00:00Z", RawPayload: map[string]any{"plugin_id": "example.plugin", "name": "compose.apply"}}, func(_ context.Context, _ string, payload map[string]any) error {
		state, _ = payload["state"].(string)
		return nil
	})
	if err != nil || state != "failed" || caller.name != "" {
		t.Fatalf("expired call: %s, %s, %v", caller.name, state, err)
	}
}

func TestPluginCallPreservesOpaqueJSONNumbers(t *testing.T) {
	var msg Message
	const wire = `{"type":"task","task":{"task_id":"request","task_type":"plugin.call","payload":{"plugin_id":"example.plugin","name":"inspect","payload":{"n":9007199254740993}}}}`
	if err := json.Unmarshal([]byte(wire), &msg); err != nil {
		t.Fatal(err)
	}
	caller := &recordingPluginCaller{}
	_, err := HandlePluginCallTask(t.Context(), caller, *msg.Task)
	if err != nil || string(caller.payload) != `{"n":9007199254740993}` {
		t.Fatalf("plugin saw %s, %v", caller.payload, err)
	}
}

func TestTaskDisconnectCancelsOnlySynchronousCalls(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	started := make(chan struct{}, 2)
	callStopped := make(chan struct{})
	group := newTaskExecutionGroup(ctx, cancel, func(job context.Context, msg TaskMessage, _ taskUpdateFunc) error {
		started <- struct{}{}
		if msg.TaskType == TaskTypePluginCall {
			<-job.Done()
			close(callStopped)
		} else {
			<-callStopped
			if job.Err() != nil {
				t.Error("stream loss canceled an accepted background task")
			}
		}
		return nil
	}, nil)
	for _, kind := range []string{TaskTypePluginCall, TaskTypeDiagnoseHTTPRule} {
		if err := group.submit(TaskMessage{TaskID: kind, TaskType: kind}); err != nil {
			t.Fatal(err)
		}
		select {
		case <-started:
		case <-ctx.Done():
			t.Fatal("worker stalled")
		}
	}
	if err := group.Wait(); err != nil || ctx.Err() != nil {
		t.Fatalf("stream shutdown: %v, %v", err, ctx.Err())
	}
}
