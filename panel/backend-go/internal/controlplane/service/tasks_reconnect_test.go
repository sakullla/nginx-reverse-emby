package service

import (
	"context"
	"testing"
	"time"
)

func TestTaskServiceWaitForSessionRecoversAcrossReconnectBlip(t *testing.T) {
	svc := NewTaskService(TaskServiceConfig{})
	defer func() { _ = svc.Close() }()

	// Never-connected agent returns false immediately without blocking.
	start := time.Now()
	if svc.WaitForSession(context.Background(), "never-seen", 2*time.Second) {
		t.Fatal("expected never-seen agent to return false")
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatalf("never-seen agent stalled for %s", time.Since(start))
	}

	// Simulate an online agent whose task stream momentarily drops and reconnects.
	firstSession := &stubTaskSession{}
	if err := svc.RegisterSession(TaskSessionRegistration{AgentID: "edge-lossy", SessionID: "s1", Session: firstSession}); err != nil {
		t.Fatalf("RegisterSession s1: %v", err)
	}
	svc.UnregisterSession("edge-lossy", firstSession)

	reconnected := make(chan bool, 1)
	go func() {
		reconnected <- svc.WaitForSession(context.Background(), "edge-lossy", 2*time.Second)
	}()

	time.Sleep(30 * time.Millisecond)
	secondSession := &stubTaskSession{}
	if err := svc.RegisterSession(TaskSessionRegistration{AgentID: "edge-lossy", SessionID: "s2", Session: secondSession}); err != nil {
		t.Fatalf("RegisterSession s2: %v", err)
	}

	select {
	case ok := <-reconnected:
		if !ok {
			t.Fatal("expected WaitForSession to succeed after reconnect")
		}
	case <-time.After(time.Second):
		t.Fatal("WaitForSession did not wake on session registration")
	}

	// Revoked agent must return false immediately.
	if err := svc.CloseAgentSessions("edge-lossy"); err != nil {
		t.Fatalf("CloseAgentSessions: %v", err)
	}
	start = time.Now()
	if svc.WaitForSession(context.Background(), "edge-lossy", 2*time.Second) {
		t.Fatal("expected revoked agent to return false")
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatalf("revoked agent stalled for %s", time.Since(start))
	}
}

type stubTaskSession struct{}

func (*stubTaskSession) SendTask(TaskEnvelope) error { return nil }
func (*stubTaskSession) Close() error                { return nil }
