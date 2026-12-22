//go:build !integration

package service

import (
	"encoding/json"
	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func testHealthPolicy() *storage.HealthCheck {
	return &storage.HealthCheck{IntervalSeconds: 2, TimeoutSeconds: 1, Failures: 2, Recoveries: 2}
}

func TestServiceHealthDowngradeBlocksDelivery(t *testing.T) {
	store := gatedHeartbeatStore()
	store.snapshot.Rules[0].HealthCheck = testHealthPolicy()
	svc := NewAgentService(config.Config{}, store)
	req := HeartbeatRequest{AgentID: store.row.ID, Platform: "linux-amd64", CurrentRevision: 116, LastApplyRevision: 116, LastApplyStatus: "success", Capabilities: []string{"http_rules", storage.ServiceSnapshotCapability}, HasCapabilities: true}
	reply, err := svc.Heartbeat(t.Context(), req, "edge-old-token")
	if err != nil || reply.HasUpdate || reply.ConfigBlocked != storage.AgentConfigBlockedNeedsUpgrade || reply.Rules != nil || store.payload != nil {
		t.Fatal("old agent got health config", err)
	}
	req.Capabilities = append(req.Capabilities, storage.HealthCheckCapability)
	reply, err = svc.Heartbeat(t.Context(), req, "edge-old-token")
	if err != nil || !reply.HasUpdate || reply.ConfigBlocked != "" || !strings.Contains(string(store.payload), "health_check") {
		t.Fatal("upgraded agent missing health configuration", err)
	}
}

func TestServiceHealthCapabilityAndProtocolGate(t *testing.T) {
	h := newServiceCenterHarness(t)
	ctx := t.Context()
	web := webInput("edge-a", "", "http://test.example", "http://127.0.0.1:8088")
	web.Options.HealthCheck = testHealthPolicy()
	if _, err := h.svc.Create(ctx, web); err == nil {
		t.Fatal("old entry accepted health checks")
	} else {
		requireFieldError(t, err, "options.health_check")
	}
	for _, protocol := range []string{"udp", "proxy", "offset"} {
		p := portInput("local", "", 4567, "localhost", 8080)
		p.Options.HealthCheck = testHealthPolicy()
		switch protocol {
		case "udp":
			p.Entry.Protocol = "udp"
		case "proxy":
			p.Entry.ListenMode = "proxy"
		case "offset":
			p.Entry.ListenPortEnd = 4569
			p.Entry.BackendPortMode = "offset"
		}
		_, err := h.svc.Create(ctx, p)
		requireFieldError(t, err, "options.health_check")
	}
	a := h.agents.agents["edge-a"]
	a.Capabilities = normalizeCapabilities([]string{storage.ServiceSnapshotCapability, storage.HealthCheckCapability})
	h.agents.agents[a.ID] = a
	created := h.create(web)
	if created.Service.Options.HealthCheck == nil {
		t.Fatal("lost policy")
	}
	off := false
	if _, err := h.svc.Patch(ctx, created.Service.ID, ServicePatch{Enabled: &off}); err != nil {
		t.Fatal(err)
	}
	a.Capabilities = []string{storage.ServiceSnapshotCapability}
	h.agents.agents[a.ID] = a
	on := true
	_, err := h.svc.Patch(ctx, created.Service.ID, ServicePatch{Enabled: &on})
	requireFieldError(t, err, "options.health_check")
}

func TestServiceHealthProjectionAndFreshness(t *testing.T) {
	h := newServiceCenterHarness(t)
	a := h.agents.agents["edge-a"]
	a.Capabilities = append(a.Capabilities, storage.HealthCheckCapability)
	h.agents.agents[a.ID] = a
	in := webInput(a.ID, "", "http://test.example", "http://127.0.0.1:8088")
	in.Routing.PathMode = "direct"
	in.Options.HealthCheck = testHealthPolicy()
	in.Options.HealthCheck.Isolate = true
	in.Backends = append(in.Backends, storage.ServiceBackend{URL: "http://127.0.0.1:8089"})
	svc := h.create(in).Service.Service
	h.applyAll()
	facts, err := h.svc.loadFacts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	a = facts.agents[a.ID]
	a.LastApplyStatus = "success"
	a.LastApplyRevision = svc.Revision
	facts.agents[a.ID] = a
	sample := func(index int, state string) storage.ServiceHealthTarget {
		return storage.ServiceHealthTarget{HealthObservation: storage.HealthObservation{ServiceID: svc.ID, Backend: index, Revision: int64(svc.Revision), Protocol: "http", State: state, CheckedAt: h.clock, Isolated: state == "unhealthy"}}
	}
	targets := []storage.ServiceHealthTarget{sample(0, "unhealthy"), sample(1, "healthy")}
	facts.health = map[int][]storage.ServiceHealthTarget{svc.ID: targets}
	view := h.svc.present(svc, facts)
	if view.Health.State != "degraded" || view.Status != ServiceStatusDegraded || len(view.Issues) != 1 || view.Issues[0].Kind != "backend_health" || *view.Issues[0].Backend != 0 {
		t.Fatalf("partial %+v %+v %s", view.Health, view.Issues, view.Status)
	}
	targets[1] = sample(1, "unhealthy")
	if v := h.svc.present(svc, facts); v.Health.State != "unavailable" || v.Status != ServiceStatusFailed {
		t.Fatal(v.Status, v.Health.State)
	}
	targets[0], targets[1] = sample(0, "healthy"), sample(1, "healthy")
	if v := h.svc.present(svc, facts); v.Health.State != "healthy" || v.Status != ServiceStatusActive {
		t.Fatal(v.Status, v.Health.State)
	}
	targets[0] = sample(0, "unhealthy")
	h.clock = h.clock.Add(time.Minute)
	for _, reason := range []string{"stale", "offline", "unsupported", "pending", "disabled"} {
		switch reason {
		case "offline":
			a.Status = "offline"
		case "unsupported":
			a.Status = "online"
			a.Capabilities = []string{storage.ServiceSnapshotCapability}
		case "pending":
			a.Capabilities = append(a.Capabilities, storage.HealthCheckCapability)
			svc.Revision++
		case "disabled":
			svc.Enabled = false
		}
		facts.agents[a.ID] = a
		v := h.svc.present(svc, facts)
		if v.Health.State != "unknown" || v.Health.Unknown != 2 || v.Health.Targets[0].Reason != reason || v.Health.Targets[0].Isolated {
			t.Fatal(reason, v.Health)
		}
	}
	svc.Options.HealthCheck = nil
	if h.svc.present(svc, facts).Health != nil {
		t.Fatal("disabled policy still visible")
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
	cfg := config.Config{LocalAgentID: "local", HeartbeatInterval: time.Second}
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
	changed, err := services.Update(WithServiceVersion(ctx, result.Service.Version), id, input)
	if err != nil || changed.Service.Revision <= result.Service.Revision {
		t.Fatalf("health-only change must publish revision %+v %v", changed, err)
	}
	revision := int64(changed.Service.Revision)
	checked := time.Now().UTC()
	event := storage.HealthObservation{ServiceID: id, Revision: revision, Protocol: "http", Backend: 0, State: "unhealthy", Reason: "unexpected_status", StatusCode: 503, LastFailure: checked, CheckedAt: checked, ChangedAt: checked}
	request := HeartbeatRequest{AgentID: "edge", Capabilities: []string{"http_rules", storage.ServiceSnapshotCapability, storage.HealthCheckCapability}, CurrentRevision: revision, LastApplyRevision: revision, LastApplyStatus: "success", BusinessMetrics: &agentembedded.AgentBusinessMetricsReport{AgentID: "wrong", Health: []storage.HealthObservation{event}}}
	if _, err := agents.Heartbeat(ctx, request, token); err != nil {
		t.Fatal(err)
	}
	view, err := services.Get(ctx, id)
	if err != nil || view.Health == nil || view.Health.Unhealthy != 1 || len(sink.snapshot()) != 1 {
		t.Fatalf("wrong health %+v %v", view.Health, err)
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
	if err != nil || latest.Health != nil || len(sink.snapshot()) != 1 {
		t.Fatal("late sample accepted", err)
	}
}

func TestServiceHealthFailedDeliveryIsVisibleAndIndependent(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite and local webhook")
	}
	store, vault := newTestAlertStoreAndVault(t)
	ctx := t.Context()
	svc := storage.Service{ID: 78, EntryAgentID: "a", Enabled: true, Revision: 5, Kind: "web", Entry: storage.ServiceEntryPoint{FrontendURL: "http://example.test"}, Backends: []storage.ServiceBackend{{URL: "http://private-target.example/path"}}, Options: storage.ServiceOptions{HealthCheck: testHealthPolicy()}}
	if err := store.SaveService(ctx, svc); err != nil {
		t.Fatal(err)
	}
	svc, _, _ = store.GetService(ctx, svc.ID)
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadRequest) }))
	defer endpoint.Close()
	alerts := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true, RetryBaseDelay: time.Millisecond})
	defer alerts.Close()
	_, err := alerts.CreateChannel(ctx, AlertChannelInput{Name: "monitor", Type: AlertChannelTypeWebhook, Config: map[string]any{"url": endpoint.URL}, Events: []string{AlertEventBackendUnhealthy, AlertEventBackendRecovered}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	sample := storage.HealthObservation{ServiceID: 78, Protocol: "http", Revision: 5, State: "unhealthy", Reason: "unexpected_status", StatusCode: 503, CheckedAt: now, ChangedAt: now, LastFailure: now}
	ingestServiceHealth(ctx, store, alerts, "a", []storage.HealthObservation{sample}, now)
	if err := alerts.WaitIdle(ctx); err != nil {
		t.Fatal(err)
	}
	items, err := alerts.ListDeliveries(ctx, AlertDeliveryQuery{})
	if err != nil || len(items) != 1 || items[0].Status != "failed" || len(items[0].AffectedServices) != 1 || items[0].AffectedServices[0].ID != svc.ID {
		t.Fatal(err, items)
	}
	targets, err := store.ServiceHealthTargets(ctx, []storage.Service{svc})
	if err != nil || len(targets[svc.ID]) != 1 || targets[svc.ID][0].State != "unhealthy" {
		t.Fatal(err, targets)
	}
	if err := store.DeleteService(ctx, svc.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveService(ctx, svc); err != nil {
		t.Fatal(err)
	}
	items, err = alerts.ListDeliveries(ctx, AlertDeliveryQuery{})
	if err != nil || len(items) != 1 || len(items[0].AffectedServices) != 0 {
		t.Fatal("event attached to replacement", err, items)
	}
}

func TestServiceHealthNotificationTransitions(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite health observations")
	}
	store, _ := newTestAlertStoreAndVault(t)
	ctx := t.Context()
	svc := storage.Service{ID: 77, EntryAgentID: "a", Enabled: true, Revision: 5, Kind: "web", Entry: storage.ServiceEntryPoint{FrontendURL: "http://example.test"}, Backends: []storage.ServiceBackend{{URL: "http://private-target.example/path"}}, Options: storage.ServiceOptions{HealthCheck: testHealthPolicy()}}
	if err := store.SaveService(ctx, svc); err != nil {
		t.Fatal(err)
	}
	sink := &recordingAlertEmitter{}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	sample := storage.HealthObservation{ServiceID: 77, Protocol: "http", Revision: 5, Backend: 0, State: "unhealthy", Reason: "unexpected_status", StatusCode: 503, ChangedAt: now}
	for i := range 6 {
		sample.CheckedAt = now.Add(time.Duration(i) * time.Second)
		if i < 4 {
			sample.LastFailure = sample.CheckedAt
		} else {
			if i == 4 {
				sample.ChangedAt = sample.CheckedAt
			}
			sample.LastSuccess = sample.CheckedAt
			sample.State = "healthy"
			sample.Reason = ""
			sample.StatusCode = 200
		}
		ingestServiceHealth(ctx, store, sink, "a", []storage.HealthObservation{sample}, sample.CheckedAt)
	}
	events := sink.snapshot()
	if len(events) != 2 || events[0].EventType != AlertEventBackendUnhealthy || events[1].EventType != AlertEventBackendRecovered || events[0].Details["event_id"] != events[1].Details["event_id"] || events[0].DedupKey == events[1].DedupKey {
		t.Fatalf("events %+v", events)
	}
	data, _ := json.Marshal(events)
	if strings.Contains(string(data), "private-target") || !strings.Contains(string(data), "/services/77") {
		t.Fatal(string(data))
	}
}
