package control

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/model"
)

type fakeChannelManager struct {
	ensured   ChannelSessionSpec
	tornDown  string
	statusFor ChannelSessionStatus
	ensureErr error
}

func (f *fakeChannelManager) EnsureChannelSession(_ context.Context, spec ChannelSessionSpec) (ChannelSessionStatus, error) {
	f.ensured = spec
	if f.ensureErr != nil {
		return ChannelSessionStatus{}, f.ensureErr
	}
	return ChannelSessionStatus{SessionID: spec.SessionID, State: "online", IngressAddress: "0.0.0.0:5000", BridgeAddress: "127.0.0.1:6000"}, nil
}

func (f *fakeChannelManager) TeardownChannelSession(_ context.Context, sessionID string) error {
	f.tornDown = sessionID
	return nil
}

func (f *fakeChannelManager) ChannelSessionStatus(_ context.Context, sessionID string) (ChannelSessionStatus, error) {
	if f.statusFor.SessionID != "" {
		return f.statusFor, nil
	}
	return ChannelSessionStatus{SessionID: sessionID, State: "offline"}, nil
}

func TestHandleChannelTaskEnsureDecodesSpec(t *testing.T) {
	manager := &fakeChannelManager{}
	result, err := HandleChannelTask(context.Background(), manager, TaskMessage{
		TaskID:   "task-1",
		TaskType: TaskTypeChannelEnsure,
		RawPayload: map[string]any{
			"session_id":      "session-1",
			"role":            "exit",
			"protocol":        "tcp",
			"entry_agent_id":  "entry",
			"exit_agent_id":   "exit",
			"dial_address":    "10.0.0.1:5000",
			"backend_address": "127.0.0.1:9000",
			"relay_chain": []any{map[string]any{
				"address": "relay.test:4443",
				"listener": map[string]any{
					"id":          71,
					"agent_id":    "relay-agent",
					"listen_host": "0.0.0.0",
					"listen_port": 4443,
					"public_host": "relay.test",
					"public_port": 4443,
					"enabled":     true,
					"tls_mode":    "pki_mtls",
				},
			}},
		},
	})
	if err != nil {
		t.Fatalf("HandleChannelTask() error = %v", err)
	}
	if manager.ensured.SessionID != "session-1" || manager.ensured.DialAddress != "10.0.0.1:5000" ||
		len(manager.ensured.RelayChain) != 1 || manager.ensured.RelayChain[0].Listener.ID != 71 ||
		manager.ensured.RelayChain[0].Listener.TLSMode != "pki_mtls" {
		t.Fatalf("decoded spec = %+v", manager.ensured)
	}
	if result["state"] != "online" || result["ingress_address"] != "0.0.0.0:5000" || result["bridge_address"] != "127.0.0.1:6000" {
		t.Fatalf("result = %+v", result)
	}
}

func TestHandleChannelTaskEnsureRejectsUnknownFields(t *testing.T) {
	manager := &fakeChannelManager{}
	_, err := HandleChannelTask(context.Background(), manager, TaskMessage{
		TaskID:   "task-2",
		TaskType: TaskTypeChannelEnsure,
		RawPayload: map[string]any{
			"session_id": "session-1",
			"surprise":   true,
		},
	})
	if err == nil {
		t.Fatal("expected unknown payload field to be rejected")
	}
}

func TestHandleChannelTaskEnsurePropagatesFailure(t *testing.T) {
	manager := &fakeChannelManager{ensureErr: errors.New("dial refused")}
	_, err := HandleChannelTask(context.Background(), manager, TaskMessage{
		TaskID:     "task-3",
		TaskType:   TaskTypeChannelEnsure,
		RawPayload: map[string]any{"session_id": "session-1", "role": "exit", "protocol": "tcp", "entry_agent_id": "a", "exit_agent_id": "b"},
	})
	if err == nil || err.Error() != "dial refused" {
		t.Fatalf("HandleChannelTask() error = %v", err)
	}
}

func TestHandleChannelTaskTeardownAndStatus(t *testing.T) {
	manager := &fakeChannelManager{}
	result, err := HandleChannelTask(context.Background(), manager, TaskMessage{
		TaskID:     "task-4",
		TaskType:   TaskTypeChannelTeardown,
		RawPayload: map[string]any{"session_id": "session-1"},
	})
	if err != nil {
		t.Fatalf("teardown error = %v", err)
	}
	if manager.tornDown != "session-1" || result["state"] != "offline" {
		t.Fatalf("tornDown = %q result = %+v", manager.tornDown, result)
	}

	manager.statusFor = ChannelSessionStatus{SessionID: "session-1", State: "online"}
	result, err = HandleChannelTask(context.Background(), manager, TaskMessage{
		TaskID:     "task-5",
		TaskType:   TaskTypeChannelStatus,
		RawPayload: map[string]any{"session_id": "session-1"},
	})
	if err != nil {
		t.Fatalf("status error = %v", err)
	}
	if result["state"] != "online" {
		t.Fatalf("status result = %+v", result)
	}

	if _, err := HandleChannelTask(context.Background(), manager, TaskMessage{
		TaskID:     "task-6",
		TaskType:   TaskTypeChannelStatus,
		RawPayload: map[string]any{},
	}); err == nil {
		t.Fatal("status without session_id should fail")
	}
}

func TestHandleChannelTaskStatusStopsOnCancel(t *testing.T) {
	manager := &blockingStatusChannelManager{started: make(chan struct{})}
	canceled, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := HandleChannelTask(canceled, manager, TaskMessage{
			TaskID:     "task-status-cancel",
			TaskType:   TaskTypeChannelStatus,
			RawPayload: map[string]any{"session_id": "session-1"},
		})
		done <- err
	}()
	select {
	case <-manager.started:
	case <-time.After(2 * time.Second):
		t.Fatal("status task did not start waiting")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("status cancel error = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("status wait did not stop after cancel")
	}

	deadline, cancelDeadline := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancelDeadline()
	if _, err := HandleChannelTask(deadline, &blockingStatusChannelManager{}, TaskMessage{
		TaskID:     "task-status-deadline",
		TaskType:   TaskTypeChannelStatus,
		RawPayload: map[string]any{"session_id": "session-1"},
	}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("status deadline error = %v", err)
	}
}

type blockingStatusChannelManager struct {
	started chan struct{}
}

func (b *blockingStatusChannelManager) EnsureChannelSession(context.Context, ChannelSessionSpec) (ChannelSessionStatus, error) {
	return ChannelSessionStatus{}, errors.New("ensure is unused")
}

func (b *blockingStatusChannelManager) TeardownChannelSession(context.Context, string) error {
	return errors.New("teardown is unused")
}

func (b *blockingStatusChannelManager) ChannelSessionStatus(ctx context.Context, _ string) (ChannelSessionStatus, error) {
	if b != nil && b.started != nil {
		select {
		case <-b.started:
		default:
			close(b.started)
		}
	}
	<-ctx.Done()
	return ChannelSessionStatus{}, ctx.Err()
}

func TestHandleChannelTaskUnsupportedType(t *testing.T) {
	if _, err := HandleChannelTask(context.Background(), &fakeChannelManager{}, TaskMessage{
		TaskID:   "task-7",
		TaskType: "channel.surprise",
	}); err == nil {
		t.Fatal("unsupported task type should fail")
	}
	if _, err := HandleChannelTask(context.Background(), nil, TaskMessage{
		TaskID:   "task-8",
		TaskType: TaskTypeChannelStatus,
	}); err == nil {
		t.Fatal("nil manager should fail")
	}
}

type fakeChannelProberManager struct {
	fakeChannelManager
	probeStatus ChannelSessionStatus
	probeErr    error
	probedID    string
}

func (f *fakeChannelProberManager) ProbeChannelSession(_ context.Context, sessionID string) (ChannelSessionStatus, error) {
	f.probedID = sessionID
	if f.probeErr != nil {
		return ChannelSessionStatus{}, f.probeErr
	}
	return f.probeStatus, nil
}

func TestHandleChannelTaskProbeAndTelemetryResult(t *testing.T) {
	// Manager without ChannelProber fails cleanly on channel.probe
	if _, err := HandleChannelTask(context.Background(), &fakeChannelManager{}, TaskMessage{
		TaskID:     "task-probe-unsupported",
		TaskType:   TaskTypeChannelProbe,
		RawPayload: map[string]any{"session_id": "channel/a/b"},
	}); err == nil {
		t.Fatal("expected error when manager does not implement ChannelProber")
	}

	prober := &fakeChannelProberManager{
		probeStatus: ChannelSessionStatus{
			SessionID: "channel/a/b",
			State:     "online",
			Telemetry: &ChannelSessionTelemetry{
				ActiveConnections: 2,
				BytesIn:           512,
				BytesOut:          1024,
				RTTMS:             7,
				LastActiveAt:      "2026-12-19T09:00:00Z",
			},
			BackendHealth: &ChannelBackendHealth{
				Reachable:     true,
				LatencyMS:     4,
				CheckedAt:     "2026-12-19T09:00:00Z",
				ActiveBackend: "127.0.0.1:8080",
			},
		},
	}
	result, err := HandleChannelTask(context.Background(), prober, TaskMessage{
		TaskID:     "task-probe-ok",
		TaskType:   TaskTypeChannelProbe,
		RawPayload: map[string]any{"session_id": "channel/a/b"},
	})
	if err != nil {
		t.Fatalf("HandleChannelTask probe: %v", err)
	}
	if prober.probedID != "channel/a/b" {
		t.Fatalf("probedID = %q", prober.probedID)
	}
	health, ok := result["backend_health"].(map[string]any)
	if !ok || health["reachable"] != true || health["active_backend"] != "127.0.0.1:8080" {
		t.Fatalf("unexpected backend_health result: %#v", result["backend_health"])
	}
	telemetry, ok := result["telemetry"].(map[string]any)
	if !ok || telemetry["active_connections"] != int64(2) || telemetry["rtt_ms"] != int64(7) {
		t.Fatalf("unexpected telemetry result: %#v", result["telemetry"])
	}

	// Ensure accepts backends and load_balancing_strategy
	if _, err := HandleChannelTask(context.Background(), &prober.fakeChannelManager, TaskMessage{
		TaskID:   "task-ensure-multi",
		TaskType: TaskTypeChannelEnsure,
		RawPayload: map[string]any{
			"session_id":              "channel/a/b",
			"role":                    "exit",
			"protocol":                "tcp",
			"entry_agent_id":          "a",
			"exit_agent_id":           "b",
			"dial_address":            "127.0.0.1:9000",
			"backend_address":         "127.0.0.1:8080",
			"backends":                []string{"127.0.0.1:8080", "127.0.0.1:8081"},
			"load_balancing_strategy": "failover",
		},
	}); err != nil {
		t.Fatalf("multi-backend channel.ensure failed: %v", err)
	}
}

var _ = model.RelayListener{}
