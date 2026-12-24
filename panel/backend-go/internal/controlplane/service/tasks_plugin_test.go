//go:build !integration

package service

import (
	"context"
	"errors"
	"testing"
	"time"
)

type pluginStreamProbe struct {
	sent     chan TaskEnvelope
	canceled chan string
	sendErr  error
}

func (s *pluginStreamProbe) SendTask(task TaskEnvelope) error { s.sent <- task; return s.sendErr }
func (s *pluginStreamProbe) CancelPluginCall(id string)       { s.canceled <- id }
func (s *pluginStreamProbe) Close() error                     { return nil }

func registerPluginProbe(t *testing.T, tasks *TaskService) *pluginStreamProbe {
	t.Helper()
	probe := &pluginStreamProbe{sent: make(chan TaskEnvelope, maxSessionPluginCalls+1), canceled: make(chan string, 1)}
	if err := tasks.RegisterSession(TaskSessionRegistration{AgentID: "edge", Session: probe}); err != nil {
		t.Fatal(err)
	}
	return probe
}

func (s *pluginStreamProbe) request(t *testing.T) TaskEnvelope {
	t.Helper()
	select {
	case msg := <-s.sent:
		return msg
	case <-time.After(2 * time.Second):
		t.Fatal("missing RPC")
		return TaskEnvelope{}
	}
}

func TestPluginCallsRouteRepliesWithoutRetainingHistory(t *testing.T) {
	tasks := NewTaskService(TaskServiceConfig{TaskTTL: 3 * time.Second})
	defer tasks.Close()
	stream := registerPluginProbe(t, tasks)
	results := make(chan string, 2)
	var calls []TaskEnvelope
	for _, name := range []string{"one", "two"} {
		go func() {
			result, err := tasks.CallPlugin(t.Context(), "edge", map[string]any{"name": name})
			if err != nil || result["payload"] != name {
				t.Errorf("reply for %s = %v, %v", name, result, err)
			}
			results <- name
		}()
		calls = append(calls, stream.request(t))
	}
	for i := len(calls) - 1; i >= 0; i-- {
		msg := calls[i]
		update := TaskUpdateInput{AgentID: "other", TaskID: msg.ID, State: "completed", Result: map[string]any{"payload": "foreign"}}
		if err := tasks.ApplyUpdate(t.Context(), update); err != nil {
			t.Fatal(err)
		}
		update.AgentID = "edge"
		update.Session = &pluginStreamProbe{}
		if err := tasks.ApplyUpdate(t.Context(), update); err != nil {
			t.Fatal(err)
		}
		update.Session = stream
		update.Result = map[string]any{"payload": msg.Payload["name"]}
		for range 2 {
			if err := tasks.ApplyUpdate(t.Context(), update); err != nil {
				t.Fatal(err)
			}
		}
		if got := <-results; got != msg.Payload["name"] {
			t.Fatalf("misrouted %s", got)
		}
	}
	tasks.mu.Lock()
	defer tasks.mu.Unlock()
	if len(tasks.sessions["edge"].calls)+len(tasks.tasks)+len(tasks.taskWaiters) != 0 {
		t.Fatal("retained synchronous call")
	}
}

func TestPluginCallCancellationAndSessionLoss(t *testing.T) {
	tasks := NewTaskService(TaskServiceConfig{})
	defer tasks.Close()
	stream := registerPluginProbe(t, tasks)
	done := make(chan error, 1)
	start := func(ctx context.Context) TaskEnvelope {
		go func() { _, err := tasks.CallPlugin(ctx, "edge", nil); done <- err }()
		return stream.request(t)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	msg := start(ctx)
	if deadline, _ := ctx.Deadline(); !deadline.Equal(msg.Deadline) {
		t.Fatal("caller deadline dropped")
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) || !tasks.HasSession("edge") {
		t.Fatalf("cancellation = %v", err)
	}
	select {
	case id := <-stream.canceled:
		if id != msg.ID {
			t.Fatal("wrong cancellation")
		}
	default:
		t.Fatal("missing cancellation")
	}
	if err := tasks.ApplyUpdate(t.Context(), TaskUpdateInput{AgentID: "edge", TaskID: msg.ID, State: "completed"}); err != nil {
		t.Fatal(err)
	}
	start(t.Context())
	replacement := registerPluginProbe(t, tasks)
	select {
	case err := <-done:
		if !errors.Is(err, errPluginCallInterrupted) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("waited for deadline after disconnect")
	}
	if len(replacement.sent) != 0 {
		t.Fatal("call replayed on replacement")
	}
	replacement.sendErr = errors.New("ambiguous flush failure")
	_, err := tasks.CallPlugin(t.Context(), "edge", nil)
	if !errors.Is(err, errPluginCallInterrupted) || len(replacement.sent) != 1 {
		t.Fatal("ambiguous delivery was retried or marked safe")
	}
}

func TestPluginCallAdmissionBoundAndRevocation(t *testing.T) {
	tasks := NewTaskService(TaskServiceConfig{})
	defer tasks.Close()
	stream := registerPluginProbe(t, tasks)
	done := make(chan error, maxSessionPluginCalls)
	for range maxSessionPluginCalls {
		go func() { _, err := tasks.CallPlugin(t.Context(), "edge", nil); done <- err }()
		stream.request(t)
	}
	if _, err := tasks.CallPlugin(t.Context(), "edge", nil); !errors.Is(err, errPluginCallBusy) {
		t.Fatalf("overflow: %v", err)
	}
	if err := tasks.CloseAgentSessions("edge"); err != nil {
		t.Fatal(err)
	}
	for range maxSessionPluginCalls {
		if err := <-done; !errors.Is(err, errPluginCallInterrupted) {
			t.Fatalf("revoke: %v", err)
		}
	}
	if _, err := tasks.CallPlugin(t.Context(), "edge", nil); !errors.Is(err, errPluginHostAgentOffline) {
		t.Fatalf("revoked agent: %v", err)
	}
}
