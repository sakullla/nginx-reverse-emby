//go:build !fast && !integration

package service

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/config"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
	sdk "github.com/sakullla/nginx-reverse-emby/plugin-sdk/go"
)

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
