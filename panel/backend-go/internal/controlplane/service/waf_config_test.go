//go:build !fast && !integration

package service

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

func TestIntegratedWAFPublishesIndependentSwitchesAndPreservesIPConfig(t *testing.T) {
	manager, candidate := newPolicyConsumptionFixtureFor(t, "waf", "waf-default")
	ctx := t.Context()
	store := manager.datasets.store
	const original = `{"id":"waf-default","overlay":{"mode":"deny"}}`
	if err := store.SeedHTTPRuleServices(ctx, "local", []storage.HTTPRuleRow{testHTTPWAFRuleRow(1, "local", original)}); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedL4RuleServices(ctx, "local", []storage.L4RuleRow{
		{ID: 2, AgentID: "local", Protocol: "tcp", Enabled: true, ListenHost: "127.0.0.1", ListenPort: 4241, BackendsJSON: `[{"host":"127.0.0.1","port":8080}]`},
		{ID: 3, AgentID: "local", Protocol: "udp", Enabled: true, ListenHost: "127.0.0.1", ListenPort: 4242, BackendsJSON: `[{"host":"127.0.0.1","port":8080}]`},
	}); err != nil {
		t.Fatal(err)
	}
	client := datasetHostRuntimeClient(t, manager, &candidate)
	stage := sdk.PolicyStageIdentity{Kind: "ip", PolicyID: candidate.InstanceID}
	inspect := sdk.PolicyControlRequest{Action: sdk.PolicyControlInspect, InstanceID: candidate.InstanceID, Stage: stage}
	initial, err := client.ControlPolicy(ctx, inspect)
	if err != nil || initial.Stage != stage || initial.Desired.Settings.DefaultMode == nil || *initial.Desired.Settings.DefaultMode != sdk.PolicyModeObserve {
		t.Fatalf("initial IP settings: %+v %v", initial, err)
	}
	const ipConfig = `{"schema":"sakullla.ip-policy/v1","default_action":"allow","rules":["192.0.2.0/24"]}`
	replace := sdk.PolicyControlRequest{Action: sdk.PolicyControlReplaceInstance, InstanceID: candidate.InstanceID, OperationID: "ip-settings", Stage: stage, Mode: sdk.PolicyModeEnforce, Config: json.RawMessage(ipConfig), ExpectedRevision: &initial.Desired.Version.Revision, ExpectedInstanceVersion: &initial.Desired.Version.InstanceVersion}
	if _, err := client.ControlPolicy(ctx, replace); err != nil {
		t.Fatal("IP update", err)
	}
	save := func(id, config string) sdk.HostRuntimeResponse {
		payload, err := json.Marshal(sdk.InstanceConfigRequest{Config: json.RawMessage(config)})
		if err != nil {
			t.Fatal(err)
		}
		return manager.DispatchPluginHostResource(ctx, candidate, sdk.HostRuntimeCall{Operation: sdk.HostRuntimeInstanceConfig, OperationID: id, Payload: payload})
	}
	if result := save("cross-stage", `{"ip_policy":{"schema":"sakullla.ip-policy/v1"}}`); result.Error == nil {
		t.Fatal("Web write overwrote IP config")
	}
	var revision int64
	for index, test := range []struct{ web, ip bool }{{false, true}, {true, false}, {false, false}, {true, true}} {
		config := fmt.Sprintf(`{"profile":"strict","web_disabled":%t,"ip_disabled":%t}`, !test.web, !test.ip)
		if out := save(fmt.Sprintf("switch-%d", index), config); out.Error != nil {
			t.Fatalf("%s: %+v", config, out.Error)
		}
		snapshot := latestWAFCoordinatorSnapshot(t, store, "local")
		if snapshot.Revision <= revision {
			t.Fatalf("unchanged revision %d", snapshot.Revision)
		}
		revision = snapshot.Revision
		active := map[string]bool{}
		for _, policy := range snapshot.PluginPolicies {
			for _, s := range policy.Stages {
				active[s.Kind] = true
				if s.Disabled || s.InstanceID != candidate.InstanceID || s.PolicyID != s.InstanceID {
					t.Fatalf("invalid projected identity: %+v", s)
				}
				switch s.Kind {
				case "ip":
					if !slices.Contains(s.ExtensionPoints, sdk.ExtensionL4Accept) || s.PolicySettings == nil || *s.PolicySettings.Settings.DefaultMode != sdk.PolicyModeEnforce || !strings.Contains(string(s.Config), "192.0.2.0/24") || strings.Contains(string(s.Config), "strict") {
						t.Fatalf("bad IP projection: %+v", s)
					}
				case "waf":
					if !slices.Equal(s.ExtensionPoints, []string{sdk.ExtensionHTTPRequest}) || s.PolicySettings != nil || string(s.Config) != `{"profile":"strict"}` {
						t.Fatalf("bad Web projection: %+v", s)
					}
				default:
					t.Fatalf("unexpected stage %s", s.Kind)
				}
			}
		}
		if active["waf"] != test.web || active["ip"] != test.ip {
			t.Fatalf("%s: projected %v", config, active)
		}
		if len(snapshot.Rules) != 1 || len(snapshot.L4Rules) != 2 {
			t.Fatalf("switch removed an entry: %+v", snapshot)
		}
		http := snapshot.Rules[0].PolicyRef
		if (http != nil) != (test.web || test.ip) {
			t.Fatalf("HTTP reference %+v", http)
		}
		if http != nil && strings.Contains(string(http.Overlay), "deny") != test.web {
			t.Fatalf("wrong overlay: %s", http.Overlay)
		}
		for _, l4 := range snapshot.L4Rules {
			if (l4.PolicyRef != nil) != test.ip {
				t.Fatalf("L4 reference: %+v", l4.PolicyRef)
			}
		}
		current, ok, err := store.GetHTTPRule(ctx, "local", 1)
		if err != nil || !ok || !strings.Contains(current.PolicyRefJSON, "deny") {
			t.Fatal("lost stored Web overlay", current.PolicyRefJSON, err)
		}
		list, err := client.ControlPolicy(ctx, sdk.PolicyControlRequest{Action: sdk.PolicyControlListEntries, InstanceID: candidate.InstanceID, Stage: stage})
		if err != nil || len(list.Entries) != 3 {
			t.Fatalf("IP editor lost entries during %s: %+v %v", config, list, err)
		}
		for _, snapshot := range list.Entries {
			// Use the same kind-only selector as the WAF management page.
			target := snapshot.Entry
			read := sdk.PolicyControlRequest{Action: sdk.PolicyControlInspect, Stage: sdk.PolicyStageIdentity{Kind: "ip"}, Entry: &target}
			detail, err := client.ControlPolicy(ctx, read)
			if err != nil || detail.InstanceID != candidate.InstanceID || detail.Entry == nil || *detail.Entry != target || !samePolicySettings(detail.Desired, snapshot.Desired) || string(detail.Overlay) != string(snapshot.Overlay) {
				t.Fatalf("single IP entry during %s differs from listing: %+v %v", config, detail, err)
			}
			if index != 0 {
				continue
			}
			target.Token = "entry-token-000000000009"
			if _, err := client.ControlPolicy(ctx, read); err == nil {
				t.Fatal("accepted stale token", target.Kind)
			}
			target = snapshot.Entry
			target.NodeID = "other"
			if _, err := client.ControlPolicy(ctx, read); err == nil {
				t.Fatal("accepted cross-node entry", target.Kind)
			}
			target = snapshot.Entry
			target.ID = "0" + target.ID
			if _, err := client.ControlPolicy(ctx, read); err == nil {
				t.Fatal("accepted non-canonical entry ID", target.Kind)
			}
		}
	}
	next, err := client.ControlPolicy(ctx, inspect)
	if err != nil {
		t.Fatal(err)
	}
	replace.OperationID = "stale"
	if _, err := client.ControlPolicy(ctx, replace); err == nil {
		t.Fatal("stale IP edit accepted")
	}
	replace.OperationID = "fresh"
	replace.ExpectedRevision = &next.Desired.Version.Revision
	replace.ExpectedInstanceVersion = &next.Desired.Version.InstanceVersion
	if _, err := client.ControlPolicy(ctx, replace); err != nil {
		t.Fatal(err)
	}
	row, _, err := store.GetPluginInstance(ctx, candidate.InstanceID)
	if err != nil || !strings.Contains(row.ConfigJSON, "strict") || !strings.Contains(row.ConfigJSON, "192.0.2.0/24") {
		t.Fatal("lost Web settings or IP config", row.ConfigJSON, err)
	}
}

func TestIntegratedWAFPolicyOptionsRespectVisibilityAndSwitches(t *testing.T) {
	mode := sdk.PolicyModeEnforce
	ip := storage.PolicyStage{Kind: "ip", Automatic: true, PluginID: "waf", InstanceID: "a", ExtensionPoints: []string{"http.request", "l4.accept"}, PolicySettings: &sdk.PolicySettingsSnapshot{Settings: sdk.PolicyModeSettings{DefaultMode: &mode}}}
	web := storage.PolicyStage{Kind: "waf", Automatic: true, PluginID: "waf", InstanceID: "a", ExtensionPoints: []string{"http.request"}, Config: json.RawMessage(`{"default_mode":"observe"}`)}
	other := ip
	other.InstanceID = "other"
	catalog := []storage.PluginPolicy{
		{ID: "ip-chain", Stages: []storage.PolicyStage{ip}},
		{ID: "private", Stages: []storage.PolicyStage{other}},
		{ID: "web", Stages: []storage.PolicyStage{web}},
	}
	allowed := map[string]struct{}{"a": {}}
	http := filterCapabilityPolicies("waf", "http.request", catalog, allowed)
	if len(http) != 2 || http[0].Kind != "waf" || http[0].DefaultMode != "observe" || http[1].Kind != "ip" || http[1].DefaultMode != string(mode) {
		t.Fatalf("HTTP options: %+v", http)
	}
	catalog[0].Stages[0].Disabled = true
	l4 := filterCapabilityPolicies("waf", "l4.accept", catalog, allowed)
	if len(l4) != 1 || !l4[0].Disabled || l4[0].Kind != "ip" || l4[0].DefaultMode != "" {
		t.Fatalf("L4 options: %+v", l4)
	}
}

func TestIntegratedWAFWebEntrySaveDisableAndReset(t *testing.T) {
	manager, candidate := newPolicyConsumptionFixtureFor(t, "waf", "waf-default")
	ctx := t.Context()
	store := manager.datasets.store
	manager.SetRuleService(NewServiceHTTPRuleAPI(config.Config{LocalAgentID: "local", EnableLocalAgent: true}, store))
	candidate.Grants = append(candidate.Grants, sdk.PermissionHTTPRule)
	candidate.Identity.Scopes = append(candidate.Identity.Scopes, sdk.PermissionHTTPRule)
	if err := store.SeedHTTPRuleServices(ctx, "local", []storage.HTTPRuleRow{testHTTPWAFRuleRow(1, "local", `{"id":"waf-default","overlay":{"mode":"observe"}}`)}); err != nil {
		t.Fatal(err)
	}
	row, found, err := store.GetHTTPRule(ctx, "local", 1)
	if err != nil || !found || row.EntryToken == "" {
		t.Fatal("entry token", err)
	}
	ip := storage.PluginPolicyEntryModeRow{InstanceID: candidate.InstanceID, NodeID: "local", Kind: sdk.PolicyEntryHTTP, EntryID: "1", EntryToken: row.EntryToken, Mode: string(sdk.PolicyModeEnforce), OverlayJSON: `{"rules":["192.0.2.27"]}`}
	if err := store.PutPluginPolicyEntryMode(ctx, ip, false); err != nil {
		t.Fatal(err)
	}
	request := func(op, overlay string) sdk.HostRuntimeResponse {
		t.Helper()
		in := sdk.HTTPRuleRequest{Action: sdk.HTTPRuleActionList, AgentID: "local"}
		if op != "" {
			in.Action = sdk.HTTPRuleActionCutover
			in.RuleRef = "1"
			in.Overlay = json.RawMessage(overlay)
		}
		payload, err := json.Marshal(in)
		if err != nil {
			t.Fatal(err)
		}
		return manager.DispatchPluginHostResource(ctx, candidate, sdk.HostRuntimeCall{Operation: sdk.HostRuntimeHTTPRule, OperationID: op, Payload: payload})
	}
	read := func() *sdk.PolicyRef {
		t.Helper()
		out := request("", "")
		var list sdk.HTTPRuleListResponse
		if out.Error != nil || json.Unmarshal(out.Payload, &list) != nil || len(list.Rules) != 1 {
			t.Fatalf("list=%s err=%+v", out.Payload, out.Error)
		}
		return list.Rules[0].PolicyRef
	}
	const web = `{"mode":"deny","profile":"strict","anomaly_threshold":12,"body_inspect_max_bytes":16384,"body_truncated_action":"deny","disabled_groups":["scanner_ua"],"block_response":{"status_code":451,"message":"site rule"}}`
	for _, tc := range []struct {
		op, overlay string
		webEnabled  bool
	}{
		{"structured", web, true},
		{"disabled", `{"mode":"off"}`, false},
		{"reset", "null", true},
	} {
		got := request(tc.op, tc.overlay)
		if got.Error != nil {
			t.Fatalf("%s: %+v", tc.op, got.Error)
		}
		ref := read()
		if ref == nil || ref.ID != candidate.InstanceID {
			t.Fatalf("%s: lost binding %+v", tc.op, ref)
		}
		var want, actual any
		if tc.overlay != "null" {
			if json.Unmarshal([]byte(tc.overlay), &want) != nil || json.Unmarshal(ref.Overlay, &actual) != nil {
				t.Fatalf("%s: missing overlay %s", tc.op, ref.Overlay)
			}
		} else if len(ref.Overlay) > 0 {
			t.Fatalf("reset ignored: %s", ref.Overlay)
		}
		if !reflect.DeepEqual(actual, want) {
			t.Fatalf("%s: saved %v want %v", tc.op, actual, want)
		}
		snapshot, err := store.LoadLocalSnapshot(ctx, "local")
		if err != nil || len(snapshot.Rules) != 1 || snapshot.Rules[0].PolicyRef == nil {
			t.Fatalf("%s: snapshot %v", tc.op, err)
		}
		projected := snapshot.Rules[0].PolicyRef
		if !strings.Contains(string(projected.Overlay), "192.0.2.27") || len(projected.StageModes) != 1 || projected.StageModes[0].Snapshot.Settings.EntryMode == nil || *projected.StageModes[0].Snapshot.Settings.EntryMode != sdk.PolicyModeEnforce {
			t.Fatalf("%s: lost IP entry binding %+v", tc.op, projected)
		}
		var foundWeb, foundIP bool
		for _, policy := range snapshot.PluginPolicies {
			if policy.ID != projected.ID {
				continue
			}
			for _, stage := range policy.Stages {
				foundWeb = foundWeb || stage.Kind == "waf"
				foundIP = foundIP || stage.Kind == "ip"
			}
		}
		if foundWeb != tc.webEnabled || !foundIP || strings.Contains(string(projected.Overlay), "body_inspect_max_bytes") != (tc.op == "structured") || strings.Contains(string(projected.Overlay), `"off"`) {
			t.Fatalf("%s: web=%t ip=%t overlay=%s", tc.op, foundWeb, foundIP, projected.Overlay)
		}
	}
	for i, invalid := range []string{`{"mode":"block"}`, `{"body_inspect_max_bytes":1024}`, `{"mode":"off","mode":"deny"}`, `{"block_response":{"status_code":200}}`, `{"ip_policy":{}}`} {
		if out := request(fmt.Sprintf("invalid-%d", i), invalid); out.Error == nil {
			t.Fatalf("accepted %s", invalid)
		}
	}
	candidate.InstanceID = "foreign"
	if read() != nil {
		t.Fatal("foreign Web binding exposed")
	}
	if out := request("foreign-save", web); out.Error == nil {
		t.Fatal("foreign instance replaced Web overlay")
	}
}

func TestIntegratedWAFInheritsGlobalWebModeWithoutRewritingExplicitChoices(t *testing.T) {
	manager, candidate := newPolicyConsumptionFixtureFor(t, "waf", "waf-default")
	ctx := t.Context()
	store := manager.datasets.store
	empty := testHTTPWAFRuleRow(1, "local", "")
	existing := testHTTPWAFRuleRow(2, "local", `{"id":"waf-default","overlay":{"mode":"observe"}}`)
	existing.FrontendURL = "http://audit.example"
	if err := store.SeedHTTPRuleServices(ctx, "local", []storage.HTTPRuleRow{empty, existing}); err != nil {
		t.Fatal(err)
	}
	for _, ipDisabled := range []bool{true, false} {
		cfg := fmt.Sprintf(`{"default_mode":"deny","ip_disabled":%t}`, ipDisabled)
		if err := store.PutPluginInstanceConfigJSON(ctx, candidate.InstanceID, json.RawMessage(cfg)); err != nil {
			t.Fatal(err)
		}
		created, err := applyDefaultOfficialWAFPolicyRef(ctx, store, "local", nil)
		if err != nil || created == nil || created.ID != candidate.InstanceID || len(created.Overlay) != 0 {
			t.Fatalf("new service got %+v, %v", created, err)
		}
		snapshot, err := store.LoadLocalSnapshot(ctx, "local")
		if err != nil || len(snapshot.Rules) != 2 {
			t.Fatalf("load snapshot: %v", err)
		}
		for _, rule := range snapshot.Rules {
			ref := rule.PolicyRef
			if ref == nil || strings.Contains(string(ref.Overlay), "observe") != (rule.ID == 2) {
				t.Fatalf("ip_disabled=%t rule=%d ref=%+v", ipDisabled, rule.ID, ref)
			}
			var web, ip bool
			for _, policy := range snapshot.PluginPolicies {
				if policy.ID != ref.ID {
					continue
				}
				for _, stage := range policy.Stages {
					if stage.Kind == "waf" {
						web = strings.Contains(string(stage.Config), `"default_mode":"deny"`)
					}
					if stage.Kind == "ip" {
						ip = true
					}
				}
			}
			if !web || ip == ipDisabled {
				t.Fatalf("ip_disabled=%t got web=%t ip=%t", ipDisabled, web, ip)
			}
		}
	}
	instances, err := store.ListPluginInstances(ctx, "waf")
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.plugins.attachOfficialWAFHTTPPolicyRefs(ctx, "waf", instances); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{1, 2} {
		row, ok, err := store.GetHTTPRule(ctx, "local", id)
		ref := parseRulePolicyRef(row.PolicyRefJSON)
		if err != nil || !ok || ref == nil || ref.ID != candidate.InstanceID || strings.Contains(string(ref.Overlay), "observe") != (id == 2) {
			t.Fatalf("attached rule %d: %s %v", id, row.PolicyRefJSON, err)
		}
	}
}
