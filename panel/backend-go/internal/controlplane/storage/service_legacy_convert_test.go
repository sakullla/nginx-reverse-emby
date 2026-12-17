package storage

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestConvertLegacyServicesCore(t *testing.T) {
	httpRows, l4Rows := compileTestRows()
	httpRows = append(httpRows,
		HTTPRuleRow{ID: 20, AgentID: "edge-a", EntryToken: "t20", FrontendURL: "https://svc.example.com", BackendsJSON: `[{"url":"http://10.0.0.9"}]`,
			Enabled: true, TagsJSON: `["nre-access-service:as1"]`, RelayLayersJSON: `[[40]]`, TimeoutsJSON: `{oops`, Revision: 1},
	)
	listeners := []RelayListenerRow{{ID: 40, AgentID: "edge-b", Enabled: true}}
	access := []AccessServiceRow{{
		ID: "as1", Name: " Svc ", EntryAgentID: "edge-a", ServiceAgentID: "edge-b", RuleAgentID: "edge-a", RuleID: 20,
		DedicatedListenerAgentID: "edge-b", DedicatedListenerID: 40, RelayListenPort: 7000, RelayPublicHost: "b.example.net",
		ProbeJSON: `[{"agent_id":"edge-a","target":"http://10.0.0.9","status":"network_error"}]`,
	}}
	result := ConvertLegacyServices(LegacyServiceInput{HTTPRules: httpRows, L4Rules: l4Rows, AccessServices: access, RelayListeners: listeners})
	if len(result.Services) != 3 || result.Report.Services != 3 || result.Report.WebServices != 2 || result.Report.PortServices != 1 {
		t.Fatalf("services = %d report = %+v", len(result.Services), result.Report)
	}
	byID := map[int]Service{}
	for _, service := range result.Services {
		byID[service.ID] = service
	}
	merged := byID[20]
	if merged.Name != "Svc" || merged.ServiceAgentID != "edge-b" || merged.Routing.PathMode != ServicePathRelay || merged.Routing.ManagedListenerID != 40 || len(merged.Tags) != 0 {
		t.Fatalf("merged = %+v", merged)
	}
	if !reflect.DeepEqual(result.ListenerOwnership, map[int]int{40: 20}) || len(merged.State.Probes) != 1 {
		t.Fatalf("ownership = %+v probes = %+v", result.ListenerOwnership, merged.State.Probes)
	}
	// Rule 3 references listeners that are absent from this input; rule 20
	// has a malformed timeouts column.
	if _, ok := merged.Options.LegacyUnmapped["timeouts"]; !ok || len(result.Report.Unmapped) != 2 ||
		result.Report.Unmapped[0].ServiceID != 3 || result.Report.Unmapped[0].Field != "missing_relay_listeners" ||
		result.Report.Unmapped[1].ServiceID != 20 || result.Report.Unmapped[1].Field != "timeouts" {
		t.Fatalf("unmapped = %+v report = %+v", merged.Options.LegacyUnmapped, result.Report.Unmapped)
	}
	if byID[3].Routing.PathMode != ServicePathCustom || byID[4].Routing.PathMode != ServicePathDirect || byID[4].Name != "range" {
		t.Fatalf("routing = %+v / %+v", byID[3].Routing, byID[4].Routing)
	}
	if _, err := json.Marshal(result.Report); err != nil {
		t.Fatalf("report must serialize: %v", err)
	}
	empty := ConvertLegacyServices(LegacyServiceInput{})
	if len(empty.Services) != 0 || empty.Report.Version != ServiceMigrationReportVersion || empty.Report.Converted == nil || empty.Report.Unmapped == nil {
		t.Fatalf("empty conversion = %+v", empty)
	}
}
