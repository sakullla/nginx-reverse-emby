package control

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/go-agent/internal/plugins/hostapi"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type atomicStateTaskManager struct {
	state *hostapi.AtomicState
}

func (m *atomicStateTaskManager) ListPolicyState(instanceID, prefix string, limit int) ([]hostapi.AtomicStateEntry, bool, error) {
	entries, truncated := m.state.ListByPrefix(instanceID, prefix, limit)
	return entries, truncated, nil
}

func (m *atomicStateTaskManager) DeletePolicyState(instanceID, key string) (bool, error) {
	return m.state.Delete(instanceID, key), nil
}

func TestHandlePolicyStateTaskListAndDeleteWireContractAndIsolation(t *testing.T) {
	state, err := hostapi.NewAtomicState(hostapi.AtomicStateLimits{
		TotalEntries: 64, NamespaceEntries: 32, TotalBytes: 4096, NamespaceBytes: 2048, KeyBytes: 256, ValueBytes: 4096,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := state.CompareAndSwapValue("waf-inst-1", "waf:ban:entry-1:198.51.100.1", false, nil, []byte(`{"level":2}`), 45*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := state.CompareAndSwapValue("waf-inst-1", "waf:ban:entry-1:198.51.100.2", false, nil, []byte(`{"level":1}`), 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := state.CompareAndSwapValue("waf-inst-1", "waf:q:s:1:198.51.100.1", false, nil, []byte("qps"), 30*time.Second); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := state.CompareAndSwapValue("waf-inst-2", "waf:ban:entry-9:203.0.113.5", false, nil, []byte(`{"level":3}`), 60*time.Second); err != nil {
		t.Fatal(err)
	}

	manager := &atomicStateTaskManager{state: state}

	// 1. policy.state.list returns exact pluginsdk.PolicyStateManageResponse wire shape.
	listResult, err := HandlePolicyStateTask(t.Context(), manager, TaskMessage{
		TaskID:   "task-list-1",
		TaskType: TaskTypePolicyStateList,
		RawPayload: map[string]any{
			"instance_id": "waf-inst-1",
			"action":      pluginsdk.PolicyStateManageActionList,
			"prefix":      "waf:ban:",
			"limit":       1,
		},
	})
	if err != nil {
		t.Fatalf("HandlePolicyStateTask(list) error = %v", err)
	}
	encoded, err := json.Marshal(listResult)
	if err != nil {
		t.Fatal(err)
	}
	var decodedList pluginsdk.PolicyStateManageResponse
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decodedList); err != nil {
		t.Fatalf("decode into pluginsdk.PolicyStateManageResponse failed: %v raw=%s", err, encoded)
	}
	if err := decodedList.Validate(); err != nil {
		t.Fatalf("PolicyStateManageResponse.Validate() error = %v", err)
	}
	if !decodedList.Truncated || len(decodedList.Entries) != 1 || decodedList.Entries[0].Key != "waf:ban:entry-1:198.51.100.1" || string(decodedList.Entries[0].Value) != `{"level":2}` || decodedList.Entries[0].TTLMs == 0 {
		t.Fatalf("decodedList = %+v", decodedList)
	}

	// 2. policy.state.delete deletes only within calling instance_id namespace.
	delForeignResult, err := HandlePolicyStateTask(t.Context(), manager, TaskMessage{
		TaskID:   "task-del-foreign",
		TaskType: TaskTypePolicyStateDelete,
		RawPayload: map[string]any{
			"instance_id": "waf-inst-1",
			"action":      pluginsdk.PolicyStateManageActionDelete,
			"key":         "waf:ban:entry-9:203.0.113.5",
		},
	})
	if err != nil {
		t.Fatalf("HandlePolicyStateTask(delete foreign) error = %v", err)
	}
	if delForeignResult["deleted"] != false {
		t.Fatalf("foreign delete result = %+v, want deleted=false", delForeignResult)
	}

	delResult, err := HandlePolicyStateTask(t.Context(), manager, TaskMessage{
		TaskID:   "task-del-1",
		TaskType: TaskTypePolicyStateDelete,
		RawPayload: map[string]any{
			"instance_id": "waf-inst-1",
			"action":      pluginsdk.PolicyStateManageActionDelete,
			"key":         "waf:ban:entry-1:198.51.100.1",
		},
	})
	if err != nil {
		t.Fatalf("HandlePolicyStateTask(delete) error = %v", err)
	}
	delEncoded, err := json.Marshal(delResult)
	if err != nil {
		t.Fatal(err)
	}
	var decodedDel pluginsdk.PolicyStateManageResponse
	delDecoder := json.NewDecoder(bytes.NewReader(delEncoded))
	delDecoder.DisallowUnknownFields()
	if err := delDecoder.Decode(&decodedDel); err != nil {
		t.Fatalf("decode delete into pluginsdk.PolicyStateManageResponse failed: %v", err)
	}
	if !decodedDel.Deleted {
		t.Fatalf("decodedDel = %+v, want deleted=true", decodedDel)
	}
	if _, found := state.Get("waf-inst-2", "waf:ban:entry-9:203.0.113.5"); !found {
		t.Fatal("foreign instance ban entry was unexpectedly removed")
	}

	// 3. Reject invalid requests (non-waf:ban: prefix/key, bare prefix on delete, limit > 200, unknown fields, mismatched action).
	invalidCases := []TaskMessage{
		{TaskType: TaskTypePolicyStateList, RawPayload: map[string]any{"instance_id": "waf-inst-1", "prefix": "waf:q:"}},
		{TaskType: TaskTypePolicyStateList, RawPayload: map[string]any{"instance_id": "waf-inst-1", "prefix": ""}},
		{TaskType: TaskTypePolicyStateList, RawPayload: map[string]any{"instance_id": "waf-inst-1", "prefix": "waf:ban:", "limit": 201}},
		{TaskType: TaskTypePolicyStateList, RawPayload: map[string]any{"instance_id": "waf-inst-1", "prefix": "waf:ban:", "key": "waf:ban:x"}},
		{TaskType: TaskTypePolicyStateList, RawPayload: map[string]any{"instance_id": "waf-inst-1", "action": "delete", "prefix": "waf:ban:"}},
		{TaskType: TaskTypePolicyStateList, RawPayload: map[string]any{"instance_id": "", "prefix": "waf:ban:"}},
		{TaskType: TaskTypePolicyStateList, RawPayload: map[string]any{"instance_id": "waf-inst-1", "prefix": "waf:ban:", "extra": true}},
		{TaskType: TaskTypePolicyStateDelete, RawPayload: map[string]any{"instance_id": "waf-inst-1", "key": "waf:ban:"}},
		{TaskType: TaskTypePolicyStateDelete, RawPayload: map[string]any{"instance_id": "waf-inst-1", "key": "waf:q:s:1:198.51.100.1"}},
		{TaskType: TaskTypePolicyStateDelete, RawPayload: map[string]any{"instance_id": "waf-inst-1", "key": "waf:ban:x", "prefix": "waf:ban:"}},
		{TaskType: TaskTypePolicyStateDelete, RawPayload: map[string]any{"instance_id": "waf-inst-1", "action": "list", "key": "waf:ban:x"}},
	}
	for index, tc := range invalidCases {
		if _, err := HandlePolicyStateTask(t.Context(), manager, tc); err == nil {
			t.Fatalf("invalid case %d (%+v) was accepted", index, tc)
		}
	}
	if _, err := HandlePolicyStateTask(t.Context(), nil, TaskMessage{
		TaskType:   TaskTypePolicyStateList,
		RawPayload: map[string]any{"instance_id": "waf-inst-1", "prefix": "waf:ban:"},
	}); err == nil {
		t.Fatal("nil manager was accepted")
	}
}

func TestTaskClientDispatchesPolicyStateTasks(t *testing.T) {
	state, err := hostapi.NewAtomicState(hostapi.AtomicStateLimits{
		TotalEntries: 16, NamespaceEntries: 8, TotalBytes: 2048, NamespaceBytes: 1024, KeyBytes: 256, ValueBytes: 4096,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := state.CompareAndSwapValue("waf-1", "waf:ban:e1:198.51.100.8", false, nil, []byte("ban"), 60*time.Second); err != nil {
		t.Fatal(err)
	}
	client := NewTaskClient(TaskClientConfig{
		AgentID:            "edge-1",
		PolicyStateManager: &atomicStateTaskManager{state: state},
	})
	var updates []map[string]any
	recordUpdate := func(_ context.Context, _ string, payload map[string]any) error {
		updates = append(updates, payload)
		return nil
	}
	if err := client.handleTaskMessage(t.Context(), TaskMessage{
		TaskID:   "t-list",
		TaskType: TaskTypePolicyStateList,
		RawPayload: map[string]any{
			"instance_id": "waf-1",
			"prefix":      "waf:ban:",
			"limit":       50,
		},
	}, recordUpdate); err != nil {
		t.Fatalf("handleTaskMessage(list) error = %v", err)
	}
	if len(updates) != 2 || updates[1]["state"] != "completed" {
		t.Fatalf("list updates = %+v", updates)
	}
	resultMap, ok := updates[1]["result"].(map[string]any)
	if !ok {
		t.Fatalf("result type = %T", updates[1]["result"])
	}
	encoded, err := json.Marshal(resultMap)
	if err != nil {
		t.Fatal(err)
	}
	var resp pluginsdk.PolicyStateManageResponse
	if err := json.Unmarshal(encoded, &resp); err != nil || len(resp.Entries) != 1 || resp.Entries[0].Key != "waf:ban:e1:198.51.100.8" {
		t.Fatalf("task client list response = %+v err=%v", resp, err)
	}

	updates = nil
	if err := client.handleTaskMessage(t.Context(), TaskMessage{
		TaskID:   "t-del",
		TaskType: TaskTypePolicyStateDelete,
		RawPayload: map[string]any{
			"instance_id": "waf-1",
			"key":         "waf:ban:e1:198.51.100.8",
		},
	}, recordUpdate); err != nil {
		t.Fatalf("handleTaskMessage(delete) error = %v", err)
	}
	if len(updates) != 2 || updates[1]["state"] != "completed" {
		t.Fatalf("delete updates = %+v", updates)
	}
	if delMap, ok := updates[1]["result"].(map[string]any); !ok || delMap["deleted"] != true {
		t.Fatalf("delete result = %+v", updates[1]["result"])
	}
}
