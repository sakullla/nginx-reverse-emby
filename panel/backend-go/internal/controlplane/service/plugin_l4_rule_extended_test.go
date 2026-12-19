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
	req := pluginsdk.L4RuleRequest{
		Action:           pluginsdk.L4RuleActionCreate,
		AgentID:          "edge-a",
		Name:             "sni-acl-rule",
		Protocol:         pluginsdk.L4RuleProtocolTCP,
		ListenHost:       "0.0.0.0",
		ListenPort:       8443,
		Backends:         []pluginsdk.L4RuleBackend{{Host: "127.0.0.1", Port: 20443}},
		SNIHosts:         []string{"app.example.com", "*.media.example.com"},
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
