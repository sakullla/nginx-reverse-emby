package service

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type recordedV2Task struct {
	agentID  string
	taskType string
	payload  map[string]any
}

type fakeV2ChannelDispatcher struct {
	mu      sync.Mutex
	results map[string]map[string]any
	tasks   []recordedV2Task
}

func (f *fakeV2ChannelDispatcher) DispatchAgentTask(_ context.Context, agentID, taskType string, payload map[string]any) (map[string]any, error) {
	f.mu.Lock()
	f.tasks = append(f.tasks, recordedV2Task{agentID: agentID, taskType: taskType, payload: payload})
	res, ok := f.results[agentID+"/"+taskType]
	f.mu.Unlock()
	if ok {
		return res, nil
	}
	return map[string]any{"session_id": payload["session_id"], "state": pluginsdk.ChannelReverseStateOffline}, nil
}

func newV2ChannelFixture(t *testing.T, entryCaps, exitCaps string) (*PluginCapabilityManager, *fakeV2ChannelDispatcher, pluginhost.Candidate) {
	t.Helper()
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	for _, row := range []storage.AgentRow{
		{ID: "entry-a", Name: "entry", CapabilitiesJSON: entryCaps},
		{ID: "exit-b", Name: "exit", CapabilitiesJSON: exitCaps},
	} {
		if err := store.SaveAgent(t.Context(), row); err != nil {
			t.Fatal(err)
		}
	}
	manager := &PluginCapabilityManager{store: store}
	dispatcher := &fakeV2ChannelDispatcher{results: map[string]map[string]any{
		"entry-a/" + TaskTypeChannelEnsure: {
			"session_id":      "channel/entry-a/exit-b",
			"state":           pluginsdk.ChannelReverseStateOnline,
			"ingress_address": "127.0.0.1:5000",
			"bridge_address":  "127.0.0.1:6000",
		},
		"exit-b/" + TaskTypeChannelEnsure: {
			"session_id": "channel/entry-a/exit-b",
			"state":      pluginsdk.ChannelReverseStateOnline,
		},
	}}
	manager.SetChannelTaskDispatcher(dispatcher)
	candidate := pluginhost.Candidate{
		Identity:        pluginhost.Identity{PluginID: "reverse-l4", Generation: "gen-1"},
		InstanceID:      "inst-1",
		ResourceGroupID: "default",
		Grants:          []string{pluginsdk.PermissionChannelReverse},
	}
	return manager, dispatcher, candidate
}

func callChannelReverse(t *testing.T, manager *PluginCapabilityManager, candidate pluginhost.Candidate, opID string, req pluginsdk.ChannelReverseRequest) pluginsdk.HostRuntimeResponse {
	t.Helper()
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	return manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
		Operation:   pluginsdk.HostRuntimeChannelReverse,
		OperationID: opID,
		Payload:     raw,
	})
}

func TestChannelReverseV2MultiBackendAndLegacyFailClosed(t *testing.T) {
	// 1. V2 exit agent accepts multi-backend + load_balancing_strategy
	manager, dispatcher, candidate := newV2ChannelFixture(t, `["channel.reverse.v2"]`, `["channel.reverse.v2"]`)
	resp := callChannelReverse(t, manager, candidate, "op-multi-ok", pluginsdk.ChannelReverseRequest{
		Action:       pluginsdk.ChannelReverseActionEnsure,
		EntryAgentID: "entry-a",
		ExitAgentID:  "exit-b",
		Protocol:     pluginsdk.L4RuleProtocolTCP,
		Backends: []pluginsdk.ChannelReverseBackend{
			{Host: "127.0.0.1", Port: 8080},
			{Host: "127.0.0.1", Port: 8081},
		},
		LoadBalancingStrategy: pluginsdk.ChannelReverseLBStrategyFailover,
	})
	if resp.Error != nil {
		t.Fatalf("v2 multi-backend ensure failed: %+v", resp.Error)
	}
	foundExit := false
	for _, task := range dispatcher.tasks {
		if task.agentID == "exit-b" && task.taskType == TaskTypeChannelEnsure {
			foundExit = true
			if task.payload["load_balancing_strategy"] != "failover" {
				t.Fatalf("exit payload missing strategy: %#v", task.payload)
			}
			backends, ok := task.payload["backends"].([]string)
			if !ok || len(backends) != 2 {
				t.Fatalf("exit payload backends = %#v", task.payload["backends"])
			}
		}
	}
	if !foundExit {
		t.Fatal("expected exit channel.ensure dispatch")
	}

	// 2. Legacy exit agent (without channel.reverse.v2) fails closed for multi-backend
	legacyMgr, legacyDisp, legacyCand := newV2ChannelFixture(t, `["l4"]`, `["l4"]`)
	legacyResp := callChannelReverse(t, legacyMgr, legacyCand, "op-multi-legacy", pluginsdk.ChannelReverseRequest{
		Action:       pluginsdk.ChannelReverseActionEnsure,
		EntryAgentID: "entry-a",
		ExitAgentID:  "exit-b",
		Protocol:     pluginsdk.L4RuleProtocolTCP,
		Backends: []pluginsdk.ChannelReverseBackend{
			{Host: "127.0.0.1", Port: 8080},
			{Host: "127.0.0.1", Port: 8081},
		},
	})
	if legacyResp.Error == nil || legacyResp.Error.Code != pluginsdk.ErrorInvalidArgument {
		t.Fatalf("expected ErrorInvalidArgument for legacy multi-backend, got %+v", legacyResp)
	}
	if len(legacyDisp.tasks) != 0 {
		t.Fatalf("legacy agent should not receive tasks on fail-closed multi-backend, got %d", len(legacyDisp.tasks))
	}

	// 3. Single backend on legacy exit agent succeeds with zero unknown fields,
	// even if a default load_balancing_strategy was supplied.
	singleResp := callChannelReverse(t, legacyMgr, legacyCand, "op-single-legacy", pluginsdk.ChannelReverseRequest{
		Action:                pluginsdk.ChannelReverseActionEnsure,
		EntryAgentID:          "entry-a",
		ExitAgentID:           "exit-b",
		Protocol:              pluginsdk.L4RuleProtocolTCP,
		BackendHost:           "127.0.0.1",
		BackendPort:           8080,
		LoadBalancingStrategy: pluginsdk.ChannelReverseLBStrategyFailover,
	})
	if singleResp.Error != nil {
		t.Fatalf("single backend on legacy agent failed: %+v", singleResp.Error)
	}
	for _, task := range legacyDisp.tasks {
		if task.agentID == "exit-b" && task.taskType == TaskTypeChannelEnsure {
			if _, hasBackends := task.payload["backends"]; hasBackends {
				t.Fatalf("legacy exit payload must not include unknown backends field: %#v", task.payload)
			}
			if _, hasLB := task.payload["load_balancing_strategy"]; hasLB {
				t.Fatalf("legacy exit payload must not include unknown load_balancing_strategy field: %#v", task.payload)
			}
		}
	}
}

func TestChannelReverseStatusBackwardCompatAndTelemetryNegotiation(t *testing.T) {
	manager, dispatcher, candidate := newV2ChannelFixture(t, `["channel.reverse.v2"]`, `["channel.reverse.v2"]`)
	dispatcher.results["entry-a/"+TaskTypeChannelStatus] = map[string]any{
		"session_id":     "channel/entry-a/exit-b",
		"state":          pluginsdk.ChannelReverseStateOnline,
		"bridge_address": "127.0.0.1:6000",
		"telemetry": map[string]any{
			"active_connections": float64(4),
			"bytes_in":           float64(1024),
			"bytes_out":          float64(2048),
			"last_active_at":     "2026-12-19T09:00:00Z",
		},
	}
	dispatcher.results["exit-b/"+TaskTypeChannelStatus] = map[string]any{
		"session_id": "channel/entry-a/exit-b",
		"state":      pluginsdk.ChannelReverseStateOnline,
		"telemetry": map[string]any{
			"rtt_ms": float64(15),
		},
		"backend_health": map[string]any{
			"reachable":      true,
			"latency_ms":     float64(3),
			"checked_at":     "2026-12-19T09:00:00Z",
			"active_backend": "127.0.0.1:8080",
		},
	}

	// 1. Old plugin (IncludeTelemetry=false): must omit telemetry/backend_health/capabilities
	// so old SDK DisallowUnknownFields decoding never breaks.
	legacyResp := callChannelReverse(t, manager, candidate, "", pluginsdk.ChannelReverseRequest{
		Action:     pluginsdk.ChannelReverseActionStatus,
		SessionRef: "channel/entry-a/exit-b",
	})
	if legacyResp.Error != nil {
		t.Fatalf("legacy status failed: %+v", legacyResp.Error)
	}
	type oldPluginChannelResp struct {
		SessionRef string `json:"session_ref"`
		State      string `json:"state"`
		BridgeHost string `json:"bridge_host,omitempty"`
		BridgePort int    `json:"bridge_port,omitempty"`
		LastError  string `json:"last_error,omitempty"`
	}
	dec := json.NewDecoder(bytes.NewReader(legacyResp.Payload))
	dec.DisallowUnknownFields()
	var oldDecoded oldPluginChannelResp
	if err := dec.Decode(&oldDecoded); err != nil {
		t.Fatalf("legacy plugin DisallowUnknownFields decode failed: %v (payload=%s)", err, string(legacyResp.Payload))
	}

	// 2. New plugin (IncludeTelemetry=true): receives aggregated telemetry, health, and capabilities
	newResp := callChannelReverse(t, manager, candidate, "", pluginsdk.ChannelReverseRequest{
		Action:           pluginsdk.ChannelReverseActionStatus,
		SessionRef:       "channel/entry-a/exit-b",
		IncludeTelemetry: true,
	})
	if newResp.Error != nil {
		t.Fatalf("telemetry status failed: %+v", newResp.Error)
	}
	var decoded pluginsdk.ChannelReverseResponse
	if err := json.Unmarshal(newResp.Payload, &decoded); err != nil {
		t.Fatalf("decode new status: %v", err)
	}
	if err := decoded.Validate(); err != nil {
		t.Fatalf("validate new status: %v", err)
	}
	if decoded.Telemetry == nil || decoded.Telemetry.ActiveConnections != 4 || decoded.Telemetry.BytesIn != 1024 || decoded.Telemetry.BytesOut != 2048 || decoded.Telemetry.RTTMS != 15 {
		t.Fatalf("unexpected telemetry: %+v", decoded.Telemetry)
	}
	if decoded.BackendHealth == nil || !decoded.BackendHealth.Reachable || decoded.BackendHealth.ActiveBackend != "127.0.0.1:8080" {
		t.Fatalf("unexpected backend_health: %+v", decoded.BackendHealth)
	}
	if decoded.Capabilities == nil || !decoded.Capabilities.Telemetry || !decoded.Capabilities.Probe || !decoded.Capabilities.MultiBackend {
		t.Fatalf("unexpected capabilities: %+v", decoded.Capabilities)
	}
}

func TestChannelReverseProbeV2AndLegacyFallback(t *testing.T) {
	// 1. V2 exit agent executes channel.probe without requiring OperationID
	manager, dispatcher, candidate := newV2ChannelFixture(t, `["channel.reverse.v2"]`, `["channel.reverse.v2"]`)
	dispatcher.results["exit-b/"+TaskTypeChannelProbe] = map[string]any{
		"session_id": "channel/entry-a/exit-b",
		"state":      pluginsdk.ChannelReverseStateOnline,
		"backend_health": map[string]any{
			"reachable":      true,
			"latency_ms":     float64(6),
			"checked_at":     "2026-12-19T09:05:00Z",
			"active_backend": "127.0.0.1:8080",
		},
	}
	resp := callChannelReverse(t, manager, candidate, "", pluginsdk.ChannelReverseRequest{
		Action:     pluginsdk.ChannelReverseActionProbe,
		SessionRef: "channel/entry-a/exit-b",
	})
	if resp.Error != nil {
		t.Fatalf("v2 probe failed: %+v", resp.Error)
	}
	var parsed pluginsdk.ChannelReverseResponse
	if err := json.Unmarshal(resp.Payload, &parsed); err != nil {
		t.Fatal(err)
	}
	if parsed.BackendHealth == nil || !parsed.BackendHealth.Reachable || parsed.BackendHealth.LatencyMS != 6 {
		t.Fatalf("unexpected v2 probe health: %+v", parsed.BackendHealth)
	}

	// 2. Legacy exit agent with TCP target falls back to probe_backend_reachability
	legacyMgr, legacyDisp, legacyCand := newV2ChannelFixture(t, `["l4"]`, `["l4"]`)
	legacyDisp.results["exit-b/"+TaskTypeChannelStatus] = map[string]any{
		"session_id": "channel/entry-a/exit-b",
		"state":      pluginsdk.ChannelReverseStateOnline,
	}
	legacyDisp.results["exit-b/"+TaskTypeProbeBackendReachability] = map[string]any{
		"status":     "connected",
		"latency_ms": float64(9),
	}
	fallbackResp := callChannelReverse(t, legacyMgr, legacyCand, "", pluginsdk.ChannelReverseRequest{
		Action:      pluginsdk.ChannelReverseActionProbe,
		SessionRef:  "channel/entry-a/exit-b",
		Protocol:    pluginsdk.L4RuleProtocolTCP,
		BackendHost: "127.0.0.1",
		BackendPort: 8080,
	})
	if fallbackResp.Error != nil {
		t.Fatalf("legacy tcp fallback probe failed: %+v", fallbackResp.Error)
	}
	var fallbackTask *recordedV2Task
	for i := range legacyDisp.tasks {
		if legacyDisp.tasks[i].agentID == "exit-b" && legacyDisp.tasks[i].taskType == TaskTypeProbeBackendReachability {
			fallbackTask = &legacyDisp.tasks[i]
			break
		}
	}
	if fallbackTask == nil {
		t.Fatal("expected legacy fallback probe to dispatch probe_backend_reachability")
	}
	if fallbackTask.payload["mode"] != "tcp" || fallbackTask.payload["target_url"] != "127.0.0.1:8080" {
		t.Fatalf("unexpected legacy fallback probe payload: %#v", fallbackTask.payload)
	}
	if _, hasOldKey := fallbackTask.payload["target"]; hasOldKey {
		t.Fatalf("legacy fallback probe payload must not use deprecated 'target' key: %#v", fallbackTask.payload)
	}
	var fbParsed pluginsdk.ChannelReverseResponse
	if err := json.Unmarshal(fallbackResp.Payload, &fbParsed); err != nil {
		t.Fatal(err)
	}
	if fbParsed.BackendHealth == nil || !fbParsed.BackendHealth.Reachable || fbParsed.BackendHealth.LatencyMS != 9 {
		t.Fatalf("unexpected fallback probe health: %+v", fbParsed.BackendHealth)
	}

	// 3. Legacy exit agent with UDP degrades gracefully (supported=false)
	udpResp := callChannelReverse(t, legacyMgr, legacyCand, "", pluginsdk.ChannelReverseRequest{
		Action:      pluginsdk.ChannelReverseActionProbe,
		SessionRef:  "channel/entry-a/exit-b",
		Protocol:    pluginsdk.L4RuleProtocolUDP,
		BackendHost: "127.0.0.1",
		BackendPort: 5353,
	})
	if udpResp.Error != nil {
		t.Fatalf("legacy udp probe should degrade cleanly, got error: %+v", udpResp.Error)
	}
	var udpParsed pluginsdk.ChannelReverseResponse
	if err := json.Unmarshal(udpResp.Payload, &udpParsed); err != nil {
		t.Fatal(err)
	}
	if udpParsed.BackendHealth == nil || udpParsed.BackendHealth.Supported == nil || *udpParsed.BackendHealth.Supported {
		t.Fatalf("expected supported=false for legacy UDP probe, got %+v", udpParsed.BackendHealth)
	}
	if !strings.Contains(udpParsed.BackendHealth.Error, "not support") {
		t.Fatalf("unexpected legacy UDP probe error: %q", udpParsed.BackendHealth.Error)
	}
}
