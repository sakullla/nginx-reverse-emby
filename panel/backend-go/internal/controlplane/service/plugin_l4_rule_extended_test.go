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
	store, err := storage.NewSQLiteStore(t.TempDir(), "local")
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

func TestPluginHostL4RuleExtendedFieldsAndLegacyACLFailClosed(t *testing.T) {
	// 1. Agent supporting l4.rule.acl.v1 persists SNI, AccessLog, IPACL, and Limits cleanly
	manager, l4API, candidate := newL4PluginFixture(t, `["l4","l4.rule.acl.v1","service_snapshot_v2"]`)
	accessLog := true
	sniHosts := []string{"app.example.com", "*.media.example.com"}
	req := pluginsdk.L4RuleRequest{
		Action:           pluginsdk.L4RuleActionCreate,
		AgentID:          "edge-a",
		Name:             "sni-acl-rule",
		Protocol:         pluginsdk.L4RuleProtocolTCP,
		ListenHost:       "0.0.0.0",
		ListenPort:       8443,
		Backends:         []pluginsdk.L4RuleBackend{{Host: "127.0.0.1", Port: 20443}},
		SNIHosts:         &sniHosts,
		AccessLogEnabled: &accessLog,
		Tuning: &pluginsdk.L4RuleTuning{
			ProxyProtocol: pluginsdk.L4RuleProxyProtocolTuning{
				Decode:       true,
				Send:         true,
				TrustedPeers: []string{"10.0.0.0/8"},
			},
		},
		IPACL: &pluginsdk.L4RuleIPACL{
			AllowCIDRs: []string{"203.0.113.10", "198.51.100.0/24"},
			DenyCIDRs:  []string{"198.51.100.99"},
		},
		Limits: &pluginsdk.L4RuleLimits{
			MaxConnections:     256,
			IdleTimeoutSeconds: 90,
		},
	}
	raw, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	resp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
		Operation:   pluginsdk.HostRuntimeL4Rule,
		OperationID: "op-l4-acl-create",
		Payload:     raw,
	})
	if resp.Error != nil {
		t.Fatalf("extended l4.rule create failed: %+v", resp.Error)
	}
	rules, err := l4API.List(t.Context(), "edge-a")
	if err != nil || len(rules) != 1 {
		t.Fatalf("l4API.List = %v, len=%d", err, len(rules))
	}
	got := rules[0]
	if got.ListenMode != "tls_sni" || len(got.SNIHosts) != 2 {
		t.Fatalf("SNI fields not projected: mode=%q hosts=%v", got.ListenMode, got.SNIHosts)
	}
	if got.AccessLogEnabled == nil || !*got.AccessLogEnabled {
		t.Fatalf("AccessLogEnabled not projected: %v", got.AccessLogEnabled)
	}
	if got.Tuning.IPACL == nil || len(got.Tuning.IPACL.AllowCIDRs) != 2 || len(got.Tuning.IPACL.DenyCIDRs) != 1 {
		t.Fatalf("IPACL not projected: %+v", got.Tuning.IPACL)
	}
	foundCanonicalIP := false
	for _, cidr := range got.Tuning.IPACL.AllowCIDRs {
		if cidr == "203.0.113.10/32" {
			foundCanonicalIP = true
		}
	}
	if !foundCanonicalIP {
		t.Fatalf("expected canonical /32 CIDR in %v", got.Tuning.IPACL.AllowCIDRs)
	}
	if got.Tuning.Limits == nil || got.Tuning.Limits.MaxConnections != 256 || got.Tuning.Limits.IdleTimeoutSeconds != 90 {
		t.Fatalf("Limits not projected: %+v", got.Tuning.Limits)
	}

	// UDP rule with IPACL and Limits must preserve them while clearing ProxyProtocol
	udpReq := pluginsdk.L4RuleRequest{
		Action:     pluginsdk.L4RuleActionCreate,
		AgentID:    "edge-a",
		Name:       "udp-acl-rule",
		Protocol:   pluginsdk.L4RuleProtocolUDP,
		ListenHost: "0.0.0.0",
		ListenPort: 5353,
		Backends:   []pluginsdk.L4RuleBackend{{Host: "127.0.0.1", Port: 25353}},
		IPACL:      &pluginsdk.L4RuleIPACL{DenyCIDRs: []string{"192.0.2.0/24"}},
		Limits:     &pluginsdk.L4RuleLimits{MaxConnections: 64, IdleTimeoutSeconds: 45},
	}
	udpRaw, _ := json.Marshal(udpReq)
	udpResp := manager.DispatchPluginHostResource(t.Context(), candidate, pluginsdk.HostRuntimeCall{
		Operation:   pluginsdk.HostRuntimeL4Rule,
		OperationID: "op-l4-udp-acl",
		Payload:     udpRaw,
	})
	if udpResp.Error != nil {
		t.Fatalf("udp l4.rule with IPACL failed: %+v", udpResp.Error)
	}
	rules, err = l4API.List(t.Context(), "edge-a")
	if err != nil || len(rules) != 2 {
		t.Fatalf("expected 2 rules, got %d err=%v", len(rules), err)
	}
	var udpRule L4Rule
	for _, r := range rules {
		if r.Protocol == "udp" {
			udpRule = r
		}
	}
	if udpRule.Tuning.IPACL == nil || len(udpRule.Tuning.IPACL.DenyCIDRs) != 1 || udpRule.Tuning.Limits == nil || udpRule.Tuning.Limits.IdleTimeoutSeconds != 45 {
		t.Fatalf("UDP rule lost IPACL/Limits through service compilation: %+v", udpRule.Tuning)
	}

	// 2. Legacy agent without l4.rule.acl.v1 must fail closed when IPACL or Limits is set
	legacyMgr, legacyAPI, legacyCand := newL4PluginFixture(t, `["l4","service_snapshot_v2"]`)
	deniedResp := legacyMgr.DispatchPluginHostResource(t.Context(), legacyCand, pluginsdk.HostRuntimeCall{
		Operation:   pluginsdk.HostRuntimeL4Rule,
		OperationID: "op-l4-legacy-acl",
		Payload:     raw,
	})
	if deniedResp.Error == nil || deniedResp.Error.Code != pluginsdk.ErrorInvalidArgument {
		t.Fatalf("expected ErrorInvalidArgument for legacy agent with IPACL, got %+v", deniedResp)
	}
	legacyRules, err := legacyAPI.List(t.Context(), "edge-a")
	if err != nil || len(legacyRules) != 0 {
		t.Fatalf("legacy agent must not persist rejected ACL rule, got %d", len(legacyRules))
	}

	// Basic rule without IPACL/Limits still succeeds on legacy agent
	basicReq := pluginsdk.L4RuleRequest{
		Action:     pluginsdk.L4RuleActionCreate,
		AgentID:    "edge-a",
		Name:       "basic-rule",
		Protocol:   pluginsdk.L4RuleProtocolTCP,
		ListenHost: "0.0.0.0",
		ListenPort: 9000,
		Backends:   []pluginsdk.L4RuleBackend{{Host: "127.0.0.1", Port: 29000}},
	}
	basicRaw, _ := json.Marshal(basicReq)
	basicResp := legacyMgr.DispatchPluginHostResource(t.Context(), legacyCand, pluginsdk.HostRuntimeCall{
		Operation:   pluginsdk.HostRuntimeL4Rule,
		OperationID: "op-l4-legacy-basic",
		Payload:     basicRaw,
	})
	if basicResp.Error != nil {
		t.Fatalf("basic rule on legacy agent failed: %+v", basicResp.Error)
	}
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
