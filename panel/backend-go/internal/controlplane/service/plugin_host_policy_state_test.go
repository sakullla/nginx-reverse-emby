//go:build !integration

package service

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

type policyStateTestSession struct {
	svc     *TaskService
	agentID string
	handler func(TaskEnvelope) (string, map[string]any, string)
	last    TaskEnvelope
	calls   int
}

func (s *policyStateTestSession) SendTask(envelope TaskEnvelope) error {
	s.last = envelope
	s.calls++
	state, result, errMsg := s.handler(envelope)
	return s.svc.ApplyUpdate(context.Background(), TaskUpdateInput{
		AgentID: s.agentID,
		TaskID:  envelope.ID,
		State:   state,
		Result:  result,
		Error:   errMsg,
	})
}

func (s *policyStateTestSession) Close() error { return nil }

func seedPolicyStatePluginInstance(t *testing.T, store *storage.GormStore, pluginID, instanceID, resourceGroupID string) {
	t.Helper()
	now := time.Now().UTC()
	publicKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	fingerprintSum := sha256.Sum256(publicKey)
	fingerprint := hex.EncodeToString(fingerprintSum[:])
	digest := strings.Repeat("b", 64)
	identity := storage.PluginPackageIdentity(digest, "test-source-"+pluginID, fingerprint)
	packageRow := storage.PluginPackageRow{
		Digest: digest, Identity: identity, PluginID: pluginID, Version: "1.0.0",
		SourceID: "test-source-" + pluginID, SourceKind: "custom", SignatureKeyID: "test-key",
		SignaturePublicKey: base64.StdEncoding.EncodeToString(publicKey), SignatureFingerprint: fingerprint,
		CachePath: "cache/" + pluginID, ManifestJSON: "{}", ConfigSchemaJSON: "{}", VerifiedAt: now,
	}
	installOp := storage.PluginOperationRow{
		ID: "op-install-" + pluginID + "-" + instanceID, PluginID: pluginID, Kind: "install", Status: "succeeded",
		ActorID: "admin", AgentResultsJSON: `[]`, CreatedAt: now, CompletedAt: &now,
	}
	if err := storage.BindPluginOperationPackage(&installOp, packageRow); err != nil {
		t.Fatal(err)
	}
	installed := storage.InstalledPluginRow{
		PluginID: pluginID, ActivePackageDigest: digest, ActivePackageIdentity: identity,
		RuntimeKind: pluginsdk.RuntimeRPCService, RuntimeABI: pluginsdk.RPCABIV1, HostScope: "control-plane",
		ActiveSourceID: packageRow.SourceID, ActiveSourceKind: "custom", ActiveSignatureKeyID: "test-key",
		ActiveSignaturePublicKey: packageRow.SignaturePublicKey, ActiveSignatureFingerprint: fingerprint,
		DesiredLifecycle: "active", CurrentLifecycle: "active",
		CleanupPolicyJSON: `{"instances":"delete","grants":"delete"}`, LastOperationID: installOp.ID,
		StateVersion: 1, InstalledAt: now, UpdatedAt: now,
	}
	if err := store.InstallPlugin(t.Context(), storage.PluginInstallTransaction{
		Package: packageRow, Installed: installed, Operation: installOp,
		Audit: storage.AuditEventRow{
			ID: "audit-install-" + pluginID + "-" + instanceID, ActorID: "admin", Action: "plugin.install",
			TargetKind: "plugin", TargetID: pluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now,
		},
	}); err != nil {
		t.Fatalf("InstallPlugin() error = %v", err)
	}

	nextInstalled := installed
	nextInstalled.LastOperationID = "op-cfg-" + instanceID
	nextInstalled.UpdatedAt = now
	instance := storage.PluginInstanceRow{
		ID: instanceID, PluginID: pluginID, ResourceGroupID: resourceGroupID,
		TargetJSON: `[]`, PolicyChainsJSON: `[]`, SecretHandlesJSON: `[]`, BindingsJSON: `[]`, ConfigJSON: `{}`,
		ConfigVersion: 1, PendingPolicyChainsJSON: `[]`, PendingBindingsJSON: `[]`, PendingSecretHandlesJSON: `[]`,
		RollbackPolicyChainsJSON: `[]`, RollbackBindingsJSON: `[]`, RollbackSecretHandlesJSON: `[]`,
		DesiredEnabled: true, CurrentState: "active", StatusSummaryJSON: `{}`, UpdatedAt: now,
	}
	if err := store.ApplyPluginMutation(t.Context(), storage.PluginMutation{
		PluginID: pluginID, ExpectedActive: installed.ActivePackageDigest, ExpectedStateVersion: installed.StateVersion,
		Installed: &nextInstalled, ReplaceInstance: &instance,
		Operation: storage.PluginOperationRow{
			ID: "op-cfg-" + instanceID, PluginID: pluginID, Kind: "configure", Status: "succeeded",
			ActorID: "admin", AgentResultsJSON: `[]`, CreatedAt: now, CompletedAt: &now,
		},
		Audit: storage.AuditEventRow{
			ID: "audit-cfg-" + instanceID, ActorID: "admin", Action: "plugin.configure",
			TargetKind: "plugin", TargetID: pluginID, Result: "success", MetadataJSON: `{}`, CreatedAt: now,
		},
	}); err != nil {
		t.Fatalf("ApplyPluginMutation() error = %v", err)
	}
}

func TestPluginHostEventListProjectsEnrichedPolicyEventFieldsAndRedacts(t *testing.T) {
	t.Parallel()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.SaveAgent(t.Context(), storage.AgentRow{
		ID:         "edge-a",
		Name:       "edge-a",
		AgentToken: "edge-token-enriched",
	}); err != nil {
		t.Fatal(err)
	}
	agentSvc := NewAgentService(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store)
	eventTime := time.Now().UTC().Truncate(time.Second).Add(-time.Hour)
	if _, err := agentSvc.Heartbeat(t.Context(), HeartbeatRequest{
		AgentID: "edge-a",
		Name:    "edge-a",
		PolicyEvents: []storage.PluginPolicyEventReport{
			{
				EventID:       "waf-evt-99",
				PluginID:      "waf",
				InstanceID:    "waf-default",
				GenerationID:  "gen-42",
				EntryID:       "http:12",
				Site:          "app.example.com",
				Path:          "/api/login?token=leak",
				Method:        "post",
				Target:        "body",
				Category:      "sqli",
				Score:         18,
				MatchedSample: "Authorization: Bearer supersecret\npassword=hunter2&q=' UNION SELECT 1--",
				RequestID:     "req-abc-123",
				SourceAddress: "203.0.113.55",
				Code:          "waf.rule_match",
				Action:        "deny",
				Disposition:   "deny",
				Reason:        "anomaly_score",
				RuleID:        "sqli-001",
				RuleIDs:       "sqli-001,sqli-009",
				Digest:        "digest-1",
				CreatedAt:     eventTime,
			},
		},
	}, "edge-token-enriched"); err != nil {
		t.Fatalf("Heartbeat() error = %v", err)
	}

	manager := &PluginCapabilityManager{store: store}
	candidate := pluginhost.Candidate{
		InstanceID:      "waf-default",
		ResourceGroupID: "default",
		Identity: pluginhost.Identity{
			PluginID:   "waf",
			Generation: "gen-42",
		},
		Grants: []string{"event.emit"},
	}

	payload, err := json.Marshal(pluginsdk.EventListRequest{
		AgentID: "edge-a",
		Code:    "waf.rule_match",
		Limit:   10,
	})
	if err != nil {
		t.Fatal(err)
	}
	resp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
		Operation: pluginsdk.HostRuntimeEventList,
		Payload:   payload,
	})
	if resp.Error != nil {
		t.Fatalf("event.list error = %+v", resp.Error)
	}
	var result pluginsdk.EventListResponse
	if err := json.Unmarshal(resp.Payload, &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Events) != 1 {
		t.Fatalf("events = %+v, want 1", result.Events)
	}
	got := result.Events[0]
	if got.EventID != "waf-evt-99" ||
		got.SourceAddress != "203.0.113.55" ||
		got.Method != "POST" ||
		got.Target != "body" ||
		got.Category != "sqli" ||
		got.Score != 18 ||
		got.RequestID != "req-abc-123" ||
		got.RuleID != "sqli-001" ||
		got.RuleIDs != "sqli-001,sqli-009" ||
		got.Path != "/api/login" {
		t.Fatalf("projected event = %+v", got)
	}
	if strings.Contains(got.MatchedSample, "supersecret") || strings.Contains(got.MatchedSample, "hunter2") {
		t.Fatalf("projected matched_sample leaked plaintext secret: %q", got.MatchedSample)
	}
	if !strings.Contains(got.MatchedSample, "[REDACTED]") || !strings.Contains(got.MatchedSample, "UNION SELECT") {
		t.Fatalf("projected matched_sample = %q", got.MatchedSample)
	}
}

func TestPluginHostPolicyStateManageListDeleteOwnershipAndOffline(t *testing.T) {
	t.Parallel()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-a", Name: "edge-a"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-offline", Name: "edge-offline"}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAgent(t.Context(), storage.AgentRow{ID: "edge-other-group", Name: "edge-other-group"}); err != nil {
		t.Fatal(err)
	}
	if err := store.BindResource(t.Context(), storage.ResourceBindingRow{
		ID: "bind-other-group", ResourceKind: "agent", ResourceID: "edge-other-group",
		ResourceGroupID: "group-b", UpdatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}

	seedPolicyStatePluginInstance(t, store, "waf", "waf-default", "default")
	seedPolicyStatePluginInstance(t, store, "other.plugin", "other-inst", "default")

	tasks := NewTaskService(TaskServiceConfig{})
	t.Cleanup(func() { _ = tasks.Close() })

	var nextListResult map[string]any
	session := &policyStateTestSession{
		svc:     tasks,
		agentID: "edge-a",
		handler: func(env TaskEnvelope) (string, map[string]any, string) {
			switch env.Type {
			case TaskTypePolicyStateList:
				if nextListResult != nil {
					res := nextListResult
					nextListResult = nil
					return "completed", res, ""
				}
				return "completed", map[string]any{
					"entries": []map[string]any{
						{
							"key":    "waf:ban:http:1:198.51.100.10",
							"value":  []byte(`{"level":2,"reason":"qps"}`),
							"ttl_ms": 60000,
						},
					},
					"truncated": true,
				}, ""
			case TaskTypePolicyStateDelete:
				return "completed", map[string]any{"deleted": true}, ""
			default:
				return "failed", nil, "unexpected task type"
			}
		},
	}
	if err := tasks.RegisterSession(TaskSessionRegistration{AgentID: "edge-a", Session: session}); err != nil {
		t.Fatal(err)
	}

	manager := &PluginCapabilityManager{store: store}
	manager.SetTaskService(tasks)

	candidate := pluginhost.Candidate{
		InstanceID:      "waf-default",
		ResourceGroupID: "default",
		Identity:        pluginhost.Identity{PluginID: "waf", Generation: "gen-1"},
		Grants:          []string{pluginsdk.PermissionStorageWrite},
	}

	if pluginHostCallRequiresOperation(pluginsdk.HostRuntimeCall{Operation: pluginsdk.HostRuntimePolicyStateManage}) {
		t.Fatal("policy.state.manage unexpectedly required a durable operation id")
	}
	if pluginHostOperationPermission(pluginsdk.HostRuntimePolicyStateManage) != pluginsdk.PermissionStorageWrite {
		t.Fatal("policy.state.manage permission mapping mismatch")
	}

	// 1. List with explicit limit=50 succeeds and injects caller instance_id.
	listPayload, err := json.Marshal(pluginsdk.PolicyStateManageRequest{
		Action:  pluginsdk.PolicyStateManageActionList,
		AgentID: "edge-a",
		Prefix:  "waf:ban:http:1:",
		Limit:   50,
	})
	if err != nil {
		t.Fatal(err)
	}
	listResp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
		Operation: pluginsdk.HostRuntimePolicyStateManage,
		Payload:   listPayload,
	})
	if listResp.Error != nil {
		t.Fatalf("list error = %+v", listResp.Error)
	}
	if session.last.Type != TaskTypePolicyStateList {
		t.Fatalf("dispatched task type = %q, want %q", session.last.Type, TaskTypePolicyStateList)
	}
	if session.last.Payload["instance_id"] != "waf-default" || session.last.Payload["prefix"] != "waf:ban:http:1:" || session.last.Payload["limit"] != 50 {
		t.Fatalf("dispatched list payload = %+v", session.last.Payload)
	}
	var listed pluginsdk.PolicyStateManageResponse
	if err := json.Unmarshal(listResp.Payload, &listed); err != nil {
		t.Fatal(err)
	}
	if !listed.Truncated || len(listed.Entries) != 1 || listed.Entries[0].Key != "waf:ban:http:1:198.51.100.10" || listed.Entries[0].TTLMs != 60000 || string(listed.Entries[0].Value) != `{"level":2,"reason":"qps"}` {
		t.Fatalf("listed response = %+v", listed)
	}

	// 2. List with limit=0 defaults to PolicyStateManageMaxListLimit (200) and bypasses durable cache when OperationID is passed.
	defaultLimitPayload, _ := json.Marshal(pluginsdk.PolicyStateManageRequest{
		Action:  pluginsdk.PolicyStateManageActionList,
		AgentID: "edge-a",
		Prefix:  pluginsdk.PolicyStateManageAllowedKeyPrefix,
	})
	callsBefore := session.calls
	for i := 0; i < 2; i++ {
		resp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
			Operation:   pluginsdk.HostRuntimePolicyStateManage,
			OperationID: "live-list-op",
			Payload:     defaultLimitPayload,
		})
		if resp.Error != nil {
			t.Fatalf("default limit list[%d] error = %+v", i, resp.Error)
		}
		if session.last.Payload["limit"] != pluginsdk.PolicyStateManageMaxListLimit {
			t.Fatalf("default limit dispatched = %#v, want %d", session.last.Payload["limit"], pluginsdk.PolicyStateManageMaxListLimit)
		}
	}
	if session.calls != callsBefore+2 {
		t.Fatalf("list with operation_id cached instead of querying live state: calls=%d want=%d", session.calls, callsBefore+2)
	}

	// 3. Delete succeeds and dispatches exact key + caller instance_id.
	deletePayload, _ := json.Marshal(pluginsdk.PolicyStateManageRequest{
		Action:  pluginsdk.PolicyStateManageActionDelete,
		AgentID: "edge-a",
		Key:     "waf:ban:http:1:198.51.100.10",
	})
	delResp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
		Operation: pluginsdk.HostRuntimePolicyStateManage,
		Payload:   deletePayload,
	})
	if delResp.Error != nil {
		t.Fatalf("delete error = %+v", delResp.Error)
	}
	if session.last.Type != TaskTypePolicyStateDelete || session.last.Payload["instance_id"] != "waf-default" || session.last.Payload["key"] != "waf:ban:http:1:198.51.100.10" {
		t.Fatalf("dispatched delete task = type=%q payload=%+v", session.last.Type, session.last.Payload)
	}
	var deleted pluginsdk.PolicyStateManageResponse
	if err := json.Unmarshal(delResp.Payload, &deleted); err != nil {
		t.Fatal(err)
	}
	if !deleted.Deleted || len(deleted.Entries) != 0 {
		t.Fatalf("deleted response = %+v", deleted)
	}

	// 4. Disconnected node returns clear offline error.
	offlinePayload, _ := json.Marshal(pluginsdk.PolicyStateManageRequest{
		Action:  pluginsdk.PolicyStateManageActionList,
		AgentID: "edge-offline",
		Prefix:  pluginsdk.PolicyStateManageAllowedKeyPrefix,
	})
	offlineResp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
		Operation: pluginsdk.HostRuntimePolicyStateManage,
		Payload:   offlinePayload,
	})
	if offlineResp.Error == nil || offlineResp.Error.Code != pluginsdk.ErrorUnavailable || !offlineResp.Error.Retryable || !strings.Contains(strings.ToLower(offlineResp.Error.Message), "offline") {
		t.Fatalf("offline error = %+v, want retryable unavailable offline message", offlineResp.Error)
	}

	// 5. Missing storage.write permission is denied.
	ungranted := candidate
	ungranted.Grants = []string{"storage.read"}
	deniedPerm := manager.DispatchPluginHostResource(t.Context(), ungranted, pluginsdk.HostRuntimeCall{
		Operation: pluginsdk.HostRuntimePolicyStateManage,
		Payload:   listPayload,
	})
	if deniedPerm.Error == nil || deniedPerm.Error.Code != pluginsdk.ErrorPermissionDenied {
		t.Fatalf("ungranted error = %+v, want ErrorPermissionDenied", deniedPerm.Error)
	}

	// 6. Caller claiming another plugin's instance is denied.
	spoofed := candidate
	spoofed.InstanceID = "other-inst"
	deniedOwner := manager.DispatchPluginHostResource(t.Context(), spoofed, pluginsdk.HostRuntimeCall{
		Operation: pluginsdk.HostRuntimePolicyStateManage,
		Payload:   listPayload,
	})
	if deniedOwner.Error == nil || deniedOwner.Error.Code != pluginsdk.ErrorPermissionDenied {
		t.Fatalf("cross-plugin instance error = %+v, want ErrorPermissionDenied", deniedOwner.Error)
	}

	// 7. Caller targeting an agent bound to another resource group is denied.
	otherGroupPayload, _ := json.Marshal(pluginsdk.PolicyStateManageRequest{
		Action:  pluginsdk.PolicyStateManageActionList,
		AgentID: "edge-other-group",
		Prefix:  pluginsdk.PolicyStateManageAllowedKeyPrefix,
	})
	deniedGroup := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
		Operation: pluginsdk.HostRuntimePolicyStateManage,
		Payload:   otherGroupPayload,
	})
	if deniedGroup.Error == nil || deniedGroup.Error.Code != pluginsdk.ErrorPermissionDenied {
		t.Fatalf("cross-group agent error = %+v, want ErrorPermissionDenied", deniedGroup.Error)
	}

	// 8. Invalid prefixes, bare delete key, and over-limit requests are rejected.
	for _, raw := range []string{
		`{"action":"list","agent_id":"edge-a","prefix":"rate:key:"}`,
		`{"action":"list","agent_id":"edge-a","prefix":"waf:ban:","limit":201}`,
		`{"action":"delete","agent_id":"edge-a","key":"waf:ban:"}`,
		`{"action":"delete","agent_id":"edge-a","key":"other:key:1"}`,
		`{"action":"clear","agent_id":"edge-a"}`,
	} {
		resp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
			Operation: pluginsdk.HostRuntimePolicyStateManage,
			Payload:   json.RawMessage(raw),
		})
		if resp.Error == nil || resp.Error.Code != pluginsdk.ErrorInvalidArgument || resp.Error.Retryable {
			t.Fatalf("invalid payload %s error = %+v, want non-retryable ErrorInvalidArgument", raw, resp.Error)
		}
	}

	// 9. Out-of-prefix agent response fails closed.
	nextListResult = map[string]any{
		"entries": []map[string]any{
			{
				"key":    "waf:ban:http:2:198.51.100.99",
				"value":  []byte(`{}`),
				"ttl_ms": 1000,
			},
		},
	}
	mismatchedResp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
		Operation: pluginsdk.HostRuntimePolicyStateManage,
		Payload:   listPayload, // requested prefix "waf:ban:http:1:"
	})
	if mismatchedResp.Error == nil || mismatchedResp.Error.Code != pluginsdk.ErrorUnavailable {
		t.Fatalf("out-of-prefix agent response error = %+v, want ErrorUnavailable", mismatchedResp.Error)
	}
}
