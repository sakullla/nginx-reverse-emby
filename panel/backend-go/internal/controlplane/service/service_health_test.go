//go:build !integration

package service

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func testHealthPolicy() *storage.HealthCheck {
	return &storage.HealthCheck{IntervalSeconds: 2, TimeoutSeconds: 1, Failures: 2, Recoveries: 2}
}

type unavailableHealthStore struct {
	*heartbeatPKIRevisionStore
	attempted bool
}

func (s *unavailableHealthStore) RecordServiceHealth(context.Context, string, []storage.HealthObservation, time.Time) ([]storage.ServiceHealthTransition, bool, error) {
	s.attempted = true
	return nil, false, fmt.Errorf("test storage unavailable")
}

func TestServiceHealthHeartbeatWithholdsAckOnStorageFailure(t *testing.T) {
	store := &unavailableHealthStore{heartbeatPKIRevisionStore: gatedHeartbeatStore()}
	req := HeartbeatRequest{
		AgentID: store.row.ID, CurrentRevision: 116, LastApplyRevision: 116, LastApplyStatus: "success",
		HasCapabilities: true, Capabilities: []string{"http_rules", storage.ServiceSnapshotCapability, storage.HealthCheckCapability},
		BusinessMetrics: &agentembedded.AgentBusinessMetricsReport{Health: []storage.HealthObservation{{ServiceID: 5}}},
	}
	reply, err := NewAgentService(config.Config{}, store).Heartbeat(t.Context(), req, "edge-old-token")
	if err != nil || !store.attempted || reply.HealthAck || !reply.HasUpdate {
		t.Fatalf("heartbeat should still deliver update without health receipt: %+v %v", reply, err)
	}
}

func TestServiceHealthRemoteHeartbeatAndPolicyUpdate(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed agent heartbeat")
	}
	store, _ := newTestAlertStoreAndVault(t)
	ctx := WithSystemMutationPrincipal(t.Context(), "test")
	now := time.Now().UTC()
	token := "remote-health-fixture"
	if err := store.SaveAgent(ctx, storage.AgentRow{ID: "edge", AgentToken: token, Name: "edge", LastSeenAt: now.Format(time.RFC3339), CapabilitiesJSON: `["http_rules","service_snapshot_v2","service_health_v1"]`}); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{LocalAgentID: "local", HeartbeatInterval: 10 * time.Second}
	agents := NewAgentService(cfg, store)
	sink := &recordingAlertEmitter{}
	agents.SetAlertEmitter(sink)
	services := NewServiceService(cfg, ServiceServiceDeps{Store: store, Agents: agents})
	input := webInput("edge", "", "http://health.example", "http://127.0.0.1:9808")
	input.Routing.PathMode = "direct"
	result, err := services.Create(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	id := result.Service.ID
	input.Options.HealthCheck = testHealthPolicy()
	input.Options.HealthCheck.IntervalSeconds = 1
	changed, err := services.Update(WithServiceVersion(ctx, result.Service.Version), id, input)
	if err != nil || changed.Service.Revision <= result.Service.Revision {
		t.Fatalf("health-only change must publish revision %+v %v", changed, err)
	}
	revision := int64(changed.Service.Revision)
	checked := time.Now().UTC()
	request := HeartbeatRequest{AgentID: "edge", Capabilities: []string{"http_rules", storage.ServiceSnapshotCapability, storage.HealthCheckCapability}, CurrentRevision: revision, LastApplyRevision: revision, LastApplyStatus: "success", BusinessMetrics: &agentembedded.AgentBusinessMetricsReport{AgentID: "wrong"}}
	event := storage.HealthObservation{ServiceID: id, Revision: revision, Protocol: "http", State: "healthy"}
	for i, code := range []int{200, 503, 503, 503, 503, 200, 200, 200, 200, 200} {
		event.CheckedAt = checked.Add(time.Duration(i-9) * time.Second)
		event.StatusCode = code
		if code == 503 {
			event.LastFailure, event.Reason = event.CheckedAt, "unexpected_status"
		} else {
			event.LastSuccess, event.Reason = event.CheckedAt, ""
		}
		if i == 2 {
			event.State, event.ChangedAt = "unhealthy", event.CheckedAt
		} else if i == 6 {
			event.State, event.ChangedAt = "healthy", event.CheckedAt
		}
		request.BusinessMetrics.Health = append(request.BusinessMetrics.Health, event)
	}
	for range 2 {
		if reply, err := agents.Heartbeat(ctx, request, token); err != nil || !reply.HealthAck {
			t.Fatal("committed heartbeat missing health receipt", err)
		}
	}
	view, err := services.Get(ctx, id)
	if err != nil || view.Health == nil || view.Health.Healthy != 1 || len(view.Health.Targets[0].Timeline) != 10 {
		t.Fatalf("wrong heartbeat timeline %+v %v", view.Health, err)
	}
	target := view.Health.Targets[0]
	events := sink.snapshot()
	if len(events) != 2 || events[0].EventType != AlertEventBackendUnhealthy || events[1].EventType != AlertEventBackendRecovered || events[0].Details["event_id"] != target.EventID || events[1].Details["event_id"] != target.EventID || !target.StartedAt.Equal(checked.Add(-7*time.Second)) || !target.RecoveredAt.Equal(checked.Add(-3*time.Second)) {
		t.Fatal("missing or duplicated heartbeat transitions", events, target)
	}
	input.Options.HealthCheck = nil
	off, err := services.Update(WithServiceVersion(ctx, view.Version), id, input)
	if err != nil || off.Service.Health != nil || off.Service.Revision <= int(revision) {
		t.Fatal("disable", err)
	}
	if _, err := agents.Heartbeat(ctx, request, token); err != nil {
		t.Fatal(err)
	}
	latest, err := services.Get(ctx, id)
	if err != nil || latest.Health != nil || len(sink.snapshot()) != 2 {
		t.Fatal("late sample accepted", err)
	}
}

func gatedHeartbeatStore() *heartbeatPKIRevisionStore {
	return &heartbeatPKIRevisionStore{
		row: storage.AgentRow{
			ID: "edge-old", Name: "edge-old", AgentToken: "edge-old-token", Platform: "linux-amd64",
			DesiredVersion: "2.0.0", DesiredRevision: 116, CurrentRevision: 116, LastApplyRevision: 116,
			LastApplyStatus: "success", CapabilitiesJSON: `["http_rules","l4","package_manifest_v1"]`,
		},
		snapshot: storage.Snapshot{
			DesiredVersion: "2.0.0",
			Revision:       120,
			VersionPackage: &storage.VersionPackage{
				URL: "/panel-api/public/agent-assets/nre-agent-linux-amd64", SHA256: strings.Repeat("a", 64), Platform: "linux-amd64",
			},
			Rules:          []storage.HTTPRule{{ID: 5, AgentID: "edge-old", FrontendURL: "http://media.example.com"}},
			L4Rules:        []storage.L4Rule{},
			RelayListeners: []storage.RelayListener{{ID: 3, AgentID: "edge-old", Enabled: true}},
		},
	}
}
