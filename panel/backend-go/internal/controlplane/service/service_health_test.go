//go:build !integration

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	agentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/coordinator"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/revision"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func testHealthPolicy() *storage.HealthCheck {
	return &storage.HealthCheck{IntervalSeconds: 2, TimeoutSeconds: 1, Failures: 2, Recoveries: 2}
}

func TestServiceHealthRevisionPullUsesStoredLocalIdentity(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed revision leases")
	}
	store, err := storage.NewSQLiteStore(t.TempDir(), "embedded-custom")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := WithSystemMutationPrincipal(t.Context(), "test")
	coord, err := coordinator.New(store, coordinator.Options{})
	if err != nil {
		t.Fatal(err)
	}
	api := NewRevisionAPI(store, coord)
	// Even a remote called "local" must advertise the extra capability.
	for _, id := range []string{store.LocalAgentID(), "local"} {
		if id != store.LocalAgentID() {
			if err := store.SaveAgent(ctx, storage.AgentRow{ID: id, Name: id, AgentToken: "health-test", CapabilitiesJSON: `["http_rules","service_snapshot_v2"]`}); err != nil {
				t.Fatal(err)
			}
		}
		snapshot := storage.Snapshot{Revision: 4, Rules: []storage.HTTPRule{{ID: 5, AgentID: id, Revision: 4, FrontendURL: "http://service.example", Backends: []storage.HTTPBackend{{URL: "http://127.0.0.1:8088"}}, HealthCheck: testHealthPolicy()}}}
		payload, digest, err := revision.CanonicalSnapshotPayload(snapshot)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.EnsureAgentHeartbeatRevision(ctx, id, snapshot, payload, digest, time.Now().UTC()); err != nil {
			t.Fatal(err)
		}
		pull, err := api.PullRemoteRevision(ctx, id)
		if err != nil || pull.DesiredRevision != 4 {
			t.Fatalf("pull %s: %+v %v", id, pull, err)
		}
		if id == store.LocalAgentID() {
			if !pull.HasUpdate || pull.Lease == nil || pull.Snapshot == nil || !pull.Snapshot.RequiresHealthChecks() {
				t.Fatalf("local revision blocked: %+v", pull)
			}
		} else if pull.HasUpdate || pull.Lease != nil || pull.Snapshot != nil {
			t.Fatalf("unsupported remote received health policy: %+v", pull)
		}
	}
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
	targets[0].StatusCode, targets[1].StatusCode = 503, 200
	facts.health = map[int][]storage.ServiceHealthTarget{svc.ID: targets}
	view := h.svc.present(svc, facts)
	if view.Health.State != "degraded" || view.Status != ServiceStatusDegraded || !ServiceNeedsAttention(view) || len(view.Issues) != 1 || view.Issues[0].Kind != "backend_health" || *view.Issues[0].Backend != 0 {
		t.Fatalf("partial %+v %+v %s", view.Health, view.Issues, view.Status)
	}
	view.Status = ServiceStatusPending
	if !ServiceNeedsAttention(view) {
		t.Fatal("pending change hid a current 503")
	}
	for _, change := range []func(*storage.ServiceHealthTarget){
		func(t *storage.ServiceHealthTarget) { t.CheckedAt = time.Time{} },
		func(t *storage.ServiceHealthTarget) { t.CheckedAt = h.clock.Add(time.Minute) },
		func(t *storage.ServiceHealthTarget) { t.Stale = true },
		func(t *storage.ServiceHealthTarget) { t.Revision++ },
		func(t *storage.ServiceHealthTarget) { t.Protocol = "tcp" },
		func(t *storage.ServiceHealthTarget) { t.Backend++ },
	} {
		old := targets[0]
		change(&targets[0])
		if v := h.svc.present(svc, facts); v.Health.Unknown != 1 || v.Health.Unhealthy != 0 || ServiceNeedsAttention(v) {
			t.Fatalf("invalid evidence affected the list: %+v %+v", targets[0], v.Health)
		}
		targets[0] = old
	}
	targets[1] = sample(1, "unhealthy")
	if v := h.svc.present(svc, facts); v.Health.State != "unavailable" || v.Status != ServiceStatusFailed {
		t.Fatal(v.Status, v.Health.State)
	}
	targets[0], targets[1] = sample(0, "healthy"), sample(1, "healthy")
	if v := h.svc.present(svc, facts); v.Health.State != "healthy" || v.Status != ServiceStatusActive {
		t.Fatal(v.Status, v.Health.State)
	}
	svc.State.Probes = []storage.ServiceProbe{{AgentID: svc.EntryAgentID, Purpose: "backend", Mode: "http", PublishedRevision: svc.Revision, CheckedAt: h.clock.Add(-time.Second).Format(time.RFC3339Nano), Status: "network_error", Target: svc.Backends[0].URL}}
	targets[0].StatusCode, targets[0].Reason = 503, "unexpected_status"
	if v := h.svc.present(svc, facts); v.Status != ServiceStatusActive || !ServiceNeedsAttention(v) || v.Health.Unhealthy != 0 || len(v.Issues) != 1 || v.Issues[0].State != ServiceCheckPending || v.Issues[0].Kind != "backend_health" {
		t.Fatalf("first unexpected response must not bypass failure threshold: %s %+v %+v", v.Status, v.Health, v.Issues)
	}
	svc.Options.HealthCheck.ExpectedStatus = 503
	targets[0].Reason = ""
	if v := h.svc.present(svc, facts); ServiceNeedsAttention(v) || len(v.Issues) != 0 {
		t.Fatalf("expected response or old route probe incorrectly raised a fault: %+v", v.Issues)
	}
	svc.Options.HealthCheck.ExpectedStatus = 0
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
		if reason == "stale" && (ServiceNeedsAttention(v) || v.Status != ServiceStatusActive) {
			t.Fatalf("route probe replaced stale monitored health: %s %+v", v.Status, v.Issues)
		}
		for _, issue := range v.Issues {
			if issue.Kind == ServiceCheckProbe {
				t.Fatalf("%s replaced by a route probe", reason)
			}
		}
	}
	svc.Options.HealthCheck = nil
	if h.svc.present(svc, facts).Health != nil {
		t.Fatal("disabled policy still visible")
	}
}

func TestServiceHealthAcrossFailedNodeRevision(t *testing.T) {
	h := newSnapshotHarness(t, false)
	agent := h.agents.agents["edge-a"]
	agent.Capabilities = append(agent.Capabilities, storage.HealthCheckCapability)
	agent.CurrentRevision, agent.LastApplyRevision = 7, 9
	agent.LastApplyStatus, agent.LastApplyMessage = "failed", "bind failed for the new service"
	h.agents.agents[agent.ID] = agent
	for id, revision := range []int{7, 9} {
		svc := storage.Service{ID: id + 1, EntryAgentID: agent.ID, Kind: storage.ServiceKindWeb, Enabled: true, Revision: revision,
			Backends: []storage.ServiceBackend{{URL: "http://127.0.0.1:8088"}}}
		svc.Options.HealthCheck = testHealthPolicy()
		h.store.services[svc.ID] = svc
	}
	for _, status := range []string{"failed", "attention", "impaired"} {
		page := h.page(ServiceListQuery{Status: status})
		if page.Total != 1 || page.Items[0].ID != 2 || page.Items[0].Nodes[0].State != ServiceNodeFailed ||
			!strings.Contains(page.Items[0].StatusReason, agent.LastApplyMessage) {
			t.Errorf("%s returned %+v", status, page.Items)
		}
	}
	facts, err := h.svc.loadFacts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	facts.health = map[int][]storage.ServiceHealthTarget{}
	for _, svc := range facts.services {
		observation := storage.HealthObservation{ServiceID: svc.ID, Revision: int64(svc.Revision), Protocol: "http", State: "healthy", CheckedAt: h.scHarness.clock}
		facts.health[svc.ID] = []storage.ServiceHealthTarget{{HealthObservation: observation}}
		view := h.svc.present(svc, facts)
		if svc.ID == 1 {
			if view.Status != ServiceStatusActive || view.Nodes[0].State != ServiceNodeApplied || view.Nodes[0].Message != "" ||
				view.StatusReason != "" || view.Health.State != "healthy" || len(view.Issues) > 0 || ServiceNeedsAttention(view) {
				t.Errorf("running revision lost health: %s %+v %+v", view.Status, view.Nodes, view.Health)
			}
		} else if view.Status != ServiceStatusFailed || view.Health.Targets[0].Reason != "pending" {
			t.Errorf("failed revision reused an unapplied observation: %s %+v", view.Status, view.Health)
		}
	}
	agent.LastApplyRevision = agent.CurrentRevision
	facts.agents[agent.ID] = agent
	if node := serviceNode(facts, agent.ID, 7); node.State != ServiceNodeFailed || node.Message != agent.LastApplyMessage {
		t.Fatalf("failure on the required revision was lost: %+v", node)
	}
}

func TestServiceProbeEvidenceExpiresWithoutChangingSavedRoute(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.probes.script["edge-a|http"] = map[string]any{"status": "http_status", "http_status_code": 503, "latency_ms": 250}
	created := h.create(webInput("edge-a", "home", "http://public.example", "http://198.51.100.8:8096"))
	h.applyAll()
	observed := h.clock
	for _, age := range []time.Duration{5 * time.Minute, 5*time.Minute + time.Nanosecond, 90 * 24 * time.Hour} {
		h.clock = observed.Add(age)
		view := h.get(created.Service.ID)
		check := findCheck(view, ServiceCheckProbe, "edge-a")
		if check == nil || check.HTTPStatusCode != 503 || check.CheckedAt != observed.Format(time.RFC3339Nano) ||
			!view.Path.Determined || view.Path.Mode != storage.ServicePathDirect || len(view.State.Probes) != 1 || view.State.Probes[0].HTTPStatusCode != 503 {
			t.Fatalf("age %s lost route or evidence: %+v %+v", age, view.Path, check)
		}
		expired := age > 5*time.Minute
		if check.Stale != expired || ServiceNeedsAttention(view) == expired || ServiceStatusIsImpaired(view.Status) == expired ||
			expired && (len(view.Issues) > 0 || view.ObservedRTTMs != nil || view.PerformanceHint != nil) {
			t.Errorf("age %s status %s issues %+v, check %+v", age, view.Status, view.Issues, check)
		}
	}
}

func TestServiceProbeEvidenceFromCurrentTargetOnly(t *testing.T) {
	h := newServiceCenterHarness(t)
	in := webInput("edge-a", "", "http://test.example", "http://127.0.0.1:8088")
	in.Routing.PathMode = "direct"
	in.Backends = append(in.Backends, storage.ServiceBackend{URL: "http://127.0.0.1:8089"})
	svc := h.create(in).Service.Service
	h.applyAll()
	facts, err := h.svc.loadFacts(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	first := storage.ServiceProbe{AgentID: svc.EntryAgentID, Purpose: "backend", Mode: "http", PublishedRevision: svc.Revision, CheckedAt: h.clock.Format(time.RFC3339Nano), Status: "http_status", HTTPStatusCode: 503, Target: svc.Backends[0].URL, LatencyMs: 158}
	second := first
	second.Target, second.HTTPStatusCode = svc.Backends[1].URL, 200
	render := func(probes ...storage.ServiceProbe) ServiceView {
		svc.State.Probes = probes
		return h.svc.present(svc, facts)
	}
	view := render(first, second)
	check := findCheck(view, ServiceCheckProbe, first.AgentID)
	if view.Status != ServiceStatusDegraded || !ServiceNeedsAttention(view) || len(view.Issues) != 1 || check == nil || check.Stale || check.Status != ServiceCheckFailed || check.Message != "HTTP 503" {
		t.Fatalf("one error masked by successful second probe: %s %+v %+v", view.Status, view.Issues, check)
	}
	if !serviceProbeReachable(first.Status) {
		t.Fatal("an HTTP response must still prove connection for route selection")
	}
	if check.HTTPStatusCode != 503 || check.Mode != "http" || check.PublishedRevision != svc.Revision {
		t.Fatalf("missing structured evidence %+v", check)
	}
	for name, change := range map[string]func(*storage.ServiceProbe){
		"old revision":     func(p *storage.ServiceProbe) { p.PublishedRevision++ },
		"missing revision": func(p *storage.ServiceProbe) { p.PublishedRevision = 0 },
		"wrong target":     func(p *storage.ServiceProbe) { p.Target = "http://other.example" },
		"other path":       func(p *storage.ServiceProbe) { p.AgentID = "home" },
		"listener":         func(p *storage.ServiceProbe) { p.Purpose = "listener" },
		"protocol":         func(p *storage.ServiceProbe) { p.Mode = "tcp" },
		"future":           func(p *storage.ServiceProbe) { p.CheckedAt = h.clock.Add(time.Minute).Format(time.RFC3339) },
		"invalid":          func(p *storage.ServiceProbe) { p.CheckedAt = "invalid" },
	} {
		probe := first
		change(&probe)
		view = render(probe)
		check = findCheck(view, ServiceCheckProbe, probe.AgentID)
		if check == nil || !check.Stale || view.ObservedRTTMs != nil || ServiceNeedsAttention(view) || len(view.Issues) > 0 {
			t.Errorf("%s affected status %s checks %+v RTT %v issues %+v", name, view.Status, check, view.ObservedRTTMs, view.Issues)
		}
	}
	network := first
	network.Status, network.HTTPStatusCode, network.Error = "network_error", 0, "connection refused"
	recovered := first
	recovered.HTTPStatusCode, recovered.CheckedAt = 200, h.clock.Format(time.RFC3339Nano)
	network.CheckedAt = h.clock.Add(-time.Minute).Format(time.RFC3339Nano)
	view = render(recovered, network)
	if ServiceNeedsAttention(view) || len(view.Issues) > 0 || !view.Checks[len(view.Checks)-1].Stale {
		t.Fatalf("older observation won after recovery %+v", view.Checks)
	}
	network.Error = "i/o timeout"
	view = render(network)
	if check := findCheck(view, ServiceCheckProbe, network.AgentID); ServiceNeedsAttention(view) || check.Status != ServiceCheckUntested || check.ReasonCode != "timeout" {
		t.Errorf("timeout presented as confirmed outage %+v", view.Checks)
	}
	network.Error = "connection refused"
	view = render(network)
	if !ServiceNeedsAttention(view) || view.Status != ServiceStatusDegraded || len(view.Issues) != 1 {
		t.Errorf("current connection refusal was hidden %+v", view.Checks)
	}
	network.CheckedAt = ""
	view = render(network)
	if ServiceNeedsAttention(view) || !findCheck(view, ServiceCheckProbe, network.AgentID).Stale {
		t.Errorf("untimed failure was considered current %+v", view.Checks)
	}
	network.CheckedAt = h.clock.Format(time.RFC3339Nano)
	agent := facts.agents[svc.EntryAgentID]
	agent.Status = "offline"
	facts.agents[svc.EntryAgentID] = agent
	view = render(network)
	if ServiceNeedsAttention(view) || !findCheck(view, ServiceCheckProbe, network.AgentID).Stale {
		t.Errorf("offline node reused old failure %s %+v", view.Status, view.Checks)
	}
}

func TestServiceProbeRejectedDirectPathIsHistorical(t *testing.T) {
	h := newServiceCenterHarness(t)
	h.probes.script["edge-a|http"] = map[string]any{"status": "network_error", "error": "connection refused"}
	h.probes.script["home|http"] = map[string]any{"status": "http_status", "http_status_code": 200}
	created := h.create(webInput("edge-a", "home", "http://public.example", "http://198.51.100.8:8096"))
	h.applyAll()
	view := h.get(created.Service.ID)
	direct := findCheck(view, ServiceCheckProbe, "edge-a")
	relay := findCheck(view, ServiceCheckProbe, "home")
	if view.Path.Mode != storage.ServicePathRelay || !view.Path.Determined || len(view.State.Probes) != 2 || direct == nil || !direct.Stale || relay == nil || relay.Stale || len(view.Issues) > 0 || ServiceNeedsAttention(view) {
		t.Fatalf("relay path %+v with checks %+v issues %+v", view.Path, view.Checks, view.Issues)
	}
	for _, action := range view.Remediations {
		if action.ID == "edit_backends" || action.ID == "retry_apply" {
			t.Fatalf("rejected route created remediation %+v", action)
		}
	}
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

func TestServiceHealthDelayedBatchRequiresFreshReplayBeforeAck(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed delayed heartbeat replay")
	}
	store, _ := newTestAlertStoreAndVault(t)
	ctx := t.Context()
	policy := testHealthPolicy()
	policy.IntervalSeconds = 1
	svc := storage.Service{ID: 90, EntryAgentID: "entry", Enabled: true, Revision: 5, Kind: "web", Backends: []storage.ServiceBackend{{URL: "http://first.example"}, {URL: "http://second.example"}}, Options: storage.ServiceOptions{HealthCheck: policy}}
	if err := store.SaveService(ctx, svc); err != nil {
		t.Fatal(err)
	}
	svc, _, _ = store.GetService(ctx, svc.ID)
	sink := &recordingAlertEmitter{}
	now := time.Now().UTC()
	sample := storage.HealthObservation{ServiceID: svc.ID, Protocol: "http", Revision: 5, State: "healthy"}
	var delayed []storage.HealthObservation
	for i, code := range []int{200, 503, 503, 200, 200} {
		sample.CheckedAt = now.Add(time.Duration(i-8) * time.Second)
		sample.StatusCode = code
		if code == 503 {
			sample.LastFailure, sample.Reason = sample.CheckedAt, "unexpected_status"
		} else {
			sample.LastSuccess, sample.Reason = sample.CheckedAt, ""
		}
		if i == 2 {
			sample.State, sample.ChangedAt = "unhealthy", sample.CheckedAt
		}
		if i == 4 {
			sample.State, sample.ChangedAt = "healthy", sample.CheckedAt
		}
		delayed = append(delayed, sample)
	}
	send := func(batch []storage.HealthObservation, at time.Time) bool {
		return ingestServiceHealth(ctx, store, sink, svc.EntryAgentID, batch, at)
	}
	if send(delayed, now) || len(sink.snapshot()) != 0 {
		t.Fatal("stale-only batch acknowledged or emitted events")
	}
	second := storage.HealthObservation{ServiceID: svc.ID, Backend: 1, Protocol: "http", Revision: 5, State: "unhealthy", Reason: "timeout", LastFailure: now, CheckedAt: now, ChangedAt: now}
	mixed := append(delayed, second)
	for range 2 {
		if send(mixed, now) || len(sink.snapshot()) != 1 {
			t.Fatal("partial commit lost its event or acknowledged entire batch")
		}
	}
	rows, err := store.ServiceHealthTargets(ctx, []storage.Service{svc})
	if err != nil || len(rows[svc.ID]) != 2 || !rows[svc.ID][0].CheckedAt.IsZero() || rows[svc.ID][1].State != "unhealthy" {
		t.Fatal("stale sample became current", rows, err)
	}
	sample.CheckedAt = now.Add(time.Second)
	sample.LastSuccess = sample.CheckedAt
	replay := append(mixed, sample)
	for _, at := range []time.Time{sample.CheckedAt, now.Add(time.Minute)} {
		if !send(replay, at) {
			t.Fatal("complete replay or stale duplicate not acknowledged")
		}
	}
	events := sink.snapshot()
	if len(events) != 3 || events[1].EventType != AlertEventBackendUnhealthy || events[2].EventType != AlertEventBackendRecovered || events[1].Details["event_id"] != events[2].Details["event_id"] {
		t.Fatal("replayed incident missing or duplicated", events)
	}
	future := second
	future.CheckedAt = now.Add(5 * time.Second)
	if send([]storage.HealthObservation{second, future}, now) || !send([]storage.HealthObservation{second, future}, future.CheckedAt) || len(sink.snapshot()) != 3 {
		t.Fatal("future sample was acknowledged before its time or produced a duplicate")
	}
}

func TestServiceHealthRepeatedAlertsUseStoredDedup(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite-backed delivery history")
	}
	store, vault := newTestAlertStoreAndVault(t)
	ctx := t.Context()
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }))
	defer endpoint.Close()
	alerts := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true})
	defer alerts.Close()
	_, err := alerts.CreateChannel(ctx, AlertChannelInput{Name: "monitor", Type: AlertChannelTypeWebhook, Config: map[string]any{"url": endpoint.URL}, Events: []string{AlertEventBackendUnhealthy, AlertEventBackendRecovered}})
	if err != nil {
		t.Fatal(err)
	}
	const cycles = 18
	for i := range cycles {
		change := storage.ServiceHealthTransition{Generation: "generation", AgentID: "edge", ServiceHealthTarget: storage.ServiceHealthTarget{EventID: fmt.Sprintf("failure-%d", i), StartedAt: time.Now().UTC(), HealthObservation: storage.HealthObservation{ServiceID: 42, State: "unhealthy"}}}
		for range 2 {
			alert := serviceHealthAlert(change)
			alerts.dispatchEvent(ctx, alert)
			alerts.dispatchEvent(ctx, alert)
			change.RecoveredAt, change.State = change.StartedAt.Add(time.Second), "healthy"
		}
	}
	deliveries, err := alerts.ListDeliveries(ctx, AlertDeliveryQuery{Limit: 100})
	if err != nil || len(deliveries) != 2*cycles || len(alerts.cooldownMemo) != 0 || len(alerts.inflightDedup) != 0 {
		t.Fatalf("deliveries=%d cache=%d active=%d err=%v", len(deliveries), len(alerts.cooldownMemo), len(alerts.inflightDedup), err)
	}
}

func TestServiceHealthQueueSaturationRecordsFailure(t *testing.T) {
	if testing.Short() {
		t.Skip("SQLite and blocked webhook workers")
	}
	store, vault := newTestAlertStoreAndVault(t)
	ctx := t.Context()
	svc := storage.Service{ID: 79, EntryAgentID: "a", Enabled: true, Revision: 5, Kind: "web", Entry: storage.ServiceEntryPoint{FrontendURL: "http://example.test"}, Backends: []storage.ServiceBackend{{URL: "http://private-target.example/path"}}, Options: storage.ServiceOptions{HealthCheck: testHealthPolicy()}}
	if err := store.SaveService(ctx, svc); err != nil {
		t.Fatal(err)
	}
	svc, _, _ = store.GetService(ctx, svc.ID)
	started := make(chan struct{}, alertWorkerCount)
	release := make(chan struct{})
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-release
	}))
	defer endpoint.Close()
	defer close(release)
	alerts := NewAlertService(store, vault, AlertServiceOptions{AllowPrivateTargets: true, RequestTimeout: time.Minute})
	defer alerts.Close()
	channel, err := alerts.CreateChannel(ctx, AlertChannelInput{Name: "monitor", Type: AlertChannelTypeWebhook, Config: map[string]any{"url": endpoint.URL}, Events: []string{AlertEventBackendUnhealthy, AlertEventBackendRecovered}})
	if err != nil {
		t.Fatal(err)
	}
	for i := range alertWorkerCount {
		alerts.Emit(AlertEvent{EventType: AlertEventBackendUnhealthy, TargetID: fmt.Sprint(i)})
	}
	for range alertWorkerCount {
		select {
		case <-started:
		case <-time.After(5 * time.Second):
			t.Fatal("channel did not block both workers")
		}
	}
	for range alertQueueCapacity {
		alerts.Emit(AlertEvent{EventType: AlertEventNodeOffline})
	}
	now := time.Now().UTC()
	sample := storage.HealthObservation{ServiceID: svc.ID, Protocol: "http", Revision: 5, State: "unhealthy", Reason: "unexpected_status", StatusCode: 503, CheckedAt: now, ChangedAt: now, LastFailure: now}
	ingestServiceHealth(ctx, store, alerts, "a", []storage.HealthObservation{sample}, now)
	targets, err := store.ServiceHealthTargets(ctx, []storage.Service{svc})
	if err != nil || len(targets[svc.ID]) != 1 || targets[svc.ID][0].State != "unhealthy" {
		t.Fatal(err, targets)
	}
	items, err := alerts.ListDeliveries(ctx, AlertDeliveryQuery{Status: "failed", ChannelID: channel.ID, EventType: AlertEventBackendUnhealthy})
	if err != nil || len(items) != 1 || !strings.Contains(items[0].ErrorMessage, "queue full") || !strings.HasSuffix(items[0].DedupKey, ":"+targets[svc.ID][0].EventID) || len(items[0].AffectedServices) != 1 || items[0].AffectedServices[0].ID != svc.ID {
		t.Fatal("missing delivery failure", err, items)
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
