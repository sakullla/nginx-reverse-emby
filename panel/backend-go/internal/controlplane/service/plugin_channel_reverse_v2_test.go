package service

import (
	"context"
	"encoding/json"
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
	store, err := newServiceSQLiteStore(t, t.TempDir())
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
