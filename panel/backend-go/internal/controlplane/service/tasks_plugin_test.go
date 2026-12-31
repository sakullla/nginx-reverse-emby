//go:build !integration

package service

import (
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

func (s *pluginStreamProbe) CancelPluginCall(id string) { s.canceled <- id }

func (s *pluginStreamProbe) Close() error { return nil }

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
