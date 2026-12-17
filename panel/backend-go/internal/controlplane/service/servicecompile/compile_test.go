package servicecompile_test

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"

	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/legacy/legacytest"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/service/servicecompile"
	"github.com/sakullla/nginx-reverse-emby/panel/backend-go/internal/controlplane/storage"
)

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func convertedDataset(t *testing.T) (legacytest.Dataset, []storage.Service) {
	t.Helper()
	data := legacytest.New()
	services, _, _ := legacy.ConvertToServices(data.HTTPRules, data.L4Rules, data.AccessServices, data.RelayListeners)
	return data, services
}

func httpRowsForAgent(rows []storage.HTTPRuleRow, agentID string) []storage.HTTPRuleRow {
	filtered := []storage.HTTPRuleRow{}
	for _, row := range rows {
		if row.AgentID == agentID {
			filtered = append(filtered, row)
		}
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].ID < filtered[j].ID })
	return filtered
}

func l4RowsForAgent(rows []storage.L4RuleRow, agentID string) []storage.L4RuleRow {
	filtered := []storage.L4RuleRow{}
	for _, row := range rows {
		if row.AgentID == agentID {
			filtered = append(filtered, row)
		}
	}
	sort.Slice(filtered, func(i, j int) bool { return filtered[i].ID < filtered[j].ID })
	return filtered
}

func enableHTTP(rows []storage.HTTPRuleRow) []storage.HTTPRuleRow {
	out := append([]storage.HTTPRuleRow(nil), rows...)
	for index := range out {
		out[index].Enabled = true
	}
	return out
}

func enableL4(rows []storage.L4RuleRow) []storage.L4RuleRow {
	out := append([]storage.L4RuleRow(nil), rows...)
	for index := range out {
		out[index].Enabled = true
	}
	return out
}

// TestCompiledLegacyServicesMatchRuleSnapshots proves that every legacy rule,
// once converted to a service and compiled, yields the same per-agent
// snapshot HTTPRule/L4Rule as the original stored row, plus the same runtime
// identity (ID, agent, entry token, revision, enabled).
func TestCompiledLegacyServicesMatchRuleSnapshots(t *testing.T) {
	data, services := convertedDataset(t)
	compiled, err := servicecompile.Rows(services)
	if err != nil {
		t.Fatal(err)
	}
	if len(compiled.HTTPRules) != len(data.HTTPRules) || len(compiled.L4Rules) != len(data.L4Rules) {
		t.Fatalf("compiled %d/%d rows, want %d/%d", len(compiled.HTTPRules), len(compiled.L4Rules), len(data.HTTPRules), len(data.L4Rules))
	}
	for _, agentID := range data.AgentIDs {
		original := httpRowsForAgent(data.HTTPRules, agentID)
		projected := compiled.ForAgent(agentID).HTTPRules
		if got, want := mustJSON(t, storage.SnapshotHTTPRules(projected)), mustJSON(t, storage.SnapshotHTTPRules(original)); got != want {
			t.Fatalf("agent %s HTTP snapshot differs\n got: %s\nwant: %s", agentID, got, want)
		}
		// Disabled rules are not published; compare them too by forcing enabled.
		if got, want := mustJSON(t, storage.SnapshotHTTPRules(enableHTTP(projected))), mustJSON(t, storage.SnapshotHTTPRules(enableHTTP(original))); got != want {
			t.Fatalf("agent %s HTTP spec differs\n got: %s\nwant: %s", agentID, got, want)
		}
		for index := range original {
			if projected[index].ID != original[index].ID || projected[index].EntryToken != original[index].EntryToken ||
				projected[index].Revision != original[index].Revision || projected[index].Enabled != original[index].Enabled {
				t.Fatalf("agent %s HTTP identity differs: %+v vs %+v", agentID, projected[index], original[index])
			}
		}

		originalL4 := l4RowsForAgent(data.L4Rules, agentID)
		projectedL4 := compiled.ForAgent(agentID).L4Rules
		if got, want := mustJSON(t, storage.SnapshotL4Rules(projectedL4)), mustJSON(t, storage.SnapshotL4Rules(originalL4)); got != want {
			t.Fatalf("agent %s L4 snapshot differs\n got: %s\nwant: %s", agentID, got, want)
		}
		if got, want := mustJSON(t, storage.SnapshotL4Rules(enableL4(projectedL4))), mustJSON(t, storage.SnapshotL4Rules(enableL4(originalL4))); got != want {
			t.Fatalf("agent %s L4 spec differs\n got: %s\nwant: %s", agentID, got, want)
		}
		for index := range originalL4 {
			if projectedL4[index].ID != originalL4[index].ID || projectedL4[index].EntryToken != originalL4[index].EntryToken ||
				projectedL4[index].Revision != originalL4[index].Revision || projectedL4[index].Enabled != originalL4[index].Enabled {
				t.Fatalf("agent %s L4 identity differs: %+v vs %+v", agentID, projectedL4[index], originalL4[index])
			}
		}
	}
}

// Persisting services (row encode/decode) must not change the projection.
func TestCompiledServicesSurviveRowRoundTrip(t *testing.T) {
	_, services := convertedDataset(t)
	decoded := make([]storage.Service, 0, len(services))
	for _, service := range services {
		row, err := storage.EncodeServiceRow(service)
		if err != nil {
			t.Fatal(err)
		}
		back, err := storage.DecodeServiceRow(row)
		if err != nil {
			t.Fatal(err)
		}
		decoded = append(decoded, back)
	}
	before, err := servicecompile.Rows(services)
	if err != nil {
		t.Fatal(err)
	}
	after, err := servicecompile.Rows(decoded)
	if err != nil {
		t.Fatal(err)
	}
	if mustJSON(t, storage.SnapshotHTTPRules(after.HTTPRules)) != mustJSON(t, storage.SnapshotHTTPRules(before.HTTPRules)) ||
		mustJSON(t, storage.SnapshotL4Rules(after.L4Rules)) != mustJSON(t, storage.SnapshotL4Rules(before.L4Rules)) {
		t.Fatalf("row round trip changed the projection")
	}
	for index := range before.HTTPRules {
		if before.HTTPRules[index].EntryToken != after.HTTPRules[index].EntryToken {
			t.Fatalf("entry token lost for %d", before.HTTPRules[index].ID)
		}
	}
}

func TestCompileEntriesCarryRolesAndSpecs(t *testing.T) {
	_, services := convertedDataset(t)
	entries, err := servicecompile.CompileAll(services)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]servicecompile.Entry{}
	for _, entry := range entries {
		byKey[entry.AgentID+"/"+entry.Kind+"/"+mustJSON(t, entry.ID)] = entry
	}
	next := byKey[legacytest.AgentEdgeB+"/http/9"]
	previous := byKey[legacytest.AgentEdgeA+"/http/8"]
	if next.ServiceID != legacytest.HTTPAccessNewEntry || next.Role != servicecompile.RolePrimary || next.HTTP == nil || next.HTTP.FrontendURL != "https://move.example.com" {
		t.Fatalf("cutover target entry = %+v", next)
	}
	if previous.ServiceID != legacytest.HTTPAccessNewEntry || previous.Role != servicecompile.RolePrevious || previous.HTTP == nil {
		t.Fatalf("cutover previous entry = %+v", previous)
	}
	disabled := byKey[legacytest.AgentLocal+"/http/5"]
	if disabled.Enabled || disabled.HTTP == nil || disabled.HTTP.FrontendURL != "http://disabled.example.com" {
		t.Fatalf("disabled entry keeps its spec: %+v", disabled)
	}
	sni := byKey[legacytest.AgentEdgeB+"/l4/24"]
	if sni.L4 == nil || sni.L4.ListenMode != "tls_sni" || !reflect.DeepEqual(sni.L4.SNIHosts, []string{"a.example.com", "*.b.example.com"}) {
		t.Fatalf("tls_sni entry = %+v", sni)
	}
	if got := len(servicecompile.ForAgent(entries, legacytest.AgentEdgeB)); got != 3 {
		t.Fatalf("edge-b entries = %d", got)
	}
	if owners := servicecompile.ManagedListeners(services); !reflect.DeepEqual(owners, map[int]int{legacytest.ListenerAccessManaged: legacytest.HTTPAccessRelay}) {
		t.Fatalf("managed listeners = %+v", owners)
	}
}

func TestCompileResolvesManagedRelayAndDirectPaths(t *testing.T) {
	base := storage.Service{
		ID: 40, Kind: storage.ServiceKindWeb, EntryAgentID: "edge-a", Enabled: true,
		Entry:    storage.ServiceEntryPoint{FrontendURL: "https://svc.example.com"},
		Backends: []storage.ServiceBackend{{URL: "http://10.0.0.1"}},
	}
	relay := base
	relay.Routing = storage.ServiceRouting{PathMode: storage.ServicePathRelay, ManagedListenerID: 77, RelayObfs: true}
	entries, err := servicecompile.Compile(relay)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || !reflect.DeepEqual(entries[0].HTTP.RelayLayers, [][]int{{77}}) || !entries[0].HTTP.RelayObfs {
		t.Fatalf("relay entry = %+v", entries)
	}
	if got := servicecompile.ReferencedListeners(relay); !reflect.DeepEqual(got, []int{77}) {
		t.Fatalf("referenced listeners = %v", got)
	}
	direct := base
	direct.Routing = storage.ServiceRouting{PathMode: storage.ServicePathDirect, RelayLayers: [][]int{{77}}}
	entries, err = servicecompile.Compile(direct)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries[0].HTTP.RelayLayers) != 0 {
		t.Fatalf("direct entry must not relay: %+v", entries[0].HTTP.RelayLayers)
	}
	deleting := base
	deleting.State.Deletion = &storage.ServiceDeletion{Pending: true}
	if entries, err := servicecompile.Compile(deleting); err != nil || len(entries) != 0 {
		t.Fatalf("deleting service entries = %+v err=%v", entries, err)
	}
	clash := base
	clash.ID = 41
	if _, err := servicecompile.CompileAll([]storage.Service{base, clash, {ID: 40, Kind: storage.ServiceKindPort, EntryAgentID: "edge-a"}}); err == nil {
		t.Fatalf("two entries in one (agent, id) slot must be rejected")
	}
}
