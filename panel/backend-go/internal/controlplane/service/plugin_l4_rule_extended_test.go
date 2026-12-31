package service

import (
	"encoding/json"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/pluginhost"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	pluginsdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func newL4PluginFixture(t *testing.T, agentCaps string) (*PluginCapabilityManager, *ServiceL4RuleAPI, pluginhost.Candidate) {
	t.Helper()
	store, err := newServiceSQLiteStore(t, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	if err := store.SaveAgent(t.Context(), storage.AgentRow{
		ID:               "edge-a",
		Name:             "edge-a",
		CapabilitiesJSON: agentCaps,
	}); err != nil {
		t.Fatal(err)
	}
	cfg := config.Default()
	l4API := NewServiceL4RuleAPI(cfg, store)
	manager := &PluginCapabilityManager{store: store}
	manager.SetL4RuleService(l4API)
	candidate := pluginhost.Candidate{
		Identity:        pluginhost.Identity{PluginID: "reverse-l4", Generation: "gen-1"},
		InstanceID:      "inst-1",
		ResourceGroupID: "default",
		Grants:          []string{pluginsdk.PermissionL4Rule},
	}
	return manager, l4API, candidate
}

func TestPluginHostL4RulePartialUpdateAndExplicitClears(t *testing.T) {
	manager, l4API, candidate := newL4PluginFixture(t, `["l4","l4.rule.acl.v1","service_snapshot_v2"]`)
	sniHosts := []string{"app.example.com"}
	sniTrue := true
	sniFalse := false
	emptyHosts := []string{}

	createRaw, err := json.Marshal(pluginsdk.L4RuleRequest{
		Action:     pluginsdk.L4RuleActionCreate,
		AgentID:    "edge-a",
		Name:       "partial-update-rule",
		Protocol:   pluginsdk.L4RuleProtocolTCP,
		ListenHost: "0.0.0.0",
		ListenPort: 8443,
		Backends:   []pluginsdk.L4RuleBackend{{Host: "127.0.0.1", Port: 20443}},
		ListenMode: "tls_sni",
		SNIHosts:   &sniHosts,
		SNIDefault: &sniTrue,
		Tuning: &pluginsdk.L4RuleTuning{
			ProxyProtocol: pluginsdk.L4RuleProxyProtocolTuning{
				Decode:       true,
				Send:         true,
				TrustedPeers: []string{"10.0.0.0/8"},
			},
		},
		IPACL: &pluginsdk.L4RuleIPACL{
			AllowCIDRs: []string{"203.0.113.10/32"},
		},
		Limits: &pluginsdk.L4RuleLimits{
			MaxConnections:     128,
			IdleTimeoutSeconds: 60,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	createResp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
		Operation:   pluginsdk.HostRuntimeL4Rule,
		OperationID: "op-partial-create",
		Payload:     createRaw,
	})
	if createResp.Error != nil {
		t.Fatalf("create failed: %+v", createResp.Error)
	}
	var created pluginsdk.L4RuleResponse
	if err := json.Unmarshal(createResp.Payload, &created); err != nil {
		t.Fatal(err)
	}
	update := func(opID string, req pluginsdk.L4RuleRequest) L4Rule {
		t.Helper()
		req.Action = pluginsdk.L4RuleActionUpdate
		req.AgentID = "edge-a"
		req.RuleRef = created.RuleRef
		raw, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		resp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
			Operation:   pluginsdk.HostRuntimeL4Rule,
			OperationID: opID,
			Payload:     raw,
		})
		if resp.Error != nil {
			t.Fatalf("%s failed: %+v", opID, resp.Error)
		}
		rules, err := l4API.List(t.Context(), "edge-a")
		if err != nil || len(rules) != 1 {
			t.Fatalf("%s list failed: len=%d err=%v", opID, len(rules), err)
		}
		return rules[0]
	}

	// 1. Updating only Limits must preserve ProxyProtocol and IPACL
	got := update("op-partial-limits", pluginsdk.L4RuleRequest{
		Limits: &pluginsdk.L4RuleLimits{MaxConnections: 512, IdleTimeoutSeconds: 90},
	})
	if !got.Tuning.ProxyProtocol.Decode || !got.Tuning.ProxyProtocol.Send || len(got.Tuning.ProxyProtocol.TrustedPeers) != 1 {
		t.Fatalf("ProxyProtocol clobbered on Limits-only update: %+v", got.Tuning.ProxyProtocol)
	}
	if got.Tuning.IPACL == nil || len(got.Tuning.IPACL.AllowCIDRs) != 1 {
		t.Fatalf("IPACL clobbered on Limits-only update: %+v", got.Tuning.IPACL)
	}
	if got.Tuning.Limits == nil || got.Tuning.Limits.MaxConnections != 512 || got.Tuning.Limits.IdleTimeoutSeconds != 90 {
		t.Fatalf("Limits not updated: %+v", got.Tuning.Limits)
	}

	// 2. Unsetting SNIDefault (true -> false) while keeping SNIHosts in tls_sni mode
	got = update("op-unset-sni-default", pluginsdk.L4RuleRequest{
		SNIDefault: &sniFalse,
	})
	if got.ListenMode != "tls_sni" || got.SNIDefault || len(got.SNIHosts) != 1 || got.SNIHosts[0] != "app.example.com" {
		t.Fatalf("SNIDefault unset failed: mode=%q default=%v hosts=%v", got.ListenMode, got.SNIDefault, got.SNIHosts)
	}

	// 3. Clearing SNIHosts while setting SNIDefault back to true in tls_sni mode
	got = update("op-clear-sni-hosts", pluginsdk.L4RuleRequest{
		SNIHosts:   &emptyHosts,
		SNIDefault: &sniTrue,
	})
	if got.ListenMode != "tls_sni" || !got.SNIDefault || len(got.SNIHosts) != 0 {
		t.Fatalf("SNIHosts clear failed: mode=%q default=%v hosts=%v", got.ListenMode, got.SNIDefault, got.SNIHosts)
	}

	// 4. Clearing IPACL explicitly preserves ProxyProtocol and Limits
	got = update("op-clear-ipacl", pluginsdk.L4RuleRequest{
		IPACL: &pluginsdk.L4RuleIPACL{},
	})
	if got.Tuning.IPACL != nil {
		t.Fatalf("expected IPACL to clear to nil, got %+v", got.Tuning.IPACL)
	}
	if !got.Tuning.ProxyProtocol.Decode || got.Tuning.Limits == nil || got.Tuning.Limits.MaxConnections != 512 {
		t.Fatalf("sibling tuning clobbered on IPACL clear: %+v", got.Tuning)
	}

	// 5. Clearing ProxyProtocol explicitly preserves Limits
	got = update("op-clear-proxy", pluginsdk.L4RuleRequest{
		Tuning: &pluginsdk.L4RuleTuning{},
	})
	if got.Tuning.ProxyProtocol.Decode || got.Tuning.ProxyProtocol.Send || len(got.Tuning.ProxyProtocol.TrustedPeers) != 0 {
		t.Fatalf("expected ProxyProtocol cleared, got %+v", got.Tuning.ProxyProtocol)
	}
	if got.Tuning.Limits == nil || got.Tuning.Limits.MaxConnections != 512 {
		t.Fatalf("Limits clobbered on ProxyProtocol clear: %+v", got.Tuning)
	}

	// 6. Leaving tls_sni mode back to plain tcp and clearing Limits
	got = update("op-leave-sni-and-clear-limits", pluginsdk.L4RuleRequest{
		ListenMode: "tcp",
		SNIHosts:   &emptyHosts,
		SNIDefault: &sniFalse,
		Limits:     &pluginsdk.L4RuleLimits{},
	})
	if got.ListenMode != "tcp" || got.SNIDefault || len(got.SNIHosts) != 0 {
		t.Fatalf("failed to exit tls_sni mode: mode=%q default=%v hosts=%v", got.ListenMode, got.SNIDefault, got.SNIHosts)
	}
	if got.Tuning.Limits != nil {
		t.Fatalf("expected Limits cleared to nil, got %+v", got.Tuning.Limits)
	}
}
