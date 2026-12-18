package localagent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	goagentembedded "github.com/sakullla/nginx-reverse-emby/go-agent/embedded"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type recordingLocalPluginCaller struct {
	pluginID string
	name     string
	payload  json.RawMessage
	response json.RawMessage
}

func (c *recordingLocalPluginCaller) DiagnoseSnapshot(context.Context, storage.Snapshot, service.TaskEnvelope) (map[string]any, error) {
	return nil, errLocalPluginCallNotDiagnostic
}

func (c *recordingLocalPluginCaller) Call(_ context.Context, pluginID, name string, payload json.RawMessage) (json.RawMessage, error) {
	c.pluginID = pluginID
	c.name = name
	c.payload = append(json.RawMessage(nil), payload...)
	if len(c.response) == 0 {
		return payload, nil
	}
	return c.response, nil
}

type recordingTaskReporter struct {
	mu      sync.Mutex
	updates []service.TaskUpdateInput
	done    chan struct{}
}

func (r *recordingTaskReporter) RegisterSession(service.TaskSessionRegistration) error { return nil }

func (r *recordingTaskReporter) ApplyUpdate(_ context.Context, input service.TaskUpdateInput) error {
	r.mu.Lock()
	r.updates = append(r.updates, input)
	if input.State == "completed" || input.State == "failed" {
		select {
		case <-r.done:
		default:
			close(r.done)
		}
	}
	r.mu.Unlock()
	return nil
}

var errLocalPluginCallNotDiagnostic = errString("diagnostic runner is not used for plugin.call")

type errString string

func (e errString) Error() string { return string(e) }

func TestLocalTaskSessionForwardsOpaquePluginCall(t *testing.T) {
	t.Parallel()
	caller := &recordingLocalPluginCaller{response: json.RawMessage(`{"ready":true}`)}
	reporter := &recordingTaskReporter{done: make(chan struct{})}
	session := NewLocalTaskSessionWithDiagnostics("local", reporter, nil, caller)
	t.Cleanup(func() { _ = session.Close() })
	if err := session.SendTaskContext(t.Context(), service.TaskEnvelope{
		ID:   "task-1",
		Type: service.TaskTypePluginCall,
		Payload: map[string]any{
			"plugin_id": "example.plugin",
			"name":      "engine.report",
			"payload":   map[string]any{"probe": true},
		},
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-reporter.done:
	case <-time.After(2 * time.Second):
		t.Fatal("plugin.call was not reported")
	}
	if caller.name != "engine.report" || caller.pluginID != "example.plugin" {
		t.Fatalf("forwarded call = plugin=%q name=%q", caller.pluginID, caller.name)
	}
	reporter.mu.Lock()
	defer reporter.mu.Unlock()
	if len(reporter.updates) == 0 || reporter.updates[len(reporter.updates)-1].State != "completed" {
		t.Fatalf("updates = %+v", reporter.updates)
	}
	payload, _ := reporter.updates[len(reporter.updates)-1].Result["payload"].(json.RawMessage)
	if string(payload) != `{"ready":true}` {
		t.Fatalf("result payload = %#v", reporter.updates[len(reporter.updates)-1].Result["payload"])
	}
}

func TestLocalTaskSessionPluginCallFailClosedWithoutCaller(t *testing.T) {
	t.Parallel()
	reporter := &recordingTaskReporter{done: make(chan struct{})}
	session := NewLocalTaskSessionWithDiagnostics("local", reporter, nil, nil)
	t.Cleanup(func() { _ = session.Close() })
	if err := session.SendTaskContext(t.Context(), service.TaskEnvelope{
		ID:      "task-1",
		Type:    service.TaskTypePluginCall,
		Payload: map[string]any{"plugin_id": "example.plugin", "name": "engine.report"},
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-reporter.done:
	case <-time.After(2 * time.Second):
		t.Fatal("plugin.call was not reported")
	}
	reporter.mu.Lock()
	defer reporter.mu.Unlock()
	if len(reporter.updates) == 0 || reporter.updates[len(reporter.updates)-1].State != "failed" {
		t.Fatalf("updates = %+v", reporter.updates)
	}
}

func TestLocalTaskSessionPolicyStateEmbeddedFallbackAndValidation(t *testing.T) {
	t.Parallel()
	tasks := service.NewTaskService(service.TaskServiceConfig{})
	t.Cleanup(func() { _ = tasks.Close() })

	session := NewLocalTaskSession("local", tasks, nil)
	t.Cleanup(func() { _ = session.Close() })
	if err := session.Register(); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	// List through real go-agent/embedded fallback succeeds and decodes cleanly.
	listRaw, err := tasks.DispatchAgentTask(t.Context(), "local", service.TaskTypePolicyStateList, map[string]any{
		"instance_id": "waf-local-1",
		"prefix":      pluginsdk.PolicyStateManageAllowedKeyPrefix,
		"limit":       50,
	})
	if err != nil {
		t.Fatalf("DispatchAgentTask(policy.state.list) error = %v", err)
	}
	encoded, err := json.Marshal(listRaw)
	if err != nil {
		t.Fatal(err)
	}
	var listResp pluginsdk.PolicyStateManageResponse
	dec := json.NewDecoder(bytes.NewReader(encoded))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&listResp); err != nil {
		t.Fatalf("decode PolicyStateManageResponse error = %v raw=%s", err, encoded)
	}
	if err := listResp.Validate(); err != nil {
		t.Fatalf("PolicyStateManageResponse.Validate() error = %v", err)
	}

	// Delete through real go-agent/embedded fallback succeeds (returns deleted=false for absent key).
	delRaw, err := tasks.DispatchAgentTask(t.Context(), "local", service.TaskTypePolicyStateDelete, map[string]any{
		"instance_id": "waf-local-1",
		"key":         "waf:ban:http:1:198.51.100.10",
	})
	if err != nil {
		t.Fatalf("DispatchAgentTask(policy.state.delete) error = %v", err)
	}
	if delRaw["deleted"] != false {
		t.Fatalf("delete result = %+v, want deleted=false", delRaw)
	}

	// Reject non-waf:ban: prefix, bare delete key, missing instance_id, and over-limit through real embedded validation.
	for _, tc := range []struct {
		name     string
		taskType string
		payload  map[string]any
	}{
		{
			name:     "non-waf-ban prefix",
			taskType: service.TaskTypePolicyStateList,
			payload:  map[string]any{"instance_id": "waf-local-1", "prefix": "waf:q:"},
		},
		{
			name:     "bare waf-ban delete key",
			taskType: service.TaskTypePolicyStateDelete,
			payload:  map[string]any{"instance_id": "waf-local-1", "key": "waf:ban:"},
		},
		{
			name:     "missing instance_id",
			taskType: service.TaskTypePolicyStateList,
			payload:  map[string]any{"prefix": "waf:ban:"},
		},
		{
			name:     "limit over max",
			taskType: service.TaskTypePolicyStateList,
			payload:  map[string]any{"instance_id": "waf-local-1", "prefix": "waf:ban:", "limit": 201},
		},
	} {
		if _, err := tasks.DispatchAgentTask(t.Context(), "local", tc.taskType, tc.payload); err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
	}
}

type fakeEmbeddedPolicyStateRuntime struct {
	mu      sync.Mutex
	entries map[string]map[string]pluginsdk.PolicyStateEntry
}

func (f *fakeEmbeddedPolicyStateRuntime) Run(context.Context) error     { return nil }
func (f *fakeEmbeddedPolicyStateRuntime) SyncNow(context.Context) error { return nil }
func (f *fakeEmbeddedPolicyStateRuntime) ApplyRevision(context.Context, goagentembedded.Snapshot) error {
	return nil
}
func (f *fakeEmbeddedPolicyStateRuntime) ApplyRevisionWithDrainTimeout(context.Context, goagentembedded.Snapshot, time.Duration) error {
	return nil
}
func (f *fakeEmbeddedPolicyStateRuntime) DiagnoseSnapshot(context.Context, goagentembedded.Snapshot, goagentembedded.DiagnosticRequest) (map[string]any, error) {
	return nil, errors.New("not diagnostic")
}

func (f *fakeEmbeddedPolicyStateRuntime) HandlePolicyStateTask(_ context.Context, taskType string, payload map[string]any) (map[string]any, error) {
	instanceID, _ := payload["instance_id"].(string)
	if err := pluginsdk.ValidatePolicyIdentity(instanceID); err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	ns := f.entries[instanceID]
	switch taskType {
	case goagentembedded.TaskTypePolicyStateList:
		prefix, _ := payload["prefix"].(string)
		if !strings.HasPrefix(prefix, pluginsdk.PolicyStateManageAllowedKeyPrefix) {
			return nil, errors.New("prefix must start with waf:ban:")
		}
		out := make([]pluginsdk.PolicyStateEntry, 0)
		for k, entry := range ns {
			if strings.HasPrefix(k, prefix) {
				out = append(out, entry)
			}
		}
		return map[string]any{"entries": out, "truncated": false}, nil
	case goagentembedded.TaskTypePolicyStateDelete:
		key, _ := payload["key"].(string)
		if !strings.HasPrefix(key, pluginsdk.PolicyStateManageAllowedKeyPrefix) || len(key) == len(pluginsdk.PolicyStateManageAllowedKeyPrefix) {
			return nil, errors.New("invalid delete key")
		}
		if _, ok := ns[key]; ok {
			delete(ns, key)
			return map[string]any{"deleted": true}, nil
		}
		return map[string]any{"deleted": false}, nil
	default:
		return nil, errors.New("unsupported task type")
	}
}

func TestLocalTaskSessionPolicyStateRuntimeDelegationAndInstanceIsolation(t *testing.T) {
	t.Parallel()
	embeddedFake := &fakeEmbeddedPolicyStateRuntime{
		entries: map[string]map[string]pluginsdk.PolicyStateEntry{
			"waf-inst-a": {
				"waf:ban:http:1:198.51.100.1": {Key: "waf:ban:http:1:198.51.100.1", Value: []byte(`{"level":1}`), TTLMs: 30000},
				"waf:q:s:1:198.51.100.1":      {Key: "waf:q:s:1:198.51.100.1", Value: []byte(`qps`), TTLMs: 1000},
			},
			"waf-inst-b": {
				"waf:ban:http:2:203.0.113.9": {Key: "waf:ban:http:2:203.0.113.9", Value: []byte(`{"level":2}`), TTLMs: 60000},
			},
		},
	}
	rt := &Runtime{runtime: embeddedFake, agentID: "local"}

	tasks := service.NewTaskService(service.TaskServiceConfig{})
	t.Cleanup(func() { _ = tasks.Close() })

	session := NewLocalTaskSessionWithDiagnostics("local", tasks, nil, rt)
	t.Cleanup(func() { _ = session.Close() })
	if err := session.Register(); err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	// List for waf-inst-a returns only its waf:ban: entry (neither waf:q: nor waf-inst-b).
	rawList, err := tasks.DispatchAgentTask(t.Context(), "local", service.TaskTypePolicyStateList, map[string]any{
		"instance_id": "waf-inst-a",
		"prefix":      "waf:ban:",
		"limit":       50,
	})
	if err != nil {
		t.Fatalf("DispatchAgentTask(list inst-a) error = %v", err)
	}
	encoded, err := json.Marshal(rawList)
	if err != nil {
		t.Fatal(err)
	}
	var resp pluginsdk.PolicyStateManageResponse
	if err := json.Unmarshal(encoded, &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Entries) != 1 || resp.Entries[0].Key != "waf:ban:http:1:198.51.100.1" || string(resp.Entries[0].Value) != `{"level":1}` || resp.Entries[0].TTLMs != 30000 {
		t.Fatalf("inst-a list = %+v", resp)
	}

	// Deleting waf-inst-b's key under waf-inst-a does NOT delete waf-inst-b's entry.
	foreignDel, err := tasks.DispatchAgentTask(t.Context(), "local", service.TaskTypePolicyStateDelete, map[string]any{
		"instance_id": "waf-inst-a",
		"key":         "waf:ban:http:2:203.0.113.9",
	})
	if err != nil {
		t.Fatalf("DispatchAgentTask(delete foreign) error = %v", err)
	}
	if foreignDel["deleted"] != false {
		t.Fatalf("foreign delete = %+v, want deleted=false", foreignDel)
	}

	// Deleting waf-inst-a's own key succeeds and leaves waf-inst-b intact.
	ownDel, err := tasks.DispatchAgentTask(t.Context(), "local", service.TaskTypePolicyStateDelete, map[string]any{
		"instance_id": "waf-inst-a",
		"key":         "waf:ban:http:1:198.51.100.1",
	})
	if err != nil {
		t.Fatalf("DispatchAgentTask(delete own) error = %v", err)
	}
	if ownDel["deleted"] != true {
		t.Fatalf("own delete = %+v, want deleted=true", ownDel)
	}

	afterListA, err := tasks.DispatchAgentTask(t.Context(), "local", service.TaskTypePolicyStateList, map[string]any{
		"instance_id": "waf-inst-a",
		"prefix":      "waf:ban:",
	})
	if err != nil {
		t.Fatal(err)
	}
	encodedA, _ := json.Marshal(afterListA)
	var respA pluginsdk.PolicyStateManageResponse
	if err := json.Unmarshal(encodedA, &respA); err != nil {
		t.Fatal(err)
	}
	if len(respA.Entries) != 0 {
		t.Fatalf("inst-a after delete = %+v, want empty", respA)
	}

	afterListB, err := tasks.DispatchAgentTask(t.Context(), "local", service.TaskTypePolicyStateList, map[string]any{
		"instance_id": "waf-inst-b",
		"prefix":      "waf:ban:",
	})
	if err != nil {
		t.Fatal(err)
	}
	encodedB, _ := json.Marshal(afterListB)
	var respB pluginsdk.PolicyStateManageResponse
	if err := json.Unmarshal(encodedB, &respB); err != nil {
		t.Fatal(err)
	}
	if len(respB.Entries) != 1 || respB.Entries[0].Key != "waf:ban:http:2:203.0.113.9" {
		t.Fatalf("inst-b unexpectedly modified: %+v", respB)
	}

	// Nil *Runtime still delegates to embedded fallback without panicking.
	var nilRuntime *Runtime
	if _, err := nilRuntime.HandlePolicyStateTask(t.Context(), service.TaskTypePolicyStateList, map[string]any{
		"instance_id": "waf-inst-a",
		"prefix":      "waf:ban:",
	}); err != nil {
		t.Fatalf("nil Runtime.HandlePolicyStateTask() error = %v", err)
	}
}
